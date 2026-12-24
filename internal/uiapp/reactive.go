package uiapp

import (
	"context"

	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// reactiveState 维护 MyGo 1.0 保留式 UI 的分层响应式信号与输入控件双向绑定缓存。
// 通过将外壳、侧栏、标题栏、内容区、弹窗与轻量定时刷新拆分为独立信号，
// 既确保任意交互与后台回调即时刷新界面，又避免打字时重建输入框而丢失焦点或中断输入法。
type reactiveState struct {
	uiCtx *ui.Context

	modeSig         *ui.Signal[appMode]
	tabSig          *ui.Signal[activeTab]
	vibrancySig     *ui.Signal[bool]
	themeRev        *ui.Signal[uint64]
	headerRev       *ui.Signal[uint64]
	sidebarRev      *ui.Signal[uint64]
	contentRev      *ui.Signal[uint64]
	searchRev       *ui.Signal[uint64]
	modalRev        *ui.Signal[uint64]
	globalSearchRev *ui.Signal[uint64]
	iconInspectRev  *ui.Signal[uint64]
	tickRev         *ui.Signal[uint64]

	lastThemeMode string
	lastLang      i18n.Lang

	strSigs   map[*string]*ui.Signal[string]
	floatSigs map[*float64]*ui.Signal[float64]
	boolSigs  map[*bool]*ui.Signal[bool]

	// 供快捷聚焦（Cmd+K / Cmd+F）持有的输入框元素引用
	globalSearchInputEl *ui.TextInputElement
	pageSearchInputEl   *ui.TextInputElement

	// 供无头测试注入单线程 UI 事件泵，模拟真实窗口的 win.Update 投递
	uiDispatchHook func(fn func())
}

// prepareViewSignals 在窗口或 Tester 挂载 View() 入口时确保响应式信号就绪并与当前 App 字段同步。
// 若已有活跃信号（例如同一 App 复用多个 Tester），保留原有信号实例避免已有视图失联。
func (a *App) prepareViewSignals() {
	if a.rx.modeSig == nil {
		a.ensureReactive()
		return
	}
	a.syncBoundSignals()
}

func (a *App) ensureReactive() {
	if a.rx.modeSig != nil {
		return
	}
	a.rx.modeSig = ui.NewSignal(a.mode)
	a.rx.tabSig = ui.NewSignal(a.tab)
	a.rx.vibrancySig = ui.NewSignal(a.vibrancy)
	a.rx.themeRev = ui.NewSignal(uint64(0))
	a.rx.headerRev = ui.NewSignal(uint64(0))
	a.rx.sidebarRev = ui.NewSignal(uint64(0))
	a.rx.contentRev = ui.NewSignal(uint64(0))
	a.rx.searchRev = ui.NewSignal(uint64(0))
	a.rx.modalRev = ui.NewSignal(uint64(0))
	a.rx.globalSearchRev = ui.NewSignal(uint64(0))
	a.rx.iconInspectRev = ui.NewSignal(uint64(0))
	a.rx.tickRev = ui.NewSignal(uint64(0))
	a.rx.lastThemeMode = a.cfg.Theme
	a.rx.lastLang = a.Language()
	a.rx.strSigs = make(map[*string]*ui.Signal[string])
	a.rx.floatSigs = make(map[*float64]*ui.Signal[float64])
	a.rx.boolSigs = make(map[*bool]*ui.Signal[bool])
}

func (a *App) strSig(ptr *string) *ui.Signal[string] {
	a.ensureReactive()
	if sig, ok := a.rx.strSigs[ptr]; ok {
		return sig
	}
	initVal := ""
	if ptr != nil {
		initVal = *ptr
	}
	sig := ui.NewSignal(initVal)
	a.rx.strSigs[ptr] = sig
	return sig
}

func (a *App) floatSig(ptr *float64) *ui.Signal[float64] {
	a.ensureReactive()
	if sig, ok := a.rx.floatSigs[ptr]; ok {
		return sig
	}
	initVal := 0.0
	if ptr != nil {
		initVal = *ptr
	}
	sig := ui.NewSignal(initVal)
	a.rx.floatSigs[ptr] = sig
	return sig
}

func (a *App) boolSig(ptr *bool) *ui.Signal[bool] {
	a.ensureReactive()
	if sig, ok := a.rx.boolSigs[ptr]; ok {
		return sig
	}
	initVal := false
	if ptr != nil {
		initVal = *ptr
	}
	sig := ui.NewSignal(initVal)
	a.rx.boolSigs[ptr] = sig
	return sig
}

// syncBoundSignals 将 App 结构体上被业务逻辑修改的字段值同步到持久化输入信号中（仅在值变化时写入）。
func (a *App) syncBoundSignals() {
	a.ensureReactive()
	for ptr, sig := range a.rx.strSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	for ptr, sig := range a.rx.floatSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	for ptr, sig := range a.rx.boolSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	if a.rx.modeSig.Peek() != a.mode {
		a.rx.modeSig.Set(a.mode)
	}
	if a.rx.tabSig.Peek() != a.tab {
		a.rx.tabSig.Set(a.tab)
	}
	if a.rx.vibrancySig.Peek() != a.vibrancy {
		a.rx.vibrancySig.Set(a.vibrancy)
	}
	curLang := a.Language()
	if a.rx.lastThemeMode != a.cfg.Theme || a.rx.lastLang != curLang {
		a.rx.lastThemeMode = a.cfg.Theme
		a.rx.lastLang = curLang
		a.rx.themeRev.Set(a.rx.themeRev.Peek() + 1)
	}
}

func bumpSig(sig *ui.Signal[uint64]) {
	if sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

// markDirty 同步受控字段并通知标题栏、侧边栏、内容区与弹窗层刷新（不破坏已挂载的持久输入框焦点）。
func (a *App) markDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.headerRev)
	bumpSig(a.rx.sidebarRev)
	bumpSig(a.rx.contentRev)
	bumpSig(a.rx.searchRev)
	bumpSig(a.rx.modalRev)
}

