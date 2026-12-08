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
	s "github.com/egoist/mygo/style"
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
		resetScroll(a.transGlossaryScroll)

		a.transTerms = a.applyTranslatorGlossarySelection(res.Terms, srcLang, dstLang)
		a.markDirty()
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
	resetScroll(a.transResultScroll)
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
		a.markDirty()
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

func (a *App) renderTranslatorView() {
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 顶部工具栏：语言方向选择（默认 日 → 中）+ AI 状态与历史/清空
		a.renderTranslatorHeader()

		// 按需内联提示条（未配置 AI / 单服跨语提示 / 后台索引构建提示 / 错误）
		a.renderTranslatorBanners()

		// 2. 主工作区（左侧翻译区 + 可展开的右侧历史抽屉）
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				// 上半区：原文与译文左右 50/50 并排
				ui.Row().Style(s.Grow(1.15), s.Shrink(1), s.Width(s.Fill), s.MinHeight(200), s.Align(s.Stretch)).Children(func() {
					a.renderTranslatorSourcePane()
					kitSeparator(true).Style(s.Height(s.Fill))
					a.renderTranslatorResultPane()
				})

				kitSeparator(false)

				// 下半区：匹配术语表（同名原文互斥 0~1 勾选并记忆选择）
				a.renderTranslatorGlossaryPane()
			})

			if a.transHistoryOpen {
				kitSeparator(true).Style(s.Height(s.Fill))
				a.renderTranslatorHistoryPane()
			}
		})
	})
}

func (a *App) renderTranslatorHistoryPane() {
	t := themeOf()
	recs := a.aiHistory.Translations
	ui.Column().Key("trans-history-drawer").Style(s.Width(300), s.NoShrink(true), s.Height(s.Fill), s.Background(t.sidebar)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text(a.t("translator.history_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				if len(recs) > 0 {
					numTextf("(%d)", len(recs)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if len(recs) > 0 {
					kitButton("trans-hist-clear", a.t("translator.history_clear_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.transBusy}).OnClick(func() {
						a.clearTranslatorHistory()
						a.markDirty()
					})
				}
				kitIconButton("trans-hist-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
					a.transHistoryOpen = false
					a.markDirty()
				})
			})
		})

		if len(recs) == 0 {
			kitEmpty(icoClock, a.t("translator.history_empty"), "", nil)
			return
		}

		ui.ScrollView().Key("trans-history-scroll").TrackScroll(a.transHistoryScroll).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(6)).Children(func() {
				for _, rec := range recs {
					isCur := a.transActiveHistoryID == rec.ID
					card := ui.Row().Key("trans-hist-card-"+rec.ID).Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Radius(t.radius.md), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Start))
					if isCur {
						card.Style(s.Background(t.tint(1.75)), s.BorderColor(t.primary))
					} else {
						card.Style(s.Background(t.card))
					}
					card.Children(func() {
						bodyBtn := ui.ButtonBase().Key("trans-hist-load-"+rec.ID).Label(collapseHistoryPreview(rec.SourceText, 24)).
							Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Align(s.Start), s.Gap(4), s.Cursor(s.CursorPointer))
						bodyBtn.Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Textf("%s → %s", a.translatorLangLabel(rec.SourceLang), a.translatorLangLabel(rec.TargetLang)).
										Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.primary), s.SingleLine(true))
									numText(time.UnixMilli(rec.CreatedAt).Format("01-02 15:04")).
										Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
								})
								if prevSrc := collapseHistoryPreview(rec.SourceText, 36); prevSrc != "" {
									ui.Text(prevSrc).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
								}
								if prevDst := collapseHistoryPreview(rec.ResultText, 40); prevDst != "" {
									ui.Text(prevDst).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
								}
								if len(rec.Terms) > 0 {
									numText(a.tf("translator.history_terms_count", "count", strconv.Itoa(len(rec.Terms)))).
										Style(s.FontSize(t.text.micro), s.TextColor(t.subdued), s.SingleLine(true))
								}
							})
						})
						bodyBtn.OnClick(func() {
							a.loadTranslationRecord(rec.ID)
							a.markContentDirty()
						})

						kitIconButton("trans-hist-del-"+rec.ID, icoTrash, a.t("translator.history_delete"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
							a.deleteTranslationRecord(rec.ID)
							a.markDirty()
						})
					})
				}
			})
		})
	})
}

