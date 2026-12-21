//go:build windows

package sqpack

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// mmapRegion 维护严格只读的 Windows 文件内存映射视图（PAGE_READONLY + FILE_MAP_READ），
// 使 .dat 随机与并发读取绕过系统调用与单句柄锁竞争。
type mmapRegion struct {
	mapping windows.Handle
	addr    uintptr
	data    []byte
}

func mapFileReadOnly(f *os.File) *mmapRegion {
	if f == nil {
		return nil
	}
	// 仅在 64 位地址空间启用内存映射，避免 32 位进程虚拟地址耗尽
	if unsafe.Sizeof(uintptr(0)) < 8 {
		return nil
	}
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	size := info.Size()
	if size <= 0 {
		return nil
	}
	h, err := windows.CreateFileMapping(windows.Handle(f.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil
	}
	addr, err := windows.MapViewOfFile(h, windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil
	}
	// 将只读映射地址包装为不可修改的字节视图
	data := unsafe.Slice((*byte)(mmapAddrPtr(addr)), int(size))
	return &mmapRegion{
		mapping: h,
		addr:    addr,
		data:    data,
	}
}

// mmapAddrPtr 将 Windows MapViewOfFile 返回的虚拟地址转换为 unsafe.Pointer。
func mmapAddrPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func (m *mmapRegion) close() {
	if m == nil {
		return
	}
	if m.addr != 0 {
		_ = windows.UnmapViewOfFile(m.addr)
		m.addr = 0
	}
	if m.mapping != 0 {
		_ = windows.CloseHandle(m.mapping)
		m.mapping = 0
	}
	m.data = nil
}
