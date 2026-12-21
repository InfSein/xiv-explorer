package uiapp

import (
	"fmt"
	"image"
	"path/filepath"
	"sync"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/model3d"
	"github.com/InfSein/xiv-explorer/internal/render3d"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// modelViewerState 管理全局 3D 模型加载、后台 GPU 渲染、轨道相机交互、染色与角色试穿配置。
type modelViewerState struct {
	mu           sync.Mutex
	reader       *sqpack.GameReader
	loader       *model3d.Loader
	renderer     render3d.Renderer
	renderLoopOn bool
	renderCh     chan struct{}
	stopCh       chan struct{}
	loopDone     chan struct{}

	// 当前展示的实体与构建选项
	activeKey      string
	activeTitle    string
	spec           *gamedata.ModelPreviewSpec
	tryOn          bool
	stain1         uint16
	stain2         uint16
	charCfg        model3d.CharacterConfig
	datNotice      string
	datNoticeErr   bool
	studioOverride int // 0=跟随界面主题, 1=深色影棚, 2=浅色影棚
	lastDarkTheme  bool
	modalOpen      bool

	// 按种族缓存的可用脸型与发型列表
	facesCache map[uint16][]int
	hairsCache map[uint16][]int

	// 场景与渲染帧状态
	loadSeq          uint64
	loading          bool
	loadErr          string
	scene            *model3d.Scene
	clearRenderCache bool
	cam              render3d.OrbitCamera
	bmp              *ui.Bitmap
	modalBmp         *ui.Bitmap
	renderW          int
	renderH          int
	modalW           int
	modalH           int
	win              *mygo.Window
	viewRevSig       *ui.Signal[uint64]
	dragging         bool
	dragBtn          int
	lastPtrX         float32
	lastPtrY         float32
	dragInView       bool
}

func newModelViewerState(preset *config.CharacterPresetConfig) *modelViewerState {
	cfg := model3d.DefaultCharacterConfig()
	if preset != nil {
		cfg = model3d.CharacterConfig{
			RaceID:                preset.RaceID,
			TribeID:               preset.TribeID,
			Female:                preset.Female,
			FaceID:                preset.FaceID,
			HairID:                preset.HairID,
			TailID:                preset.TailID,
			SkinColorIdx:          preset.SkinColorIdx,
			HairColorIdx:          preset.HairColorIdx,
			HighlightsEnabled:     preset.HighlightsEnabled,
			HighlightColorIdx:     preset.HighlightColorIdx,
			EyeColorIdx:           preset.EyeColorIdx,
			OddEyeEnabled:         preset.OddEyeEnabled,
			LeftEyeColorIdx:       preset.LeftEyeColorIdx,
			LipEnabled:            preset.LipEnabled,
			LipColorIdx:           preset.LipColorIdx,
			FacePaintID:           preset.FacePaintID,
			FacePaintFlipped:      preset.FacePaintFlipped,
			FacePaintColorIdx:     preset.FacePaintColorIdx,
			FacialFeatures:        preset.FacialFeatures,
			FacialFeatureColorIdx: preset.FacialFeatureColorIdx,
		}.Normalized()
	}
	return &modelViewerState{
		charCfg:    cfg,
		cam:        render3d.DefaultCamera(),
		facesCache: make(map[uint16][]int),
		hairsCache: make(map[uint16][]int),
		renderCh:   make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
		renderW:    1152,
		renderH:    688,
		modalW:     1344,
		modalH:     1040,
		viewRevSig: ui.NewSignal[uint64](0),
	}
}

func (mv *modelViewerState) bumpViewRev() {
	if mv == nil || mv.viewRevSig == nil {
		return
	}
	mv.viewRevSig.Update(func(v uint64) uint64 { return v + 1 })
}

func (mv *modelViewerState) resetReader(reader *sqpack.GameReader) bool {
	if mv == nil {
		return false
	}
	mv.mu.Lock()
	if mv.reader == reader && (reader == nil || mv.loader != nil) {
		mv.mu.Unlock()
		return false
	}
	mv.reader = reader
	if reader != nil {
		mv.loader = model3d.NewLoader(reader)
	} else {
		mv.loader = nil
		mv.activeKey = ""
		mv.spec = nil
		mv.bmp = nil
		mv.modalBmp = nil
	}
	mv.facesCache = make(map[uint16][]int)
	mv.hairsCache = make(map[uint16][]int)
	mv.scene = nil
	mv.loadErr = ""
	mv.loading = false
	mv.clearRenderCache = true
	mv.loadSeq++
	needFlush := reader == nil && mv.renderLoopOn && mv.renderer != nil
	mv.mu.Unlock()
	if needFlush {
		mv.requestRender()
	}
	return true
}

func (mv *modelViewerState) close() {
	if mv == nil {
		return
	}
	mv.mu.Lock()
	var done chan struct{}
	var r render3d.Renderer
	if mv.renderLoopOn {
		close(mv.stopCh)
		mv.renderLoopOn = false
		done = mv.loopDone
	} else {
		r = mv.renderer
		mv.renderer = nil
	}
	mv.mu.Unlock()
	// 等待后台渲染协程完成当前帧并在其自身线程上安全释放渲染器，避免并发 Close/Render 竞态
	if done != nil {
		<-done
	}
	if r != nil {
		r.Close()
	}
}

func (mv *modelViewerState) ensureRenderLoop(win *mygo.Window) {
	if mv == nil || win == nil {
		return
	}
	mv.mu.Lock()
	mv.win = win
	if mv.renderLoopOn {
		mv.mu.Unlock()
		return
	}
	mv.renderLoopOn = true
	stop := mv.stopCh
	done := make(chan struct{})
	mv.loopDone = done
	mv.mu.Unlock()

	go func() {
		defer func() {
			mv.mu.Lock()
			r := mv.renderer
			mv.renderer = nil
			mv.mu.Unlock()
			if r != nil {
				r.Close()
			}
			close(done)
		}()
		for {
			select {
			case <-stop:
				return
			case <-mv.renderCh:
				mv.renderOneFrame()
			}
		}
	}()
}

func (mv *modelViewerState) requestRender() {
	if mv == nil {
		return
	}
	select {
	case mv.renderCh <- struct{}{}:
	default:
	}
}

func (mv *modelViewerState) renderOneFrame() {
	mv.mu.Lock()
	scene := mv.scene
	cam := mv.cam
	dark := mv.effectiveDarkLocked()
	forModal := mv.modalOpen
	w, h := mv.renderW, mv.renderH
	if forModal {
		w, h = mv.modalW, mv.modalH
	}
	win := mv.win
	r := mv.renderer
	clearCache := mv.clearRenderCache
	mv.clearRenderCache = false
	mv.mu.Unlock()

	if clearCache && r != nil {
		r.ResetCache()
	}
	if scene == nil || win == nil {
		return
	}
	if r == nil {
		r = render3d.NewRenderer()
		mv.mu.Lock()
		if mv.renderer == nil {
			mv.renderer = r
		} else {
			r.Close()
			r = mv.renderer
		}
		mv.mu.Unlock()
	}

	// 软件回退后端限制最大分辨率以保持流畅；硬件 GPU 后端保留完整 2x 超采样高精画质
	if r.Backend() == "software-cpu" {
		if w > 720 {
			h = max(h*720/w, 128)
			w = 720
		}
		if h > 560 {
			w = max(w*560/h, 128)
			h = 560
		}
	}

	img, err := r.Render(scene, cam, render3d.RenderOptions{
		Width:     w,
		Height:    h,
		DarkTheme: dark,
	})
	if err != nil || img == nil {
		return
	}

	win.Update(func() {
		mv.mu.Lock()
		var prev, next *ui.Bitmap
		if forModal {
			prev = mv.modalBmp
			next = updateOrCreateBitmap(prev, img)
			mv.modalBmp = next
		} else {
			prev = mv.bmp
			next = updateOrCreateBitmap(prev, img)
			mv.bmp = next
		}
		mv.mu.Unlock()
		// 首帧建图或位图句柄变化时仅刷新画布内部，常规帧由 Bitmap.Update 原地重绘，避免整页重建打断拖拽
		if next != prev {
			mv.bumpViewRev()
		}
	})
}

func updateOrCreateBitmap(existing *ui.Bitmap, img *image.RGBA) *ui.Bitmap {
	if existing == nil {
		return ui.NewBitmap(img)
	}
	existing.Update(img)
	return existing
}

// syncViewportResolution 根据视口实际布局尺寸自动按 2x 超采样对齐渲染目标，确保 HiDPI 下依然清晰且无裁剪变形。
func (mv *modelViewerState) syncViewportResolution(isModal bool, boxW, boxH float32) {
	if mv == nil || boxW < 80 || boxH < 80 {
		return
	}
	// 对齐到 16 像素倍数以防微幅抖动反复重建 GPU 缓冲，上限 1920×1280 兼顾 2K 细腻度与 100+ FPS 响应
	const ss float32 = 2.0
	tw := int((boxW*ss+8)/16) * 16
	th := int((boxH*ss+8)/16) * 16
	if tw < 320 {
		tw = 320
	}
	if th < 240 {
		th = 240
	}
	if tw > 1920 {
		th = max(th*1920/tw, 240)
		tw = 1920
	}
	if th > 1280 {
		tw = max(tw*1280/th, 320)
		th = 1280
	}
	tw = (tw / 16) * 16
	th = (th / 16) * 16

	mv.mu.Lock()
	var changed bool
	if isModal {
		if absInt(mv.modalW-tw) >= 32 || absInt(mv.modalH-th) >= 32 {
			mv.modalW, mv.modalH = tw, th
			changed = mv.scene != nil
		}
	} else {
		if absInt(mv.renderW-tw) >= 32 || absInt(mv.renderH-th) >= 32 {
			mv.renderW, mv.renderH = tw, th
			changed = mv.scene != nil
		}
	}
	mv.mu.Unlock()
	if changed {
		mv.requestRender()
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (mv *modelViewerState) effectiveDarkLocked() bool {
	switch mv.studioOverride {
	case 1:
		return true
	case 2:
		return false
	default:
		return mv.lastDarkTheme
	}
}

func (mv *modelViewerState) selectTarget(key, title string, spec *gamedata.ModelPreviewSpec, reader *sqpack.GameReader, win *mygo.Window, appDark bool) {
	if mv == nil || spec == nil {
		return
	}
	readerChanged := mv.resetReader(reader)
	mv.ensureRenderLoop(win)

	mv.mu.Lock()
	themeChanged := mv.studioOverride == 0 && mv.lastDarkTheme != appDark
	mv.lastDarkTheme = appDark
	sameTarget := mv.activeKey == key
	if sameTarget && !readerChanged {
		mv.activeTitle = title
		if themeChanged && mv.scene != nil {
			mv.mu.Unlock()
			mv.requestRender()
			return
		}
		mv.mu.Unlock()
		return
	}
	mv.activeKey = key
	mv.activeTitle = title
	mv.spec = spec
	if !sameTarget {
		// 切换至不同物品时重置染料，避免上次染料意外套到新装备上
		mv.stain1 = 0
		mv.stain2 = 0
	}
	if !spec.CanTryOn {
		mv.tryOn = false
	}
	mv.mu.Unlock()

	mv.reloadScene(!sameTarget)
}

func (mv *modelViewerState) reloadScene(resetCam bool) {
	if mv == nil {
		return
	}
	mv.mu.Lock()
	loader := mv.loader
	spec := mv.spec
	win := mv.win
	opts := model3d.BuildOptions{
		TryOn:     mv.tryOn && spec != nil && spec.CanTryOn,
		Stain1:    mv.stain1,
		Stain2:    mv.stain2,
		Character: mv.charCfg,
	}
	mv.loadSeq++
	seq := mv.loadSeq
	mv.loading = true
	mv.loadErr = ""
	mv.mu.Unlock()

	if loader == nil || spec == nil || win == nil {
		mv.mu.Lock()
		if mv.loadSeq == seq {
			mv.loading = false
		}
		mv.mu.Unlock()
		return
	}

	go func() {
		sc, err := loader.BuildScene(spec, opts)
		win.Update(func() {
			mv.mu.Lock()
			if mv.loadSeq != seq {
				mv.mu.Unlock()
				return
			}
			mv.loading = false
			if err != nil {
				mv.scene = nil
				mv.loadErr = err.Error()
				mv.mu.Unlock()
				mv.bumpViewRev()
				return
			}
			mv.scene = sc
			mv.loadErr = ""
			if resetCam {
				mv.cam.FitScene(sc)
			}
			mv.mu.Unlock()
			mv.bumpViewRev()
			mv.requestRender()
		})
	}()
}

func (a *App) persistCharacterConfig() {
	if a.modelViewer == nil {
		return
	}
	a.modelViewer.mu.Lock()
	ch := a.modelViewer.charCfg
	a.modelViewer.mu.Unlock()
	a.cfg.CharacterPreset = &config.CharacterPresetConfig{
		RaceID:                ch.RaceID,
		TribeID:               ch.TribeID,
		Female:                ch.Female,
		FaceID:                ch.FaceID,
		HairID:                ch.HairID,
		TailID:                ch.TailID,
		SkinColorIdx:          ch.SkinColorIdx,
		HairColorIdx:          ch.HairColorIdx,
		HighlightsEnabled:     ch.HighlightsEnabled,
		HighlightColorIdx:     ch.HighlightColorIdx,
		EyeColorIdx:           ch.EyeColorIdx,
		OddEyeEnabled:         ch.OddEyeEnabled,
		LeftEyeColorIdx:       ch.LeftEyeColorIdx,
		LipEnabled:            ch.LipEnabled,
		LipColorIdx:           ch.LipColorIdx,
		FacePaintID:           ch.FacePaintID,
		FacePaintFlipped:      ch.FacePaintFlipped,
		FacePaintColorIdx:     ch.FacePaintColorIdx,
		FacialFeatures:        ch.FacialFeatures,
		FacialFeatureColorIdx: ch.FacialFeatureColorIdx,
	}
	a.saveConfigAsync()
}

// applyCharacterDatFile 从游戏 FFXIV_CHARA_*.dat 文件只读解析并应用角色外观配置。
func (a *App) applyCharacterDatFile(path string) error {
	if a.modelViewer == nil {
		return nil
	}
	preset, err := model3d.ParseCharaDatFile(path)
	if err != nil {
		a.modelViewer.mu.Lock()
		a.modelViewer.datNotice = a.tf("model3d.import_dat_fail", "err", err.Error())
		a.modelViewer.datNoticeErr = true
		a.modelViewer.mu.Unlock()
		a.markDirty()
		return err
	}

	label := preset.Comment
	if label == "" {
		label = filepath.Base(path)
	}
	a.modelViewer.mu.Lock()
	a.modelViewer.charCfg = preset.Config
	a.modelViewer.datNotice = a.tf("model3d.import_dat_ok", "name", label)
	a.modelViewer.datNoticeErr = false
	a.modelViewer.mu.Unlock()

	a.persistCharacterConfig()
	a.modelViewer.reloadScene(false)
	a.markDirty()
	return nil
}

// importCharacterDatAsync 弹出系统原生文件选择器，引导用户只读导入 FFXIV_CHARA_*.dat 外观预设。
func (a *App) importCharacterDatAsync() {
	if a.win == nil {
		return
	}
	title := a.t("model3d.import_dat_dialog")
	filterName := a.t("model3d.import_dat_filter")
	defaultDir := model3d.DefaultCharaDatDir(a.cfg.CNPath, a.cfg.GlobalPath)
	win := a.win

	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: defaultDir,
			Filters: []mygo.FileFilter{
				{Name: filterName, Extensions: []string{"dat"}},
			},
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		picked := paths[0]
		a.dispatchUI(func() {
			_ = a.applyCharacterDatFile(picked)
		})
	}()
}

func (mv *modelViewerState) availableFaces(raceCode uint16) []int {
	mv.mu.Lock()
	if list, ok := mv.facesCache[raceCode]; ok {
		mv.mu.Unlock()
		return list
	}
	loader := mv.loader
	mv.mu.Unlock()

	if loader == nil {
		return []int{1, 2, 3, 4}
	}
	list := loader.AvailableFaces(raceCode)
	mv.mu.Lock()
	mv.facesCache[raceCode] = list
	mv.mu.Unlock()
	return list
}

func (mv *modelViewerState) availableHairs(raceCode uint16) []int {
	mv.mu.Lock()
	if list, ok := mv.hairsCache[raceCode]; ok {
		mv.mu.Unlock()
		return list
	}
	loader := mv.loader
	mv.mu.Unlock()

	if loader == nil {
		return []int{1, 2, 3, 4, 5, 6, 7, 8}
	}
	list := loader.AvailableHairs(raceCode)
	mv.mu.Lock()
	mv.hairsCache[raceCode] = list
	mv.mu.Unlock()
	return list
}

// renderModelPreviewSection 在物品、坐骑或宠物详情页内嵌渲染 3D 模型预览区块。
func (a *App) renderModelPreviewSection(keyPrefix, targetKey, title string, spec *gamedata.ModelPreviewSpec) {
	if spec == nil || spec.Kind == gamedata.ModelKindNone || a.service == nil || a.modelViewer == nil {
		return
	}
	reader := a.service.ModelReader()
	if reader == nil && a.win != nil {
		return
	}
	t := themeOf()
	mv := a.modelViewer
	mv.selectTarget(targetKey, title, spec, reader, a.win, t.dark)

	mv.mu.Lock()
	tryOn := mv.tryOn
	studioOverride := mv.studioOverride
	darkStudio := mv.effectiveDarkLocked()
	mv.mu.Unlock()

	// 标题行右侧快捷操作栏
	rightControls := func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			if spec.CanTryOn {
				selIdx := 0
				if tryOn {
					selIdx = 1
				}
				kitSegmentedTabs(keyPrefix+"-mode", selIdx, []string{
					a.t("model3d.mode_item"),
					a.t("model3d.mode_tryon"),
				}, func(nextIdx int) {
					mv.mu.Lock()
					mv.tryOn = nextIdx == 1
					mv.mu.Unlock()
					mv.reloadScene(true)
					a.markDirty()
				})

				// 点击「配置角色」直接复用放大预览弹窗并自动切入试穿模式
				kitButton(keyPrefix+"-char-cfg-btn", a.t("model3d.config_character"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoUser}).OnClick(func() {
					mv.mu.Lock()
					needReload := !mv.tryOn
					mv.tryOn = true
					mv.modalOpen = true
					mv.mu.Unlock()
					if needReload {
						mv.reloadScene(true)
					} else {
						mv.requestRender()
					}
					a.markDirty()
				})
			}

			// 切换影棚深/浅背景（方便观察纯白或纯黑模型）
			studioIco := icoMoon
			if darkStudio {
				studioIco = icoSun
			}
			kitIconButton(keyPrefix+"-studio-bg", studioIco, a.t("model3d.toggle_backdrop"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
				mv.mu.Lock()
				if studioOverride == 0 {
					if darkStudio {
						mv.studioOverride = 2
					} else {
						mv.studioOverride = 1
					}
				} else if studioOverride == 1 {
					mv.studioOverride = 2
				} else {
					mv.studioOverride = 1
				}
				mv.mu.Unlock()
				mv.requestRender()
				a.markDirty()
			})

			kitIconButton(keyPrefix+"-reset-cam", icoRefresh, a.t("model3d.reset_view"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
				mv.mu.Lock()
				if mv.scene != nil {
					mv.cam.FitScene(mv.scene)
				}
				mv.mu.Unlock()
				mv.requestRender()
				a.markDirty()
			})

			kitIconButton(keyPrefix+"-expand", icoMaximize, a.t("model3d.expand_view"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
				mv.mu.Lock()
				mv.modalOpen = true
				mv.mu.Unlock()
				mv.requestRender()
				a.markDirty()
			})
		})
	}

	drawDetailSection(a.t("model3d.section_title"), "", rightControls, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			// 1. 3D 交互视口画布
			a.renderModelViewportCanvas(keyPrefix+"-viewport", false, 340)

			// 2. 染料选择栏（仅可染色装备/武器显示）
			if spec.DyeCount > 0 {
				a.renderModelDyeBar(keyPrefix+"-dye", spec.DyeCount)
			}
		})
	})
}

