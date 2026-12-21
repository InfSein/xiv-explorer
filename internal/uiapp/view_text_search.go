package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var textSearchScopeModes = []gamedata.TextSearchScope{
	gamedata.TextScopeAll,
	gamedata.TextScopeCore,
	gamedata.TextScopeStory,
	gamedata.TextScopeUI,
	gamedata.TextScopeOther,
}

var textSearchPageSizeChoices = []int{30, 50, 100}

const (
	textColSourceW   float32 = 212
	textColActionsW  float32 = 52
	textColContentMn float32 = 220
	textColCompareMn float32 = 200
	textSnippetLimit int     = 260
	textTransSnipLim int     = 180
)

func (a *App) textSearchScopeLabels() []string {
	return []string{
		a.t("text_search.scope_all"),
		a.t("text_search.scope_core"),
		a.t("text_search.scope_story"),
		a.t("text_search.scope_ui"),
		a.t("text_search.scope_other"),
	}
}

func (a *App) cancelTextSearchTasks() {
	if a.textSearchIdxCancel != nil {
		a.textSearchIdxCancel()
		a.textSearchIdxCancel = nil
	}
	if a.textSearchRunCancel != nil {
		a.textSearchRunCancel()
		a.textSearchRunCancel = nil
	}
	a.textSearchIdxBusy = false
	a.textSearchBusy = false
	a.textSearchProgLatest.Store(nil)
	a.textSearchIdxSeq++
	a.textSearchRunSeq++
}

func (a *App) effectiveTextSearchLang() string {
	if a.service == nil {
		return "chs"
	}
	return a.service.DefaultTextSearchLang()
}

// isTextIndexPending 返回全量文本检索索引是否仍在后台静默加载或尚未完成构建。
func (a *App) isTextIndexPending() bool {
	if a.textSearchIdxBusy {
		return true
	}
	if a.service == nil || a.textSearchIdxErr != "" {
		return false
	}
	if len(a.service.CoreTextSearchLangs()) == 0 {
		return false
	}
	return !a.service.HasAllCoreTextSearchIndices()
}

func (a *App) currentTextSearchProgress() gamedata.TextIndexProgress {
	if p := a.textSearchProgLatest.Load(); p != nil {
		return *p
	}
	return a.textSearchIdxProg
}

// syncTextSearchOnLangChange 在启动进入主界面或切换应用语言并激活新 Service 时：
// 优先复用已构建的全部语言全文索引；若尚未构建完成且处于带窗口的真实客户端环境，则与图标索引一致立即在后台静默预构建。
func (a *App) syncTextSearchOnLangChange() {
	if a.service == nil {
		return
	}
	for code, idx := range a.textIndexCache {
		if idx != nil {
			a.service.SetTextSearchIndex(code, idx)
		}
	}
	a.textSearchSheet = ""
	a.textSearchPage = 1
	a.textSearchPageStr = "1"
	clear(a.textSearchExpanded)

	if a.service.HasAllCoreTextSearchIndices() {
		a.textSearchIdxBusy = false
		a.textSearchIdxErr = ""
		a.textSearchProgLatest.Store(nil)
		if a.tab == tabTextSearch {
			a.ensureTextSearchReady()
		} else {
			a.textSearchRes = gamedata.TextSearchResponse{
				LangCode:   a.effectiveTextSearchLang(),
				Page:       1,
				PageSize:   max(1, a.textSearchPageSize),
				TotalPages: 1,
				IndexStats: a.service.CombinedTextIndexStats(),
			}
		}
		return
	}

	if a.tab == tabTextSearch {
		a.ensureTextSearchReady()
		return
	}
	// 与全量图标索引一致：启动进入主界面后立即在后台静默预构建全文索引，不阻塞首屏，且仅在有图形窗口及可用客户端时自动触发。
	if a.win != nil && len(a.service.CoreTextSearchLangs()) > 0 {
		a.startBackgroundTextIndexLoad()
	}
}

