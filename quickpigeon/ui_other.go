//go:build !windows

package main

// alertBox 在非 Windows 平台直接输出到标准错误
func alertBox(title, text string) {
	println(title + ": " + text)
}
