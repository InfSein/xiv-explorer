package uiapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/updater"
	"github.com/egoist/mygo/ui"
)

func TestSettingsAutoUpdateSwitchAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	if !app.autoUpdate {
		t.Fatalf("新建应用默认应开启自动更新")
	}

	app.mode = modeReady
	app.tab = tabSettings
	tt := ui.NewTester(app.View, 1366, 2000)
	tt.Frame()

	label := app.t("settings.auto_update_title")
	if !tt.HasText(label) {
		t.Fatalf("设置页未渲染自动更新开关文案 %q", label)
	}

	// 点击开关关闭自动更新
	sw, ok := tt.AccessByRole(ui.RoleSwitch, label)
	if !ok {
		t.Fatalf("设置页未找到自动更新开关控件 %q", label)
	}
	tt.ClickAt(sw.Bounds.Center())
	tt.Frame()
	if app.autoUpdate {
		t.Fatalf("点击开关后 autoUpdate 应变为 false (switch bounds=%+v)", sw.Bounds)
	}

	// 验证持久化写入 config.json 且重建 App 时保留关闭状态
	loaded, err := config.LoadAppConfig(dataDir)
	if err != nil {
		t.Fatalf("读取配置文件失败: %v", err)
	}
	if loaded.ShouldAutoUpdate() {
		t.Fatalf("关闭自动更新状态未正确写入 config.json")
	}

	app2 := NewApp("test", dataDir, nil)
	defer app2.Close()
	if app2.autoUpdate {
		t.Fatalf("重新加载配置后 autoUpdate 应保持 false")
	}

	// 再次开启并验证持久化恢复为 true
	app2.SetAutoUpdate(true)
	loaded2, err := config.LoadAppConfig(dataDir)
	if err != nil {
		t.Fatalf("再次读取配置文件失败: %v", err)
	}
	if !loaded2.ShouldAutoUpdate() {
		t.Fatalf("重新开启自动更新未正确持久化")
	}
}

func TestDisableAutoUpdateSkipsStartupCheckButAllowsManualCheck(t *testing.T) {
	installDir := t.TempDir()
	exePath := filepath.Join(installDir, "FFXIV Explorer.exe")
	if err := os.WriteFile(exePath, makeTestPEBytes("v2.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	zipBytes, zipSHA := makeTestPortableZip(t, makeTestPEBytes("v2.1.0"))
	var requestCount atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v2.1.0",
			"name":         "FFXIV Explorer v2.1.0",
			"html_url":     srv.URL + "/releases/tag/v2.1.0",
			"published_at": "2026-11-24T10:00:00Z",
			"assets": []map[string]any{{
				"name":                 "xiv-explorer-portable-2.1.0-windows-amd64.zip",
				"size":                 len(zipBytes),
				"browser_download_url": srv.URL + "/dl/xiv-explorer-portable-2.1.0-windows-amd64.zip",
				"digest":               "sha256:" + zipSHA,
			}},
		})
	}))
	defer srv.Close()

	isDev := false
	client := updater.NewClient(updater.Options{
		CurrentVersion: "2.1.0",
		OS:             "windows",
		Arch:           "amd64",
		ExePath:        exePath,
		IsDev:          &isDev,
		APIBaseURL:     srv.URL,
		WebBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
	})

	dataDir := t.TempDir()
	app := newReadyUpdateTestApp(t, dataDir, "2.1.0")
	defer app.Close()
	app.SetUpdaterClient(client)
	app.SetAutoUpdate(false)

	// 1. 禁用自动更新时，启动静默检查不应发起任何网络请求
	app.StartStartupUpdateCheck()
	if got := requestCount.Load(); got != 0 {
		t.Fatalf("禁用自动更新时启动检查不应发起网络请求，实际请求次数: %d", got)
	}
	if app.updateState != updateIdle {
		t.Fatalf("禁用自动更新时状态应保持 updateIdle，实际: %v", app.updateState)
	}

	// 2. 禁用自动更新后，用户主动手动检查更新仍应正常工作
	app.openManualUpdateCheck()
	if got := requestCount.Load(); got == 0 {
		t.Fatalf("禁用自动更新不应阻止用户手动检查更新")
	}
	if app.updateState != updateUpToDate {
		t.Fatalf("手动检查更新期望得到 updateUpToDate，实际: %v", app.updateState)
	}
}

func TestDisableAutoUpdateCancelsInFlightSilentUpdate(t *testing.T) {
	app := newZHApp(t, t.TempDir())
	defer app.Close()

	cancelled := false
	app.updateSilentRunning = true
	app.updateManualActive = false
	app.updateState = updateDownloading
	app.updateCancel = func() { cancelled = true }

	app.SetAutoUpdate(false)
	if !cancelled {
		t.Fatalf("关闭自动更新时应取消正在进行的后台静默更新")
	}
	if app.updateSilentRunning || app.updateState != updateIdle {
		t.Fatalf("取消静默更新后应恢复空闲态: silent=%v state=%v", app.updateSilentRunning, app.updateState)
	}
}
