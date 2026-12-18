//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

// windowsOSVersion 返回底层 Windows 操作系统的主版本号与内部构建号，
// 不受应用清单兼容层伪装影响。
func windowsOSVersion() (major, build uint32) {
	info := windows.RtlGetVersion()
	if info == nil {
		return 0, 0
	}
	return info.MajorVersion, info.BuildNumber
}

// showStartupErrorDialog 在 Windows 图形子系统（无控制台窗口）下弹出原生错误对话框，
// 确保启动失败或崩溃时用户能看到明确原因与日志文件位置。
func showStartupErrorDialog(title, message string) {
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	msgPtr, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, msgPtr, titlePtr, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
