//go:build windows
// +build windows

package main

import (
	"os"
	"os/exec"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/logger"

	"golang.org/x/sys/windows"
)

// ApplyMacUpdate 仅 macOS 实现（.app bundle 整体替换），其他平台为编译占位
func (a *App) RestartApp() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	// 停止定时任务，减少收尾期间的新写入
	if a.cron != nil {
		a.cron.Stop()
	}
	cmd := exec.Command(exePath, buildRestartArgs()...)
	// GUI 程序重启时避免闪烁控制台窗口
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	if err = cmd.Start(); err != nil {
		logger.SugaredLogger.Errorf("restart app error: %s", err.Error())
		return err
	}
	// os.Exit(0) 会跳过 defer：必须先合并 WAL 并关闭数据库再退出，
	// 否则新进程启动时要全量扫描恢复巨型 WAL（实测 2.1GB 卡 db.Init 62 秒无窗口）
	db.Close(20 * time.Second)
	_ = logger.SugaredLogger.Sync()
	os.Exit(0)
	return nil
}

// waitForProcessExit 等待指定进程退出（超时后返回），用于重启时等待旧实例释放单实例锁
func waitForProcessExit(pid int, timeout time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// 进程已退出或无法打开，无需等待
		return
	}
	defer windows.CloseHandle(h)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := windows.WaitForSingleObject(h, 2000)
		if err != nil || status == windows.WAIT_OBJECT_0 {
			return
		}
	}
}
