package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/InfSein/xiv-explorer/internal/ai"
	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/ui"
)

type translatorTermItem struct {
	Term     gamedata.GlossaryTerm
	Selected bool
}

func (a *App) translatorLangOptions() []selectOption[string] {
	return []selectOption[string]{
		{value: "ja", label: a.t("translator.lang_ja")},
		{value: "zh", label: a.t("translator.lang_zh")},
		{value: "en", label: a.t("translator.lang_en")},
	}
}

func (a *App) translatorLangLabel(code string) string {
	switch code {
	case "ja":
		return a.t("translator.lang_ja")
	case "en":
		return a.t("translator.lang_en")
	default:
		return a.t("translator.lang_zh")
	}
}

func (a *App) translatorCategoryLabel(cat string) string {
	key := "translator.cat_" + cat
	lbl := a.t(key)
	if lbl == key {
		return a.t("translator.cat_core")
	}
	return lbl
}

func (a *App) selectedGlossaryTerms() []gamedata.GlossaryTerm {
	var out []gamedata.GlossaryTerm
	for _, it := range a.transTerms {
		if it.Selected {
			out = append(out, it.Term)
		}
	}
	return out
}

func (a *App) countSelectedGlossaryTerms() int {
	n := 0
	for _, it := range a.transTerms {
		if it.Selected {
			n++
		}
	}
	return n
}

func (a *App) countUniqueGlossarySources() int {
	if len(a.transTerms) == 0 {
		return 0
	}
	seen := make(map[string]bool, len(a.transTerms))
	for _, it := range a.transTerms {
		seen[it.Term.Source] = true
	}
	return len(seen)
}

// applyTranslatorGlossarySelection 按同名原文最多保留 0~1 个选中的互斥规则应用上次记忆并生成勾选状态。
func (a *App) applyTranslatorGlossarySelection(terms []gamedata.GlossaryTerm, srcLang, dstLang string) []translatorTermItem {
	items := make([]translatorTermItem, len(terms))
	grouped := make(map[string][]int)
	var order []string
	for i, term := range terms {
		items[i] = translatorTermItem{Term: term}
		if _, exists := grouped[term.Source]; !exists {
			order = append(order, term.Source)
		}
		grouped[term.Source] = append(grouped[term.Source], i)
	}
	for _, src := range order {
		idxs := grouped[src]
		prefTarget, hasPref := a.aiHistory.GetTermPref(srcLang, dstLang, src)
		if hasPref && prefTarget == "" {
			continue
		}
		chosen := idxs[0]
		if hasPref {
			for _, idx := range idxs {
				if terms[idx].Target == prefTarget {
					chosen = idx
					break
				}
			}
		}
		items[chosen].Selected = true
	}
	return items
}

// setGlossaryTermSelected 更新指定术语勾选状态；勾选同原文项时自动取消其余候选项（保持 0~1 互斥）。
func (a *App) setGlossaryTermSelected(idx int, selected bool) {
	if idx < 0 || idx >= len(a.transTerms) {
		return
	}
	a.transTerms[idx].Selected = selected
	if !selected {
		return
	}
	src := a.transTerms[idx].Term.Source
	for i := range a.transTerms {
		if i != idx && a.transTerms[i].Term.Source == src {
			a.transTerms[i].Selected = false
		}
	}
}

// selectAllGlossaryTerms 为当前尚未选中任何译名的原文分组自动勾选一个候选（优先采用上次记忆，否则取首项）。
func (a *App) selectAllGlossaryTerms() {
	hasSelected := make(map[string]bool, len(a.transTerms))
	for _, it := range a.transTerms {
		if it.Selected {
			hasSelected[it.Term.Source] = true
		}
	}
	firstBySrc := make(map[string]int, len(a.transTerms))
	prefBySrc := make(map[string]int, len(a.transTerms))
	for i, it := range a.transTerms {
		src := it.Term.Source
		if _, ok := firstBySrc[src]; !ok {
			firstBySrc[src] = i
		}
		if _, ok := prefBySrc[src]; !ok {
			if prefTarget, hasPref := a.aiHistory.GetTermPref(a.transSrcLang, a.transDstLang, src); hasPref && prefTarget != "" && it.Term.Target == prefTarget {
				prefBySrc[src] = i
			}
		}
	}
	for src, firstIdx := range firstBySrc {
		if hasSelected[src] {
			continue
		}
		pick := firstIdx
		if prefIdx, ok := prefBySrc[src]; ok {
			pick = prefIdx
		}
		a.setGlossaryTermSelected(pick, true)
	}
}

