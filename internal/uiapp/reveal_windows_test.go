//go:build windows

package uiapp

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsPIDLAndShellWindowsLookup(t *testing.T) {
	// 验证 oleVariant 结构体大小与 Win32 ABI 一致（64 位 24 字节，32 位 16 字节）
	wantSize := uintptr(24)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		wantSize = 16
	}
	if got := unsafe.Sizeof(oleVariant{}); got != wantSize {
		t.Fatalf("oleVariant 大小不匹配: got %d, want %d", got, wantSize)
	}

	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "sample.txt")
	if err := os.WriteFile(tmpFile, []byte("ok"), 0o644); err != nil {
		t.Fatalf("创建临时文件失败: %v", err)
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if hrInit == hresultOK || hrInit == hresultFalse {
		defer procCoUninitialize.Call()
	}

	pidlDir, err := parseDisplayNamePIDL(tmpDir)
	if err != nil {
		t.Fatalf("parseDisplayNamePIDL(dir) 失败: %v", err)
	}
	defer procCoTaskMemFree.Call(pidlDir)

	if sz, _, _ := procILGetSize.Call(pidlDir); sz == 0 {
		t.Fatalf("目录 PIDL 大小不应为 0")
	}

	pidlFile, err := parseDisplayNamePIDL(tmpFile)
	if err != nil {
		t.Fatalf("parseDisplayNamePIDL(file) 失败: %v", err)
	}
	defer procCoTaskMemFree.Call(pidlFile)

	if child, _, _ := procILFindLastID.Call(pidlFile); child == 0 {
		t.Fatalf("ILFindLastID 不应返回空指针")
	}

	// 新建的临时目录不可能已在资源管理器中打开，FindWindowSW 应安全返回 0 且无崩溃
	if hwnd := findExplorerWindowByPIDL(pidlDir); hwnd != 0 {
		t.Fatalf("未打开的临时目录不应匹配到资源管理器窗口，实际 hwnd=0x%X", hwnd)
	}
}
