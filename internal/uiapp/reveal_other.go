//go:build !windows

package uiapp

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// revealPathInFileManager 在 macOS（Finder）或 Linux 文件管理器中定位目标文件或打开目录。
// macOS 的 activateFileViewerSelectingURLs 与 Linux 的 org.freedesktop.FileManager1.ShowItems
// 均会原生优先复用已打开对应目录的窗口并将其带到前台。
func revealPathInFileManager(targetPath string, isFile bool) {
	if isFile {
		if info, err := os.Stat(targetPath); err == nil && !info.IsDir() {
			mygo.Shell.ShowItemInFolder(targetPath)
			return
		}
		dir := filepath.Dir(targetPath)
		_ = os.MkdirAll(dir, 0o755)
		_ = mygo.Shell.OpenPath(dir)
		return
	}
	_ = os.MkdirAll(targetPath, 0o755)
	_ = mygo.Shell.OpenPath(targetPath)
}
