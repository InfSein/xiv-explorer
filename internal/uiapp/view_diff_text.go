package uiapp

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	diffTextColSourceW  float32 = 184
	diffTextColTypeW    float32 = 66
	diffTextColActionsW float32 = 68
	diffTextColSideMin  float32 = 150
	diffTextSnipLimit   int     = 220
)

// renderTextDiffPartition 绘制「版本对比 → 文本」独立分区：仅呈现变更与移除记录（不含新增），
// 采用一列旧文本、一列新文本的双列并排布局，支持精确多段差异高亮、长文本展开、一键复制与关联实体直跳。
func (a *App) renderTextDiffPartition() {
	t := themeOf()
	if a.diffRes == nil {
		kitEmpty(icoTextSearch, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
		return
	}
	sum := a.diffRes.Summary

	if !sum.TextDiffAvailable {
		kitEmpty(icoTextSearch, a.t("diff.text_missing_title"), a.t("diff.text_missing_desc"), func() {
			kitButton("df-txt-open-mgr", a.t("diff.open_manager_btn"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoDownload}).OnClick(func() {
				a.openSnapshotManager()
				a.markDirty()
			})
		})
		return
	}

	// 分区统计说明行（无外框，与表头自然过渡）
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Gap(16), s.Align(s.Center), s.Wrap(true), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Text(a.t("diff.text_partition_note")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
		drawCompactDiffStat(a.t("diff.change_modified"), formatInt(sum.ModifiedTexts), t.warningText)
		drawCompactDiffStat(a.t("diff.change_removed"), "-"+formatInt(sum.RemovedTexts), t.dangerText)
	})

	// 双列表头：来源表 | 类型 | 旧文本 | 新文本 | 操作
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(t.card), s.BorderColor(t.border), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Text(a.t("diff.text_col_source")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffTextColSourceW), s.NoShrink(true))
		ui.Text(a.t("diff.text_col_type")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffTextColTypeW), s.NoShrink(true), s.TextAlign(s.Center))
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin*2+10), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("diff.text_before_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin))
			ui.Text(a.t("diff.text_after_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin))
		})
		ui.Text(a.t("text_search.col_actions")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffTextColActionsW), s.NoShrink(true), s.TextAlign(s.End))
	})

	if len(a.diffRes.Items) == 0 {
		kitEmpty(icoTextSearch, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
		return
	}

	now := time.Now()
	ui.ScrollView().Key("diff-text-scroll").TrackScroll(a.diffScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Selectable().Children(func() {
			for i, entry := range a.diffRes.Items {
				if i > 0 {
					kitSeparator(false).Style(s.Margin(0, 16))
				}
				entryKey := fmt.Sprintf("%s#%d.%d:%d", entry.TextSheet, entry.ID, entry.TextSubRow, entry.TextColIdx)
				row := ui.Row().Key("df-txt-row-"+entryKey).Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Align(s.Start), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast))
				row.Children(func() {
					// 1. 来源表 / 行号 / 列名
					ui.Column().Style(s.Width(diffTextColSourceW), s.NoShrink(true), s.Gap(3)).Children(func() {
						ui.Text(entry.TextSheet).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							numText(gamedata.FormatTextRowKey(entry.ID, entry.TextSubRow)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
							if entry.TextColName != "" {
								drawPill(entry.TextColName, pillOutline)
							}
						})
					})

					// 2. 变更 / 移除徽章
					ui.Row().Style(s.Width(diffTextColTypeW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Padding(2, 0, 0, 0)).Children(func() {
						if entry.ChangeType == "modified" {
							drawPill(a.t("diff.change_modified"), pillWarning)
						} else {
							drawPill(a.t("diff.change_removed"), pillNegative)
						}
					})

					// 3. 左旧右新双列文本比对（支持精确多段差异高亮与长文本展开）
					expanded := a.diffTextExpanded[entryKey]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin*2+10), s.Gap(5)).Children(func() {
						truncated := false
						if entry.ChangeType == "modified" {
							bSpans, aSpans := backup.ComputeInlineTextDiffSpans(entry.TextBefore, entry.TextAfter)
							dispB, dispBSpans, truncB := sliceTextSnippet(entry.TextBefore, bSpans, diffTextSnipLimit, expanded)
							dispA, dispASpans, truncA := sliceTextSnippet(entry.TextAfter, aSpans, diffTextSnipLimit, expanded)
							truncated = truncB || truncA

							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
								ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin)).Children(func() {
									renderTextDiffCell(dispB, dispBSpans, true, t)
								})
								ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin)).Children(func() {
									renderTextDiffCell(dispA, dispASpans, false, t)
								})
							})
						} else {
							dispB, _, truncB := sliceTextSnippet(entry.TextBefore, nil, diffTextSnipLimit, expanded)
							truncated = truncB

							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
								ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin)).Children(func() {
									renderTextDiffCell(dispB, nil, true, t)
								})
								ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffTextColSideMin), s.Padding(6, 9), s.Radius(t.radius.md), s.Background(t.card), s.Align(s.Start)).Children(func() {
									ui.Text(a.t("diff.change_removed")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
								})
							})
						}

						if truncated || expanded {
							lbl := a.t("text_search.expand_text")
							if expanded {
								lbl = a.t("text_search.collapse_text")
							}
							ui.Row().Style(s.Justify(s.Start)).Children(func() {
								kitButton("df-txt-exp-"+entryKey, lbl, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
									a.diffTextExpanded[entryKey] = !expanded
									a.markDirty()
								})
							})
						}
					})

					// 4. 操作列：复制与直跳关联实体详情
					ui.Row().Style(s.Width(diffTextColActionsW), s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).Children(func() {
						copied := a.diffTextCopiedKey == entryKey && now.Before(a.diffTextCopiedEnd)
						copyTip := a.t("text_search.copy_text")
						copyIco := icoCopy
						if copied {
							copyTip = a.t("text_search.copied")
							copyIco = icoCheck
						}
						kitIconButton("df-txt-cp-"+entryKey, copyIco, copyTip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							copyContent := entry.TextAfter
							if entry.ChangeType == "removed" || copyContent == "" {
								copyContent = entry.TextBefore
							}
							if a.win != nil {
								mygo.Clipboard.WriteText(copyContent)
							}
							a.diffTextCopiedKey = entryKey
							a.diffTextCopiedEnd = time.Now().Add(1500 * time.Millisecond)
							a.markDirty()
						})

						if entry.TextJumpKind != "" && entry.TextJumpID > 0 {
							jumpTip := a.textSearchJumpTooltip(entry.TextJumpKind)
							kitIconButton("df-txt-jmp-"+entryKey, icoExternalLink, jumpTip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.inspectTextSearchHit(gamedata.TextSearchHit{
									JumpKind: entry.TextJumpKind,
									JumpID:   entry.TextJumpID,
								})
								a.markDirty()
							})
						}
					})
				})
			}
		})
	})
}

