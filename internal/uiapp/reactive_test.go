package uiapp

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/model3d"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestMyGo1ReactiveHygieneAndLiveSearchFocus 验证 MyGo 1.0 保留式响应式视图满足零 Untracked/StaticEffects/OwnedWrites 约束，
// 且页内实时检索在输入过程中始终保持搜索框焦点不中断并同步刷新结果数与重置按钮。
func TestMyGo1ReactiveHygieneAndLiveSearchFocus(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	row1 := make(sqpack.Row, 95)
	row1[9] = "图拉尔菠萝蛋糕"
	row2 := make(sqpack.Row, 95)
	row2[9] = "秘银矿"

	store := &gamedata.Store{
		PrimaryVersion: "2026.11.01",
		ItemsPrimary:   map[int]sqpack.Row{44099: row1, 5111: row2},
		ItemSummaries: []gamedata.ItemSummary{
			{ID: 44099, NameCn: "图拉尔菠萝蛋糕", CategoryName: "食品", ItemLevel: 690},
			{ID: 5111, NameCn: "秘银矿", CategoryName: "石材", ItemLevel: 35},
		},
		ItemSummaryByID: map[int]gamedata.ItemSummary{
			44099: {ID: 44099, NameCn: "图拉尔菠萝蛋糕", CategoryName: "食品", ItemLevel: 690},
			5111:  {ID: 5111, NameCn: "秘银矿", CategoryName: "石材", ItemLevel: 35},
		},
	}

	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabWorkbench
	app.refreshItemList()
	app.selectItem(44099)

	tt := ui.NewTester(app.View, 1366, 768)

	// 1. 连续输入页内关键词时，输入框焦点应保持不丢失，且列表、计数与重置按钮实时更新
	tt.Key(ui.Cmd, ui.KeyF)
	searchLabel := app.t("search.item_label")
	if !tt.Focused(searchLabel) {
		t.Fatalf("Ctrl+F 未聚焦物品页内搜索框")
	}
	tt.Type("秘银")
	if !tt.Focused(searchLabel) {
		t.Fatalf("连续输入后物品页内搜索框丢失焦点")
	}
	if !tt.HasText("秘银矿") || !tt.HasText(app.t("common.reset")) {
		t.Fatalf("实时检索后未刷新匹配条目或重置按钮: %v", tt.Texts())
	}

	// 2. 切换核心页签并校验 MyGo 1.0 响应式诊断无告警
	for _, navKey := range []string{"nav.quests", "nav.achievements", "nav.music", "nav.recent", "nav.favorites", "nav.diff", "nav.settings", "nav.items"} {
		if err := tt.Click(app.t(navKey)); err != nil {
			t.Fatalf("切换页签 %q 失败: %v", navKey, err)
		}
	}

	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("检测到未追踪的响应式读取 (Untracked): %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("检测到无依赖的静态副作用 (StaticEffects): %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("检测到渲染期信号写入 (OwnedWrites): %v", got)
	}
}

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("检测到未追踪的响应式读取 (Untracked): %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("检测到无依赖的静态副作用 (StaticEffects): %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("检测到渲染期信号写入 (OwnedWrites): %v", got)
	}
}

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func relativeLuminance(r, g, b uint8) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