func (a *App) persistTranslatorTermPreferences() {
	if len(a.transTerms) == 0 {
		return
	}
	chosen := make(map[string]string, len(a.transTerms))
	for _, it := range a.transTerms {
		if _, exists := chosen[it.Term.Source]; !exists {
			chosen[it.Term.Source] = ""
		}
		if it.Selected {
			chosen[it.Term.Source] = it.Term.Target
		}
	}
	for src, dst := range chosen {
		a.aiHistory.SetTermPref(a.transSrcLang, a.transDstLang, src, dst)
	}
}

func (a *App) saveTranslationHistoryRecord(srcLang, dstLang, sourceText string, terms []gamedata.GlossaryTerm, resultText string) {
	if strings.TrimSpace(sourceText) == "" || strings.TrimSpace(resultText) == "" {
		return
	}
	savedTerms := make([]config.SavedGlossaryTerm, len(terms))
	for i, term := range terms {
		savedTerms[i] = config.SavedGlossaryTerm{
			Source:    term.Source,
			Target:    term.Target,
			Category:  term.Category,
			SheetName: term.SheetName,
		}
	}
	now := time.Now().UnixMilli()
	rec := config.TranslationRecord{
		ID:         config.NewAIHistoryID("tr"),
		CreatedAt:  now,
		SourceLang: srcLang,
		TargetLang: dstLang,
		Model:      a.cfg.AI.Model,
		SourceText: sourceText,
		Terms:      savedTerms,
		ResultText: resultText,
	}
	a.aiHistory.AddTranslation(rec)
	a.transActiveHistoryID = rec.ID
	a.saveAIHistoryAsync()
}

func (a *App) loadTranslationRecord(id string) {
	if a.transBusy {
		return
	}
	for _, rec := range a.aiHistory.Translations {
		if rec.ID != id {
			continue
		}
		a.transSrcLang = rec.SourceLang
		a.transDstLang = rec.TargetLang
		a.transSourceText = rec.SourceText
		a.transResultText = rec.ResultText
		a.transError = ""
		a.transActiveHistoryID = rec.ID
		a.transMatchedOnce = true
		a.transTermFilter = ""
		terms := make([]translatorTermItem, len(rec.Terms))
		for i, st := range rec.Terms {
			terms[i] = translatorTermItem{
				Term: gamedata.GlossaryTerm{
					Source:    st.Source,
					Target:    st.Target,
					Category:  st.Category,
					SheetName: st.SheetName,
				},
				Selected: true,
			}
		}
		a.transTerms = terms
		return
	}
}

func (a *App) deleteTranslationRecord(id string) {
	if a.aiHistory.DeleteTranslation(id) {
		if a.transActiveHistoryID == id {
			a.transActiveHistoryID = ""
		}
		a.saveAIHistoryAsync()
	}
}

func (a *App) clearTranslatorHistory() {
	if a.aiHistory.ClearTranslations() {
		a.transActiveHistoryID = ""
		a.saveAIHistoryAsync()
	}
}

