//go:build windows

package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	modOle32    = windows.NewLazySystemDLL("ole32.dll")
	modOleAut32 = windows.NewLazySystemDLL("oleaut32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modNtdll    = windows.NewLazySystemDLL("ntdll.dll")

	procCoInitializeEx             = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize             = modOle32.NewProc("CoUninitialize")
	procCoTaskMemFree              = modOle32.NewProc("CoTaskMemFree")
	procCoCreateInstance           = modOle32.NewProc("CoCreateInstance")
	procSafeArrayCreateVector      = modOleAut32.NewProc("SafeArrayCreateVector")
	procSafeArrayAccessData        = modOleAut32.NewProc("SafeArrayAccessData")
	procSafeArrayUnaccessData      = modOleAut32.NewProc("SafeArrayUnaccessData")
	procSafeArrayDestroy           = modOleAut32.NewProc("SafeArrayDestroy")
	procSHParseDisplayName         = modShell32.NewProc("SHParseDisplayName")
	procILFindLastID               = modShell32.NewProc("ILFindLastID")
	procILGetSize                  = modShell32.NewProc("ILGetSize")
	procSHOpenFolderAndSelectItems = modShell32.NewProc("SHOpenFolderAndSelectItems")
	procSHChangeNotify             = modShell32.NewProc("SHChangeNotify")
	procAllowSetForegroundWindow   = modUser32.NewProc("AllowSetForegroundWindow")
	procGetAncestor                = modUser32.NewProc("GetAncestor")
	procIsIconic                   = modUser32.NewProc("IsIconic")
	procShowWindow                 = modUser32.NewProc("ShowWindow")
	procBringWindowToTop           = modUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow        = modUser32.NewProc("SetForegroundWindow")
	procRtlMoveMemory              = modNtdll.NewProc("RtlMoveMemory")
)

const (
	coinitApartmentThreaded = 0x2
	clsctxAll               = 0x17

	hresultOK    = 0x00000000
	hresultFalse = 0x00000001

	vtUI1            = 17
	vtArray          = 0x2000
	swcExplorer      = 0
	swcBrowser       = 1
	swfoNeedDispatch = 1

	shcneCreate    = 0x00000002
	shcneUpdateDir = 0x00001000
	shcnfPathW     = 0x0005
	shcnfFlush     = 0x1000
	shcnfFlushNow  = 0x2000

	asfwAny   = ^uintptr(0)
	gaRoot    = 2
	swRestore = 9
)

var (
	// CLSID_ShellWindows: {9BA05972-F6A8-11CF-A442-00A0C90A8F39}
	clsidShellWindows = windows.GUID{
		Data1: 0x9BA05972,
		Data2: 0xF6A8,
		Data3: 0x11CF,
		Data4: [8]byte{0xA4, 0x42, 0x00, 0xA0, 0xC9, 0x0A, 0x8F, 0x39},
	}
	// IID_IShellWindows: {85CB6900-4D95-11CF-960C-0080C7F4EE85}
	iidIShellWindows = windows.GUID{
		Data1: 0x85CB6900,
		Data2: 0x4D95,
		Data3: 0x11CF,
		Data4: [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85},
	}
)

// comObject 表示标准 COM 接口对象的头部布局（首字段为虚函数表指针）。
type comObject struct {
	vtbl *[24]uintptr
}

// oleVariant 对应 Win32 VARIANT 结构（64 位占 24 字节、32 位占 16 字节，Data1 位于偏移 8）。
type oleVariant struct {
	VT        uint16
	Reserved1 uint16
	Reserved2 uint16
	Reserved3 uint16
	Data1     uintptr
	Data2     uintptr
}

