package main

import (
	"bytes"
	"errors"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/changelog"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/InfSein/xiv-explorer/resources"
	"github.com/egoist/mygo"
)

func TestResolveUserDataDirUsesSlugDirectory(t *testing.T) {
	appDataRoot := t.TempDir()
	mygo.App.SetName("FFXIV Explorer")
	mygo.App.SetPath(mygo.PathAppData, appDataRoot)
	mygo.App.SetPath(mygo.PathUserData, "")
	t.Cleanup(func() {
		mygo.App.SetName("")
		mygo.App.SetPath(mygo.PathAppData, "")
		mygo.App.SetPath(mygo.PathUserData, "")
	})

	wantDir := filepath.Join(appDataRoot, "xiv-explorer")
	gotDir := resolveUserDataDir()
	if gotDir != wantDir {
		t.Fatalf("resolveUserDataDir() = %q, want %q", gotDir, wantDir)
	}

	info, err := os.Stat(gotDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("期望自动创建用户数据目录 %q: err=%v", gotDir, err)
	}

	gotMyGoDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatalf("mygo.App.Path(PathUserData) 返回错误: %v", err)
	}
	if gotMyGoDir != wantDir {
		t.Fatalf("mygo.PathUserData = %q, want %q", gotMyGoDir, wantDir)
	}
}

func TestResolveUserDataDirFallbackWhenAppDataUnwritable(t *testing.T) {
	tmpRoot := t.TempDir()
	// 用普通文件充当 PathAppData，确保拼接子目录并 MkdirAll 时必然失败以验证回退路径。
	notADir := filepath.Join(tmpRoot, "file-as-appdata")
	if err := os.WriteFile(notADir, []byte("x"), 0o644); err != nil {
		t.Fatalf("创建占位文件失败: %v", err)
	}

	workDir := filepath.Join(tmpRoot, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("创建工作目录失败: %v", err)
	}
	t.Chdir(workDir)

	mygo.App.SetPath(mygo.PathAppData, notADir)
	mygo.App.SetPath(mygo.PathUserData, "")
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathAppData, "")
		mygo.App.SetPath(mygo.PathUserData, "")
	})

	wantDir := filepath.Join(workDir, "data")
	gotDir := resolveUserDataDir()
	if gotDir != wantDir {
		t.Fatalf("resolveUserDataDir() 回退路径 = %q, want %q", gotDir, wantDir)
	}

	gotMyGoDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || gotMyGoDir != wantDir {
		t.Fatalf("回退时 mygo.PathUserData = %q (err=%v), want %q", gotMyGoDir, err, wantDir)
	}
}

