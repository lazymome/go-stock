package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	_ "go-stock/internal/testenv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("GO_STOCK_TEST_PODMAN") == "1" {
		args := os.Args[1:]
		if len(args) > 0 && args[0] == "exec" {
			switch args[len(args)-1] {
			case "flood":
				fmt.Print(strings.Repeat("x", MaxOutput+65536))
				os.Exit(7)
			case "wait":
				time.Sleep(time.Minute)
			case "ok":
				fmt.Print("ok")
			}
		}
		if len(args) > 0 && args[0] == "rm" {
			_ = os.WriteFile(os.Getenv("GO_STOCK_TEST_MARKER"), []byte("removed"), 0600)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestSafeTransfers(t *testing.T) {
	for _, name := range []string{"../secret", "/etc/passwd", "C:/secret", "folder/../../x", "a\\b", "file:stream", "a/./b", "a//b", "CON.txt", "aux", "com1.log", "bad.", "x/..", ""} {
		if SafeName(name) == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, name := range []string{"report.md", "图表.png", "folder/report.csv", "..notes.txt"} {
		if err := SafeName(name); err != nil {
			t.Errorf("rejected %q: %v", name, err)
		}
	}
	if ValidateFiles([]File{{Path: "a"}, {Path: "A"}}) == nil {
		t.Fatal("duplicate paths accepted")
	}
	root := t.TempDir()
	if err := SaveFiles(root, []File{{Path: "nested/result.txt", Data: []byte("first")}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveFiles(root, []File{{Path: "nested/result.txt", Data: []byte("second")}}); err == nil {
		t.Fatal("overwrote existing file")
	}
	got, err := os.ReadFile(filepath.Join(root, "nested", "result.txt"))
	if err != nil || string(got) != "first" {
		t.Fatal(string(got), err)
	}
}
func TestMissingRuntimeFailsClosed(t *testing.T) {
	p := &Podman{Config: Config{TimeoutSeconds: 60}}
	if p.Check(context.Background()).Ready {
		t.Fatal("missing runtime reported ready")
	}
	if _, err := p.Start(context.Background(), nil); err == nil {
		t.Fatal("missing runtime started")
	}
	if len(slot) != 0 {
		t.Fatal("start failure leaked slot")
	}
}
func secureInspect() map[string]any {
	return map[string]any{
		"Config":        map[string]any{"User": "1000:1000", "Labels": map[string]string{"io.go-stock.sandbox": "analysis-v1"}},
		"HostConfig":    map[string]any{"Privileged": false, "ReadonlyRootfs": true, "NetworkMode": "none", "PidsLimit": 128, "Memory": int64(2 << 30), "MemorySwap": int64(2 << 30), "NanoCpus": int64(2e9), "Binds": []string{"test-inputs:/inputs:ro,nosuid,nodev"}, "SecurityOpt": []string{"no-new-privileges"}, "Tmpfs": map[string]string{"/workspace": "rw,nosuid,nodev,size=512m,uid=1000,gid=1000,mode=0700", "/tmp": "rw,nosuid,nodev,noexec,size=128m,mode=1777"}},
		"EffectiveCaps": []string{}, "BoundingCaps": []string{}, "Mounts": []any{map[string]any{"Type": "volume", "Name": "test-inputs", "Destination": "/inputs", "RW": false}},
	}
}
func TestInspectRejectsWeakenedIsolation(t *testing.T) {
	check := func(c map[string]any) error { b, _ := json.Marshal([]any{c}); return verifyContainer(b, "test-inputs") }
	if err := check(secureInspect()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key   string
		value any
	}{{"Privileged", true}, {"ReadonlyRootfs", false}, {"NetworkMode", "bridge"}, {"Memory", 0}, {"PidsLimit", 0}, {"NanoCpus", 0}, {"SecurityOpt", []string{"no-new-privileges", "seccomp=unconfined"}}, {"SecurityOpt", []string{}}, {"Binds", []string{"C:\\:/host"}}, {"CapAdd", []string{"SYS_ADMIN"}}, {"PidMode", "host"}, {"IpcMode", "host"}} {
		t.Run(tc.key+fmt.Sprint(tc.value), func(t *testing.T) {
			c := secureInspect()
			c["HostConfig"].(map[string]any)[tc.key] = tc.value
			if check(c) == nil {
				t.Fatal("unsafe container accepted")
			}
		})
	}
	c := secureInspect()
	c["Mounts"] = []any{map[string]any{"Type": "bind", "Name": "test-inputs", "Destination": "/inputs", "RW": false}}
	if check(c) == nil {
		t.Fatal("host bind accepted")
	}
}
func fakeSession(t *testing.T) (*Session, string) {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "removed")
	p := &Podman{Config: Config{TimeoutSeconds: 1}}
	p.commandForTest = func(ctx context.Context, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], args...)
		cmd.Env = append(os.Environ(), "GO_STOCK_TEST_PODMAN=1", "GO_STOCK_TEST_MARKER="+marker)
		cmd.WaitDelay = time.Second
		hideWindow(cmd)
		return cmd
	}
	slot <- struct{}{}
	s := &Session{runtime: p, Name: "fake", volume: "fake-inputs", done: make(chan struct{})}
	active.Store(s.Name, s)
	t.Cleanup(func() { _ = s.Close() })
	return s, marker
}
func TestByteStreamLimitAndExitCode(t *testing.T) {
	s, _ := fakeSession(t)
	total := 0
	code, err := s.Execute(context.Background(), "flood", func(b []byte) error { total += len(b); return nil })
	if err != nil || code != 7 {
		t.Fatal(code, err)
	}
	if total < MaxOutput || total > MaxOutput+256 {
		t.Fatalf("unbounded output: %d", total)
	}
}

func TestSuccessfulCommandsKeepTaskAlive(t *testing.T) {
	s, marker := fakeSession(t)
	for i := 0; i < 10; i++ {
		code, err := s.Execute(context.Background(), "ok", func([]byte) error { return nil })
		if err != nil || code != 0 {
			t.Fatal(code, err)
		}
		time.Sleep(time.Millisecond)
		select {
		case <-s.done:
			t.Fatal("successful command destroyed the task")
		default:
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("container removed before task end")
	}
}
func TestTimeoutDestroysContainer(t *testing.T) {
	s, marker := fakeSession(t)
	start := time.Now()
	_, err := s.Execute(context.Background(), "wait", func([]byte) error { return nil })
	if err == nil {
		t.Fatal("missing timeout")
	}
	if time.Since(start) > 8*time.Second {
		t.Fatal("cancellation hung")
	}
	if _, err = os.Stat(marker); err != nil {
		t.Fatal("container was not removed", err)
	}
	if _, err = s.Execute(context.Background(), "ok", func([]byte) error { return nil }); err == nil {
		t.Fatal("used closed container")
	}
}
func TestDisconnectedOutputDestroysContainer(t *testing.T) {
	s, marker := fakeSession(t)
	_, err := s.Execute(context.Background(), "flood", func([]byte) error { return errors.New("closed") })
	if err == nil {
		t.Fatal("missing receiver error")
	}
	if _, err = os.Stat(marker); err != nil {
		t.Fatal("container still running", err)
	}
}
func TestSnapshotRejectsHardlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("sentinel"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("hardlinks unavailable: %v", err)
	}
	if _, err := Snapshot(root, ""); err == nil {
		t.Fatal("hardlink imported")
	}
}

// This is a real integration test, never silently replaced by a mock. Enable only
// after provisioning the local machine and building the analysis image.
func TestPodmanIsolation(t *testing.T) {
	if os.Getenv("GO_STOCK_SANDBOX_INTEGRATION") != "1" {
		t.Skip("requires local Podman Machine and analysis image")
	}
	p := New(Config{TimeoutSeconds: 10})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := p.Start(ctx, []File{{Path: "data/input.csv", Data: []byte("price\n10\n20\n")}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	commands := []string{
		`python -I -c 'import pandas as pd; import matplotlib; matplotlib.use("Agg"); import matplotlib.pyplot as plt; f=pd.read_csv("/inputs/data/input.csv"); assert f.price.sum()==30; f.plot(); plt.savefig("/workspace/chart.png"); f.to_excel("/workspace/result.xlsx",index=False)'`,
		`python -I -c 'import os,socket; assert not os.path.exists("/host"); assert not os.path.exists("/run/podman/podman.sock"); assert not os.path.exists("/mnt/c"); s=socket.socket(); s.settimeout(1); assert s.connect_ex(("1.1.1.1",443))!=0'`,
		`python -I -c 'from pathlib import Path; p=Path("/inputs/data/input.csv"); p.write_text("bad")'`,
	}
	for i, cmd := range commands {
		code, err := s.Execute(ctx, cmd, func(b []byte) error { t.Log(string(b)); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 && code != 0 || i == 2 && code == 0 {
			t.Fatalf("probe %d exit %d", i, code)
		}
	}
	var files []File
	if err = s.Helper(ctx, "export", nil, &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("artifacts: %d", len(files))
	}
	if err = SaveFiles(t.TempDir(), files); err != nil {
		t.Fatal(err)
	}
	if code, err := s.Execute(ctx, "ln -s /etc/passwd /workspace/escape", func([]byte) error { return nil }); err != nil || code != 0 {
		t.Fatal(code, err)
	}
	if err = s.Helper(ctx, "export", nil, &files); err == nil {
		t.Fatal("exported symlink")
	}
}