func (a *App) renderModelViewportCanvas(key string, isModal bool, height float32) {
	t := themeOf()
	mv := a.modelViewer
	if mv.viewRevSig == nil {
		mv.viewRevSig = ui.NewSignal[uint64](0)
	}

	mv.mu.Lock()
	darkStudio := mv.effectiveDarkLocked()
	initDragging := mv.dragging
	mv.mu.Unlock()

	bgCol, pillBg, pillFg := studioColors(darkStudio)
	draggingSig := ui.NewSignal(initDragging)

	canvas := ui.Box().Key(key).Style(
		s.Width(s.Fill),
		s.Height(height),
		s.Radius(t.radius.xl),
		s.Background(bgCol),
		s.BorderWidth(hairline),
		s.BorderColor(t.border),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			if draggingSig.Get() {
				return s.Cursor(s.CursorGrabbing)
			}
			return s.Cursor(s.CursorGrab)
		}),
	)

	// 按视口真实 DIP 宽高响应式同步 2x 超采样渲染分辨率，保证精确 1:1 纵横比与锐利画质
	ui.Watch(canvas.Size().Get, func(sz, _ ui.Size) {
		if sz.Width > 0 && sz.Height > 0 {
			mv.syncViewportResolution(isModal, sz.Width, sz.Height)
		}
	})

	// 捕获拖拽旋转、右键平移、滚轮缩放与双击复位（消耗滚轮事件，避免外层详情页跟着滚动）
	canvas.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Clicks >= 2 && ev.Button == 0 {
				mv.mu.Lock()
				if mv.scene != nil {
					mv.cam.FitScene(mv.scene)
				}
				mv.dragging = false
				mv.mu.Unlock()
				draggingSig.Set(false)
				mv.requestRender()
				return
			}
			mv.mu.Lock()
			mv.dragging = true
			mv.dragBtn = ev.Button
			mv.lastPtrX = ev.X
			mv.lastPtrY = ev.Y
			mv.mu.Unlock()
			draggingSig.Set(true)

		case ui.PointerMove:
			mv.mu.Lock()
			if !mv.dragging {
				mv.mu.Unlock()
				return
			}
			dx := ev.X - mv.lastPtrX
			dy := ev.Y - mv.lastPtrY
			mv.lastPtrX = ev.X
			mv.lastPtrY = ev.Y
			if mv.dragBtn == 1 || mv.dragBtn == 2 || (ev.Mods&ui.Shift) != 0 {
				mv.cam.Pan(dx, dy, height)
			} else {
				mv.cam.Rotate(dx, dy)
			}
			mv.mu.Unlock()
			mv.requestRender()

		case ui.PointerRelease, ui.PointerCancel:
			mv.mu.Lock()
			mv.dragging = false
			mv.mu.Unlock()
			draggingSig.Set(false)
		}
	})
	canvas.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		factor := float32(1.0)
		if ev.DY > 0 {
			factor = 1.12
		} else {
			factor = 0.89
		}
		mv.mu.Lock()
		rad := float32(1.0)
		if mv.scene != nil {
			rad = mv.scene.Radius
		}
		mv.cam.Zoom(factor, rad)
		mv.mu.Unlock()
		mv.requestRender()
		return true
	})
	canvas.OnPinch(func(ev ui.Pinch) {
		if ev.Scale <= 0 {
			return
		}
		mv.mu.Lock()
		rad := float32(1.0)
		if mv.scene != nil {
			rad = mv.scene.Radius
		}
		mv.cam.Zoom(1.0/ev.Scale, rad)
		mv.mu.Unlock()
		mv.requestRender()
	})

	canvas.Children(func() {
		ui.DynamicOn(mv.viewRevSig.Get, func(uint64) {
			mv.mu.Lock()
			bmp := mv.bmp
			if isModal {
				bmp = mv.modalBmp
			}
			loading := mv.loading
			loadErr := mv.loadErr
			mv.mu.Unlock()

			if bmp != nil && loadErr == "" {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else if loading {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(s.FontSize(spinnerSizeLg), s.TextColor(t.primary)).Label(a.t("model3d.loading"))
					ui.Text(a.t("model3d.loading")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				})
			} else if loadErr != "" {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16), s.Gap(6)).Children(func() {
					ui.Icon(icoCube).Style(s.Width(22), s.Height(22), s.TextColor(t.muted))
					ui.Text(a.t("model3d.unavailable")).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground))
					ui.Text(loadErr).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.TextAlign(s.Center), s.MaxWidth(360))
				})
			} else {
				// 无窗口测试模式静态占位
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(icoCube).Style(s.Width(24), s.Height(24), s.TextColor(t.muted))
					ui.Text(a.t("model3d.section_title")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				})
			}

			if loading && bmp != nil {
				ui.Row().Style(s.Position(s.Absolute), s.Right(10), s.Top(10), s.Padding(4, 9), s.Radius(t.radius.md), s.Background(pillBg), s.Gap(6), s.Align(s.Center)).PassThrough(true).Children(func() {
					ui.Spinner().Style(s.FontSize(spinnerSizeSm), s.TextColor(t.primary)).Label(a.t("model3d.loading"))
					ui.Text(a.t("model3d.loading")).Style(s.FontSize(t.text.micro), s.TextColor(pillFg), s.SingleLine(true))
				})
			}
		})

		// 底部极简悬浮交互提示条
		ui.Row().Style(s.Position(s.Absolute), s.Left(10), s.Bottom(10), s.Padding(4, 9), s.Radius(t.radius.md), s.Background(pillBg), s.Gap(6), s.Align(s.Center)).PassThrough(true).Children(func() {
			ui.Text(a.t("model3d.controls_hint")).Style(s.FontSize(t.text.micro), s.TextColor(pillFg), s.SingleLine(true))
		})
	})
}

