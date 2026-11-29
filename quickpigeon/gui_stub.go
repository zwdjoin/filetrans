//go:build !(linux && cgo)

package main

import "fmt"

// guiAvailable 报告本二进制是否内置图形界面。没编进去时自动退回命令行，
// 不报错——服务器上直接跑 qp 也不该被挡住。
func guiAvailable() bool { return false }

func startGUI() error {
	return fmt.Errorf("当前构建不支持图形界面（需要 Linux + cgo + X11）")
}
