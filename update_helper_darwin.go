//go:build darwin
// +build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go-stock/backend/db"
)

func (a *App) RestartApp() error {
	// 停止定时任务，减少收尾期间的新写入
	if a.cron != nil {
		a.cron.Stop()
	}
	if bundleRoot, _, err := currentAppBundle(); err == nil {
		openArgs := append([]string{"open", "-n", bundleRoot, "--args"}, buildRestartArgs()...)
		if err = exec.Command(openArgs[0], openArgs[1:]...).Start(); err == nil {
			// os.Exit(0) 会跳过 defer：必须先合并 WAL 并关闭数据库再退出，
			// 避免新进程启动时扫描恢复巨型 WAL 而长时间无响应
			db.Close(20 * time.Second)
			os.Exit(0)
			return nil
		}
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if err = exec.Command(exePath, buildRestartArgs()...).Start(); err != nil {
		return err
	}
	db.Close(20 * time.Second)
	os.Exit(0)
	return nil
}

// waitForProcessExit 等待指定进程退出（超时后返回），用于重启时等待旧实例释放单实例锁
func waitForProcessExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		// 信号 0 仅探测进程是否存在，返回 ESRCH 表示已退出
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// currentAppBundle 返回当前运行的 .app bundle 根目录与可执行文件路径。
// 非法运行环境（开发模式等）返回错误。
func currentAppBundle() (bundleRoot, exePath string, err error) {
	exePath, err = os.Executable()
	if err != nil {
		return "", "", fmt.Errorf("无法确定当前程序路径: %w", err)
	}
	exePath, _ = filepath.EvalSymlinks(exePath)

	// App Translocation：带 quarantine 属性且未移入 /Applications 的 app，
	// macOS 会在只读的随机路径 /private/var/folders/.../AppTranslocation/... 下运行
	if strings.Contains(exePath, "AppTranslocation") {
		return "", "", errors.New("检测到应用正从临时隔离位置运行。请先将 go-stock 拖入「应用程序」文件夹，重新打开后再检查更新")
	}
	// 安装镜像（DMG）为只读卷
	if strings.HasPrefix(exePath, "/Volumes/") {
		return "", "", errors.New("检测到应用正从安装镜像(DMG)中运行。请先将 go-stock 拖入「应用程序」文件夹，重新打开后再检查更新")
	}

	// Contents/MacOS/exe → 上三级（MacOS → Contents → bundle 根）
	bundleRoot = filepath.Dir(filepath.Dir(filepath.Dir(exePath)))
	if !strings.HasSuffix(bundleRoot, ".app") {
		return "", "", errors.New("当前运行环境不是 .app 安装包（可能是开发模式），请手动下载更新")
	}
	return bundleRoot, exePath, nil
}

// ApplyMacUpdate 用下载的 .app bundle zip 整体替换当前应用。
// 替换采用同卷 rename 原子交换：旧 bundle → .old，新 bundle → 原位；失败自动回滚。
// 替换成功后不强制重启（不打断用户），用户下次打开应用即加载新版本。