func (a *App) renderTranslatorHeader() {
	t := themeOf()
	langOpts := a.translatorLangOptions()

	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(12), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Text(a.t("translator.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))

			// 源语言 ⇄ 目标语言组合控件
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				prevSrc := a.transSrcLang
				kitSelect("trans-src-lang", &a.transSrcLang, langOpts, 96, 120, false, func() {
					if a.transSrcLang == a.transDstLang {
						a.transDstLang = prevSrc
					}
					a.transTerms = nil
					a.transMatchedOnce = false
					a.markDirty()
				})
				kitIconButton("trans-swap-lang", icoSwap, a.t("translator.swap_langs"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.transSrcLang, a.transDstLang = a.transDstLang, a.transSrcLang
					a.transTerms = nil
					a.transMatchedOnce = false
					a.markDirty()
				})
				prevDst := a.transDstLang
				kitSelect("trans-dst-lang", &a.transDstLang, langOpts, 96, 120, false, func() {
					if a.transDstLang == a.transSrcLang {
						a.transSrcLang = prevDst
					}
					a.transTerms = nil
					a.transMatchedOnce = false
					a.markDirty()
				})
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if a.isAIConfigured() {
				drawPill(a.cfg.AI.Model, pillNeutral)
			} else {
				kitButton("trans-go-settings", a.t("settings.ai_go_configure"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoSettings}).OnClick(func() {
					a.navigateTab(tabSettings)
					a.markDirty()
				})
			}
			histLbl := a.t("translator.history_btn")
			if n := len(a.aiHistory.Translations); n > 0 {
				histLbl += fmt.Sprintf(" (%d)", n)
			}
			histVar := btnOutline
			if a.transHistoryOpen {
				histVar = btnSecondary
			}
			kitButton("trans-history-toggle", histLbl, btnOpts{variant: histVar, size: btnSizeSm, icon: icoClock}).OnClick(func() {
				a.transHistoryOpen = !a.transHistoryOpen
				a.markDirty()
			})
			hasContent := a.transSourceText != "" || a.transResultText != "" || len(a.transTerms) > 0
			kitButton("trans-clear-all", a.t("common.clear"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: !hasContent || a.transBusy}).OnClick(func() {
				a.transSourceText = ""
				a.transResultText = ""
				a.transTerms = nil
				a.transMatchedOnce = false
				a.transTermFilter = ""
				a.transError = ""
				a.transActiveHistoryID = ""
				a.markDirty()
			})
		})
	})
}

func (a *App) renderTranslatorBanners() {
	t := themeOf()
	showSingleWarn := a.transMissingTargetDB && a.transMatchedOnce
	showIndexHint := a.isTextIndexPending() && !showSingleWarn
	if a.transError == "" && !showSingleWarn && !showIndexHint {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 16, 0, 16), s.Gap(6)).Children(func() {
		if a.transError != "" {
			kitAlert(toneDanger, a.transError)
		}
		if showSingleWarn {
			kitAlert(toneWarning, a.t("translator.single_client_warn"))
		} else if showIndexHint {
			kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(7, 12), s.Gap(8), s.Align(s.Center)), toneInfo).Children(func() {
				ui.Spinner().Style(s.FontSize(iconSm), s.TextColor(t.primary))
				ui.Text(a.t("translator.index_building_hint")).Style(s.FontSize(t.text.xs), s.Grow(1), s.Shrink(1))
			})
		}
	})
}