func (a *App) renderModelDyeBar(keyPrefix string, dyeCount int) {
	t := themeOf()
	mv := a.modelViewer
	stains := a.service.GetStains()
	if len(stains) == 0 {
		return
	}

	opts := make([]selectOption[uint16], 0, len(stains)+1)
	opts = append(opts, selectOption[uint16]{value: 0, label: a.t("model3d.dye_none")})
	stainColorMap := make(map[uint16]uint32, len(stains))
	for _, st := range stains {
		opts = append(opts, selectOption[uint16]{value: st.ID, label: st.Name})
		stainColorMap[st.ID] = st.ColorRGB
	}

	mv.mu.Lock()
	s1 := mv.stain1
	s2 := mv.stain2
	mv.mu.Unlock()

	drawSwatch := func(id uint16) {
		col := t.card
		if rgb, ok := stainColorMap[id]; ok && id > 0 {
			col = s.RGB(uint8((rgb>>16)&0xFF), uint8((rgb>>8)&0xFF), uint8(rgb&0xFF))
		}
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(t.radius.sm), s.Background(col), s.BorderWidth(hairline), s.BorderColor(t.border), s.NoShrink(true))
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.dye_slot1")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			drawSwatch(s1)
			kitSelect(keyPrefix+"-s1", &s1, opts, 148, 220, true, func() {
				mv.mu.Lock()
				mv.stain1 = s1
				mv.mu.Unlock()
				mv.reloadScene(false)
				a.markDirty()
			})
		})

		if dyeCount >= 2 {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("model3d.dye_slot2")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				drawSwatch(s2)
				kitSelect(keyPrefix+"-s2", &s2, opts, 148, 220, true, func() {
					mv.mu.Lock()
					mv.stain2 = s2
					mv.mu.Unlock()
					mv.reloadScene(false)
					a.markDirty()
				})
			})
		}

		if s1 > 0 || s2 > 0 {
			kitButton(keyPrefix+"-clear", a.t("model3d.dye_clear"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
				mv.mu.Lock()
				mv.stain1 = 0
				mv.stain2 = 0
				mv.mu.Unlock()
				mv.reloadScene(false)
				a.markDirty()
			})
		}
	})
}

