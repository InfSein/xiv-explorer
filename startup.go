package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	// windowsMicaMinBuild 是 Windows 11 22H2 的最低内部构建号，
	// 仅该版本及以上原生支持 DWMWA_SYSTEMBACKDROP_TYPE (Mica)。
	windowsMicaMinBuild uint32 = 22621
	startupLogFileName         = "startup.log"
	crashLogFileName           = "crash.log"
	maxStartupLogBytes  int64  = 1 << 20 // 单个日志文件上限 1 MiB
)

// supportsWindowsMica 判断指定 Windows 主版本与构建号是否支持系统级 Mica 材质。
func supportsWindowsMica(major, build uint32) bool {
	return major > 10 || (major == 10 && build >= windowsMicaMinBuild)
}

// bestEffortMultiWriter 依次向多个目标写入，忽略单个目标（如 Windows GUI 下无效的 stderr）的错误，
// 确保启动日志一定能落盘。
type bestEffortMultiWriter struct {
	primary   io.Writer
	secondary io.Writer
}

func (w bestEffortMultiWriter) Write(p []byte) (int, error) {
	if w.secondary != nil {
		_, _ = w.secondary.Write(p)
	}
	if w.primary != nil {
		return w.primary.Write(p)
	}
	return len(p), nil
}

// rotateLogIfOversized 在日志文件超过上限时截断重置，避免长期运行导致文件无限增长。
func rotateLogIfOversized(path string, maxBytes int64) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxBytes {
		_ = os.Truncate(path, 0)
	}
}

// setupStartupLogging 统一配置应用日志目录（dataDir/logs），将标准日志写入 startup.log，
// 并提前接管 Go 运行时崩溃输出至 crash.log（覆盖 mygo.App.Run 之前的早期启动阶段）。
func setupStartupLogging(dataDir string) (logDir, startupLogPath string, cleanup func()) {
	noop := func() {}
	if strings.TrimSpace(dataDir) == "" {
		return "", "", noop
	}

	logDir = filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", "", noop
	}
	// 同步覆盖 mygo.PathLogs，使框架自身的崩溃日志也归档在同一目录下。
	mygo.App.SetPath(mygo.PathLogs, logDir)

	startupLogPath = filepath.Join(logDir, startupLogFileName)
	rotateLogIfOversized(startupLogPath, maxStartupLogBytes)
	startupFile, err := os.OpenFile(startupLogPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return logDir, "", noop
	}

	prevOut := log.Writer()
	log.SetOutput(bestEffortMultiWriter{primary: startupFile, secondary: os.Stderr})

	crashPath := filepath.Join(logDir, crashLogFileName)
	rotateLogIfOversized(crashPath, maxStartupLogBytes)
	crashInstalled := false
	if crashFile, cerr := os.OpenFile(crashPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644); cerr == nil {
		if setErr := debug.SetCrashOutput(crashFile, debug.CrashOptions{}); setErr == nil {
			crashInstalled = true
		}
		_ = crashFile.Close()
	}

	cleanup = func() {
		log.SetOutput(prevOut)
		if crashInstalled {
			_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		}
		_ = startupFile.Close()
	}
	return logDir, startupLogPath, cleanup
}

// formatStartupErrorMessage 生成面向用户的简明启动失败提示，并附上日志路径便于反馈排查。
func formatStartupErrorMessage(detail, logDir, startupLogPath string) string {
	var b strings.Builder
	b.WriteString("FFXIV Explorer 启动失败 / Failed to start FFXIV Explorer.\n\n")
	if msg := strings.TrimSpace(detail); msg != "" {
		b.WriteString("错误信息 / Error:\n")
		b.WriteString(msg)
		b.WriteString("\n")
	}
	switch {
	case startupLogPath != "":
		b.WriteString("\n日志位置 / Log file:\n")
		b.WriteString(startupLogPath)
	case logDir != "":
		b.WriteString("\n日志目录 / Log folder:\n")
		b.WriteString(logDir)
	}
	return b.String()
}

// reportFatalStartup 记录致命启动错误并弹出系统错误对话框。
func reportFatalStartup(ver, logDir, startupLogPath, detail string, stack []byte) {
	major, build := windowsOSVersion()
	log.Printf("[%s] fatal startup failure (version=%s, os=%s/%s, win=%d.%d): %s",
		time.Now().Format(time.RFC3339), ver, runtime.GOOS, runtime.GOARCH, major, build, detail)
	if len(stack) > 0 {
		log.Printf("stack trace:\n%s", string(stack))
	}
	showStartupErrorDialog("FFXIV Explorer", formatStartupErrorMessage(detail, logDir, startupLogPath))
}

// recoverStartupPanic 捕获启动主链路中的未预期 panic，写入日志、弹出错误提示后以非零状态退出。
func recoverStartupPanic(ver, logDir, startupLogPath string) {
	if r := recover(); r != nil {
		reportFatalStartup(ver, logDir, startupLogPath, fmt.Sprintf("panic: %v", r), debug.Stack())
		os.Exit(1)
	}
}