func collapseHistoryPreview(raw string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if collapsed == "" || maxRunes <= 0 {
		return collapsed
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	return string(runes[:maxRunes]) + "..."
}

// MatchTranslatorGlossary 根据当前原文与源/目标语言匹配本地游戏数据术语表（同名原文互斥仅默认选首项或恢复上次记忆）。
func (a *App) MatchTranslatorGlossary() {
	src := strings.TrimSpace(a.transSourceText)
	if src == "" {
		a.transError = a.t("translator.err_empty_source")
		return
	}
	if a.service == nil {
		return
	}
	if a.transMatchCancel != nil {
		a.transMatchCancel()
		a.transMatchCancel = nil
	}
	a.transMatchSeq++
	seq := a.transMatchSeq
	a.transMatchBusy = true
	a.transError = ""

	ctx, cancel := context.WithCancel(context.Background())
	a.transMatchCancel = cancel
	svc := a.service
	srcLang := a.transSrcLang
	dstLang := a.transDstLang
	rawText := a.transSourceText

	applyDone := func(res gamedata.GlossaryMatchResult) {
		cancel()
		if a.transMatchSeq != seq {
			return
		}
		a.transMatchCancel = nil
		a.transMatchBusy = false
		a.transMatchedOnce = true
		a.transUsedFullIndex = res.UsedFullIndex
		a.transMissingTargetDB = res.MissingTargetDB
		a.transMatchMs = res.ElapsedMs
		a.transTermFilter = ""
		a.transGlossaryScroll.Y = 0

		a.transTerms = a.applyTranslatorGlossarySelection(res.Terms, srcLang, dstLang)
	}

	if a.win == nil {
		res := svc.MatchGlossaryTerms(ctx, rawText, srcLang, dstLang, 200)
		applyDone(res)
		return
	}
	go func() {
		res := svc.MatchGlossaryTerms(ctx, rawText, srcLang, dstLang, 200)
		a.dispatchUI(func() {
			applyDone(res)
		})
	}()
}

// StartTranslation 将当前原文与已勾选术语表提交给 AI 进行保格式流式翻译。
func (a *App) StartTranslation() {
	if strings.TrimSpace(a.transSourceText) == "" {
		a.transError = a.t("translator.err_empty_source")
		return
	}
	client := a.activeAIClient()
	if client == nil {
		a.transError = a.t("translator.ai_unconfigured")
		return
	}

	if a.transCancel != nil {
		a.transCancel()
		a.transCancel = nil
	}
	a.transSeq++
	seq := a.transSeq
	a.transBusy = true
	a.transError = ""
	a.transResultText = ""
	a.transStartedAt = time.Now()
	a.transResultScroll.Y = 0
	a.transActiveHistoryID = ""

	a.persistTranslatorTermPreferences()
	if len(a.transTerms) > 0 {
		a.saveAIHistoryAsync()
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.transCancel = cancel
	req := ai.TranslateRequest{
		SourceText: a.transSourceText,
		SourceLang: a.transSrcLang,
		TargetLang: a.transDstLang,
		Terms:      a.selectedGlossaryTerms(),
	}

	if a.win == nil {
		res, err := ai.TranslateStream(ctx, client, req, func(delta string) {
			a.transResultText += delta
		})
		cancel()
		if a.transSeq == seq {
			a.transCancel = nil
			a.transBusy = false
			if err != nil && !errors.Is(err, context.Canceled) {
				a.transError = a.tf("translator.err_failed", "err", err.Error())
			} else {
				if res != "" {
					a.transResultText = res
				}
				if err == nil && strings.TrimSpace(a.transResultText) != "" {
					a.saveTranslationHistoryRecord(req.SourceLang, req.TargetLang, req.SourceText, req.Terms, a.transResultText)
				}
			}
		}
		return
	}

	batcher := newStreamDeltaBatcher(func(chunk string) {
		a.dispatchUI(func() {
			if a.transSeq == seq {
				a.transResultText += chunk
			}
		})
	})

	go func() {
		res, err := ai.TranslateStream(ctx, client, req, func(delta string) {
			batcher.Push(delta)
		})
		batcher.FlushAndClose()
		a.dispatchUI(func() {
			cancel()
			if a.transSeq != seq {
				return
			}
			a.transCancel = nil
			a.transBusy = false
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				a.transError = a.tf("translator.err_failed", "err", err.Error())
				return
			}
			if res != "" {
				a.transResultText = res
			}
			if strings.TrimSpace(a.transResultText) != "" {
				a.saveTranslationHistoryRecord(req.SourceLang, req.TargetLang, req.SourceText, req.Terms, a.transResultText)
			}
		})
	}()
}

// StopTranslation 中止当前进行中的流式翻译请求。
func (a *App) StopTranslation() {
	if a.transCancel != nil {
		a.transCancel()
		a.transCancel = nil
	}
	a.transBusy = false
}

func (a *App) renderTranslatorView(c *ui.Context) {
	kitPanel(c, a.panelRadius(c)).Fill().Children(func() {
		// 1. 顶部工具栏：语言方向选择（默认 日 → 中）+ AI 状态与历史/清空
		a.renderTranslatorHeader(c)

		// 按需内联提示条（未配置 AI / 单服跨语提示 / 后台索引构建提示 / 错误）
		a.renderTranslatorBanners(c)

		// 2. 主工作区（左侧翻译区 + 可展开的右侧历史抽屉）
		ui.Row(c).Grow(1).Shrink(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
				// 上半区：原文与译文左右 50/50 并排
				ui.Row(c).Grow(1.15).Shrink(1).FillWidth().MinHeight(200).AlignItems(ui.Stretch).Children(func() {
					a.renderTranslatorSourcePane(c)
					kitSeparator(c, true).FillHeight()
					a.renderTranslatorResultPane(c)
				})

				kitSeparator(c, false)

				// 下半区：匹配术语表（同名原文互斥 0~1 勾选并记忆选择）
				a.renderTranslatorGlossaryPane(c)
			})

			if a.transHistoryOpen {
				kitSeparator(c, true).FillHeight()
				a.renderTranslatorHistoryPane(c)
			}
		})
	})
}

