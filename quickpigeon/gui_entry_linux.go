//go:build linux && cgo

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// guiAvailable 报告本二进制是否内置图形界面（Linux + cgo 构建总是有）
func guiAvailable() bool { return true }

// startGUI 启动 Linux 原生界面（内核由界面自己拉起）
func startGUI() error {
	// 单实例：多个窗口会各自拉起内核、抢占端口，互相干扰
	lockDir := filepath.Join(os.Getenv("HOME"), ".config", "QuickPigeon")
	_ = os.MkdirAll(lockDir, 0o755)
	lf, err := os.OpenFile(filepath.Join(lockDir, "gui.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err == nil {
		if e := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
			return fmt.Errorf("快鸽已经在运行了（同一时间只开一个窗口）")
		}
		// 锁随进程存活保持，故意不关闭
		_ = lf.Truncate(0)
		_, _ = lf.WriteAt([]byte(fmt.Sprintf("%d\n", os.Getpid())), 0)
	}

	selfID = loadSelfID()
	core, err := launchCore()
	if err != nil {
		return fmt.Errorf("启动内核失败: %v", err)
	}
	defer func() {
		if core != nil && core.Process != nil {
			_, _ = httpPostJSON("http://"+coreBase()+"/api/quit", []byte("{}"), 1e9)
		}
	}()
	return runLinuxGUI(1200, 820)
}
