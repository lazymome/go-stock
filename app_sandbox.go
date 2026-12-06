//go:build analysis_sandbox

// Deferred prototype only. The default build uses app_sandbox_disabled.go.
// This tag exposes manual prototype APIs; it does NOT enable Agent execution.
// Restore lifecycle cleanup and finish full acceptance before any future integration.
// See docs/script-analysis-roadmap.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/sandbox"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type SandboxArtifact struct {
	Run  string `json:"run"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

var sandboxRunName = regexp.MustCompile(`^go-stock-analysis-[a-f0-9]{32}$`)

func (a *App) GetSandboxStatus() sandbox.Status {
	return sandbox.New(sandbox.LoadConfig(agent.RootDir())).Check(context.Background())
}
func (a *App) SaveSandboxConfig(cfg sandbox.Config) error {
	return sandbox.SaveConfig(agent.RootDir(), cfg)
}
func (a *App) CleanupSandbox() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return sandbox.New(sandbox.LoadConfig(agent.RootDir())).Cleanup(ctx)
}

// ImportSandboxFiles only accepts paths returned by the native picker, never model paths.
func (a *App) ImportSandboxFiles() ([]string, error) {
	selected, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择分析数据（最多 64 MiB）"})
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, nil
	}
	var files []sandbox.File
	var names []string
	for _, name := range selected {
		file, e := sandbox.ReadSelectedFile(name)
		if e != nil {
			return nil, e
		}
		files = append(files, file)
		names = append(names, file.Path)
	}
	base := filepath.Join(agent.RootDir(), "sandbox", "imports")
	existing, err := sandbox.Snapshot(base, "")
	if err != nil {
		return nil, err
	}
	if err = sandbox.ValidateFiles(append(existing, files...)); err != nil {
		return nil, err
	}
	if err = sandbox.SaveFiles(base, files); err != nil {
		return nil, err
	}
	return names, nil
}
func (a *App) ListSandboxInputs() ([]string, error) {
	files, err := sandbox.Snapshot(filepath.Join(agent.RootDir(), "sandbox", "imports"), "")
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Path)
	}
	return names, err
}
func (a *App) RemoveSandboxInput(name string) error {
	if err := sandbox.SafeName(name); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Join(agent.RootDir(), "sandbox", "imports"))
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(filepath.FromSlash(name))
}
func (a *App) ListSandboxArtifacts() ([]SandboxArtifact, error) {
	base := filepath.Join(agent.RootDir(), "outputs", "agent-sandbox")
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return []SandboxArtifact{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []SandboxArtifact{}
	for _, entry := range entries {
		if !sandboxRunName.MatchString(entry.Name()) || !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		files, e := sandbox.Snapshot(filepath.Join(base, entry.Name()), "")
		if e != nil {
			continue
		}
		for _, file := range files {
			out = append(out, SandboxArtifact{Run: entry.Name(), Path: file.Path, Size: int64(len(file.Data))})
		}
	}
	return out, nil
}
func (a *App) ExportSandboxArtifact(run, name string) (string, error) {
	if !sandboxRunName.MatchString(run) {
		return "", errors.New("无效任务")
	}
	if err := sandbox.SafeName(name); err != nil {
		return "", err
	}
	directory := filepath.Join(agent.RootDir(), "outputs", "agent-sandbox", run)
	files, err := sandbox.Snapshot(directory, "")
	if err != nil {
		return "", err
	}
	var selected *sandbox.File
	for i := range files {
		if files[i].Path == name {
			selected = &files[i]
			break
		}
	}
	if selected == nil {
		return "", errors.New("产物不存在")
	}
	destination, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出分析产物", DefaultFilename: filepath.Base(name)})
	if err != nil || destination == "" {
		return "", err
	}
	// Destination is explicitly selected by the human, not supplied by model output.
	if info, e := os.Lstat(destination); e == nil && !info.Mode().IsRegular() {
		return "", errors.New("目标不是普通文件")
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".go-stock-export-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(selected.Data); err != nil {
		f.Close()
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	if err = os.Rename(tmp, destination); err != nil {
		return "", fmt.Errorf("导出失败: %w", err)
	}
	return strings.TrimSpace(destination), nil
}
