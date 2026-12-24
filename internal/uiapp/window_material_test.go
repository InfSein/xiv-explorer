package uiapp

import (
	"testing"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestWindowMaterialSettingVisibilityByPlatform(t *testing.T) {
	cases := []struct {
		goos string
		want bool
	}{
		{goos: "windows", want: true},
		{goos: "darwin", want: false},
		{goos: "linux", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.goos, func(t *testing.T) {
			app := newZHApp(t, t.TempDir())
			defer app.Close()
			app.platformGOOS = tc.goos
			app.winBackdropSupported = tc.goos == "windows"
			app.mode = modeReady
			app.tab = tabSettings

			tt := ui.NewTester(app.View, 1366, 1200)
			tt.Frame()

			title := app.t("settings.window_material_title")
			if got := tt.HasText(title); got != tc.want {
				t.Fatalf("平台 %s 下设置页是否显示「%s」= %v, want %v", tc.goos, title, got, tc.want)
			}
		})
	}
}

func TestSettingsWindowMaterialSwitchingAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	app.platformGOOS = "windows"
	app.winBackdropSupported = true
	app.vibrancy = true
	app.mode = modeReady
	app.tab = tabSettings

	var applied []mygo.Vibrancy
	app.setVibrancyHook = func(v mygo.Vibrancy) {
		applied = append(applied, v)
	}

	if got := app.WindowMaterial(); got != config.WindowMaterialMica {
		t.Fatalf("默认窗口材质应为 mica，实际 = %q", got)
	}

	tt := ui.NewTester(app.View, 1366, 1200)
	tt.SetVibrancy(true)
	tt.Frame()

	steps := []struct {
		labelKey     string
		wantMaterial string
		wantVibrancy mygo.Vibrancy
		wantActive   bool
	}{
		{"settings.window_material_acrylic", config.WindowMaterialAcrylic, mygo.VibrancyAcrylic, true},
		{"settings.window_material_tabbed", config.WindowMaterialTabbed, mygo.VibrancyTabbed, true},
		{"settings.window_material_none", config.WindowMaterialNone, mygo.VibrancyNone, false},
		{"settings.window_material_mica", config.WindowMaterialMica, mygo.VibrancyMica, true},
	}

	for _, st := range steps {
		lbl := app.t(st.labelKey)
		btn, ok := tt.AccessByRole(ui.RoleButton, lbl)
		if !ok {
			t.Fatalf("未找到窗口材质选项按钮 %q", lbl)
		}
		tt.ClickAt(btn.Bounds.Center())
		tt.Frame()

		if got := app.WindowMaterial(); got != st.wantMaterial {
			t.Fatalf("点击 %q 后材质 = %q, want %q", lbl, got, st.wantMaterial)
		}
		if app.vibrancy != st.wantActive {
			t.Fatalf("点击 %q 后 vibrancy = %v, want %v", lbl, app.vibrancy, st.wantActive)
		}
		if len(applied) == 0 || applied[len(applied)-1] != st.wantVibrancy {
			t.Fatalf("点击 %q 后应用材质记录 = %v, want last %q", lbl, applied, st.wantVibrancy)
		}
	}

	// 再次切换为亚克力并验证配置持久化与重新加载
	acrylicBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.window_material_acrylic"))
	if !ok {
		t.Fatalf("未找到亚克力按钮")
	}
	tt.ClickAt(acrylicBtn.Bounds.Center())
	tt.Frame()

	loaded, err := config.LoadAppConfig(dataDir)
	if err != nil {
		t.Fatalf("读取配置文件失败: %v", err)
	}
	if loaded.EffectiveWindowMaterial() != config.WindowMaterialAcrylic {
		t.Fatalf("持久化窗口材质异常: got %q, want %q", loaded.EffectiveWindowMaterial(), config.WindowMaterialAcrylic)
	}

	app2 := NewApp("test", dataDir, nil)
	defer app2.Close()
	if app2.WindowMaterial() != config.WindowMaterialAcrylic {
		t.Fatalf("重新加载后窗口材质应保持 acrylic，实际 = %q", app2.WindowMaterial())
	}
}

func TestSettingsWindowMaterialUnsupportedOnOlderWindows(t *testing.T) {
	app := newZHApp(t, t.TempDir())
	defer app.Close()

	app.platformGOOS = "windows"
	app.winBackdropSupported = false
	app.vibrancy = false
	app.mode = modeReady
	app.tab = tabSettings

	var applied []mygo.Vibrancy
	app.setVibrancyHook = func(v mygo.Vibrancy) {
		applied = append(applied, v)
	}

	tt := ui.NewTester(app.View, 1366, 1200)
	tt.Frame()

	if !tt.HasText(app.t("settings.window_material_unsupported")) {
		t.Fatalf("旧版 Windows 应展示系统版本不支持提示")
	}

	acrylicBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.window_material_acrylic"))
	if !ok {
		t.Fatalf("未找到亚克力按钮")
	}
	tt.ClickAt(acrylicBtn.Bounds.Center())
	tt.Frame()

	if len(applied) != 0 || app.vibrancy {
		t.Fatalf("不支持系统材质的 Windows 版本点击选项不应生效: applied=%v vibrancy=%v", applied, app.vibrancy)
	}
}