func (a *App) renderTranslatorHistoryPane(c *ui.Context) {
	t := themeOf(c)
	recs := a.aiHistory.Translations
	ui.Column(c.Key("trans-history-drawer")).Width(300).Shrink(0).FillHeight().Background(t.sidebar).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 12).Gap(6).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Shrink(1).Children(func() {
				ui.Text(c, a.t("translator.history_title")).FontSize(t.text.xs).FontWeight(600).TextColor(t.foreground).SingleLine()
				if len(recs) > 0 {
					numTextf(c, "(%d)", len(recs)).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				if len(recs) > 0 {
					if kitButton(c, "trans-hist-clear", a.t("translator.history_clear_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.transBusy}) {
						a.clearTranslatorHistory()
					}
				}
				if kitIconButton(c, "trans-hist-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeXs}) {
					a.transHistoryOpen = false
				}
			})
		})

		if len(recs) == 0 {
			kitEmpty(c, icoClock, a.t("translator.history_empty"), "", nil)
			return
		}

		ui.Scroll(c.Key("trans-history-scroll")).TrackScroll(&a.transHistoryScroll).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(8).Gap(6).Children(func() {
				for _, rec := range recs {
					isCur := a.transActiveHistoryID == rec.ID
					card := ui.Row(c.Key("trans-hist-card-"+rec.ID)).FillWidth().Padding(8, 10).Gap(6).Radius(t.radius.md).
						Border(hairline, t.border).AlignItems(ui.Start)
					if isCur {
						card.Background(t.tint(1.75)).Border(hairline, t.primary)
					} else {
						card.Background(t.card)
					}
					card.Children(func() {
						bodyBtn := ui.ButtonBase(c.Key("trans-hist-load-" + rec.ID)).Label(collapseHistoryPreview(rec.SourceText, 24)).
							Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Gap(4).Cursor(ui.CursorPointer)
						bodyBtn.Children(func() {
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(4).Children(func() {
									ui.Textf(c, "%s → %s", a.translatorLangLabel(rec.SourceLang), a.translatorLangLabel(rec.TargetLang)).
										FontSize(t.text.micro).FontWeight(600).TextColor(t.primary).SingleLine()
									numText(c, time.UnixMilli(rec.CreatedAt).Format("01-02 15:04")).
										FontSize(t.text.micro).TextColor(t.muted).SingleLine()
								})
								if prevSrc := collapseHistoryPreview(rec.SourceText, 36); prevSrc != "" {
									ui.Text(c, prevSrc).FontSize(t.text.xs).FontWeight(500).TextColor(t.foreground).SingleLine().Shrink(1)
								}
								if prevDst := collapseHistoryPreview(rec.ResultText, 40); prevDst != "" {
									ui.Text(c, prevDst).FontSize(t.text.micro).TextColor(t.muted).SingleLine().Shrink(1)
								}
								if len(rec.Terms) > 0 {
									numText(c, a.tf("translator.history_terms_count", "count", strconv.Itoa(len(rec.Terms)))).
										FontSize(t.text.micro).TextColor(t.subdued).SingleLine()
								}
							})
						})
						if bodyBtn.Clicked() {
							a.loadTranslationRecord(rec.ID)
						}

						if kitIconButton(c, "trans-hist-del-"+rec.ID, icoTrash, a.t("translator.history_delete"), btnOpts{variant: btnGhost, size: btnSizeXs}) {
							a.deleteTranslationRecord(rec.ID)
						}
					})
				}
			})
		})
	})
}

