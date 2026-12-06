// Package sandbox runs untrusted analysis code in a rootless Podman container.
// There is deliberately no host-shell fallback and no model-controlled runtime flags.
// Deferred prototype: normal application/Agent lifecycles do not call this runtime.
// Resume only after the acceptance gates in docs/script-analysis-roadmap.md.
package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go-stock/backend/logger"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const Image = "localhost/go-stock-analysis:1"
const Machine = "go-stock-analysis"
const label = "io.go-stock.sandbox=analysis-v1"
const MaxOutput = 4 << 20
const MaxTransfer = 64 << 20
const MaxFiles = 1000

type Config struct {
	TimeoutSeconds int `json:"timeoutSeconds"`
}
type Status struct {
	Ready   bool   `json:"ready"`
	Message string `json:"message"`
	Image   string `json:"image"`
	Version string `json:"version"`
	Config  Config `json:"config"`
}
type File struct {
	Path string `json:"path"`
	Data []byte `json:"data"`
}
type Runtime interface {
	Check(context.Context) Status
	Start(context.Context, []File) (*Session, error)
	Cleanup(context.Context) error
}
type Podman struct {
	Binary         string
	Config         Config
	commandForTest func(context.Context, ...string) *exec.Cmd
}

var slot = make(chan struct{}, 1)
var active sync.Map

func New(cfg Config) *Podman {
	if cfg.TimeoutSeconds < 1 || cfg.TimeoutSeconds > 300 {
		cfg.TimeoutSeconds = 60
	}
	binary, _ := exec.LookPath("podman")
	return &Podman{Binary: binary, Config: cfg}
}

// The client needs the user's Podman configuration, but does not inherit arbitrary secrets.
func clientEnv() []string {
	var env []string
	for _, k := range []string{"PATH", "SystemRoot", "WINDIR", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}
func (p *Podman) command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if p.commandForTest != nil {
		return p.commandForTest(ctx, args...), nil
	}
	if p.Binary == "" {
		return nil, errors.New("未找到 Podman；请按沙箱安装说明准备运行环境，宿主 Shell 已禁用")
	}
	if runtime.GOOS != "linux" {
		args = append([]string{"--connection", Machine}, args...)
	} else {
		args = append([]string{"--remote=false"}, args...)
	}
	cmd := exec.CommandContext(ctx, p.Binary, args...)
	cmd.Env = clientEnv()
	cmd.WaitDelay = 2 * time.Second
	hideWindow(cmd)
	return cmd, nil
}

type cappedWriter struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *cappedWriter) Write(v []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(v)
	left := b.limit - b.buf.Len()
	if left > 0 {
		if left > n {
			left = n
		}
		b.buf.Write(v[:left])
	}
	if n > left {
		b.overflow = true
	}
	return n, nil
}
func (p *Podman) call(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	cmd, err := p.command(ctx, args...)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(input)
	out := &cappedWriter{limit: MaxTransfer * 2}
	stderr := &cappedWriter{limit: 4096}
	cmd.Stdout = out
	cmd.Stderr = stderr
	if err = cmd.Run(); err != nil {
		return nil, fmt.Errorf("Podman 操作失败: %w (%s)", err, strings.TrimSpace(stderr.buf.String()))
	}
	if out.overflow {
		return nil, errors.New("沙箱响应超过传输上限")
	}
	return out.buf.Bytes(), nil
}
func (p *Podman) Check(ctx context.Context) Status {
	st := Status{Image: Image, Config: p.Config}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if runtime.GOOS != "linux" {
		connections, e := p.call(ctx, nil, "system", "connection", "list", "--format", "json")
		if e != nil {
			st.Message = e.Error()
			return st
		}
		var list []struct{ Name, URI string }
		if json.Unmarshal(connections, &list) != nil {
			st.Message = "无法核验本地 Podman 连接"
			return st
		}
		local := false
		for _, c := range list {
			if c.Name == Machine {
				u, e := url.Parse(c.URI)
				if e == nil {
					ip := net.ParseIP(u.Hostname())
					local = u.Scheme == "ssh" && ip != nil && ip.IsLoopback()
				}
			}
		}
		if !local {
			st.Message = "需要名为 go-stock-analysis 的本机 Podman Machine 连接；拒绝远程执行"
			return st
		}
	}
	b, err := p.call(ctx, nil, "info", "--format", "json")
	if err != nil {
		st.Message = err.Error()
		return st
	}
	var info struct {
		Host struct {
			Security      struct{ Rootless bool }
			CgroupVersion string
		}
		Version struct{ Version string }
	}
	if json.Unmarshal(b, &info) != nil || !info.Host.Security.Rootless || info.Host.CgroupVersion != "v2" {
		st.Message = "需要 rootless Podman 和 cgroup v2；不会降级执行"
		return st
	}
	st.Version = info.Version.Version
	if _, err = p.call(ctx, nil, "image", "exists", Image); err != nil {
		st.Message = "分析镜像尚未准备；请先运行本地镜像构建脚本"
		return st
	}
	st.Ready = true
	st.Message = "离线沙箱已就绪（任务启动时仍会核验隔离配置）"
	return st
}

