//go:build !windows

package main

// windowsOSVersion 在非 Windows 平台返回零值。
func windowsOSVersion() (major, build uint32) {
	return 0, 0
}

// showStartupErrorDialog 在非 Windows 平台为空操作，错误信息已输出至标准错误与启动日志。
func showStartupErrorDialog(title, message string) {}
