//go:build !analysis_sandbox

package main

import (
	"go-stock/backend/sandbox"
	"testing"
)

func TestDeferredSandboxAPIsAreInert(t *testing.T) {
	// An uninitialised receiver has no Wails context or application data directory.
	// All default APIs must still return immediately without dialogs/runtime access.
	var app *App
	status := app.GetSandboxStatus()
	if status.Ready || status.Version != "" || status.Image != "" || status.Message != scriptAnalysisDeferred {
		t.Fatalf("unexpected deferred status: %+v", status)
	}
	for name, err := range map[string]error{
		"save":    app.SaveSandboxConfig(sandbox.Config{TimeoutSeconds: 30}),
		"cleanup": app.CleanupSandbox(),
		"remove":  app.RemoveSandboxInput("existing.csv"),
	} {
		if err == nil || err.Error() != scriptAnalysisDeferred {
			t.Fatalf("%s must reject deferred operation: %v", name, err)
		}
	}
	if files, err := app.ImportSandboxFiles(); err == nil || len(files) != 0 {
		t.Fatal("import must be disabled")
	}
	if file, err := app.ExportSandboxArtifact("run", "result.xlsx"); err == nil || file != "" {
		t.Fatal("export must be disabled")
	}
	if files, err := app.ListSandboxInputs(); err != nil || len(files) != 0 {
		t.Fatal("input listing must be empty without reading disk")
	}
	if files, err := app.ListSandboxArtifacts(); err != nil || len(files) != 0 {
		t.Fatal("artifact listing must be empty without reading disk")
	}
}
