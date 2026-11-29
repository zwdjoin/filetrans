//go:build !(linux && cgo)

package main

import "fmt"

func startGUI() error {
	return fmt.Errorf("当前构建不支持图形界面（需要 Linux + cgo + X11）")
}