func (a *App) renderTranslatorSourcePane() {
	c := ui.Current()
	t := themeOf()
	charCnt := utf8.RuneCountInString(a.transSourceText)

	ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(10, 14, 12, 16), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
				ui.Text(a.t("translator.source_title")+" · "+a.translatorLangLabel(a.transSrcLang)).
					Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued), s.SingleLine(true))
				numText(a.tf("translator.char_count", "count", formatInt(charCnt))).
					Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				kitButton("trans-paste-btn", a.t("translator.paste_btn"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: a.transBusy}).OnClick(func() {
					if clip := c.Clipboard().Text(); clip != "" {
						a.transSourceText = clip
						a.transError = ""
					}
					a.markDirty()
				})
				matchLbl := a.t("translator.match_btn")
				if a.transMatchBusy {
					matchLbl = a.t("translator.matching")
				}
				kitButton("trans-match-btn", matchLbl, btnOpts{
					variant:  btnSecondary,
					size:     btnSizeSm,
					icon:     icoSearch,
					disabled: a.transMatchBusy || strings.TrimSpace(a.transSourceText) == "",
				}).OnClick(func() {
					a.MatchTranslatorGlossary()
					a.markDirty()
				})
			})
		})

		kitTextArea("trans-source-area", &a.transSourceText, kitTextAreaOpts{
			placeholder: a.t("translator.source_placeholder"),
			label:       a.t("translator.source_title"),
			disabled:    a.transBusy,
			fillHeight:  true,
			sig:         a.strSig(&a.transSourceText),
		}).OnChange(func() {
			a.transError = ""
		})
	})
}

func (a *App) renderTranslatorResultPane() {
	c := ui.Current()
	t := themeOf()
	copied := time.Now().Before(a.transCopiedUntil)

	ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(10, 16, 12, 14), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("translator.target_title")+" · "+a.translatorLangLabel(a.transDstLang)).
					Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued), s.SingleLine(true))
				if a.transBusy {
					ui.Spinner().Style(s.FontSize(iconSm), s.TextColor(t.primary))
					numTextf("%.1fs", time.Since(a.transStartedAt).Seconds()).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				copyLbl := a.t("translator.copy_result")
				if copied {
					copyLbl = a.t("translator.copied")
				}
				kitButton("trans-copy-btn", copyLbl, btnOpts{
					variant:  btnOutline,
					size:     btnSizeSm,
					icon:     icoCopy,
					disabled: strings.TrimSpace(a.transResultText) == "",
				}).OnClick(func() {
					c.WriteClipboard(a.transResultText)
					a.transCopiedUntil = time.Now().Add(2 * time.Second)
					a.markDirty()
				})

				if a.transBusy {
					kitButton("trans-stop-btn", a.t("translator.stop_btn"), btnOpts{
						variant: btnDanger,
						size:    btnSizeSm,
						icon:    icoStop,
					}).OnClick(func() {
						a.StopTranslation()
						a.markDirty()
					})
				} else {
					kitButton("trans-run-btn", a.t("translator.translate_btn"), btnOpts{
						variant:  btnDefault,
						size:     btnSizeSm,
						icon:     icoTranslate,
						disabled: strings.TrimSpace(a.transSourceText) == "" || !a.isAIConfigured(),
					}).OnClick(func() {
						a.StartTranslation()
						a.markDirty()
					})
				}
			})
		})

		// 译文展示容器（与左侧输入框等高对齐、支持自由拖选复制）
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.Radius(t.radius.lg), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Overflow(s.Clip)).Children(func() {
			switch {
			case a.transResultText != "":
				ui.ScrollView().Key("trans-result-scroll").TrackScroll(a.transResultScroll).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12)).Selectable().Children(func() {
						ui.Text(a.transResultText).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.foreground), s.Width(s.Fill))
					})
				})
			case a.transBusy:
				kitLoading(a.t("translator.translating"), "")
			default:
				kitEmpty(icoTranslate, a.t("translator.result_empty_title"), a.t("translator.result_empty_desc"), nil)
			}
		})
	})
}

