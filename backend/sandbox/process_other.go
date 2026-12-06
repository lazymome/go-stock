//go:build !windows

package sandbox

import "os/exec"

func hideWindow(c *exec.Cmd) {}