// startBackgroundTextIndexLoad 在后台静默扫描并构建当前客户端全部核心语言（中/日/英）的全文检索索引。
// 进度通过原子指针更新，不打扰其他页面的渲染；仅在构建完成时同步 UI 状态。
func (a *App) startBackgroundTextIndexLoad() {
	svc := a.service
	if svc == nil || svc.HasAllCoreTextSearchIndices() || a.textSearchIdxBusy {
		return
	}

	if a.textSearchIdxCancel != nil {
		a.textSearchIdxCancel()
		a.textSearchIdxCancel = nil
	}
	a.textSearchIdxSeq++
	seq := a.textSearchIdxSeq
	primaryLang := a.effectiveTextSearchLang()
	initProg := gamedata.TextIndexProgress{
		LangCode:  primaryLang,
		LangIndex: 1,
		LangTotal: max(1, len(svc.CoreTextSearchLangs())),
		Phase:     "scanning",
	}
	a.textSearchIdxBusy = true
	a.textSearchIdxErr = ""
	a.textSearchIdxProg = initProg
	a.textSearchProgLatest.Store(&initProg)

	ctx, cancel := context.WithCancel(context.Background())
	a.textSearchIdxCancel = cancel

	applyDone := func(builtMap map[string]*gamedata.TextSearchIndex, err error) {
		cancel()
		if a.textSearchIdxSeq != seq {
			return
		}
		a.textSearchIdxCancel = nil
		a.textSearchIdxBusy = false
		a.textSearchProgLatest.Store(nil)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			a.textSearchIdxErr = a.tf("text_search.indexing_failed", "err", err.Error())
			return
		}
		for code, built := range builtMap {
			if built != nil {
				a.textIndexCache[code] = built
				if a.service != nil {
					a.service.SetTextSearchIndex(code, built)
				}
			}
		}
		a.textSearchIdxErr = ""
		a.runTextSearch(false)
	}

	if a.win == nil {
		builtMap, err := svc.BuildAllTextSearchIndices(ctx, func(p gamedata.TextIndexProgress) {
			if a.textSearchIdxSeq == seq {
				cp := p
				a.textSearchIdxProg = cp
				a.textSearchProgLatest.Store(&cp)
			}
		})
		applyDone(builtMap, err)
		return
	}

	go func() {
		builtMap, err := svc.BuildAllTextSearchIndices(ctx, func(p gamedata.TextIndexProgress) {
			cp := p
			a.textSearchProgLatest.Store(&cp)
		})
		a.dispatchUI(func() {
			applyDone(builtMap, err)
		})
	}()
}

// ensureTextSearchReady 确保当前客户端可用的全部核心语言（中/日/英）全文索引均已就绪；
// 若后台静默加载尚未完成则继续等待并展示进度提示，若尚未启动则立即触发构建。
func (a *App) ensureTextSearchReady() {
	if a.service == nil {
		return
	}
	for code, idx := range a.textIndexCache {
		if idx != nil {
			a.service.SetTextSearchIndex(code, idx)
		}
	}
	primaryLang := a.effectiveTextSearchLang()

	if a.service.HasAllCoreTextSearchIndices() {
		a.textSearchIdxBusy = false
		a.textSearchIdxErr = ""
		a.textSearchProgLatest.Store(nil)
		if strings.TrimSpace(a.textSearchQ) != "" {
			a.runTextSearch(false)
		} else {
			a.textSearchRes = gamedata.TextSearchResponse{
				LangCode:   primaryLang,
				Page:       1,
				PageSize:   max(1, a.textSearchPageSize),
				TotalPages: 1,
				IndexStats: a.service.CombinedTextIndexStats(),
			}
			a.markContentDirty()
		}
		return
	}

	// 若后台静默构建已在运行，直接继续复用其进度
	if a.textSearchIdxBusy {
		return
	}
	a.startBackgroundTextIndexLoad()
}