func (a *App) renderTranslatorGlossaryPane() {
	t := themeOf()
	total := len(a.transTerms)
	selectedCnt := a.countSelectedGlossaryTerms()

	ui.Column().Style(s.Grow(0.85), s.Shrink(1), s.Width(s.Fill), s.MinHeight(170)).Children(func() {
		// 术语表工具条
		ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Gap(10), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Background(t.card), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Baseline)).Children(func() {
				ui.Text(a.t("translator.glossary_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				if a.transMatchedOnce {
					numText(a.tf("translator.glossary_stats",
						"selected", strconv.Itoa(selectedCnt),
						"total", strconv.Itoa(total),
						"ms", formatElapsedMs(a.transMatchMs),
					)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				if total > 0 {
					ui.Box().Style(s.Width(180)).Children(func() {
						kitInput("trans-term-filter", &a.transTermFilter, kitInputOpts{
							placeholder: a.t("translator.glossary_filter_placeholder"),
							label:       a.t("translator.glossary_filter_placeholder"),
							size:        btnSizeXs,
							leading:     icoSearch,
							clearable:   true,
						})
					})
					uniqueCnt := a.countUniqueGlossarySources()
					kitButton("trans-sel-all", a.t("translator.glossary_select_all"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: selectedCnt >= uniqueCnt}).OnClick(func() {
						a.selectAllGlossaryTerms()
						a.markDirty()
					})
					kitButton("trans-sel-none", a.t("translator.glossary_select_none"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: selectedCnt == 0}).OnClick(func() {
						for i := range a.transTerms {
							a.transTerms[i].Selected = false
						}
						a.markDirty()
					})
				}
			})
		})

		// 术语列表内容
		switch {
		case a.transMatchBusy:
			kitLoading(a.t("translator.matching"), "")
		case !a.transMatchedOnce:
			kitEmpty(icoTextSearch, a.t("translator.glossary_empty_title"), a.t("translator.glossary_empty_desc"), nil)
		case total == 0:
			kitEmpty(icoCheck, a.t("translator.glossary_none_found"), "", nil)
		default:
			kw := strings.ToLower(strings.TrimSpace(a.transTermFilter))
			ui.ScrollView().Key("trans-glossary-scroll").TrackScroll(a.transGlossaryScroll).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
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
							kitSeparator(false).Style(s.Margin(0, 16))
						}
						rowIdx++
						a.renderGlossaryRow(i, item)
					}
					if rowIdx == 0 {
						ui.Text(a.t("common.none")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.Padding(20, 16), s.TextAlign(s.Center), s.Width(s.Fill))
					}
				})
			})
		}
	})
}

func (a *App) renderGlossaryRow(idx int, item *translatorTermItem) {
	t := themeOf()
	row := ui.Row().Key(fmt.Sprintf("trans-term-row-%d", idx)).Style(s.Width(s.Fill), s.Padding(6, 16), s.Gap(10), s.Align(s.Center), s.Hover(s.Background(t.tint(0.8))), colorTransition(motionFast))
	row.Children(func() {
		kitCheckbox(fmt.Sprintf("trans-term-cb-%d", idx), &item.Selected, item.Term.Source, func() {
			a.setGlossaryTermSelected(idx, item.Selected)
			a.markContentDirty()
		})

		srcCol := t.foreground
		dstCol := t.primary
		if !item.Selected {
			srcCol = t.idle
			dstCol = t.idle
		}

		// 原文术语 → 目标译名
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Selectable().Children(func() {
			ui.Text(item.Term.Source).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(srcCol), s.SingleLine(true), s.Shrink(1))
			ui.Icon(icoArrowRight).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
			ui.Text(item.Term.Target).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(dstCol), s.SingleLine(true), s.Grow(1), s.Shrink(1))
		})

		// 分类徽章 + 来源表 + 可选跳转详情
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			drawPill(a.translatorCategoryLabel(item.Term.Category), pillNeutral)
			if item.Term.SheetName != "" {
				numText(item.Term.SheetName).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			}
			if item.Term.Occurrences > 1 {
				numTextf("×%d", item.Term.Occurrences).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			}
			if item.Term.JumpKind != "" && item.Term.JumpID > 0 {
				tip := a.textSearchJumpTooltip(item.Term.JumpKind)
				kitIconButton(fmt.Sprintf("trans-term-jump-%d", idx), icoExternalLink, tip, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
					a.inspectTextSearchHit(gamedata.TextSearchHit{
						JumpKind: item.Term.JumpKind,
						JumpID:   item.Term.JumpID,
					})
					a.markDirty()
				})
			}
		})
	})
}
