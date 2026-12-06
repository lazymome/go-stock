package tools

import (
	"context"
	"github.com/cloudwego/eino/adk/filesystem"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSandboxBackendNeverFallsBack(t *testing.T) {
	root := t.TempDir()
	backend := NewSandboxBackend(root)
	if err := backend.Write(context.Background(), &filesystem.WriteRequest{FilePath: "escape.txt", Content: "sentinel"}); err == nil {
		t.Fatal("unbound backend wrote file")
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("host file was touched")
	}
	if _, err := backend.ExecuteStreaming(context.Background(), &filesystem.ExecuteRequest{Command: "echo sentinel"}); err == nil {
		t.Fatal("unbound backend started shell")
	}
	if _, err := backend.Finish(); err != nil {
		t.Fatal(err)
	}
	backend.Bind(context.Background())
	if _, err := backend.Read(context.Background(), &filesystem.ReadRequest{FilePath: "file"}); err == nil {
		t.Fatal("finished backend reused")
	}
}
func TestLocalFilesystemRejectsLinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("junction unavailable: %v %s", err, out)
		}
	} else {
		if err := os.Symlink(outside, link); err != nil {
			t.Skip(err)
		}
	}
	backend := NewLocalFilesystemBackend(root)
	if _, err := backend.Read(context.Background(), &filesystem.ReadRequest{FilePath: "escape/sentinel.txt"}); err == nil {
		t.Fatal("read through link")
	}
	if err := backend.Write(context.Background(), &filesystem.WriteRequest{FilePath: "escape/new.txt", Content: "bad"}); err == nil {
		t.Fatal("wrote through link")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("outside file created")
	}
}