func (a *App) renderTranslatorHeader(c *ui.Context) {
	t := themeOf(c)
	langOpts := a.translatorLangOptions()

	ui.Row(c).FillWidth().Padding(10, 16).Gap(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).
		BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Grow(1).Shrink(1).Children(func() {
			ui.Text(c, a.t("translator.title")).FontSize(t.text.base).FontWeight(600).TextColor(t.foreground).SingleLine()

			// 源语言 ⇄ 目标语言组合控件
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				prevSrc := a.transSrcLang
				if kitSelect(c, "trans-src-lang", &a.transSrcLang, langOpts, 96, 120, false) {
					if a.transSrcLang == a.transDstLang {
						a.transDstLang = prevSrc
					}
					a.transTerms = nil
					a.transMatchedOnce = false
				}
				if kitIconButton(c, "trans-swap-lang", icoSwap, a.t("translator.swap_langs"), btnOpts{variant: btnGhost, size: btnSizeSm}) {
					a.transSrcLang, a.transDstLang = a.transDstLang, a.transSrcLang
					a.transTerms = nil
					a.transMatchedOnce = false
				}
				prevDst := a.transDstLang
				if kitSelect(c, "trans-dst-lang", &a.transDstLang, langOpts, 96, 120, false) {
					if a.transDstLang == a.transSrcLang {
						a.transSrcLang = prevDst
					}
					a.transTerms = nil
					a.transMatchedOnce = false
				}
			})
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.isAIConfigured() {
				drawPill(c, a.cfg.AI.Model, pillNeutral)
			} else {
				if kitButton(c, "trans-go-settings", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoSettings}) {
					a.navigateTab(tabSettings)
				}
			}
			histLbl := a.t("translator.history_btn")
			if n := len(a.aiHistory.Translations); n > 0 {
				histLbl += fmt.Sprintf(" (%d)", n)
			}
			histVar := btnOutline
			if a.transHistoryOpen {
				histVar = btnSecondary
			}
			if kitButton(c, "trans-history-toggle", histLbl, btnOpts{variant: histVar, size: btnSizeSm, icon: icoClock}) {
				a.transHistoryOpen = !a.transHistoryOpen
			}
			hasContent := a.transSourceText != "" || a.transResultText != "" || len(a.transTerms) > 0
			if kitButton(c, "trans-clear-all", a.t("common.clear"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: !hasContent || a.transBusy}) {
				a.transSourceText = ""
				a.transResultText = ""
				a.transTerms = nil
				a.transMatchedOnce = false
				a.transTermFilter = ""
				a.transError = ""
				a.transActiveHistoryID = ""
			}
		})
	})
}

func (a *App) renderTranslatorBanners(c *ui.Context) {
	t := themeOf(c)
	showSingleWarn := a.transMissingTargetDB && a.transMatchedOnce
	showIndexHint := a.isTextIndexPending() && !showSingleWarn
	if a.transError == "" && !showSingleWarn && !showIndexHint {
		return
	}
	ui.Column(c).FillWidth().Padding(8, 16, 0, 16).Gap(6).Children(func() {
		if a.transError != "" {
			kitAlert(c, toneDanger, a.transError)
		}
		if showSingleWarn {
			kitAlert(c, toneWarning, a.t("translator.single_client_warn"))
		} else if showIndexHint {
			kitBlock(c, ui.Row(c).FillWidth().Padding(7, 12).Gap(8).AlignItems(ui.Center), toneInfo).Children(func() {
				ui.Spinner(c).FontSize(iconSm).TextColor(t.primary)
				ui.Text(c, a.t("translator.index_building_hint")).FontSize(t.text.xs).Grow(1).Shrink(1)
			})
		}
	})
}

func (a *App) renderTranslatorSourcePane(c *ui.Context) {
	t := themeOf(c)
	charCnt := utf8.RuneCountInString(a.transSourceText)

	ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Padding(10, 14, 12, 16).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, a.t("translator.source_title")+" · "+a.translatorLangLabel(a.transSrcLang)).
					FontSize(t.text.xs).FontWeight(600).TextColor(t.subdued).SingleLine()
				numText(c, a.tf("translator.char_count", "count", formatInt(charCnt))).
					FontSize(t.text.micro).TextColor(t.muted).SingleLine()
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				if kitButton(c, "trans-paste-btn", a.t("translator.paste_btn"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.transBusy}) {
					if clip := c.ReadClipboard(); clip != "" {
						a.transSourceText = clip
						a.transError = ""
					}
				}
				matchLbl := a.t("translator.match_btn")
				if a.transMatchBusy {
					matchLbl = a.t("translator.matching")
				}
				if kitButton(c, "trans-match-btn", matchLbl, btnOpts{
					variant:  btnSecondary,
					size:     btnSizeSm,
					icon:     icoSearch,
					disabled: a.transMatchBusy || strings.TrimSpace(a.transSourceText) == "",
				}) {
					a.MatchTranslatorGlossary()
				}
			})
		})

		if kitTextArea(c, "trans-source-area", &a.transSourceText, kitTextAreaOpts{
			placeholder: a.t("translator.source_placeholder"),
			label:       a.t("translator.source_title"),
			disabled:    a.transBusy,
			fillHeight:  true,
		}).Changed() {
			a.transError = ""
		}
	})
}