func secureArgs(name string) []string {
	return []string{"--name", name, "--label", label, "--pull=never", "--network=none", "--http-proxy=false", "--image-volume=ignore", "--read-only", "--read-only-tmpfs=false", "--user=1000:1000", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=128", "--memory=2g", "--memory-swap=2g", "--cpus=2", "--cgroupns=private", "--ipc=private", "--pid=private", "--uts=private", "--no-hosts", "--log-driver=none", "--env=HOME=/workspace", "--env=TMPDIR=/tmp", "--env=PYTHONNOUSERSITE=1", "--env=MPLCONFIGDIR=/tmp/matplotlib", "--tmpfs=/tmp:rw,nosuid,nodev,noexec,size=128m,mode=1777"}
}
func (p *Podman) Start(ctx context.Context, files []File) (s *Session, err error) {
	select {
	case slot <- struct{}{}:
	default:
		return nil, errors.New("已有分析沙箱任务运行，请等待完成")
	}
	release := true
	defer func() {
		if release {
			<-slot
		}
	}()
	if err = ValidateFiles(files); err != nil {
		return nil, err
	}
	if files == nil {
		files = []File{}
	}
	st := p.Check(ctx)
	if !st.Ready {
		return nil, errors.New(st.Message)
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return nil, err
	}
	name := "go-stock-analysis-" + hex.EncodeToString(random[:])
	volume := name + "-inputs"
	cleanup := func() {
		c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p.call(c, nil, "rm", "--force", name, name+"-seed")
		p.call(c, nil, "volume", "rm", "--force", volume)
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()
	if _, err = p.call(ctx, nil, "volume", "create", "--label", label, volume); err != nil {
		return nil, err
	}
	// The short-lived seed container only receives broker-selected bytes. It has the
	// same restrictions as the task, except that the input volume must be writable.
	args := append([]string{"run", "--rm", "--interactive"}, secureArgs(name+"-seed")...)
	args = append(args, "--mount", "type=volume,src="+volume+",dst=/inputs,U=true", "--entrypoint=/usr/local/bin/python", Image, "-I", "/opt/go-stock/helper.py", "seed")
	payload, _ := json.Marshal(files)
	if _, err = p.call(ctx, payload, args...); err != nil {
		return nil, err
	}
	args = append([]string{"create"}, secureArgs(name)...)
	args = append(args, "--workdir=/workspace", "--tmpfs=/workspace:rw,nosuid,nodev,size=512m,uid=1000,gid=1000,mode=0700", "--mount", "type=volume,src="+volume+",dst=/inputs,ro=true", "--entrypoint=/usr/local/bin/python", Image, "-I", "-c", "import time; time.sleep(86400)")
	if _, err = p.call(ctx, nil, args...); err != nil {
		return nil, err
	}
	b, e := p.call(ctx, nil, "inspect", name)
	if e != nil {
		return nil, e
	}
	if err = verifyContainer(b, volume); err != nil {
		return nil, err
	}
	if _, err = p.call(ctx, nil, "start", name); err != nil {
		return nil, err
	}
	if _, err = p.call(ctx, []byte("null"), "exec", "--interactive", name, "/usr/local/bin/python", "-I", "/opt/go-stock/helper.py", "attest"); err != nil {
		return nil, fmt.Errorf("运行时隔离核验失败: %w", err)
	}
	s = &Session{runtime: p, Name: name, volume: volume, done: make(chan struct{})}
	active.Store(name, s)
	logger.SugaredLogger.Infof("analysis sandbox started: task=%s runtime=%s image=%s", name, st.Version, Image)
	release = false
	go func() {
		select {
		case <-ctx.Done():
			s.Close()
		case <-s.done:
		}
	}()
	return s, nil
}

// Reject unexpected mounts and weakened limits before any model code is executed.
func verifyContainer(b []byte, volume string) error {
	var list []struct {
		Config struct {
			User   string
			Labels map[string]string
		}
		HostConfig struct {
			Privileged, ReadonlyRootfs              bool
			NetworkMode, PidMode, IpcMode           string
			Binds, CapAdd, SecurityOpt              []string
			PidsLimit, Memory, MemorySwap, NanoCpus int64
			Tmpfs                                   map[string]string
		}
		EffectiveCaps, BoundingCaps []string
		Mounts                      []struct {
			Type, Name, Destination string
			RW                      bool
		}
	}
	if json.Unmarshal(b, &list) != nil || len(list) != 1 {
		return errors.New("无法核验容器配置")
	}
	c := list[0]
	h := c.HostConfig
	valid := c.Config.User == "1000:1000" && c.Config.Labels["io.go-stock.sandbox"] == "analysis-v1" && !h.Privileged && h.ReadonlyRootfs && h.NetworkMode == "none" && len(h.CapAdd) == 0 && len(c.EffectiveCaps) == 0 && len(c.BoundingCaps) == 0 && h.PidsLimit == 128 && h.Memory == 2<<30 && h.MemorySwap == 2<<30 && h.NanoCpus == 2e9 && h.PidMode != "host" && h.IpcMode != "host"
	// Podman includes named volumes in HostConfig.Binds as well as Mounts.
	for _, bind := range h.Binds {
		parts := strings.Split(bind, ":")
		if len(parts) != 3 || parts[0] != volume || parts[1] != "/inputs" || !strings.Contains(","+parts[2]+",", ",ro,") {
			valid = false
		}
	}
	nnp := false
	for _, opt := range h.SecurityOpt {
		if opt == "no-new-privileges" || opt == "no-new-privileges=true" {
			nnp = true
		}
		if strings.Contains(opt, "unconfined") {
			valid = false
		}
	}
	inputs := 0
	for _, m := range c.Mounts {
		switch m.Destination {
		case "/inputs":
			if m.Type != "volume" || m.Name != volume || m.RW {
				valid = false
			}
			inputs++
		case "/workspace", "/tmp":
			if m.Type != "tmpfs" {
				valid = false
			}
		default:
			valid = false
		}
	}
	for dest, size := range map[string]string{"/workspace": "size=512m", "/tmp": "size=128m"} {
		opts := strings.ToLower(h.Tmpfs[dest])
		if !strings.Contains(opts, size) || !strings.Contains(opts, "nosuid") || !strings.Contains(opts, "nodev") {
			valid = false
		}
	}
	if !valid || !nnp || inputs != 1 {
		return errors.New("容器隔离或资源配置不符合策略，已拒绝启动")
	}
	return nil
}

type Session struct {
	runtime      *Podman
	Name, volume string
	mu           sync.Mutex
	closeMu      sync.Mutex
	once         sync.Once
	done         chan struct{}
	closed       bool
}

func (s *Session) Close() error {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closed {
		return nil
	}
	s.once.Do(func() { close(s.done) })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := s.runtime.call(ctx, nil, "rm", "--force", "--ignore", s.Name); err != nil {
		return err
	}
	if _, err := s.runtime.call(ctx, nil, "volume", "exists", s.volume); err == nil {
		if _, err = s.runtime.call(ctx, nil, "volume", "rm", "--force", s.volume); err != nil {
			return err
		}
	} else {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return err
		}
	}
	s.closed = true
	active.Delete(s.Name)
	<-slot
	logger.SugaredLogger.Infof("analysis sandbox removed: task=%s", s.Name)
	return nil
}
func (s *Session) Helper(ctx context.Context, op string, req any, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return errors.New("沙箱任务已结束")
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.runtime.Config.TimeoutSeconds)*time.Second)
	defer cancel()
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	b, err = s.runtime.call(ctx, b, "exec", "--interactive", s.Name, "/usr/local/bin/python", "-I", "/opt/go-stock/helper.py", op)
	if err != nil {
		if ctx.Err() != nil {
			s.Close()
		}
		return err
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}
func (s *Session) Execute(ctx context.Context, command string, emit func([]byte) error) (exitCode int, runError error) {
	started := time.Now()
	defer func() {
		logger.SugaredLogger.Infof("analysis sandbox command finished: task=%s exit=%d failed=%t elapsed=%s", s.Name, exitCode, runError != nil, time.Since(started).Round(time.Millisecond))
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return -1, errors.New("沙箱任务已结束")
	default:
	}
	if strings.TrimSpace(command) == "" || len(command) > 1<<20 {
		return -1, errors.New("命令为空或过长")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.runtime.Config.TimeoutSeconds)*time.Second)
	defer cancel()
	cmd, err := s.runtime.command(ctx, "exec", s.Name, "/bin/sh", "-c", command)
	if err != nil {
		return -1, err
	}
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err = cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return -1, err
	}
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			select {
			case <-finished:
				return
			default:
				_ = s.Close()
			}
		case <-finished:
		}
	}()
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait(); pw.Close() }()
	defer pr.Close()
	buf := make([]byte, 16*1024)
	total := 0
	truncated := false
	for {
		n, e := pr.Read(buf)
		if n > 0 {
			left := MaxOutput - total
			if left > n {
				left = n
			}
			if left > 0 {
				if err = emit(buf[:left]); err != nil {
					cancel()
					s.Close()
					break
				}
				total += left
			}
			if n > left && !truncated {
				truncated = true
				logger.SugaredLogger.Warnf("analysis sandbox output truncated: task=%s limit=%d", s.Name, MaxOutput)
				if err = emit([]byte("\n[输出超过 4 MiB，后续输出已丢弃]\n")); err != nil {
					cancel()
					s.Close()
					break
				}
			}
		}
		if e != nil {
			break
		}
	}
	pr.Close() // Unblock exec's output copier when the consumer stops before EOF.
	runErr := <-wait
	close(finished)
	if ctx.Err() != nil {
		_ = s.Close()
		return -1, fmt.Errorf("沙箱命令已取消或超时: %w", ctx.Err())
	}
	if err != nil {
		return -1, err
	}
	if runErr != nil {
		var e *exec.ExitError
		if errors.As(runErr, &e) {
			return e.ExitCode(), nil
		}
		return -1, runErr
	}
	return 0, nil
}
func (p *Podman) Cleanup(ctx context.Context) error {
	// Do not disrupt active work when the settings page asks to clean stale resources.
	var retryErr error
	active.Range(func(_, v any) bool {
		s := v.(*Session)
		select {
		case <-s.done:
			retryErr = s.Close()
			return retryErr == nil
		default:
			retryErr = errors.New("分析任务运行中，无法清理")
			return false
		}
	})
	if retryErr != nil {
		return retryErr
	}
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	default:
		return errors.New("分析任务运行中，无法清理")
	}
	b, err := p.call(ctx, nil, "ps", "--all", "--filter", "label="+label, "--format", "{{.ID}}")
	if err != nil {
		return err
	}
	for _, id := range strings.Fields(string(b)) {
		if _, err = p.call(ctx, nil, "rm", "--force", id); err != nil {
			return err
		}
	}
	b, err = p.call(ctx, nil, "volume", "ls", "--filter", "label="+label, "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	for _, id := range strings.Fields(string(b)) {
		if _, err = p.call(ctx, nil, "volume", "rm", id); err != nil {
			return err
		}
	}
	return nil
}
func CloseAll() { active.Range(func(_, v any) bool { _ = v.(*Session).Close(); return true }) }