func (a *App) renderCharacterConfigControls(keyPrefix string, vertical bool) {
	t := themeOf()
	mv := a.modelViewer

	mv.mu.Lock()
	ch := mv.charCfg
	loader := mv.loader
	mv.mu.Unlock()

	races := a.service.GetRaces()
	raceOpts := make([]selectOption[int], 0, len(races))
	var activeTribes []gamedata.TribeOption
	for _, r := range races {
		raceOpts = append(raceOpts, selectOption[int]{value: r.ID, label: r.Name})
		if r.ID == ch.RaceID {
			activeTribes = r.Tribes
		}
	}
	if len(raceOpts) == 0 {
		for id := 1; id <= 8; id++ {
			raceOpts = append(raceOpts, selectOption[int]{value: id, label: fmt.Sprintf("Race %d", id)})
		}
	}
	tribeOpts := make([]selectOption[int], 0, len(activeTribes))
	for _, tr := range activeTribes {
		tribeOpts = append(tribeOpts, selectOption[int]{value: tr.ID, label: tr.Name})
	}
	if len(tribeOpts) == 0 {
		t1 := (ch.RaceID-1)*2 + 1
		tribeOpts = []selectOption[int]{
			{value: t1, label: fmt.Sprintf("#%d", t1)},
			{value: t1 + 1, label: fmt.Sprintf("#%d", t1+1)},
		}
	}

	raceCode := ch.GenderRaceCode()
	faces := mv.availableFaces(raceCode)
	faceOpts := make([]selectOption[int], 0, len(faces))
	for i, fid := range faces {
		faceOpts = append(faceOpts, selectOption[int]{value: fid, label: a.tf("model3d.style_index", "n", formatInt(i+1))})
	}
	hairs := mv.availableHairs(raceCode)
	hairOpts := make([]selectOption[int], 0, len(hairs))
	for _, hid := range hairs {
		hairOpts = append(hairOpts, selectOption[int]{value: hid, label: a.tf("model3d.hair_index", "n", formatInt(hid))})
	}

	selectW := float32(126)
	if vertical {
		selectW = 160
	}

	applyChange := func(next model3d.CharacterConfig, resetCam bool) {
		next = next.Normalized()
		mv.mu.Lock()
		mv.charCfg = next
		mv.mu.Unlock()
		a.persistCharacterConfig()
		mv.reloadScene(resetCam)
		a.markDirty()
	}

	// 基础外观选择器（种族 / 部族 / 性别 / 脸型 / 发型 / 尾耳）
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		// 性别
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.char_gender")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			gIdx := 0
			if ch.Female {
				gIdx = 1
			}
			kitSegmentedTabs(keyPrefix+"-gender", gIdx, []string{
				a.t("model3d.gender_male"),
				a.t("model3d.gender_female"),
			}, func(nextG int) {
				ch.Female = nextG == 1
				applyChange(ch, true)
			})
		})

		// 种族
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.char_race")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			kitSelect(keyPrefix+"-race", &ch.RaceID, raceOpts, selectW, 190, true, func() {
				ch.TribeID = (ch.RaceID-1)*2 + 1
				ch.FaceID = 1
				ch.HairID = 1
				applyChange(ch, true)
			})
		})

		// 部族
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.char_tribe")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			kitSelect(keyPrefix+"-tribe", &ch.TribeID, tribeOpts, selectW, 190, true, func() {
				applyChange(ch, true)
			})
		})

		// 脸型
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.char_face")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			kitSelect(keyPrefix+"-face", &ch.FaceID, faceOpts, 96, 150, true, func() {
				applyChange(ch, false)
			})
		})

		// 发型
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("model3d.char_hair")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			kitSelect(keyPrefix+"-hair", &ch.HairID, hairOpts, 108, 170, true, func() {
				applyChange(ch, false)
			})
		})

		// 尾巴或兔耳（猫魅/敖龙/硌狮/维埃拉）
		if ch.RaceID == 4 || ch.RaceID == 6 || ch.RaceID == 7 || ch.RaceID == 8 {
			lbl := a.t("model3d.char_tail")
			if ch.RaceID == 8 {
				lbl = a.t("model3d.char_ear")
			}
			tailOpts := []selectOption[int]{
				{value: 1, label: a.tf("model3d.style_index", "n", "1")},
				{value: 2, label: a.tf("model3d.style_index", "n", "2")},
				{value: 3, label: a.tf("model3d.style_index", "n", "3")},
				{value: 4, label: a.tf("model3d.style_index", "n", "4")},
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(lbl).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				kitSelect(keyPrefix+"-tail", &ch.TailID, tailOpts, 96, 140, true, func() {
					applyChange(ch, false)
				})
			})
		}
	})

	// 肤色 / 发色 / 瞳色快捷色盘（直接读取游戏 human.cmp 真实调色板）
	var cmp *sqpack.CMPFile
	if loader != nil {
		cmp = loader.CMP()
	}
	if cmp != nil {
		drawPaletteRow := func(rowKey, label string, curIdx *int, indices []int, lookup func(int) [4]uint8) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(label).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.Width(44), s.NoShrink(true))
				for _, idx := range indices {
					rgba := lookup(idx)
					selected := *curIdx == idx
					bdr := t.border
					bdrW := hairline
					if selected {
						bdr = t.primary
						bdrW = 2
					}
					sw := ui.ButtonBase().Key(fmt.Sprintf("%s-%d", rowKey, idx)).
						Label(fmt.Sprintf("%s %d", label, idx)).
						Style(s.Width(18), s.Height(18), s.Radius(t.radius.sm), s.Background(s.RGB(rgba[0], rgba[1], rgba[2])), s.BorderWidth(bdrW), s.BorderColor(bdr), s.Cursor(s.CursorPointer))
					cIdx := idx
					sw.OnClick(func() {
						*curIdx = cIdx
						applyChange(ch, false)
					})
				}
			})
		}

		// 均匀覆盖 human.cmp 192 色板中的代表色
		skinPreset := []int{0, 8, 16, 24, 32, 40, 48, 56, 68, 84, 100, 120, 144, 168}
		hairPreset := []int{0, 6, 12, 20, 32, 48, 64, 80, 96, 112, 128, 144, 160, 184}
		eyePreset := []int{0, 12, 24, 36, 48, 64, 80, 96, 112, 128, 144, 160, 176, 188}

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			drawPaletteRow(keyPrefix+"-skin", a.t("model3d.char_skin"), &ch.SkinColorIdx, skinPreset, func(i int) [4]uint8 {
				return cmp.SkinColor(ch.TribeID, ch.Female, i)
			})
			drawPaletteRow(keyPrefix+"-hairc", a.t("model3d.char_hair_color"), &ch.HairColorIdx, hairPreset, func(i int) [4]uint8 {
				return cmp.HairColor(ch.TribeID, ch.Female, i)
			})
			drawPaletteRow(keyPrefix+"-eyec", a.t("model3d.char_eye_color"), &ch.EyeColorIdx, eyePreset, func(i int) [4]uint8 {
				return cmp.EyeColor(i)
			})
		})
	}
}