// runTextSearch 触发跨语言全量文本检索。pagingOnly=true 时命中内部翻页缓存可同帧瞬时返回，
// 新关键词检索在有窗口时后台执行并自动取消陈旧查询，保障连续打字零掉帧。
func (a *App) runTextSearch(pagingOnly bool) {
	if a.service == nil || a.textSearchIdxBusy {
		if a.textSearchIdxBusy {
			a.markTickDirty()
		}
		return
	}
	stats := a.service.CombinedTextIndexStats()
	if stats.TotalTexts == 0 {
		return
	}
	lang := a.effectiveTextSearchLang()

	pageSize := a.textSearchPageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	qStr := a.textSearchQ
	parsed := gamedata.ParseTextSearchQuery(qStr)
	if parsed.Empty {
		if a.textSearchRunCancel != nil {
			a.textSearchRunCancel()
			a.textSearchRunCancel = nil
		}
		a.textSearchRunSeq++
		a.textSearchBusy = false
		a.textSearchPage = 1
		a.textSearchPageStr = "1"
		resetScroll(a.textSearchScroll)
		clear(a.textSearchExpanded)
		a.textSearchRes = gamedata.TextSearchResponse{
			LangCode:   lang,
			Query:      qStr,
			Mode:       parsed.Mode,
			Page:       1,
			PageSize:   pageSize,
			TotalPages: 1,
			IndexStats: stats,
		}
		a.markContentDirty()
		return
	}

	query := gamedata.TextSearchQuery{
		LangCode:    lang,
		Q:           qStr,
		Scope:       a.textSearchScope,
		SheetFilter: a.textSearchSheet,
		Page:        a.textSearchPage,
		PageSize:    pageSize,
	}

	if a.textSearchRunCancel != nil {
		a.textSearchRunCancel()
		a.textSearchRunCancel = nil
	}
	a.textSearchRunSeq++
	seq := a.textSearchRunSeq
	svc := a.service

	// 翻页或无头单元测试模式直接同步执行（翻页命中内存缓存耗时 < 0.1ms，无闪烁）
	if a.win == nil || pagingOnly {
		res, err := svc.SearchTexts(context.Background(), query)
		if err == nil {
			a.textSearchBusy = false
			a.textSearchRes = res
			a.textSearchPage = res.Page
			a.textSearchPageStr = strconv.Itoa(res.Page)
			resetScroll(a.textSearchScroll)
		}
		a.markSearchDirty()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.textSearchRunCancel = cancel
	a.textSearchBusy = true

	go func() {
		res, err := svc.SearchTexts(ctx, query)
		a.postUIScoped(func() {
			cancel()
			if a.textSearchRunSeq != seq {
				return
			}
			a.textSearchRunCancel = nil
			a.textSearchBusy = false
			if err != nil {
				return
			}
			a.textSearchRes = res
			a.textSearchPage = res.Page
			a.textSearchPageStr = strconv.Itoa(res.Page)
			resetScroll(a.textSearchScroll)
		}, a.markSearchDirty)
	}()
}

func (a *App) hasTextSearchFilter() bool {
	return strings.TrimSpace(a.textSearchQ) != "" ||
		a.textSearchScope != gamedata.TextScopeAll ||
		strings.TrimSpace(a.textSearchSheet) != ""
}

func (a *App) resetTextSearchFilters() {
	a.textSearchQ = ""
	a.textSearchScope = gamedata.TextScopeAll
	a.textSearchSheet = ""
	a.textSearchPage = 1
	a.textSearchPageStr = "1"
	clear(a.textSearchExpanded)
	a.runTextSearch(false)
}

func (a *App) inspectTextSearchHit(hit gamedata.TextSearchHit) {
	if hit.JumpID <= 0 {
		return
	}
	switch hit.JumpKind {
	case "item":
		a.inspectItemFromOtherTab(hit.JumpID)
	case "quest":
		a.inspectQuestFromOtherTab(hit.JumpID)
	case "leve":
		a.inspectLeveFromOtherTab(hit.JumpID)
	case "achievement":
		a.inspectAchievementFromOtherTab(hit.JumpID, 0)
	case "duty":
		a.inspectDutyFromOtherTab(hit.JumpID)
	case "mount":
		a.inspectMountFromOtherTab(hit.JumpID)
	case "companion":
		a.inspectCompanionFromOtherTab(hit.JumpID)
	case "tripletriad":
		a.inspectTripleTriadFromOtherTab(hit.JumpID)
	case "action":
		a.inspectActionFromOtherTab(hit.JumpID)
	case "bgm":
		a.inspectBGMFromOtherTab(hit.JumpID)
	case "orchestrion":
		a.inspectMusicFromOtherTab("orchestrion", hit.JumpID)
	}
}

func (a *App) textSearchJumpTooltip(kind string) string {
	switch kind {
	case "item":
		return a.t("text_search.jump_item")
	case "quest":
		return a.t("text_search.jump_quest")
	case "leve":
		return a.t("text_search.jump_leve")
	case "achievement":
		return a.t("text_search.jump_achievement")
	case "duty":
		return a.t("text_search.jump_duty")
	case "mount":
		return a.t("text_search.jump_mount")
	case "companion":
		return a.t("text_search.jump_companion")
	case "tripletriad":
		return a.t("text_search.jump_tripletriad")
	case "action":
		return a.t("text_search.jump_action")
	case "bgm", "orchestrion":
		return a.t("text_search.jump_music")
	default:
		return ""
	}
}

func (a *App) renderTextSearchView() {
	t := themeOf()
	pending := a.isTextIndexPending()
	var idxStats gamedata.TextIndexStats
	if a.service != nil && !pending {
		idxStats = a.service.CombinedTextIndexStats()
	}

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 页头、主搜索框、匹配模式指示与范围/表筛选控制区
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			// 第一行：标题 + 索引概览 + 右侧重置/每页条数
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Baseline)).Children(func() {
					ui.Text(a.t("text_search.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					if pending {
						ui.Text(a.t("text_search.loading_badge")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
					} else if idxStats.TotalTexts > 0 {
						numText(a.tf("text_search.summary_ready",
							"texts", formatInt(idxStats.TotalTexts),
							"sheets", formatInt(idxStats.TotalSheets),
						)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
					}
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					if a.hasTextSearchFilter() {
						kitButton("ts-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.resetTextSearchFilters()
							a.markDirty()
						})
					}

					psOpts := make([]selectOption[int], 0, len(textSearchPageSizeChoices))
					for _, sz := range textSearchPageSizeChoices {
						psOpts = append(psOpts, selectOption[int]{
							value: sz,
							label: a.tf("text_search.page_size_opt", "size", strconv.Itoa(sz)),
						})
					}
					kitSelect("ts-pagesize-select", &a.textSearchPageSize, psOpts, 102, 118, true, func() {
						a.textSearchPage = 1
						a.textSearchPageStr = "1"
						a.runTextSearch(true)
						a.markDirty()
					})
				})
			})

			// 第二行：宽敞检索输入框 + 实时匹配模式胶囊（模糊 / 精确）+ 耗时与命中数
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(260)).Children(func() {
					ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(220), s.MaxWidth(560)).Children(func() {
						inp := kitInput("ts-page-search", &a.textSearchQ, kitInputOpts{
							placeholder: a.t("text_search.placeholder"),
							label:       a.t("text_search.label"),
							size:        btnSizeSm,
							tintBg:      true,
							leading:     icoSearch,
							shortcut:    shortcutLabel("F"),
							clearable:   true,
							sig:         a.strSig(&a.textSearchQ),
						})
						a.rx.pageSearchInputEl = inp
						if a.focusPageSearch {
							inp.AutoFocus()
							a.focusPageSearch = false
						}
						triggerSearch := func() {
							a.textSearchPage = 1
							a.textSearchPageStr = "1"
							clear(a.textSearchExpanded)
							a.runTextSearch(false)
							a.markSearchDirty()
						}
						inp.OnChange(triggerSearch).OnSubmit(triggerSearch)
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					curParsed := gamedata.ParseTextSearchQuery(a.textSearchQ)
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						if a.textSearchBusy {
							ui.Spinner().Style(s.FontSize(iconSm), s.TextColor(t.primary))
						}
						if !curParsed.Empty && idxStats.TotalTexts > 0 && !pending {
							msStr := formatElapsedMs(a.textSearchRes.ElapsedMs)
							numText(a.tf("text_search.result_stats",
								"count", formatInt(a.textSearchRes.Total),
								"ms", msStr,
							)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
						}
					})
				})
			})

			// 第三行：数据范围分段切换 + 动态数据表下钻筛选
			ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					curScopeIdx := 0
					for i, sc := range textSearchScopeModes {
						if sc == a.textSearchScope {
							curScopeIdx = i
							break
						}
					}
					kitSegmentedTabs("ts-scope", curScopeIdx, a.textSearchScopeLabels(), func(nextIdx int) {
						a.textSearchScope = textSearchScopeModes[nextIdx]
						a.textSearchSheet = ""
						a.textSearchPage = 1
						a.textSearchPageStr = "1"
						clear(a.textSearchExpanded)
						a.runTextSearch(false)
						a.markSearchDirty()
					})

					// 若有结果表分布或已锁定某张表，提供快捷下拉按表过滤
					if len(a.textSearchRes.TopSheets) > 0 || a.textSearchSheet != "" {
						sheetOpts := a.buildTextSearchSheetOptions()
						kitSelect("ts-sheet-select", &a.textSearchSheet, sheetOpts, 200, 280, true, func() {
							a.textSearchPage = 1
							a.textSearchPageStr = "1"
							clear(a.textSearchExpanded)
							a.runTextSearch(false)
							a.markSearchDirty()
						})
					}
				})
			})
		})

		// 2. 主内容区：索引构建态 / 失败态 / 引导态 / 空结果 / 匹配列表（绑定 searchRev，打字不重建上方输入框）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			curParsed := gamedata.ParseTextSearchQuery(a.textSearchQ)
			switch {
			case pending:
				ui.DynamicOn(a.rx.tickRev.Get, func(uint64) {
					a.renderTextSearchIndexingState()
				})
			case a.textSearchIdxErr != "":
				kitEmpty(icoAlertCircle, a.t("text_search.title"), a.textSearchIdxErr, func() {
					kitButton("ts-idx-retry", a.t("text_search.retry"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoRefresh}).OnClick(func() {
						a.textSearchIdxErr = ""
						a.ensureTextSearchReady()
						a.markDirty()
					})
				})
			case curParsed.Empty:
				kitEmpty(icoTextSearch, a.t("text_search.empty_prompt_title"), a.t("text_search.empty_prompt_desc"), nil)
			case len(a.textSearchRes.Items) == 0 && !a.textSearchBusy:
				kitEmpty(icoSearch, a.t("text_search.empty_no_result_title"), a.t("text_search.empty_no_result_desc"), func() {
					kitButton("ts-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
						a.resetTextSearchFilters()
						a.markDirty()
					})
				})
			default:
				showCompare := hasAnyHitTranslation(a.textSearchRes.Items)
				showActions := hasAnyHitJump(a.textSearchRes.Items)
				a.renderTextSearchTableHeader(showCompare, showActions)
				a.renderTextSearchRows(showCompare, showActions)
				a.renderWidePaginationBar(
					"ts-pg",
					a.textSearchRes.Page,
					a.textSearchRes.TotalPages,
					&a.textSearchPageStr,
					func(next int) {
						a.textSearchPage = next
						a.runTextSearch(true)
					},
				)
			}
		})
	})
}