func ValidateFiles(files []File) error {
	if len(files) > MaxFiles {
		return errors.New("文件数量超过 1000")
	}
	total := 0
	seen := map[string]bool{}
	for _, f := range files {
		if err := SafeName(f.Path); err != nil {
			return err
		}
		key := strings.ToLower(f.Path)
		if seen[key] {
			return errors.New("重复文件名")
		}
		seen[key] = true
		total += len(f.Data)
		if total > MaxTransfer {
			return errors.New("文件总量超过 64 MiB")
		}
	}
	return nil
}
func SafeName(name string) error {
	if name == "" || !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return errors.New("非法文件路径")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return errors.New("非法路径分量")
		}
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || strings.HasPrefix(stem, "COM") && len(stem) == 4 || strings.HasPrefix(stem, "LPT") && len(stem) == 4 {
			return errors.New("保留文件名")
		}
	}
	return nil
}

// SaveFiles never extracts archives or follows links supplied by the analysis process.
func SaveFiles(directory string, files []File) error {
	if err := ValidateFiles(files); err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range files {
		if err = root.MkdirAll(filepath.Dir(filepath.FromSlash(f.Path)), 0700); err != nil {
			return err
		}
		out, e := root.OpenFile(filepath.FromSlash(f.Path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = out.Write(f.Data)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
