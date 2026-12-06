// Deferred analysis prototype. Not registered by createDeepAgent in normal builds.
// See docs/script-analysis-roadmap.md before restoring runtime integration.
package tools

import (
	"context"
	"errors"
	"fmt"
	"github.com/cloudwego/eino/adk/filesystem"
	"github.com/cloudwego/eino/schema"
	"go-stock/backend/sandbox"
	"path/filepath"
	"sync"
	"time"
)

// SandboxBackend routes EVERY generic file operation and execute call into the same
// container. Typed market/memory tools remain outside this boundary by design.
type SandboxBackend struct {
	mu       sync.Mutex
	base     string
	ctx      context.Context
	session  *sandbox.Session
	finished bool
}

func NewSandboxBackend(base string) *SandboxBackend { return &SandboxBackend{base: base} }
func (b *SandboxBackend) Bind(ctx context.Context)  { b.mu.Lock(); defer b.mu.Unlock(); b.ctx = ctx }
func (b *SandboxBackend) get() (*sandbox.Session, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished {
		return nil, errors.New("本次分析沙箱已结束")
	}
	if b.session != nil {
		return b.session, nil
	}
	if b.ctx == nil {
		return nil, errors.New("沙箱尚未绑定分析任务")
	}
	files, err := sandbox.Snapshot(filepath.Join(b.base, "sandbox", "imports"), "data/")
	if err != nil {
		return nil, err
	}
	skills, err := sandbox.Snapshot(filepath.Join(b.base, "skills"), "skills/")
	if err != nil {
		return nil, err
	}
	files = append(files, skills...)
	b.session, err = sandbox.New(sandbox.LoadConfig(b.base)).Start(b.ctx, files)
	return b.session, err
}
func (b *SandboxBackend) helper(ctx context.Context, op string, req, out any) error {
	s, err := b.get()
	if err != nil {
		return err
	}
	return s.Helper(ctx, op, req, out)
}
func (b *SandboxBackend) LsInfo(ctx context.Context, req *filesystem.LsInfoRequest) (out []filesystem.FileInfo, err error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	err = b.helper(ctx, "ls", req, &out)
	return
}
func (b *SandboxBackend) Read(ctx context.Context, req *filesystem.ReadRequest) (out *filesystem.FileContent, err error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	out = &filesystem.FileContent{}
	err = b.helper(ctx, "read", req, out)
	return
}
func (b *SandboxBackend) GrepRaw(ctx context.Context, req *filesystem.GrepRequest) (out []filesystem.GrepMatch, err error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	err = b.helper(ctx, "grep", req, &out)
	return
}
func (b *SandboxBackend) GlobInfo(ctx context.Context, req *filesystem.GlobInfoRequest) (out []filesystem.FileInfo, err error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	err = b.helper(ctx, "glob", req, &out)
	return
}
func (b *SandboxBackend) Write(ctx context.Context, req *filesystem.WriteRequest) error {
	if req == nil {
		return errors.New("请求为空")
	}
	return b.helper(ctx, "write", req, nil)
}
func (b *SandboxBackend) Edit(ctx context.Context, req *filesystem.EditRequest) error {
	if req == nil {
		return errors.New("请求为空")
	}
	return b.helper(ctx, "edit", req, nil)
}
func (b *SandboxBackend) ExecuteStreaming(ctx context.Context, req *filesystem.ExecuteRequest) (*schema.StreamReader[*filesystem.ExecuteResponse], error) {
	if req == nil {
		return nil, errors.New("请求为空")
	}
	s, err := b.get()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(sandbox.LoadConfig(b.base).TimeoutSeconds)*time.Second)
	reader, writer := schema.Pipe[*filesystem.ExecuteResponse](20)
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			select {
			case <-finished:
				return
			default:
				reader.Close()
			}
		case <-finished:
		}
	}()
	go func() {
		defer cancel()
		defer close(finished)
		defer writer.Close()
		code, err := s.Execute(ctx, req.Command, func(data []byte) error {
			closed := writer.Send(&filesystem.ExecuteResponse{Output: string(data)}, nil)
			if closed {
				return errors.New("输出接收已关闭")
			}
			return nil
		})
		if err != nil {
			writer.Send(&filesystem.ExecuteResponse{Output: fmt.Sprintf("\n[%v]\n", err)}, nil)
		}
		writer.Send(&filesystem.ExecuteResponse{ExitCode: &code}, nil)
	}()
	return reader, nil
}

// Finish exports bounded regular files and then destroys the complete process tree.
func (b *SandboxBackend) Finish() (directory string, err error) {
	b.mu.Lock()
	b.finished = true
	s := b.session
	b.mu.Unlock()
	if s == nil {
		return "", nil
	}
	defer func() {
		if e := s.Close(); err == nil {
			err = e
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var files []sandbox.File
	if err := s.Helper(ctx, "export", nil, &files); err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", nil
	}
	destination := filepath.Join(b.base, "outputs", "agent-sandbox", s.Name)
	if err := sandbox.SaveFiles(destination, files); err != nil {
		return "", err
	}
	return destination, nil
}

var _ filesystem.Backend = (*SandboxBackend)(nil)
var _ filesystem.StreamingShell = (*SandboxBackend)(nil)