func (a *App) buildTextSearchSheetOptions() []selectOption[string] {
	opts := []selectOption[string]{{value: "", label: a.t("text_search.all_sheets")}}
	if len(a.textSearchRes.TopSheets) > 0 {
		opts[0].label = a.tf("text_search.all_sheets_count", "count", strconv.Itoa(len(a.textSearchRes.TopSheets)))
	}
	hasSelected := a.textSearchSheet == ""
	for _, f := range a.textSearchRes.TopSheets {
		if strings.EqualFold(f.SheetName, a.textSearchSheet) {
			hasSelected = true
		}
		opts = append(opts, selectOption[string]{
			value: f.SheetName,
			label: fmt.Sprintf("%s (%s)", f.SheetName, formatInt(f.Count)),
		})
	}
	if !hasSelected && a.textSearchSheet != "" {
		opts = append(opts, selectOption[string]{
			value: a.textSearchSheet,
			label: a.textSearchSheet,
		})
	}
	return opts
}

func (a *App) renderTextSearchIndexingState() {
	t := themeOf()
	prog := a.currentTextSearchProgress()
	langFrac := 0.0
	msg := ""
	switch {
	case prog.Phase == "indexing":
		langFrac = 0.88
		msg = a.tf("text_search.indexing_build", "texts", formatInt(prog.IndexedTexts))
	case prog.TotalSheets > 0:
		langFrac = float64(prog.DoneSheets) / float64(prog.TotalSheets) * 0.85
		msg = a.tf("text_search.indexing_scan",
			"done", formatInt(prog.DoneSheets),
			"total", formatInt(prog.TotalSheets),
			"texts", formatInt(prog.IndexedTexts),
		)
	default:
		msg = a.t("text_search.indexing_preparing")
	}
	pct := langFrac
	if prog.LangTotal > 1 {
		idx := max(1, min(prog.LangIndex, prog.LangTotal))
		pct = (float64(idx-1) + langFrac) / float64(prog.LangTotal)
		if prog.LangCode != "" {
			msg = fmt.Sprintf("[%d/%d %s] %s", idx, prog.LangTotal, gamedata.TextLangBadge(prog.LangCode), msg)
		}
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32, 24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Style(s.FontSize(iconMd), s.TextColor(t.primary))
			ui.Text(a.t("text_search.indexing_title")).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
		})
		ui.Box().Style(s.Width(360)).Children(func() {
			kitProgressBar(float32(pct * 100))
		})
		numText(msg).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.TextAlign(s.Center))
		ui.Text(a.t("text_search.indexing_hint")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.TextAlign(s.Center), s.MaxWidth(440))
	})
}