// revealPathInFileManager 在 Windows 资源管理器中打开指定目录或定位并选中指定文件。
// 若已有资源管理器窗口打开了目标目录，优先复用并将其前置（含最小化恢复），不重复新开窗口。
func revealPathInFileManager(targetPath string, isFile bool) {
	absPath, err := filepath.Abs(filepath.Clean(targetPath))
	if err != nil {
		absPath = filepath.Clean(targetPath)
	}

	var folderPath string
	var selectItem bool
	if isFile {
		if info, statErr := os.Stat(absPath); statErr == nil && !info.IsDir() {
			folderPath = filepath.Dir(absPath)
			selectItem = !stringsEqualFoldPath(folderPath, absPath)
		} else {
			folderPath = filepath.Dir(absPath)
			_ = os.MkdirAll(folderPath, 0o755)
		}
	} else {
		_ = os.MkdirAll(absPath, 0o755)
		folderPath = absPath
	}

	if err := revealInWindowsExplorer(folderPath, absPath, selectItem); err != nil {
		// 原生 Shell API 失败时回退到 MyGo 默认实现，保证功能可用
		if selectItem {
			mygo.Shell.ShowItemInFolder(absPath)
			return
		}
		_ = mygo.Shell.OpenPath(folderPath)
	}
}

func stringsEqualFoldPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func revealInWindowsExplorer(folderPath, itemPath string, selectItem bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	if hrInit == hresultOK || hrInit == hresultFalse {
		defer procCoUninitialize.Call()
	}

	// 通知 Shell 刷新新建文件或目录，避免已打开的资源管理器窗口尚未感知新文件导致选中失败
	if selectItem {
		if p, err := windows.UTF16PtrFromString(itemPath); err == nil {
			_, _, _ = procSHChangeNotify.Call(shcneCreate, shcnfPathW|shcnfFlush, uintptr(unsafe.Pointer(p)), 0)
		}
	} else {
		if p, err := windows.UTF16PtrFromString(folderPath); err == nil {
			_, _, _ = procSHChangeNotify.Call(shcneUpdateDir, shcnfPathW|shcnfFlushNow, uintptr(unsafe.Pointer(p)), 0)
		}
	}

	pidlFolder, err := parseDisplayNamePIDL(folderPath)
	if err != nil {
		return err
	}
	defer procCoTaskMemFree.Call(pidlFolder)

	// 允许资源管理器接管前台焦点
	_, _, _ = procAllowSetForegroundWindow.Call(asfwAny)

	existingHwnd := findExplorerWindowByPIDL(pidlFolder)

	if !selectItem {
		// 打开目录：若已有资源管理器窗口正在浏览该目录，直接恢复并前置，不再新开窗口
		if existingHwnd != 0 {
			bringWindowToForeground(existingHwnd)
			return nil
		}
		return mygo.Shell.OpenPath(folderPath)
	}

	pidlItem, err := parseDisplayNamePIDL(itemPath)
	if err != nil {
		return err
	}
	defer procCoTaskMemFree.Call(pidlItem)

	childPidl, _, _ := procILFindLastID.Call(pidlItem)
	if childPidl == 0 {
		return fmt.Errorf("ILFindLastID 返回空指针")
	}

	// 若目标目录窗口已存在且处于最小化状态，先恢复窗口再选中文件，确保视图处于激活态
	if existingHwnd != 0 {
		restoreWindowIfMinimized(existingHwnd)
	}

	// SHOpenFolderAndSelectItems(pidlFolder, 1, &childPidl, 0) 会原生复用已打开该目录的资源管理器窗口并高亮选中文件
	apidl := [1]uintptr{childPidl}
	hr, _, _ := procSHOpenFolderAndSelectItems.Call(
		pidlFolder,
		1,
		uintptr(unsafe.Pointer(&apidl[0])),
		0,
	)
	if int32(hr) < 0 {
		return fmt.Errorf("SHOpenFolderAndSelectItems 失败: HRESULT=0x%08X", uint32(hr))
	}

	// 确保被复用或新打开的资源管理器窗口被带到前台（绕过后台窗口闪烁不前置的问题）
	hwnd := findExplorerWindowByPIDL(pidlFolder)
	if hwnd == 0 {
		hwnd = existingHwnd
	}
	if hwnd != 0 {
		bringWindowToForeground(hwnd)
	}
	return nil
}

