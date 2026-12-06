// Package testenv assigns Go test processes isolated writable paths.
package testenv

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func init() {
	if err := prepare(); err != nil {
		log.Fatalf("go-stock test storage setup failed: %v", err)
	}
}

func prepare() error {
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		return fmt.Errorf("resolve test helper source path")
	}
	projectRoot := strings.TrimSpace(os.Getenv("GO_STOCK_PROJECT_ROOT"))
	if projectRoot == "" {
		projectRoot = filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", ".."))
	}
	projectRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}

	dataRoot := strings.TrimSpace(os.Getenv("GO_STOCK_TEST_DATA_ROOT"))
	if dataRoot == "" {
		if runtime.GOOS == "windows" {
			dataRoot = `D:\stock-test-data`
		} else {
			dataRoot = filepath.Join(os.TempDir(), "go-stock-test-data")
		}
	}
	dataRoot, err = filepath.Abs(dataRoot)
	if err != nil {
		return fmt.Errorf("resolve test data root: %w", err)
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.VolumeName(dataRoot), `D:`) {
		return fmt.Errorf("test data root must be on D:, got %s", dataRoot)
	}
	if err := os.MkdirAll(filepath.Join(dataRoot, "runs"), 0o755); err != nil {
		return fmt.Errorf("create test data root: %w", err)
	}

	runRoot := strings.TrimSpace(os.Getenv("GO_STOCK_TEST_RUN_DIR"))
	if runRoot == "" {
		runRoot, err = os.MkdirTemp(filepath.Join(dataRoot, "runs"), "direct-")
		if err != nil {
			return fmt.Errorf("create isolated test run: %w", err)
		}
	} else if err := os.MkdirAll(runRoot, 0o755); err != nil {
		return fmt.Errorf("create configured test run: %w", err)
	}
	runRoot, err = filepath.Abs(runRoot)
	if err != nil {
		return fmt.Errorf("resolve test run: %w", err)
	}
	if runtime.GOOS == "windows" {
		for _, path := range []string{dataRoot, runRoot} {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return fmt.Errorf("resolve test storage path %s: %w", path, err)
			}
			if !strings.EqualFold(filepath.VolumeName(resolved), `D:`) {
				return fmt.Errorf("test storage path resolves outside D: %s", resolved)
			}
		}
	}
	if !pathIsWithin(dataRoot, runRoot) {
		return fmt.Errorf("test run must remain under the test data root: %s", runRoot)
	}
	if pathIsWithin(projectRoot, runRoot) {
		return fmt.Errorf("test run must remain outside the project tree: %s", runRoot)
	}

	pathVariables := map[string]string{
		"TEMP":                           filepath.Join(runRoot, "temp"),
		"TMP":                            filepath.Join(runRoot, "temp"),
		"GOTMPDIR":                       filepath.Join(runRoot, "go-temp"),
		"GO_STOCK_WEBVIEW_USER_DATA_DIR": filepath.Join(runRoot, "webview"),
	}
	for name, path := range pathVariables {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return fmt.Errorf("create %s directory: %w", name, err)
		}
		if runtime.GOOS == "windows" {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return fmt.Errorf("resolve %s directory: %w", name, err)
			}
			if !strings.EqualFold(filepath.VolumeName(resolved), `D:`) {
				return fmt.Errorf("%s resolves outside D: %s", name, resolved)
			}
		}
		if err := os.Setenv(name, path); err != nil {
			return fmt.Errorf("set %s: %w", name, err)
		}
	}

	values := map[string]string{
		"GO_STOCK_TEST_DATA_ROOT": dataRoot,
		"GO_STOCK_TEST_RUN_DIR":   runRoot,
		"GO_STOCK_TEST_MODE":      "1",
		"GO_STOCK_PROJECT_ROOT":   projectRoot,
		"GO_STOCK_ROOT_DIR":       runRoot,
	}
	for name, value := range values {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("set %s: %w", name, err)
		}
	}
	return nil
}

func pathIsWithin(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