// renderModelModal 渲染放大 3D 检视与角色试穿全功能弹窗。
func (a *App) renderModelModal() {
	mv := a.modelViewer
	if mv == nil {
		return
	}
	mv.mu.Lock()
	open := mv.modalOpen
	title := mv.activeTitle
	spec := mv.spec
	tryOn := mv.tryOn
	studioOverride := mv.studioOverride
	darkStudio := mv.effectiveDarkLocked()
	mv.mu.Unlock()
	if !open || spec == nil {
		return
	}

	t := themeOf()
	showSidePanel := (spec.CanTryOn && tryOn) || spec.DyeCount > 0
	dialogW := float32(780)
	if showSidePanel {
		dialogW = 980
	}

	a.kitDialogBase(func() {
		mv.mu.Lock()
		mv.modalOpen = false
		mv.mu.Unlock()
		// 关闭弹窗后立即刷新内嵌视口，保持与弹窗调整后的角度和配置一致
		mv.requestRender()
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(dialogW), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 弹窗顶栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Icon(icoCube).Style(s.Width(iconMd), s.Height(iconMd), s.TextColor(t.primary), s.NoShrink(true))
				ui.Text(title).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if spec.CanTryOn {
					selIdx := 0
					if tryOn {
						selIdx = 1
					}
					kitSegmentedTabs("modal-m3d-mode", selIdx, []string{
						a.t("model3d.mode_item"),
						a.t("model3d.mode_tryon"),
					}, func(nextIdx int) {
						mv.mu.Lock()
						mv.tryOn = nextIdx == 1
						mv.mu.Unlock()
						mv.reloadScene(true)
						a.markDirty()
					})
				}
				studioIco := icoMoon
				if darkStudio {
					studioIco = icoSun
				}
				kitIconButton("modal-m3d-studio", studioIco, a.t("model3d.toggle_backdrop"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					mv.mu.Lock()
					if studioOverride == 1 {
						mv.studioOverride = 2
					} else {
						mv.studioOverride = 1
					}
					mv.mu.Unlock()
					mv.requestRender()
					a.markDirty()
				})
				kitIconButton("modal-m3d-reset", icoRefresh, a.t("model3d.reset_view"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					mv.mu.Lock()
					if mv.scene != nil {
						mv.cam.FitScene(mv.scene)
					}
					mv.mu.Unlock()
					mv.requestRender()
					a.markDirty()
				})
				kitIconButton("modal-m3d-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					mv.mu.Lock()
					mv.modalOpen = false
					mv.mu.Unlock()
					a.markModalDirty()
				})
			})
		})

		// 主体区：左侧大画布 + 右侧染色与角色配置面板
		ui.Row().Style(s.Width(s.Fill), s.Padding(16), s.Gap(16), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				a.renderModelViewportCanvas("modal-m3d-viewport", true, 520)
			})

			if showSidePanel {
				ui.ScrollView().Key("modal-m3d-side-scroll").Style(s.Width(280), s.Height(520), s.NoShrink(true)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 4, 2, 0)).Children(func() {
						if spec.DyeCount > 0 {
							kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8)), toneCard).Children(func() {
								ui.Text(a.t("model3d.dye_section_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.muted))
								a.renderModelDyeBar("modal-m3d-dye", spec.DyeCount)
							})
						}
						if spec.CanTryOn && tryOn {
							kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10)), toneCard).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Text(a.t("model3d.character_panel_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.muted))
									kitButton("modal-m3d-import-dat", a.t("model3d.import_dat"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoFolder}).OnClick(func() {
										a.importCharacterDatAsync()
										a.markDirty()
									})
								})
								mv.mu.Lock()
								notice := mv.datNotice
								isErr := mv.datNoticeErr
								mv.mu.Unlock()
								if notice != "" {
									nCol := t.primary
									if isErr {
										nCol = t.danger
									}
									ui.Text(notice).Style(s.FontSize(t.text.micro), s.LineHeight(lineProse), s.TextColor(nCol))
								}
								a.renderCharacterConfigControls("modal-m3d-char", true)
							})
						}
					})
				})
			}
		})
	})
}