func renderTextDiffCell(text string, diffSpans []gamedata.TextMatchSpan, isDeletion bool, t uiTokens) {
	boxBg := t.insBg.Alpha(0.45)
	hlBg := t.insBg
	hlFg := t.insText
	if isDeletion {
		boxBg = t.delBg.Alpha(0.60)
		hlBg = t.delBg
		hlFg = t.delText
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 9), s.Radius(t.radius.md), s.Background(boxBg)).Children(func() {
		if len(diffSpans) == 0 || !utf8.ValidString(text) {
			col := t.foreground
			if isDeletion {
				col = t.subdued
			}
			ui.Text(text).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(col), s.Width(s.Fill)).Selectable()
			return
		}
		uiSpans := make([]ui.Span, 0, len(diffSpans)*2+1)
		cursor := 0
		for _, sp := range diffSpans {
			if sp.Start < cursor || sp.End <= sp.Start || sp.End > len(text) {
				continue
			}
			if sp.Start > cursor {
				uiSpans = append(uiSpans, ui.Span{Text: text[cursor:sp.Start]})
			}
			uiSpans = append(uiSpans, ui.Span{
				Text: text[sp.Start:sp.End],
				Style: s.Of(s.FontWeight(600),
					s.TextColor(hlFg),
					s.Background(hlBg),
					s.Radius(t.radius.xs)),
			})
			cursor = sp.End
		}
		if cursor < len(text) {
			uiSpans = append(uiSpans, ui.Span{Text: text[cursor:]})
		}
		ui.Spans(uiSpans).Style(s.FontSize(t.text.xs), s.FontWeight(400), s.TextColor(t.foreground), s.LineHeight(lineProse), s.Width(s.Fill)).Selectable()
	})
}