func (a *App) renderTranslatorResultPane(c *ui.Context) {
	t := themeOf(c)
	copied := time.Now().Before(a.transCopiedUntil)

	ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Padding(10, 16, 12, 14).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("translator.target_title")+" · "+a.translatorLangLabel(a.transDstLang)).
					FontSize(t.text.xs).FontWeight(600).TextColor(t.subdued).SingleLine()
				if a.transBusy {
					ui.Spinner(c).FontSize(iconSm).TextColor(t.primary)
					numTextf(c, "%.1fs", time.Since(a.transStartedAt).Seconds()).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				copyLbl := a.t("translator.copy_result")
				if copied {
					copyLbl = a.t("translator.copied")
				}
				if kitButton(c, "trans-copy-btn", copyLbl, btnOpts{
					variant:  btnOutline,
					size:     btnSizeSm,
					icon:     icoCopy,
					disabled: strings.TrimSpace(a.transResultText) == "",
				}) {
					c.WriteClipboard(a.transResultText)
					a.transCopiedUntil = time.Now().Add(2 * time.Second)
				}

				if a.transBusy {
					if kitButton(c, "trans-stop-btn", a.t("translator.stop_btn"), btnOpts{
						variant: btnDanger,
						size:    btnSizeSm,
						icon:    icoStop,
					}) {
						a.StopTranslation()
					}
				} else {
					if kitButton(c, "trans-run-btn", a.t("translator.translate_btn"), btnOpts{
						variant:  btnDefault,
						size:     btnSizeSm,
						icon:     icoTranslate,
						disabled: strings.TrimSpace(a.transSourceText) == "" || !a.isAIConfigured(),
					}) {
						a.StartTranslation()
					}
				}
			})
		})

		// 译文展示容器（与左侧输入框等高对齐、支持自由拖选复制）
		ui.Column(c).FillWidth().Grow(1).Shrink(1).Radius(t.radius.lg).Background(t.card).Border(hairline, t.border).Clip().Children(func() {
			switch {
			case a.transResultText != "":
				ui.Scroll(c.Key("trans-result-scroll")).TrackScroll(&a.transResultScroll).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(10, 12).Selectable().Children(func() {
						ui.Text(c, a.transResultText).FontSize(t.text.sm).LineHeight(lineProse).TextColor(t.foreground).FillWidth()
					})
				})
			case a.transBusy:
				kitLoading(c, a.t("translator.translating"), "")
			default:
				kitEmpty(c, icoTranslate, a.t("translator.result_empty_title"), a.t("translator.result_empty_desc"), nil)
			}
		})
	})
}

