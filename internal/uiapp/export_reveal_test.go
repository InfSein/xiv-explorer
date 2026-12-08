package uiapp

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/exporter"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/InfSein/xiv-explorer/internal/snapshot"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo/ui"
)

func TestSettingsRevealAfterExportSwitchAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	if !app.revealAfterExport {
		t.Fatalf("新建应用默认应开启导出后自动定位文件")
	}

	app.mode = modeReady
	app.tab = tabSettings
	tt := ui.NewTester(app.View, 1366, 1200)
	tt.Frame()

	label := app.t("settings.reveal_after_export_title")
	if !tt.HasText(label) {
		t.Fatalf("设置页未渲染开关文案 %q", label)
	}

	// 点击开关关闭自动定位
	sw, ok := tt.AccessByRole(ui.RoleSwitch, label)
	if !ok {
		t.Fatalf("设置页未找到开关控件 %q", label)
	}
	tt.ClickAt(sw.Bounds.Center())
	if app.revealAfterExport {
		t.Fatalf("点击开关后 revealAfterExport 应变为 false (switch bounds=%+v)", sw.Bounds)
	}

	// 验证已持久化到 config.json，且重新创建 App 时保留关闭状态
	loaded, err := config.LoadAppConfig(dataDir)
	if err != nil {
		t.Fatalf("读取配置文件失败: %v", err)
	}
	if loaded.ShouldRevealAfterExport() {
		t.Fatalf("关闭状态未正确写入 config.json")
	}

	app2 := NewApp("test", dataDir, nil)
	defer app2.Close()
	if app2.revealAfterExport {
		t.Fatalf("重新加载配置后 revealAfterExport 应保持 false")
	}

	// 手动点击「打开」本地目录不受「导出后自动打开」开关关闭影响
	var manualCalls []string
	app2.openPathHook = func(p string, isFile bool) {
		manualCalls = append(manualCalls, p)
	}
	app2.revealExportedPath(filepath.Join(dataDir, "auto.png"), true)
	if len(manualCalls) != 0 {
		t.Fatalf("关闭自动定位时 revealExportedPath 不应触发打开，实际: %v", manualCalls)
	}
	app2.openLocalDirectoryInExplorer(filepath.Join(dataDir, "config.json"), true)
	if len(manualCalls) != 1 {
		t.Fatalf("手动打开目录应正常触发，实际调用次数: %d", len(manualCalls))
	}
}