// markContentDirty 仅刷新当前页结果列表/详情内容区（用于搜索输入时保持搜索框焦点稳定）。
func (a *App) markContentDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.contentRev)
}

// markSearchDirty 仅刷新页内检索结果列表/表格与分页区域，绝不重建当前搜索输入框，确保输入法与焦点不中断。
func (a *App) markSearchDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.searchRev)
}

// markModalDirty 仅刷新全局模态弹窗层。
func (a *App) markModalDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.modalRev)
}

// markGlobalSearchDirty 仅刷新顶栏全局搜索下拉面板，不重建顶栏输入框。
func (a *App) markGlobalSearchDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.globalSearchRev)
}

// markIconInspectDirty 仅刷新「图标」页面右侧检查器面板，避免重建左侧虚拟网格导致滚动与选中态中断。
func (a *App) markIconInspectDirty() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.iconInspectRev)
}

// markTickDirty 推进轻量定时刷新信号（加载页耗时、音乐播放进度条、导出进度与复制提示等），不扫描无关输入框信号表。
func (a *App) markTickDirty() {
	a.ensureReactive()
	bumpSig(a.rx.tickRev)
}

// SyncUI 强制全量同步全部状态信号（供测试或跨语言/主题全量重载使用）。
func (a *App) SyncUI() {
	a.ensureReactive()
	a.syncBoundSignals()
	bumpSig(a.rx.themeRev)
	bumpSig(a.rx.headerRev)
	bumpSig(a.rx.sidebarRev)
	bumpSig(a.rx.contentRev)
	bumpSig(a.rx.searchRev)
	bumpSig(a.rx.modalRev)
	bumpSig(a.rx.globalSearchRev)
	bumpSig(a.rx.iconInspectRev)
	bumpSig(a.rx.tickRev)
}

// postUIScoped 将后台 goroutine 的状态更新投递到 UI 主线程，仅调用指定的窄范围刷新回调（避免无条件全窗 5 信号重建）。
func (a *App) postUIScoped(fn func(), notify func()) {
	run := func() {
		if fn != nil {
			fn()
		}
		if notify != nil {
			notify()
		}
	}
	if a.win != nil {
		a.win.Update(run)
		return
	}
	if a.rx.uiDispatchHook != nil {
		a.rx.uiDispatchHook(run)
		return
	}
	run()
}

// postUI 将后台 goroutine 的状态更新安全投递到 UI 主线程，并在执行完毕后自动触发界面刷新。
func (a *App) postUI(fn func()) {
	run := func() {
		if fn != nil {
			fn()
		}
		a.markDirty()
	}
	if a.win != nil {
		a.win.Update(run)
		return
	}
	if a.rx.uiDispatchHook != nil {
		a.rx.uiDispatchHook(run)
		return
	}
	// 无窗口的同步测试场景直接执行，确保回调结果立即可见并触发响应式信号更新
	run()
}

