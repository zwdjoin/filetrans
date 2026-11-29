//go:build windows

package main

import "syscall"

// processAlive 在 Windows 上通过打开进程句柄判断存活
func processAlive(pid int) bool {
	const PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
	k32 := syscall.NewLazyDLL("kernel32.dll")
	open := k32.NewProc("OpenProcess")
	h, _, _ := open.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
	if h == 0 {
		return false
	}
	closeH := k32.NewProc("CloseHandle")
	_, _, _ = closeH.Call(h)
	return true
}