func TestResolveUserDataDirMigratesLegacyDirectory(t *testing.T) {
	t.Run("moves legacy directory when new directory does not exist", func(t *testing.T) {
		appDataRoot := t.TempDir()
		legacyDir := filepath.Join(appDataRoot, legacyUserDataDirName)
		if err := os.MkdirAll(filepath.Join(legacyDir, "snapshots"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"language":"zh"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, "snapshots", "test.xivsnap"), []byte("snap"), 0o644); err != nil {
			t.Fatal(err)
		}

		mygo.App.SetPath(mygo.PathAppData, appDataRoot)
		mygo.App.SetPath(mygo.PathUserData, "")
		t.Cleanup(func() {
			mygo.App.SetPath(mygo.PathAppData, "")
			mygo.App.SetPath(mygo.PathUserData, "")
		})

		gotDir := resolveUserDataDir()
		wantDir := filepath.Join(appDataRoot, userDataDirName)
		if gotDir != wantDir {
			t.Fatalf("resolveUserDataDir() = %q, want %q", gotDir, wantDir)
		}
		gotCfg, err := os.ReadFile(filepath.Join(gotDir, "config.json"))
		if err != nil || string(gotCfg) != `{"language":"zh"}` {
			t.Fatalf("期望迁移 config.json: err=%v got=%q", err, gotCfg)
		}
		gotSnap, err := os.ReadFile(filepath.Join(gotDir, "snapshots", "test.xivsnap"))
		if err != nil || string(gotSnap) != "snap" {
			t.Fatalf("期望迁移 snapshots/test.xivsnap: err=%v got=%q", err, gotSnap)
		}
	})

	t.Run("does not overwrite existing new config", func(t *testing.T) {
		appDataRoot := t.TempDir()
		legacyDir := filepath.Join(appDataRoot, legacyUserDataDirName)
		newDir := filepath.Join(appDataRoot, userDataDirName)
		if err := os.MkdirAll(legacyDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(newDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"language":"ja"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(newDir, "config.json"), []byte(`{"language":"en"}`), 0o644); err != nil {
			t.Fatal(err)
		}

		mygo.App.SetPath(mygo.PathAppData, appDataRoot)
		mygo.App.SetPath(mygo.PathUserData, "")
		t.Cleanup(func() {
			mygo.App.SetPath(mygo.PathAppData, "")
			mygo.App.SetPath(mygo.PathUserData, "")
		})

		gotDir := resolveUserDataDir()
		gotCfg, err := os.ReadFile(filepath.Join(gotDir, "config.json"))
		if err != nil || string(gotCfg) != `{"language":"en"}` {
			t.Fatalf("不应覆盖新目录现有配置: err=%v got=%q", err, gotCfg)
		}
	})
}

func TestEmbeddedChangelogAllLanguagesSynced(t *testing.T) {
	fsys := getChangelogFS()
	zhDoc, err := changelog.LoadForLang(fsys, i18n.LangZH)
	if err != nil {
		t.Fatalf("加载内嵌中文更新日志失败: %v", err)
	}
	enDoc, err := changelog.LoadForLang(fsys, i18n.LangEN)
	if err != nil {
		t.Fatalf("加载内嵌英文更新日志失败: %v", err)
	}
	jaDoc, err := changelog.LoadForLang(fsys, i18n.LangJA)
	if err != nil {
		t.Fatalf("加载内嵌日文更新日志失败: %v", err)
	}

	if len(zhDoc.Releases) == 0 {
		t.Fatalf("中文更新日志不应为空")
	}
	if zhDoc.Intro != "" || enDoc.Intro != "" || jaDoc.Intro != "" {
		t.Fatalf("三语更新日志不应再包含规范导语段落: zh=%q en=%q ja=%q", zhDoc.Intro, enDoc.Intro, jaDoc.Intro)
	}
	if len(enDoc.Releases) != len(zhDoc.Releases) || len(jaDoc.Releases) != len(zhDoc.Releases) {
		t.Fatalf("三语更新日志版本数量不一致: zh=%d en=%d ja=%d", len(zhDoc.Releases), len(enDoc.Releases), len(jaDoc.Releases))
	}
	for i := range zhDoc.Releases {
		if zhDoc.Releases[i].Version != enDoc.Releases[i].Version || zhDoc.Releases[i].Version != jaDoc.Releases[i].Version {
			t.Fatalf("版本 #%d 标识不一致: zh=%q en=%q ja=%q", i, zhDoc.Releases[i].Version, enDoc.Releases[i].Version, jaDoc.Releases[i].Version)
		}
		if zhDoc.Releases[i].TotalItems != enDoc.Releases[i].TotalItems || zhDoc.Releases[i].TotalItems != jaDoc.Releases[i].TotalItems {
			t.Fatalf("版本 %s 条目数不一致: zh=%d en=%d ja=%d", zhDoc.Releases[i].Version, zhDoc.Releases[i].TotalItems, enDoc.Releases[i].TotalItems, jaDoc.Releases[i].TotalItems)
		}
	}
}

func TestEmbeddedAppIconPNGValidAndTransparentCorners(t *testing.T) {
	if len(resources.IconPNG) == 0 {
		t.Fatalf("内嵌应用图标 IconPNG 不应为空")
	}
	img, err := png.Decode(bytes.NewReader(resources.IconPNG))
	if err != nil {
		t.Fatalf("解码内嵌应用图标 PNG 失败: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 1024 || b.Dy() != 1024 {
		t.Fatalf("应用图标尺寸 = %dx%d, 期望 1024x1024", b.Dx(), b.Dy())
	}
	for _, pt := range [][2]int{{0, 0}, {1023, 0}, {0, 1023}, {1023, 1023}} {
		_, _, _, a := img.At(pt[0], pt[1]).RGBA()
		if a != 0 {
			t.Fatalf("应用图标四角 (%d,%d) 期望完全透明，实际 alpha=%d", pt[0], pt[1], a)
		}
	}
	_, _, _, centerA := img.At(512, 512).RGBA()
	if centerA == 0 {
		t.Fatalf("应用图标中心区域不应透明")
	}
}

func TestSupportsWindowsMica(t *testing.T) {
	cases := []struct {
		name  string
		major uint32
		build uint32
		want  bool
	}{
		{name: "win10 22H2 19045", major: 10, build: 19045, want: false},
		{name: "win11 21H2 22000", major: 10, build: 22000, want: false},
		{name: "win11 22H2 22621", major: 10, build: 22621, want: true},
		{name: "win11 24H2 26100", major: 10, build: 26100, want: true},
		{name: "future windows major", major: 11, build: 1000, want: true},
		{name: "unknown version", major: 0, build: 0, want: false},
	}
	for _, tc := range cases {
		if got := supportsWindowsMica(tc.major, tc.build); got != tc.want {
			t.Errorf("%s: supportsWindowsMica(%d, %d) = %v, want %v", tc.name, tc.major, tc.build, got, tc.want)
		}
	}
}

func TestWindowOptionsForPlatform(t *testing.T) {
	win10, win10Active, win10Supported := windowOptionsForPlatform("windows", 10, 19045, "mica")
	if win10.Vibrancy != mygo.VibrancyNone || win10Active != mygo.VibrancyNone || win10Supported {
		t.Fatalf("Windows 10 不应启用系统材质: opts=%q active=%q supported=%v", win10.Vibrancy, win10Active, win10Supported)
	}
	if win10.TitleBarHeight != 40 || win10.Hidden {
		t.Fatalf("Windows 10 窗口参数异常: titleBar=%d hidden=%v", win10.TitleBarHeight, win10.Hidden)
	}

	win11Default, win11DefaultActive, win11Supported := windowOptionsForPlatform("windows", 10, 22621, "")
	if win11Default.Vibrancy != mygo.VibrancyMica || win11DefaultActive != mygo.VibrancyMica || !win11Supported || win11Default.Hidden {
		t.Fatalf("Windows 11 22H2 默认应启用 Mica 材质: opts=%q active=%q supported=%v hidden=%v", win11Default.Vibrancy, win11DefaultActive, win11Supported, win11Default.Hidden)
	}
	if win11Default.TitleBarHeight != 40 {
		t.Fatalf("Windows 11 TitleBarHeight = %d, want 40", win11Default.TitleBarHeight)
	}

	win11Tabbed, win11TabbedActive, _ := windowOptionsForPlatform("windows", 10, 22621, "tabbed")
	if win11Tabbed.Vibrancy != mygo.VibrancyTabbed || win11TabbedActive != mygo.VibrancyTabbed || win11Tabbed.Hidden {
		t.Fatalf("Windows 11 22H2 Tabbed 材质配置异常: opts=%q active=%q hidden=%v", win11Tabbed.Vibrancy, win11TabbedActive, win11Tabbed.Hidden)
	}

	win11Acrylic, win11AcrylicActive, _ := windowOptionsForPlatform("windows", 10, 22621, "acrylic")
	if win11Acrylic.Vibrancy != mygo.VibrancyAcrylic || win11AcrylicActive != mygo.VibrancyAcrylic || win11Acrylic.Hidden {
		t.Fatalf("Windows 11 22H2 Acrylic 材质配置异常: opts=%q active=%q hidden=%v", win11Acrylic.Vibrancy, win11AcrylicActive, win11Acrylic.Hidden)
	}

	win11None, win11NoneActive, win11NoneSupported := windowOptionsForPlatform("windows", 10, 22621, "none")
	if win11None.Vibrancy != mygo.VibrancyMica || win11NoneActive != mygo.VibrancyNone || !win11None.Hidden || !win11NoneSupported {
		t.Fatalf("Windows 11 22H2 纯色模式应先隐式初始化合成层并切换无材质: opts=%q active=%q hidden=%v supported=%v", win11None.Vibrancy, win11NoneActive, win11None.Hidden, win11NoneSupported)
	}

	mac, macActive, macSupported := windowOptionsForPlatform("darwin", 0, 0, "none")
	if mac.Vibrancy != mygo.VibrancySidebar || macActive != mygo.VibrancySidebar || !mac.Transparent || macSupported {
		t.Fatalf("macOS 窗口材质配置异常: vibrancy=%q active=%q transparent=%v winSupported=%v", mac.Vibrancy, macActive, mac.Transparent, macSupported)
	}

	linux, linuxActive, linuxSupported := windowOptionsForPlatform("linux", 0, 0, "acrylic")
	if linux.Vibrancy != mygo.VibrancyNone || linuxActive != mygo.VibrancyNone || linuxSupported {
		t.Fatalf("Linux 窗口材质配置异常: vibrancy=%q active=%q winSupported=%v", linux.Vibrancy, linuxActive, linuxSupported)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("invalid handle")
}

func TestBestEffortMultiWriterIgnoresSecondaryError(t *testing.T) {
	var primary bytes.Buffer
	w := bestEffortMultiWriter{primary: &primary, secondary: failingWriter{}}
	n, err := w.Write([]byte("hello startup"))
	if err != nil {
		t.Fatalf("主日志写入不应受次级目标错误影响: %v", err)
	}
	if n != len("hello startup") || primary.String() != "hello startup" {
		t.Fatalf("主日志内容异常: n=%d got=%q", n, primary.String())
	}
}

func TestSetupStartupLoggingOverridesPathAndWritesFile(t *testing.T) {
	dataDir := t.TempDir()
	mygo.App.SetPath(mygo.PathLogs, "")
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathLogs, "")
	})

	logDir, startupLogPath, cleanup := setupStartupLogging(dataDir)
	defer cleanup()

	wantDir := filepath.Join(dataDir, "logs")
	if logDir != wantDir {
		t.Fatalf("logDir = %q, want %q", logDir, wantDir)
	}
	if startupLogPath != filepath.Join(wantDir, startupLogFileName) {
		t.Fatalf("startupLogPath = %q, want %q", startupLogPath, filepath.Join(wantDir, startupLogFileName))
	}
	gotMyGoLogs, err := mygo.App.Path(mygo.PathLogs)
	if err != nil || gotMyGoLogs != wantDir {
		t.Fatalf("mygo.PathLogs = %q (err=%v), want %q", gotMyGoLogs, err, wantDir)
	}

	log.Printf("startup logging smoke test")
	raw, err := os.ReadFile(startupLogPath)
	if err != nil {
		t.Fatalf("读取 startup.log 失败: %v", err)
	}
	if !strings.Contains(string(raw), "startup logging smoke test") {
		t.Fatalf("startup.log 缺少写入内容: %q", string(raw))
	}
}

func TestFormatStartupErrorMessage(t *testing.T) {
	msg := formatStartupErrorMessage("init failed", `C:\Users\demo\AppData\Roaming\xiv-explorer\logs`, `C:\Users\demo\AppData\Roaming\xiv-explorer\logs\startup.log`)
	if !strings.Contains(msg, "init failed") || !strings.Contains(msg, "startup.log") {
		t.Fatalf("错误提示内容不完整: %q", msg)
	}
}