// runOnUI 将必须运行在 MyGo 单线程 UI 上下文中的操作（如无头光栅化）同步投递到 UI 线程并等待完成。
func (a *App) runOnUI(ctx context.Context, fn func()) bool {
	if fn == nil {
		return true
	}
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	dispatch := a.rx.uiDispatchHook
	if a.win != nil {
		dispatch = a.win.Update
	}
	if dispatch == nil {
		fn()
		return true
	}
	done := make(chan struct{})
	dispatch(func() {
		defer close(done)
		if ctx != nil && ctx.Err() != nil {
			return
		}
		fn()
	})
	if ctx == nil {
		<-done
		return true
	}
	select {
	case <-done:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

// initScrolls 统一为所有滚动区域创建 MyGo 1.0 *ui.ScrollState。
func (a *App) initScrolls() {
	a.globalSearchScroll = ui.NewScrollState()
	a.detailScroll = ui.NewScrollState()
	a.itemOrderScroll = ui.NewScrollState()
	a.itemListScroll = ui.NewScrollState()
	a.questListScroll = ui.NewScrollState()
	a.questDetailScroll = ui.NewScrollState()
	a.leveListScroll = ui.NewScrollState()
	a.leveDetailScroll = ui.NewScrollState()
	a.achScroll = ui.NewScrollState()
	a.dutyListScroll = ui.NewScrollState()
	a.dutyDetailScroll = ui.NewScrollState()
	a.mountListScroll = ui.NewScrollState()
	a.mountDetailScroll = ui.NewScrollState()
	a.companionListScroll = ui.NewScrollState()
	a.companionDetailScroll = ui.NewScrollState()
	a.ttListScroll = ui.NewScrollState()
	a.ttDetailScroll = ui.NewScrollState()
	a.actionJobsScroll = ui.NewScrollState()
	a.actionGridScroll = ui.NewScrollState()
	a.actionDetailScroll = ui.NewScrollState()
	a.musicListScroll = ui.NewScrollState()
	a.musicDetailScroll = ui.NewScrollState()
	a.playlistListScroll = ui.NewScrollState()
	a.playlistTrackScroll = ui.NewScrollState()
	a.iconGroupScroll = ui.NewScrollState()
	a.iconGridScroll = ui.NewScrollState()
	a.iconInspectorScroll = ui.NewScrollState()
	a.recentListScroll = ui.NewScrollState()
	a.recentItemScroll = ui.NewScrollState()
	a.recentQuestScroll = ui.NewScrollState()
	a.recentLeveScroll = ui.NewScrollState()
	a.recentDutyScroll = ui.NewScrollState()
	a.recentMountScroll = ui.NewScrollState()
	a.recentCompanionScroll = ui.NewScrollState()
	a.recentTTScroll = ui.NewScrollState()
	a.recentActionScroll = ui.NewScrollState()
	a.recentMusicScroll = ui.NewScrollState()
	a.favItemScroll = ui.NewScrollState()
	a.favItemDetailScroll = ui.NewScrollState()
	a.favQuestScroll = ui.NewScrollState()
	a.favQuestDetailScroll = ui.NewScrollState()
	a.favLeveScroll = ui.NewScrollState()
	a.favLeveDetailScroll = ui.NewScrollState()
	a.favDutyScroll = ui.NewScrollState()
	a.favDutyDetailScroll = ui.NewScrollState()
	a.favMountScroll = ui.NewScrollState()
	a.favMountDetailScroll = ui.NewScrollState()
	a.favCompanionScroll = ui.NewScrollState()
	a.favCompanionDetailScroll = ui.NewScrollState()
	a.favTTScroll = ui.NewScrollState()
	a.favTTDetailScroll = ui.NewScrollState()
	a.favActionScroll = ui.NewScrollState()
	a.favActionDetailScroll = ui.NewScrollState()
	a.favAchScroll = ui.NewScrollState()
	a.favMusicScroll = ui.NewScrollState()
	a.favMusicDetailScroll = ui.NewScrollState()
	a.diffScroll = ui.NewScrollState()
	a.snapMgrScroll = ui.NewScrollState()
	a.textSearchScroll = ui.NewScrollState()
	a.changelogScroll = ui.NewScrollState()
	a.transGlossaryScroll = ui.NewScrollState()
	a.transResultScroll = ui.NewScrollState()
	a.transHistoryScroll = ui.NewScrollState()
	a.assistScroll = ui.NewScrollState()
	a.assistHistoryScroll = ui.NewScrollState()
}

// resetScroll 安全地将滚动容器复位至顶部。
func resetScroll(st *ui.ScrollState) {
	if st != nil {
		st.ScrollTo(0, 0)
	}
}

// kitDialogBase 在保留式 UI 中封装 ui.DialogBase：当用户按 Escape 或点击遮罩关闭时自动执行 onClose 并刷新界面。
func (a *App) kitDialogBase(onClose func(), fn func(backdrop, panel ui.Element)) {
	openSig := ui.NewSignal(true)
	ui.DialogBase(openSig, fn)
	ui.Watch(openSig.Get, func(open, prev bool) {
		if prev && !open {
			if onClose != nil {
				onClose()
			}
			a.markModalDirty()
		}
	})
}

// kitPopoverBase 在保留式 UI 中封装 ui.PopoverBase，自动双向同步 *bool 与关闭回调。
func (a *App) kitPopoverBase(anchor ui.Element, open *bool, place ui.Placement, onClose func(), fn func(panel ui.Element)) {
	openSig := a.boolSig(open)
	ui.PopoverBase(anchor, openSig, fn, place)
	ui.Watch(openSig.Get, func(cur, prev bool) {
		if prev && !cur {
			if open != nil {
				*open = false
			}
			if onClose != nil {
				onClose()
			}
		}
	})
}
