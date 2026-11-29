//go:build !windows

package main

import "syscall"

// processAlive 用信号 0 探测进程是否存在
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
