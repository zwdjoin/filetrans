//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// alertBox 在没有控制台的 Windows 构建里弹出原生错误提示
func alertBox(title, text string) {
	defer func() { _ = recover() }()
	user32 := syscall.NewLazyDLL("user32.dll")
	mb := user32.NewProc("MessageBoxW")
	t, err1 := syscall.UTF16PtrFromString(text)
	c, err2 := syscall.UTF16PtrFromString(title)
	if err1 != nil || err2 != nil {
		return
	}
	_, _, _ = mb.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