func parseDisplayNamePIDL(path string) (uintptr, error) {
	u16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var pidl uintptr
	hr, _, _ := procSHParseDisplayName.Call(
		uintptr(unsafe.Pointer(u16)),
		0,
		uintptr(unsafe.Pointer(&pidl)),
		0,
		0,
	)
	if int32(hr) < 0 || pidl == 0 {
		return 0, fmt.Errorf("SHParseDisplayName(%q) 失败: HRESULT=0x%08X", path, uint32(hr))
	}
	return pidl, nil
}

// findExplorerWindowByPIDL 通过 IShellWindows::FindWindowSW 查找当前已打开指定目录的资源管理器窗口句柄。
func findExplorerWindowByPIDL(pidlFolder uintptr) uintptr {
	if pidlFolder == 0 {
		return 0
	}
	size, _, _ := procILGetSize.Call(pidlFolder)
	if size == 0 {
		return 0
	}

	var sw *comObject
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellWindows)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIShellWindows)),
		uintptr(unsafe.Pointer(&sw)),
	)
	if int32(hr) < 0 || sw == nil {
		return 0
	}
	defer releaseCOMObject(sw)

	psa, _, _ := procSafeArrayCreateVector.Call(vtUI1, 0, size)
	if psa == 0 {
		return 0
	}
	defer procSafeArrayDestroy.Call(psa)

	var dataPtr uintptr
	hr, _, _ = procSafeArrayAccessData.Call(psa, uintptr(unsafe.Pointer(&dataPtr)))
	if int32(hr) < 0 || dataPtr == 0 {
		return 0
	}
	_, _, _ = procRtlMoveMemory.Call(dataPtr, pidlFolder, size)
	_, _, _ = procSafeArrayUnaccessData.Call(psa)

	locVar := oleVariant{
		VT:    vtArray | vtUI1,
		Data1: psa,
	}
	var emptyVar oleVariant

	// 依次查询标准文件资源管理器（SWC_EXPLORER）与浏览器视图（SWC_BROWSER）
	for _, swClass := range []uintptr{swcExplorer, swcBrowser} {
		var hwndLong int32
		var disp *comObject
		// IShellWindows vtable 索引 15 对应 FindWindowSW
		r, _, _ := syscall.SyscallN(
			sw.vtbl[15],
			uintptr(unsafe.Pointer(sw)),
			uintptr(unsafe.Pointer(&locVar)),
			uintptr(unsafe.Pointer(&emptyVar)),
			swClass,
			uintptr(unsafe.Pointer(&hwndLong)),
			swfoNeedDispatch,
			uintptr(unsafe.Pointer(&disp)),
		)
		if disp != nil {
			releaseCOMObject(disp)
		}
		if r == hresultOK && hwndLong != 0 {
			return uintptr(int64(hwndLong))
		}
	}
	return 0
}

func releaseCOMObject(obj *comObject) {
	if obj == nil || obj.vtbl == nil {
		return
	}
	// IUnknown::Release 位于 vtable 索引 2
	_, _, _ = syscall.SyscallN(obj.vtbl[2], uintptr(unsafe.Pointer(obj)))
}

func resolveRootHWND(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	root, _, _ := procGetAncestor.Call(hwnd, gaRoot)
	if root != 0 {
		return root
	}
	return hwnd
}

func restoreWindowIfMinimized(hwnd uintptr) {
	root := resolveRootHWND(hwnd)
	if root == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(root); iconic != 0 {
		_, _, _ = procShowWindow.Call(root, swRestore)
	}
}

func bringWindowToForeground(hwnd uintptr) {
	root := resolveRootHWND(hwnd)
	if root == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(root); iconic != 0 {
		_, _, _ = procShowWindow.Call(root, swRestore)
	}
	_, _, _ = procBringWindowToTop.Call(root)
	_, _, _ = procSetForegroundWindow.Call(root)
}