func (a *App) renderTranslatorGlossaryPane(c *ui.Context) {
	t := themeOf(c)
	total := len(a.transTerms)
	selectedCnt := a.countSelectedGlossaryTerms()

	ui.Column(c).Grow(0.85).Shrink(1).FillWidth().MinHeight(170).Children(func() {
		// 术语表工具条
		ui.Row(c).FillWidth().Padding(8, 16).Gap(10).Justify(ui.SpaceBetween).AlignItems(ui.Center).
			Background(t.card).BorderWidth(0, 0, hairline, 0).BorderColor(t.border).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, a.t("translator.glossary_title")).FontSize(t.text.xs).FontWeight(600).TextColor(t.foreground).SingleLine()
				if a.transMatchedOnce {
					numText(c, a.tf("translator.glossary_stats",
						"selected", strconv.Itoa(selectedCnt),
						"total", strconv.Itoa(total),
						"ms", formatElapsedMs(a.transMatchMs),
					)).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				if total > 0 {
					ui.Box(c).Width(180).Children(func() {
						kitInput(c, "trans-term-filter", &a.transTermFilter, kitInputOpts{
							placeholder: a.t("translator.glossary_filter_placeholder"),
							label:       a.t("translator.glossary_filter_placeholder"),
							size:        btnSizeXs,
							leading:     icoSearch,
							clearable:   true,
						})
					})
					uniqueCnt := a.countUniqueGlossarySources()
					if kitButton(c, "trans-sel-all", a.t("translator.glossary_select_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: selectedCnt >= uniqueCnt}) {
						a.selectAllGlossaryTerms()
					}
					if kitButton(c, "trans-sel-none", a.t("translator.glossary_select_none"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: selectedCnt == 0}) {
						for i := range a.transTerms {
							a.transTerms[i].Selected = false
						}
					}
				}
			})
		})

		// 术语列表内容
		switch {
		case a.transMatchBusy:
			kitLoading(c, a.t("translator.matching"), "")
		case !a.transMatchedOnce:
			kitEmpty(c, icoTextSearch, a.t("translator.glossary_empty_title"), a.t("translator.glossary_empty_desc"), nil)
		case total == 0:
			kitEmpty(c, icoCheck, a.t("translator.glossary_none_found"), "", nil)
		default:
			kw := strings.ToLower(strings.TrimSpace(a.transTermFilter))
			ui.Scroll(c.Key("trans-glossary-scroll")).TrackScroll(&a.transGlossaryScroll).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					rowIdx := 0
					for i := range a.transTerms {
						item := &a.transTerms[i]
						if kw != "" &&
							!strings.Contains(strings.ToLower(item.Term.Source), kw) &&
							!strings.Contains(strings.ToLower(item.Term.Target), kw) &&
							!strings.Contains(strings.ToLower(item.Term.SheetName), kw) {
							continue
						}
						if rowIdx > 0 {
							kitSeparator(c, false).Margin(0, 16)
						}
						rowIdx++
						a.renderGlossaryRow(c, i, item)
					}
					if rowIdx == 0 {
						ui.Text(c, a.t("common.none")).FontSize(t.text.xs).TextColor(t.muted).Padding(20, 16).TextAlign(ui.Center).FillWidth()
					}
				})
			})
		}
	})
}

func (a *App) renderGlossaryRow(c *ui.Context, idx int, item *translatorTermItem) {
	t := themeOf(c)
	row := ui.Row(c.Key(fmt.Sprintf("trans-term-row-%d", idx))).FillWidth().Padding(6, 16).Gap(10).
		AlignItems(ui.Center).Transition(colorTransition(motionFast))
	if row.Hovered() {
		row.Background(t.tint(0.8))
	}
	row.Children(func() {
		prevSelected := item.Selected
		kitCheckbox(c, fmt.Sprintf("trans-term-cb-%d", idx), &item.Selected, item.Term.Source)
		if item.Selected != prevSelected {
			a.setGlossaryTermSelected(idx, item.Selected)
		}

		srcCol := t.foreground
		dstCol := t.primary
		if !item.Selected {
			srcCol = t.idle
			dstCol = t.idle
		}

		// 原文术语 → 目标译名
		ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Selectable().Children(func() {
			ui.Text(c, item.Term.Source).FontSize(t.text.xs).FontWeight(500).TextColor(srcCol).SingleLine().Shrink(1)
			ui.Icon(c, icoArrowRight).Size(iconXs, iconXs).Shrink(0).TextColor(t.muted)
			ui.Text(c, item.Term.Target).FontSize(t.text.xs).FontWeight(600).TextColor(dstCol).SingleLine().Grow(1).Shrink(1)
		})

		// 分类徽章 + 来源表 + 可选跳转详情
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			drawPill(c, a.translatorCategoryLabel(item.Term.Category), pillNeutral)
			if item.Term.SheetName != "" {
				numText(c, item.Term.SheetName).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
			}
			if item.Term.Occurrences > 1 {
				numTextf(c, "×%d", item.Term.Occurrences).FontSize(t.text.micro).TextColor(t.muted).SingleLine()
			}
			if item.Term.JumpKind != "" && item.Term.JumpID > 0 {
				tip := a.textSearchJumpTooltip(item.Term.JumpKind)
				if kitIconButton(c, fmt.Sprintf("trans-term-jump-%d", idx), icoExternalLink, tip, btnOpts{variant: btnGhost, size: btnSizeXs}) {
					a.inspectTextSearchHit(gamedata.TextSearchHit{
						JumpKind: item.Term.JumpKind,
						JumpID:   item.Term.JumpID,
					})
				}
			}
		})
	})
}