func hasAnyHitTranslation(items []gamedata.TextSearchHit) bool {
	for i := range items {
		if len(items[i].Translations) > 0 {
			return true
		}
	}
	return false
}

func hasAnyHitJump(items []gamedata.TextSearchHit) bool {
	for i := range items {
		if items[i].JumpKind != "" && items[i].JumpID > 0 {
			return true
		}
	}
	return false
}

func (a *App) renderTextSearchTableHeader(showCompare, showActions bool) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(t.card), s.BorderColor(t.border), s.Gap(12), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Text(a.t("text_search.col_source")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(textColSourceW), s.NoShrink(true))
		ui.Text(a.t("text_search.col_content")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1.15), s.Shrink(1), s.MinWidth(textColContentMn))
		if showCompare {
			ui.Text(a.t("text_search.col_compare")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(textColCompareMn))
		}
		if showActions {
			ui.Text(a.t("text_search.col_actions")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(textColActionsW), s.NoShrink(true), s.TextAlign(s.End))
		}
	})
}

func (a *App) renderTextSearchRows(showCompare, showActions bool) {
	t := themeOf()
	primaryLang := a.textSearchRes.LangCode
	ui.ScrollView().Key("ts-table-scroll").TrackScroll(a.textSearchScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Selectable().Children(func() {
			for i, hit := range a.textSearchRes.Items {
				if i > 0 {
					kitSeparator(false).Style(s.Margin(0, 16))
				}
				row := ui.Row().Key(fmt.Sprintf("ts-row-%d", hit.DocID)).Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(12), s.Align(s.Start), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast))
				row.Children(func() {
					// 1. 来源表 / 行号 / 列名（点击表名可快速按该表过滤）
					ui.Column().Style(s.Width(textColSourceW), s.NoShrink(true), s.Gap(3)).Children(func() {
						shBtn := ui.ButtonBase().Key(fmt.Sprintf("ts-sh-%d", hit.DocID)).
							Label(a.tf("text_search.filter_by_sheet_tip", "sheet", hit.SheetName)).Group().
							Style(s.Width(s.Fill), s.Padding(0), s.Justify(s.Start), s.Align(s.Center), s.Cursor(s.CursorPointer))
						kitTooltip(shBtn, a.tf("text_search.filter_by_sheet_tip", "sheet", hit.SheetName))
						shBtn.Children(func() {
							ui.Text(hit.SheetName).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.GroupHover(s.TextColor(t.primary)), s.SingleLine(true), s.Grow(1), s.Shrink(1))
						})
						shBtn.OnClick(func() {
							a.textSearchSheet = hit.SheetName
							a.textSearchPage = 1
							a.textSearchPageStr = "1"
							a.runTextSearch(false)
							a.markDirty()
						})

						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							numText(gamedata.FormatTextRowKey(hit.RowID, hit.SubRowID)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
							if hit.ColName != "" {
								drawPill(hit.ColName, pillOutline)
							}
						})
					})

					// 2. 命中文本内容（高亮匹配字符，超长文本默认围绕首命中截取并提供展开/收起）
					expanded := a.textSearchExpanded[hit.DocID]
					anyTransTrunc := false
					if showCompare && !expanded {
						for _, tr := range hit.Translations {
							if utf8.RuneCountInString(tr.Text) > textTransSnipLim {
								anyTransTrunc = true
								break
							}
						}
					}
					ui.Column().Style(s.Grow(1.15), s.Shrink(1), s.MinWidth(textColContentMn), s.Gap(4)).Children(func() {
						dispText, dispSpans, truncated := sliceTextSnippet(hit.Text, hit.MatchSpans, textSnippetLimit, expanded)
						if hit.LangCode != "" && primaryLang != "" && hit.LangCode != primaryLang {
							// 主语言无该条目时，标注当前展示的回退语言徽章
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Start)).Children(func() {
								ui.Box().Style(s.Padding(2, 0, 0, 0), s.NoShrink(true)).Children(func() {
									drawPill(gamedata.TextLangBadge(hit.LangCode), pillNeutral)
								})
								ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
									renderHighlightedSearchText(dispText, dispSpans, t)
								})
							})
						} else {
							renderHighlightedSearchText(dispText, dispSpans, t)
						}
						if truncated || anyTransTrunc || expanded {
							lbl := a.t("text_search.expand_text")
							if expanded {
								lbl = a.t("text_search.collapse_text")
							}
							ui.Row().Style(s.Justify(s.Start)).Children(func() {
								kitButton(fmt.Sprintf("ts-exp-%d", hit.DocID), lbl, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
									a.textSearchExpanded[hit.DocID] = !expanded
									a.markDirty()
								})
							})
						}
					})

					// 3. 多语言对照列（仅在当前页存在对照数据时展示，清晰并排呈现 JA / EN / ZH 译文并高亮命中词）
					if showCompare {
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(textColCompareMn), s.Gap(5)).Children(func() {
							if len(hit.Translations) == 0 {
								ui.Text(emptyPlaceholder).Style(s.FontSize(t.text.xs), s.TextColor(t.idle))
								return
							}
							for _, tr := range hit.Translations {
								dispTr, dispTrSpans, _ := sliceTextSnippet(tr.Text, tr.MatchSpans, textTransSnipLim, expanded)
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Start)).Children(func() {
									ui.Box().Style(s.Padding(1, 0, 0, 0), s.NoShrink(true)).Children(func() {
										drawPill(tr.Badge, pillNeutral)
									})
									ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
										renderHighlightedTranslationText(dispTr, dispTrSpans, t)
									})
								})
							}
						})
					}

					// 4. 操作列：若关联内置实体则显示直跳详情按钮
					if showActions {
						ui.Row().Style(s.Width(textColActionsW), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).Children(func() {
							if hit.JumpKind != "" && hit.JumpID > 0 {
								jumpTip := a.textSearchJumpTooltip(hit.JumpKind)
								kitIconButton(fmt.Sprintf("ts-jump-%d", hit.DocID), icoExternalLink, jumpTip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.inspectTextSearchHit(hit)
									a.markDirty()
								})
							}
						})
					}
				})
			}
		})
	})
}