func TestDiffAndActionExportsTriggerRevealRespectingSetting(t *testing.T) {
	dataDir := t.TempDir()
	oldStore := &gamedata.Store{
		HasCN:          true,
		CNVersion:      "2026.09.10.0000.0000",
		PrimaryVersion: "2026.09.10.0000.0000",
		PrimaryLang:    sqpack.LangChineseSimplified,
		AppLang:        i18n.LangZH,
	}
	pldJob := gamedata.JobSkillGroup{
		ID:           19,
		Abbreviation: "PLD",
		NameCn:       "骑士",
		NameJa:       "ナイト",
		NameEn:       "Paladin",
		RoleGroup:    gamedata.JobRoleTank,
		PvEJobCount:  1,
	}
	actFastBlade := gamedata.JobActionEntry{
		ID:             9,
		Source:         "action",
		NameCn:         "先锋剑",
		NameJa:         "ファストブレード",
		NameEn:         "Fast Blade",
		ClassJobID:     19,
		ClassJobName:   "骑士",
		CategoryID:     3,
		CategoryName:   "战技",
		Level:          1,
		IsPlayerAction: true,
		PrimaryJobID:   19,
		ApplicableJobs: []int{19},
	}
	liveStore := &gamedata.Store{
		HasCN:          true,
		CNVersion:      "2026.11.03.0000.0000",
		PrimaryVersion: "2026.11.03.0000.0000",
		PrimaryLang:    sqpack.LangChineseSimplified,
		AppLang:        i18n.LangZH,
		ItemSummaries: []gamedata.ItemSummary{
			{ID: 44099, NameCn: "辉光魔晶石", IconID: 26290, ItemLevel: 710, CategoryName: "魔晶石"},
		},
		JobSkillGroups: []gamedata.JobSkillGroup{pldJob},
		JobRosterByID: map[int]*gamedata.JobSkillRoster{
			19: {
				Job:           pldJob,
				PvEJobActions: []int{9},
			},
		},
		Actions:    []gamedata.JobActionEntry{actFastBlade},
		ActionByID: map[int]gamedata.JobActionEntry{9: actFastBlade},
	}

	svc := gamedata.NewService(liveStore)
	bSvc := backup.NewService(liveStore, filepath.Join(dataDir, "snapshots"))
	bSvc.RegisterMemorySnapshot(backup.MemorySnapshot{
		Region:  snapshot.RegionCN,
		Patch:   "7.55",
		Version: "2026.09.10.0000.0000",
		Store:   oldStore,
	})

	app := newZHApp(t, dataDir)
	defer app.Close()
	app.activateLangState(&langSessionCache{
		service:           svc,
		backupSvc:         bSvc,
		diffExporterSvc:   exporter.NewDiffService(svc, bSvc),
		actionExporterSvc: exporter.NewActionService(svc),
		status:            svc.GetSystemStatus(),
		versionStatus:     bSvc.GetVersionStatus(),
	}, false)
	app.mode = modeReady
	app.diffRegion = snapshot.RegionCN
	app.diffEntity = "item"
	app.refreshDiff()

	type revealEvent struct {
		path   string
		isFile bool
	}
	var mu sync.Mutex
	var events []revealEvent
	app.openPathHook = func(p string, isFile bool) {
		mu.Lock()
		events = append(events, revealEvent{path: p, isFile: isFile})
		mu.Unlock()
	}

	// 注入单线程 UI 事件队列模拟真实窗口的 win.Update，确保所有 App 字段与 MyGo 反应式信号更新均在主测试协程执行
	uiQueue := make(chan func(), 256)
	app.rx.uiDispatchHook = func(fn func()) {
		uiQueue <- fn
	}

	waitUntil := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			for {
				select {
				case fn := <-uiQueue:
					fn()
				default:
					goto checkCond
				}
			}
		checkCond:
			if cond() {
				return
			}
			timer := time.NewTimer(15 * time.Millisecond)
			select {
			case fn := <-uiQueue:
				timer.Stop()
				fn()
			case <-timer.C:
			}
		}
		t.Fatalf("等待导出任务完成超时: diffErr=%q actionErr=%q diffProg=%+v actionProg=%+v",
			app.diffExportError, app.actionExportError, app.diffExportProgress, app.actionExportProgress)
	}

	// 1. 开启自动定位时：版本对比单文件导出完成后应定位该文件（isFile=true）且仅触发一次
	csvOut := filepath.Join(dataDir, "diff_items.csv")
	app.startDiffExportTask(exporter.DiffExportOptions{
		Query:      app.currentDiffExportQuery(),
		Kind:       exporter.DiffExportCSV,
		Lang:       i18n.LangZH,
		OutputPath: csvOut,
	})
	waitUntil(func() bool {
		return app.diffExportProgress != nil && app.diffExportProgress.IsCompleted
	})
	mu.Lock()
	if len(events) != 1 || events[0].path != csvOut || !events[0].isFile {
		t.Fatalf("版本对比单文件导出后自动定位结果异常: %+v", events)
	}
	events = nil
	mu.Unlock()

	// 2. 开启自动定位时：技能表 Excel 单文件导出完成后应定位该文件（isFile=true）
	xlsxOut := filepath.Join(dataDir, "pld_skills.xlsx")
	app.startActionExportTask(exporter.ActionExportOptions{
		JobID:      19,
		Mode:       exporter.ActionExportPvE,
		Format:     exporter.ActionExportExcel,
		Lang:       i18n.LangZH,
		OutputPath: xlsxOut,
	})
	waitUntil(func() bool {
		return app.actionExportProgress != nil && app.actionExportProgress.IsCompleted
	})
	mu.Lock()
	if len(events) != 1 || events[0].path != xlsxOut || !events[0].isFile {
		t.Fatalf("技能表 Excel 导出后自动定位结果异常: %+v", events)
	}
	events = nil
	mu.Unlock()

	// 3. 开启自动定位时：技能表目录图片导出完成后应打开输出目录（isFile=false）
	imgDir := filepath.Join(dataDir, "action_imgs")
	app.actionExportProgress = nil
	app.startActionExportTask(exporter.ActionExportOptions{
		JobID:               19,
		Mode:                exporter.ActionExportPvE,
		Format:              exporter.ActionExportImage,
		Lang:                i18n.LangZH,
		OutputPath:          imgDir,
		MaxSliceBytes:       exporter.DefaultMaxActionSliceBytes,
		TargetPageHeightDIP: exporter.DefaultActionPageHeightDIP,
	})
	waitUntil(func() bool {
		return app.actionExportProgress != nil && app.actionExportProgress.IsCompleted
	})
	mu.Lock()
	if len(events) != 1 || events[0].path != app.actionExportProgress.OutputPath || events[0].isFile {
		t.Fatalf("技能表目录导出后自动定位结果异常: %+v (expected dir %q)", events, app.actionExportProgress.OutputPath)
	}
	events = nil
	mu.Unlock()

	// 4. 关闭自动定位后：再次导出不应触发资源管理器定位
	app.SetRevealAfterExport(false)
	csvOut2 := filepath.Join(dataDir, "diff_items_2.csv")
	app.diffExportProgress = nil
	app.startDiffExportTask(exporter.DiffExportOptions{
		Query:      app.currentDiffExportQuery(),
		Kind:       exporter.DiffExportCSV,
		Lang:       i18n.LangZH,
		OutputPath: csvOut2,
	})
	waitUntil(func() bool {
		return app.diffExportProgress != nil && app.diffExportProgress.IsCompleted
	})
	mu.Lock()
	if len(events) != 0 {
		t.Fatalf("关闭自动定位后不应触发资源管理器，实际: %+v", events)
	}
	mu.Unlock()
}