func contrastRatioRGBA(a, b color.RGBA) float64 {
	l1 := relativeLuminance(a.R, a.G, a.B)
	l2 := relativeLuminance(b.R, b.G, b.B)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func styleColorToRGBA(c style.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// TestModelViewerContinuousLeftAndRightDragDuringFrameUpdates 回归验证 Bug 1：
// 3D 模型渲染帧更新不再触发整页重建，左右键连续拖动在多帧更新期间保持指针捕获且相机连续旋转/平移。
func TestModelViewerContinuousLeftAndRightDragDuringFrameUpdates(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	rowArmor := make(sqpack.Row, 95)
	rowArmor[9] = "测试铠甲"
	rowArmor[17] = 4
	rowArmor[47] = uint64(0x000100000001)

	store := &gamedata.Store{
		PrimaryVersion: "2026.11.01",
		ItemsPrimary:   map[int]sqpack.Row{1001: rowArmor},
		ItemSummaries:  []gamedata.ItemSummary{{ID: 1001, NameCn: "测试铠甲", CategoryName: "身体防具", ItemLevel: 100}},
		ItemSummaryByID: map[int]gamedata.ItemSummary{
			1001: {ID: 1001, NameCn: "测试铠甲", CategoryName: "身体防具", ItemLevel: 100},
		},
		ItemModelCols: gamedata.ItemModelCols{ModelMain: 47, ModelSub: -1, EquipSlotCategory: 17, DyeCount: -1},
		EquipSlotMeta: map[int]gamedata.EquipSlotMeta{4: {Kind: gamedata.ModelKindEquipment, SlotCode: "top"}},
	}
	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabWorkbench
	app.refreshItemList()
	app.selectItem(1001)

	mv := app.modelViewer
	mv.scene = &model3d.Scene{Radius: 1.5}
	mv.cam.FitScene(mv.scene)
	mv.bmp = ui.NewBitmap(solidRGBA(320, 240, color.RGBA{R: 40, G: 50, B: 60, A: 255}))

	tt := ui.NewTester(app.View, 1366, 768)
	defer tt.Close()

	hintRect, ok := tt.Find(app.t("model3d.controls_hint"))
	if !ok {
		t.Fatalf("未找到 3D 模型预览画布提示条")
	}
	// 提示条在画布左下角，向上偏移 120px 落在画布中央可拖拽区域
	startPt := ui.Point{X: hintRect.X + 80, Y: hintRect.Y - 120}
	midPt := ui.Point{X: startPt.X + 40, Y: startPt.Y - 20}
	endPt := ui.Point{X: startPt.X + 90, Y: startPt.Y - 35}

	// 1. 左键连续旋转：拖动中途模拟后台帧更新（Bitmap.Update + bumpViewRev），不应中断指针捕获
	yaw0 := mv.cam.Yaw
	tt.PressButton(startPt, 0, 1)
	if !mv.dragging {
		t.Fatalf("左键按下后未进入拖拽态")
	}
	tt.MoveTo(midPt)
	yaw1 := mv.cam.Yaw
	if yaw1 == yaw0 {
		t.Fatalf("左键首次拖动未旋转相机 yaw")
	}
	// 模拟后台渲染更新帧并触发画布内部刷新
	mv.bmp = updateOrCreateBitmap(mv.bmp, solidRGBA(320, 240, color.RGBA{R: 50, G: 60, B: 70, A: 255}))
	mv.bumpViewRev()
	tt.Frame()

	tt.MoveTo(endPt)
	yaw2 := mv.cam.Yaw
	if !mv.dragging {
		t.Fatalf("帧更新后左键拖拽态被异常中断")
	}
	if yaw2 == yaw1 || (yaw2-yaw1)*(yaw1-yaw0) <= 0 {
		t.Fatalf("帧更新后左键继续拖动未能持续旋转: yaw0=%v yaw1=%v yaw2=%v", yaw0, yaw1, yaw2)
	}
	tt.ReleaseButton(endPt, 0)
	if mv.dragging {
		t.Fatalf("左键松开后未退出拖拽态")
	}

	// 2. 右键连续平移：同样在帧更新后保持连续平移
	target0 := mv.cam.Target
	tt.PressButton(startPt, 1, 1)
	tt.MoveTo(midPt)
	target1 := mv.cam.Target
	if target1 == target0 {
		t.Fatalf("右键首次拖动未平移相机目标点")
	}
	mv.bmp = updateOrCreateBitmap(mv.bmp, solidRGBA(320, 240, color.RGBA{R: 60, G: 70, B: 80, A: 255}))
	mv.bumpViewRev()
	tt.Frame()

	tt.MoveTo(endPt)
	target2 := mv.cam.Target
	if !mv.dragging || target2 == target1 {
		t.Fatalf("帧更新后右键继续拖动被中断: dragging=%v target0=%v target1=%v target2=%v", mv.dragging, target0, target1, target2)
	}
	tt.ReleaseButton(endPt, 1)
	assertReactiveClean(t, tt)
}

// TestIconGridSquareBoxReactiveDecodeAndSelectionContrast 回归验证 Bug 2 与图标选中对比度：
// 图标网格内 48×48 槽位严格保持正方形（不被文字压缩成扁矩形），单格异步解码与点击选中均不重建整个 GridView，
// 且选中单元格文字与背景保持清晰对比度。
func TestIconGridSquareBoxReactiveDecodeAndSelectionContrast(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	store := buildSyntheticIconTestStore()
	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabIcons
	app.refreshIcons(true)

	tt := ui.NewTester(app.View, 1366, 768)
	defer tt.Close()

	// 1. 通过单格信号注入一张纯红 64×64 正方形测试贴图，验证渲染到网格中的像素包围盒严格为 1:1 正方形且不触发 contentRev 整页重建
	langTag := string(app.Language())
	sig := app.iconTileCache.GetSignal(app.service, app.win, langTag, 37618, "", false)
	if sig == nil {
		t.Fatalf("获取图标单格信号失败")
	}
	beforeContentRev := app.rx.contentRev.Peek()
	redImg := solidRGBA(64, 64, color.RGBA{R: 220, G: 30, B: 30, A: 255})
	sig.Set(ui.NewBitmap(redImg))
	tt.Frame()

	if afterContentRev := app.rx.contentRev.Peek(); afterContentRev != beforeContentRev {
		t.Fatalf("单格贴图解码更新不应触发整页 contentRev 重建: before=%d after=%d", beforeContentRev, afterContentRev)
	}

	frame := tt.Image()
	b := frame.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	redCount := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px := frame.RGBAAt(x, y)
			if px.R > 190 && px.G < 60 && px.B < 60 {
				redCount++
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if redCount == 0 {
		t.Fatalf("图标单格信号更新后未在画面中绘制出红色测试图标")
	}
	w := maxX - minX + 1
	h := maxY - minY + 1
	if w < 38 || h < 38 || absInt(w-h) > 2 {
		t.Fatalf("图标列表中的图标长宽比异常（期望接近 42×42 正方形）: got %dx%d", w, h)
	}

	// 2. 点击切换到另一格图标时，仅更新右侧检查器（iconInspectRev），不应重建左侧 GridView（contentRev 不变）
	beforeInspectRev := app.rx.iconInspectRev.Peek()
	if err := tt.Click("037619"); err != nil {
		t.Fatalf("点击图标格位 037619 失败: %v", err)
	}
	if app.selectedIconID != 37619 {
		t.Fatalf("点击后选中图标未切换: got %d, want 37619", app.selectedIconID)
	}
	if app.rx.contentRev.Peek() != beforeContentRev {
		t.Fatalf("点击图标单元格不应触发 contentRev 重建 GridView")
	}
	if app.rx.iconInspectRev.Peek() <= beforeInspectRev {
		t.Fatalf("点击图标单元格应触发 iconInspectRev 局部刷新检查器")
	}

	// 3. 校验聚焦选中单元格的文字区域存在高对比度前景像素（不再出现蓝底蓝字）
	codeRect, ok := tt.Find("037619")
	if !ok {
		t.Fatalf("未找到已选中图标编码文本 037619")
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		img := tt.Image()
		// 采样文本行内部亮度极差：若背景与文字近似（如蓝底蓝字），最大最小对比度会接近 1
		var minLum, maxLum float64 = 1.0, 0.0
		x0, x1 := max(0, int(codeRect.X)), min(img.Bounds().Max.X, int(codeRect.X+codeRect.W))
		y0, y1 := max(0, int(codeRect.Y)), min(img.Bounds().Max.Y, int(codeRect.Y+codeRect.H))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				px := img.RGBAAt(x, y)
				l := relativeLuminance(px.R, px.G, px.B)
				if l < minLum {
					minLum = l
				}
				if l > maxLum {
					maxLum = l
				}
			}
		}
		ratio := (maxLum + 0.05) / (minLum + 0.05)
		if ratio < 3.0 {
			t.Fatalf("图标选中格位文本对比度过低 (dark=%v): ratio=%.2f (minLum=%.3f maxLum=%.3f)", dark, ratio, minLum, maxLum)
		}
	}
	assertReactiveClean(t, tt)
}

// TestMusicPlayerProgressAdvancesReactivelyOnTick 回归验证 Bug 3：
// 音乐播放时，乐谱详情页、歌单底栏与全局迷你播放器均能随 150ms 定时器自动推进进度与当前时间。
func TestMusicPlayerProgressAdvancesReactivelyOnTick(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	store := buildTestPlaylistStore()
	entry := store.BGMs[0]
	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabMusic
	app.refreshMusicList()
	app.selectMusic(entry.Kind, entry.ID)
	app.musicAudioSlot.key = entry.Key
	app.musicAudioSlot.err = ""
	app.musicAudioSlot.loading = false
	app.musicAudioSlot.detail = &gamedata.MusicAudioDetail{
		Playable:    true,
		DurationSec: 120,
		FormatName:  "Ogg Vorbis",
	}

	// 启动模拟播放状态（当前 00:05 / 02:00）
	app.musicPlayer.setMockPlaybackForTest(entry.Key, true)
	app.musicPlayer.setMockProgressForTest(5*time.Second, 120*time.Second)

	tt := ui.NewTester(app.View, 1366, 768)
	defer tt.Close()

	if !tt.HasText("0:05") {
		t.Fatalf("音乐详情初始播放时间应为 0:05: %v", tt.Texts())
	}

	// 推进模拟播放器位置到 0:25，并推进 Tester 时钟触发 150ms 定时器
	app.musicPlayer.setMockProgressForTest(25*time.Second, 120*time.Second)
	tt.Advance(200 * time.Millisecond)

	if !tt.HasText("0:25") {
		t.Fatalf("定时器触发后，音乐详情当前时间未自动更新到 0:25: %v", tt.Texts())
	}
	if app.musicAudioSlot.seekPos < 24.5 || app.musicAudioSlot.seekPos > 25.5 {
		t.Fatalf("音乐详情进度槽位未同步推进: got %.2f, want ~25.0", app.musicAudioSlot.seekPos)
	}

	// 验证歌单控制底栏也能随定时器自动推进当前时间
	pl := app.createPlaylist("测试歌单")
	app.toggleTrackInPlaylist(pl.ID, config.RecordKindBGM, entry.ID)
	app.selectedPlaylistID = pl.ID
	app.playlistPlayID = pl.ID
	app.playlistPlayIdx = 0
	app.tab = tabPlaylists
	app.markDirty()
	tt.Frame()

	app.musicPlayer.setMockProgressForTest(42*time.Second, 120*time.Second)
	tt.Advance(200 * time.Millisecond)

	if !tt.HasText("0:42") {
		t.Fatalf("定时器触发后，歌单底栏当前时间未自动更新到 0:42: %v", tt.Texts())
	}

	// 验证全局迷你播放器弹窗随定时器更新且保持进度条挂载
	app.playerPopoverOpen = true
	app.markDirty()
	tt.Frame()

	app.musicPlayer.setMockProgressForTest(58*time.Second, 120*time.Second)
	tt.Advance(200 * time.Millisecond)

	if !tt.HasText("0:58 / 2:00") {
		t.Fatalf("定时器触发后，全局迷你播放器当前时间未自动更新到 0:58 / 2:00: %v", tt.Texts())
	}

	assertReactiveClean(t, tt)
}

// TestSelectedItemContrastInActionsFavoritesAndRecent 回归验证 Bug 4：
// 技能页（职业行、技能卡、特性卡）、收藏页标签栏与最近页列表行在浅色/深色主题下选中时，
// 均不得被 MyGo 1.0 默认纯强调色覆盖背景导致背景与文本过于近似。
func TestSelectedItemContrastInActionsFavoritesAndRecent(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	act := gamedata.JobActionEntry{
		ID:             9,
		Source:         "action",
		NameCn:         "先锋剑",
		ClassJobID:     19,
		ClassJobName:   "骑士",
		Level:          1,
		CategoryName:   "战技",
		IsPlayerAction: true,
		PrimaryJobID:   19,
		ApplicableJobs: []int{19},
	}
	tr := gamedata.JobTraitEntry{
		ID:           1,
		NameCn:       "盾牌精通",
		ClassJobID:   19,
		ClassJobName: "骑士",
		Level:        10,
	}
	job := gamedata.JobSkillGroup{
		ID:            19,
		NameCn:        "骑士",
		RoleGroup:     gamedata.JobRoleTank,
		PvEBaseCount:  1,
		PvETraitCount: 1,
	}
	roster := &gamedata.JobSkillRoster{
		Job:            job,
		PvEBaseActions: []int{9},
		PvETraits:      []gamedata.JobTraitEntry{tr},
	}
	rowItem := make(sqpack.Row, 95)
	rowItem[9] = "秘银长剑"
	itemSum := gamedata.ItemSummary{ID: 101, NameCn: "秘银长剑", CategoryName: "单手剑", ItemLevel: 50}
	store := &gamedata.Store{
		PrimaryVersion:  "2026.11.01",
		ItemsPrimary:    map[int]sqpack.Row{101: rowItem},
		ItemSummaries:   []gamedata.ItemSummary{itemSum},
		ItemSummaryByID: map[int]gamedata.ItemSummary{101: itemSum},
		JobSkillGroups:  []gamedata.JobSkillGroup{job},
		JobRosterByID:   map[int]*gamedata.JobSkillRoster{19: roster},
		Actions:         []gamedata.JobActionEntry{act},
		ActionByID:      map[int]gamedata.JobActionEntry{9: act},
	}
	svc := gamedata.NewService(store)
	app.activateLangState(&langSessionCache{
		service: svc,
		status:  svc.GetSystemStatus(),
	}, false)
	app.mode = modeReady
	app.recordRecent(config.RecordKindItem, 101)
	app.toggleFavorite(config.RecordKindItem, 101)

	tt := ui.NewTester(app.View, 1366, 768)
	defer tt.Close()

	sampleButtonBg := func(role ui.AccessRole, name string) (color.RGBA, ui.Rect) {
		info, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("未找到目标控件 role=%v name=%q", role, name)
		}
		r := info.Bounds
		img := tt.Image()
		// 取控件右上角内侧 3px 处（位于内边距空白区，避开边框、图标与文本笔画）作为背景采样点
		sx := min(max(int(r.X+r.W-4), img.Bounds().Min.X), img.Bounds().Max.X-1)
		sy := min(max(int(r.Y+3), img.Bounds().Min.Y), img.Bounds().Max.Y-1)
		return img.RGBAAt(sx, sy), r
	}

	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tok := lightTokens()
		if dark {
			tok = darkTokens()
		}
		fg := styleColorToRGBA(tok.foreground)

		// 1. 技能页：选中职业、技能卡、特性卡
		app.tab = tabActions
		app.actionPvESubTab = "job"
		app.selectActionJob(19, false)
		app.selectAction(9, false)
		app.markDirty()
		tt.Frame()

		for _, target := range []string{"骑士", "先锋剑"} {
			bg, r := sampleButtonBg(ui.RoleButton, target)
			ratio := contrastRatioRGBA(bg, fg)
			if ratio < 7.0 {
				t.Fatalf("技能页选中项 %q 对比度过低 (dark=%v, rect=%+v): bg=%v fg=%v ratio=%.2f", target, dark, r, bg, fg, ratio)
			}
		}

		// 切换到特性子标签并选中特性卡
		app.actionPvESubTab = "trait"
		app.selectedAction = nil
		app.selectedActionTrait = &tr
		app.markDirty()
		tt.Frame()
		bgTrait, rTrait := sampleButtonBg(ui.RoleButton, "盾牌精通")
		if ratio := contrastRatioRGBA(bgTrait, fg); ratio < 7.0 {
			t.Fatalf("技能页选中特性卡对比度过低 (dark=%v, rect=%+v): bg=%v fg=%v ratio=%.2f", dark, rTrait, bgTrait, fg, ratio)
		}

		// 2. 收藏页：选中顶部标签栏
		app.tab = tabFavorites
		app.favTab = "item"
		app.markDirty()
		tt.Frame()
		bgFavTab, rFavTab := sampleButtonBg(ui.RoleTab, app.t("favorites.tab_item_a11y"))
		if ratio := contrastRatioRGBA(bgFavTab, fg); ratio < 7.0 {
			t.Fatalf("收藏页选中标签对比度过低 (dark=%v, rect=%+v): bg=%v fg=%v ratio=%.2f", dark, rFavTab, bgFavTab, fg, ratio)
		}

		// 3. 最近页：选中最近列表项
		app.tab = tabRecent
		app.selectRecentEntry(config.RecordKindItem, 101)
		app.markDirty()
		tt.Frame()
		var recentBounds ui.Rect
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Bounds.W > 180 && info.Bounds.H >= 40 && info.Bounds.H <= 90 {
				recentBounds = info.Bounds
				break
			}
		}
		if recentBounds.W == 0 {
			t.Fatalf("未找到最近页选中列表行按钮")
		}
		img := tt.Image()
		bgRecent := img.RGBAAt(int(recentBounds.X+recentBounds.W-4), int(recentBounds.Y+3))
		if ratio := contrastRatioRGBA(bgRecent, fg); ratio < 7.0 {
			t.Fatalf("最近页选中项对比度过低 (dark=%v, rect=%+v): bg=%v fg=%v ratio=%.2f", dark, recentBounds, bgRecent, fg, ratio)
		}
	}

	assertReactiveClean(t, tt)
}