// sliceTextSnippet 为超长剧情或说明文本生成围绕首命中位置的紧凑上下文摘录，并同步重映射高亮字节区间。
func sliceTextSnippet(text string, spans []gamedata.TextMatchSpan, maxRunes int, expanded bool) (string, []gamedata.TextMatchSpan, bool) {
	if expanded || maxRunes <= 0 {
		return text, spans, false
	}
	runeCount := utf8.RuneCountInString(text)
	if runeCount <= maxRunes {
		return text, spans, false
	}

	// 定位所有 rune 的字节起点，以首个命中区间为中心构造截取窗口
	starts := make([]int, 0, runeCount+1)
	for i := range text {
		starts = append(starts, i)
	}
	starts = append(starts, len(text))

	anchorRune := 0
	if len(spans) > 0 {
		for rIdx, bOff := range starts {
			if bOff >= spans[0].Start {
				anchorRune = rIdx
				break
			}
		}
	}

	winStart := max(0, anchorRune-maxRunes/4)
	winEnd := winStart + maxRunes
	if winEnd > runeCount {
		winEnd = runeCount
		winStart = max(0, winEnd-maxRunes)
	}

	byteStart := starts[winStart]
	byteEnd := starts[winEnd]

	prefix := ""
	if winStart > 0 {
		prefix = "…"
	}
	suffix := ""
	if winEnd < runeCount {
		suffix = "…"
	}
	outText := prefix + text[byteStart:byteEnd] + suffix
	shift := len(prefix) - byteStart

	var outSpans []gamedata.TextMatchSpan
	for _, sp := range spans {
		if sp.End <= byteStart || sp.Start >= byteEnd {
			continue
		}
		ns := max(sp.Start, byteStart) + shift
		ne := min(sp.End, byteEnd) + shift
		if ne > ns {
			outSpans = append(outSpans, gamedata.TextMatchSpan{Start: ns, End: ne})
		}
	}
	return outText, outSpans, true
}

