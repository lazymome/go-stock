//go:build !analysis_sandbox

package main

import (
	"errors"
	"go-stock/backend/sandbox"
)

// Keep the Wails API shape stable for old bindings, but make normal builds inert.
// No filesystem access, runtime detection, dialogs, or subprocesses are allowed here.
// Script analysis is deferred until docs/script-analysis-roadmap.md is accepted.
const scriptAnalysisDeferred = "脚本分析暂未开放，当前版本优先完善看盘与基础功能；无需安装沙箱运行时。"

type SandboxArtifact struct {
	Run  string `json:"run"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (a *App) GetSandboxStatus() sandbox.Status {
	return sandbox.Status{Ready: false, Message: scriptAnalysisDeferred, Config: sandbox.Config{TimeoutSeconds: 60}}
}
func (a *App) SaveSandboxConfig(sandbox.Config) error { return errors.New(scriptAnalysisDeferred) }
func (a *App) CleanupSandbox() error                  { return errors.New(scriptAnalysisDeferred) }
func (a *App) ImportSandboxFiles() ([]string, error) {
	return nil, errors.New(scriptAnalysisDeferred)
}
func (a *App) ListSandboxInputs() ([]string, error) { return []string{}, nil }
func (a *App) RemoveSandboxInput(string) error      { return errors.New(scriptAnalysisDeferred) }
func (a *App) ListSandboxArtifacts() ([]SandboxArtifact, error) {
	return []SandboxArtifact{}, nil
}
func (a *App) ExportSandboxArtifact(string, string) (string, error) {
	return "", errors.New(scriptAnalysisDeferred)
}