// renderHighlightedSearchText 将命中的字符区间以语义高亮样式渲染为可框选富文本。
func renderHighlightedSearchText(text string, spans []gamedata.TextMatchSpan, t uiTokens) {
	renderHighlightedTextStyled(text, spans, t.text.sm, t.foreground, t)
}

// renderHighlightedTranslationText 渲染多语言对照列译文，若该语言译文直接命中搜索词则同步高亮。
func renderHighlightedTranslationText(text string, spans []gamedata.TextMatchSpan, t uiTokens) {
	renderHighlightedTextStyled(text, spans, t.text.xs, t.subdued, t)
}

func renderHighlightedTextStyled(text string, spans []gamedata.TextMatchSpan, fontSize float32, baseColor s.Color, t uiTokens) {
	if len(spans) == 0 {
		ui.Text(text).Style(s.FontSize(fontSize), s.LineHeight(lineProse), s.TextColor(baseColor), s.Width(s.Fill)).Selectable()
		return
	}

	uiSpans := make([]ui.Span, 0, len(spans)*2+1)
	cursor := 0
	for _, sp := range spans {
		if sp.Start < cursor || sp.End <= sp.Start || sp.End > len(text) {
			continue
		}
		if sp.Start > cursor {
			uiSpans = append(uiSpans, ui.Span{Text: text[cursor:sp.Start]})
		}
		uiSpans = append(uiSpans, ui.Span{
			Text: text[sp.Start:sp.End],
			Style: s.Of(s.FontWeight(600),
				s.TextColor(t.infoText),
				s.Background(t.accentSoft),
				s.Radius(t.radius.xs)),
		})
		cursor = sp.End
	}
	if cursor < len(text) {
		uiSpans = append(uiSpans, ui.Span{Text: text[cursor:]})
	}
	if len(uiSpans) == 0 {
		ui.Text(text).Style(s.FontSize(fontSize), s.LineHeight(lineProse), s.TextColor(baseColor), s.Width(s.Fill)).Selectable()
		return
	}
	ui.Spans(uiSpans).Style(s.FontSize(fontSize), s.FontWeight(400), s.TextColor(baseColor), s.LineHeight(lineProse), s.Width(s.Fill)).Selectable()
}

func formatElapsedMs(ms float64) string {
	if ms < 0.05 {
		return "<0.1"
	}
	if ms < 10 {
		return fmt.Sprintf("%.1f", ms)
	}
	return fmt.Sprintf("%.0f", ms)
}
