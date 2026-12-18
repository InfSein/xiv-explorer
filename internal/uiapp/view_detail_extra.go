package uiapp

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const itemDetailBatchPageSize = 30

func (a *App) getItemListLimit(keyPrefix string, itemID int, secKey string) int {
	if a.itemFoldInitID == nil {
		a.itemFoldInitID = make(map[string]int)
	}
	if a.itemListLimit == nil {
		a.itemListLimit = make(map[string]int)
	}
	if a.itemFoldInitID[keyPrefix] != itemID {
		prefix := keyPrefix + ":"
		for k := range a.itemFoldOpen {
			if strings.HasPrefix(k, prefix) {
				delete(a.itemFoldOpen, k)
			}
		}
		for k := range a.itemListLimit {
			if strings.HasPrefix(k, prefix) {
				delete(a.itemListLimit, k)
			}
		}
		a.itemFoldInitID[keyPrefix] = itemID
	}
	k := keyPrefix + ":" + secKey
	if lim := a.itemListLimit[k]; lim > 0 {
		return lim
	}
	return itemDetailBatchPageSize
}

func (a *App) expandItemListLimit(keyPrefix, secKey string, cur int) {
	if a.itemListLimit == nil {
		a.itemListLimit = make(map[string]int)
	}
	a.itemListLimit[keyPrefix+":"+secKey] = cur + itemDetailBatchPageSize
	a.markContentDirty()
}

// formatDyeLabel 按染色通道数格式化简洁染色状态文案（0=不可染色 / 1=单染色 / 2+=双染色）。
func (a *App) formatDyeLabel(dyeCount int) string {
	switch {
	case dyeCount <= 0:
		return a.t("detail.dye_no")
	case dyeCount == 1:
		return a.t("detail.dye_single")
	default:
		return a.t("detail.dye_double")
	}
}

func dyePillKind(dyeCount int) pillKind {
	switch {
	case dyeCount <= 0:
		return pillNeutral
	case dyeCount == 1:
		return pillAccent
	default:
		return pillPositive
	}
}

// renderEquipmentMeldCapsTable 在装备属性区展示 NQ / HQ / 镶嵌上限 / 可镶嵌值 对比表（默认折叠）。
func (a *App) renderEquipmentMeldCapsTable(keyPrefix string, itemID int, canBeHQ bool, caps []gamedata.EquipmentMeldCap) {
	if len(caps) == 0 {
		return
	}
	t := themeOf()
	_ = a.getItemListLimit(keyPrefix, itemID, "meld-caps")
	if a.itemFoldOpen == nil {
		a.itemFoldOpen = make(map[string]bool)
	}
	stateKey := keyPrefix + ":meld-caps"
	open := a.itemFoldOpen[stateKey]

	ui.Column().Key(fmt.Sprintf("%s-meld-caps-%d", keyPrefix, itemID)).Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		toggleBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-meld-caps-toggle-%d", keyPrefix, itemID)).
			Label(a.t("detail.meld_caps_title")).
			Style(
				style.Width(style.Fill), style.Padding(6, 10), style.Radius(t.radius.md),
				style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border),
				style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8),
				style.Cursor(style.CursorPointer), colorTransition(motionFast),
				style.Hover(style.Background(t.tint(1.25))),
			)
		toggleBtn.Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				chev := icoChevronRight
				if open {
					chev = icoChevronDown
				}
				ui.Icon(chev).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(t.muted))
				ui.Text(a.t("detail.meld_caps_title")).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
				numText(a.tf("common.items_count", "count", strconv.Itoa(len(caps)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
			})
			hintLbl := a.t("common.expand")
			if open {
				hintLbl = a.t("common.collapse")
			}
			ui.Text(hintLbl).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.NoShrink(true))
		})
		toggleBtn.OnClick(func() {
			a.itemFoldOpen[stateKey] = !open
			a.markContentDirty()
		})

		if !open {
			return
		}
		kitBlock(ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
			// 表头
			ui.Row().Style(style.Width(style.Fill), style.Padding(7, 12), style.Gap(8), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0), style.BorderColor(t.border)).Children(func() {
				ui.Text(a.t("detail.meld_col_param")).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Grow(1), style.Shrink(1), style.MinWidth(0))
				ui.Text(a.t("detail.meld_col_nq")).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Width(64), style.TextAlign(style.End), style.NoShrink(true))
				if canBeHQ {
					ui.Text(a.t("detail.meld_col_hq")).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Width(64), style.TextAlign(style.End), style.NoShrink(true))
				}
				ui.Text(a.t("detail.meld_col_cap")).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Width(72), style.TextAlign(style.End), style.NoShrink(true))
				ui.Text(a.t("detail.meld_col_avail")).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Width(72), style.TextAlign(style.End), style.NoShrink(true))
			})

			for idx, c := range caps {
				rowStyle := []style.Attr{
					style.Width(style.Fill), style.Padding(6, 12), style.Gap(8), style.Align(style.Center),
				}
				if idx > 0 {
					rowStyle = append(rowStyle, style.BorderWidth(hairline, 0, 0, 0), style.BorderColor(t.border))
				}
				ui.Row().Style(rowStyle...).Children(func() {
					ui.Text(c.Name).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))

					nqTxt := emptyPlaceholder
					nqCol := t.muted
					if c.BaseNQ > 0 {
						nqTxt = strconv.Itoa(c.BaseNQ)
						nqCol = t.subdued
					}
					numText(nqTxt).Style(style.FontSize(t.text.xs), style.TextColor(nqCol), style.Width(64), style.TextAlign(style.End), style.NoShrink(true))

					if canBeHQ {
						hqTxt := emptyPlaceholder
						hqCol := t.muted
						if c.BaseHQ > 0 {
							hqTxt = strconv.Itoa(c.BaseHQ)
							hqCol = t.foreground
						}
						numText(hqTxt).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(hqCol), style.Width(64), style.TextAlign(style.End), style.NoShrink(true))
					}

					numText(strconv.Itoa(c.Cap)).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.Width(72), style.TextAlign(style.End), style.NoShrink(true))

					availTxt := emptyPlaceholder
					availCol := t.muted
					availW := 400
					if c.Meldable > 0 {
						availTxt = fmt.Sprintf("+%d", c.Meldable)
						availCol = t.infoText
						availW = 600
					}
					numText(availTxt).Style(style.FontSize(t.text.xs), style.FontWeight(availW), style.TextColor(availCol), style.Width(72), style.TextAlign(style.End), style.NoShrink(true))
				})
			}
		})
	})
}

// renderEquipmentSpecialBonusBlock 渲染装备的套装效果或探索区域专属效果。
func (a *App) renderEquipmentSpecialBonusBlock(sb *gamedata.EquipmentSpecialBonus) {
	if sb == nil || len(sb.Entries) == 0 {
		return
	}
	t := themeOf()
	title := sb.Title
	if sb.SeriesName != "" && (sb.BonusType == 2 || sb.BonusType == 6 || sb.BonusType == 10) {
		title += " · " + sb.SeriesName
	}
	kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(6)), toneCard).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
			ui.Text(title).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground))
			if sb.RequirementText != "" {
				ui.Text(sb.RequirementText).Style(style.FontSize(t.text.micro), style.TextColor(t.warningText))
			}
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			for _, e := range sb.Entries {
				valStr := fmt.Sprintf("%+d", e.Value)
				if e.IsPercent {
					valStr += "%"
				}
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
					label := e.Name
					if e.PieceCount > 0 {
						label = a.tf("detail.special_bonus_pieces", "count", strconv.Itoa(e.PieceCount)) + "  " + e.Name
					}
					ui.Text(label).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.Grow(1), style.Shrink(1))
					numText(valStr).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.NoShrink(true))
				})
			}
		})
	})
}

// renderSameModelsSection 渲染同模型装备专区：区分“模型完全相同物品”“副模型相同物品”“主模型相同物品”。
func (a *App) renderSameModelsSection(keyPrefix string, item *gamedata.ItemDetail, onJumpItem func(int)) {
	sm := item.SameModels
	if sm == nil {
		return
	}
	total := len(sm.ExactSame) + len(sm.SubSame) + len(sm.BaseSame)
	if total == 0 {
		return
	}
	t := themeOf()

	trailing := func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(a.t("detail.same_model_self_dye")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
			drawPill(a.formatDyeLabel(item.DyeCount), dyePillKind(item.DyeCount))
		})
	}

	drawDetailSection(
		a.t("detail.same_model_title"),
		a.tf("common.items_count", "count", strconv.Itoa(total)),
		trailing,
		func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				if len(sm.ExactSame) > 0 {
					a.renderSameModelGroupBlock(
						keyPrefix, item.ID, "same-exact",
						a.t("detail.same_model_exact"),
						a.t("detail.same_model_exact_hint"),
						pillPositive,
						sm.ExactSame,
						onJumpItem,
					)
				}
				if len(sm.SubSame) > 0 {
					a.renderSameModelGroupBlock(
						keyPrefix, item.ID, "same-sub",
						a.t("detail.same_model_sub"),
						a.t("detail.same_model_sub_hint"),
						pillAccent,
						sm.SubSame,
						onJumpItem,
					)
				}
				if len(sm.BaseSame) > 0 {
					a.renderSameModelGroupBlock(
						keyPrefix, item.ID, "same-base",
						a.t("detail.same_model_base"),
						a.t("detail.same_model_base_hint"),
						pillNeutral,
						sm.BaseSame,
						onJumpItem,
					)
				}
			})
		},
	)
}

func (a *App) renderSameModelGroupBlock(
	keyPrefix string,
	itemID int,
	groupKey, title, hint string,
	badgeKind pillKind,
	entries []gamedata.SameModelItemEntry,
	onJumpItem func(int),
) {
	t := themeOf()
	renderRows := func() {
		lim := a.getItemListLimit(keyPrefix, itemID, groupKey)
		showCount := min(len(entries), lim)
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			if hint != "" {
				ui.Text(hint).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
			}
			for idx := 0; idx < showCount; idx++ {
				e := entries[idx]
				btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-%s-%d", keyPrefix, groupKey, e.ItemID)).
					Label(a.tf("common.view_item", "name", e.NameCn)).
					Style(style.Width(style.Fill), style.Padding(7, 10), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)))
				btn.Children(func() {
					ui.Row().Style(style.Gap(9), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						a.drawGameIcon(e.IconID, false, 30, t.radius.md)
						ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							ui.Row().Style(style.Gap(6), style.Align(style.Baseline), style.MinWidth(0)).Children(func() {
								ui.Text(e.NameCn).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
								numTextf("#%d", e.ItemID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
							})
							var subParts []string
							if e.ItemLevel > 0 {
								subParts = append(subParts, a.tf("detail.ilvl", "ilvl", strconv.Itoa(e.ItemLevel)))
							}
							if e.EquipLevel > 0 {
								subParts = append(subParts, a.tf("detail.equip_lv", "lv", strconv.Itoa(e.EquipLevel)))
							}
							if e.ClassJobLabel != "" {
								subParts = append(subParts, e.ClassJobLabel)
							}
							if e.SourceSummary != "" {
								subParts = append(subParts, e.SourceSummary)
							}
							if len(subParts) > 0 {
								numText(strings.Join(subParts, " · ")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
							}
						})
					})
					ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						drawPill(a.formatDyeLabel(e.DyeCount), dyePillKind(e.DyeCount))
						ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(t.muted))
					})
				})
				targetID := e.ItemID
				btn.OnClick(func() {
					onJumpItem(targetID)
				})
				a.attachRecordContextMenu(btn, config.RecordKindItem, targetID)
			}
			if showCount < len(entries) {
				ui.Row().Style(style.Width(style.Fill), style.Padding(4, 0, 0, 0), style.Justify(style.Center)).Children(func() {
					kitButton(
						fmt.Sprintf("%s-%s-more-%d", keyPrefix, groupKey, itemID),
						a.tf("detail.show_more_items", "shown", strconv.Itoa(showCount), "total", strconv.Itoa(len(entries))),
						btnOpts{variant: btnOutline, size: btnSizeXs},
					).OnClick(func() {
						a.expandItemListLimit(keyPrefix, groupKey, lim)
					})
				})
			}
		})
	}

	// 同组内条目数超过阈值时支持折叠；「模型完全相同物品」默认展开以便优先查阅
	if len(entries) > itemDetailAutoCollapseLimit && groupKey != "same-exact" {
		stateKey := keyPrefix + ":" + groupKey
		_ = a.getItemListLimit(keyPrefix, itemID, groupKey)
		open := a.itemFoldOpen[stateKey]
		drawCollapsibleDetailSection(
			fmt.Sprintf("%s-fold-%s-%d", keyPrefix, groupKey, itemID),
			title,
			a.tf("common.items_count", "count", strconv.Itoa(len(entries))),
			&open, "", "",
			func() {
				a.itemFoldOpen[stateKey] = open
				a.markContentDirty()
			},
			renderRows,
		)
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			drawPill(title, badgeKind)
			numText(a.tf("common.items_count", "count", strconv.Itoa(len(entries)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
		})
		renderRows()
	})
}

// renderMateriaSection 渲染魔晶石属性与可镶嵌装备品级要求。
func (a *App) renderMateriaSection(m *gamedata.MateriaEffectInfo) {
	if m == nil {
		return
	}
	drawDetailSection(a.t("detail.materia_section"), "", nil, func() {
		kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
			drawMetricSplitCell(a.t("detail.materia_effect"), fmt.Sprintf("%s %+d", m.ParamName, m.Value), false)
			if m.RequiredItemLevel > 0 {
				drawMetricSplitCell(a.t("detail.materia_req_ilvl"), a.tf("detail.materia_req_ilvl_val", "ilvl", strconv.Itoa(m.RequiredItemLevel)), true)
			}
		})
	})
}

// renderWorkshopPartSection 渲染飞空艇/潜水艇配件的装备条件、航行性能与修理信息。
func (a *App) renderWorkshopPartSection(ps *gamedata.CompanyCraftPartStats) {
	if ps == nil {
		return
	}
	t := themeOf()
	title := a.t("detail.airship_part_title")
	if ps.Kind == "submarine" {
		title = a.t("detail.submarine_part_title")
	}
	meta := a.tf("detail.part_cond_meta", "rank", strconv.Itoa(ps.Rank), "comp", strconv.Itoa(ps.Components))
	drawDetailSection(title, meta, nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			stats := []struct {
				label string
				val   int
			}{
				{a.t("detail.part_surveillance"), ps.Surveillance},
				{a.t("detail.part_retrieval"), ps.Retrieval},
				{a.t("detail.part_speed"), ps.Speed},
				{a.t("detail.part_range"), ps.Range},
				{a.t("detail.part_favor"), ps.Favor},
			}
			kitBlock(ui.Row().Style(style.Width(style.Fill), style.Wrap(true)), toneCard).Children(func() {
				for i, st := range stats {
					cell := ui.Column().Style(style.MinWidth(96), style.Grow(1), style.Shrink(1), style.Padding(8, 12), style.Gap(2))
					if i > 0 {
						cell.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
					}
					valCol := t.foreground
					if st.val > 0 {
						valCol = t.infoText
					} else if st.val < 0 {
						valCol = t.dangerText
					}
					valStr := strconv.Itoa(st.val)
					if st.val > 0 {
						valStr = "+" + valStr
					}
					cell.Children(func() {
						ui.Text(st.label).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
						numText(valStr).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(valCol), style.SingleLine(true))
					})
				}
			})
			if ps.RepairMaterials > 0 {
				numText(a.tf("detail.part_repair_mat", "count", strconv.Itoa(ps.RepairMaterials))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
			}
		})
	})
}

// renderOutfitPiecesSection 渲染套装物品（ItemUICategory=112）包含的全部装备件。
func (a *App) renderOutfitPiecesSection(keyPrefix string, contentW float32, pieces []gamedata.ItemLinkRef, onJumpItem func(int)) {
	if len(pieces) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.outfit_pieces_title"), a.tf("common.items_count", "count", strconv.Itoa(len(pieces))), nil, func() {
		renderAlignedCardGrid(keyPrefix+"-outfit-pieces", contentW, len(pieces), 220, 8, 2, func(idx int) {
			p := pieces[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-op-%d", keyPrefix, p.ItemID)).
				Label(a.tf("common.view_item", "name", p.NameCn)).
				Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)))
			btn.Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					a.drawGameIcon(p.IconID, false, 26, t.radius.md)
					ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						ui.Text(p.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
						numTextf("#%d · %s", p.ItemID, a.formatDyeLabel(p.DyeCount)).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
					})
				})
				ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(t.muted))
			})
			targetID := p.ItemID
			btn.OnClick(func() {
				onJumpItem(targetID)
			})
			a.attachRecordContextMenu(btn, config.RecordKindItem, targetID)
		})
	})
}

// renderBelongsToOutfitsSection 渲染单件装备所属的套装幻影化组合及全套部件。
func (a *App) renderBelongsToOutfitsSection(keyPrefix string, selfItemID int, contentW float32, outfits []gamedata.OutfitSetRef, onJumpItem func(int)) {
	if len(outfits) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.belongs_outfit_title"), a.tf("common.items_count", "count", strconv.Itoa(len(outfits))), nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			for oIdx, o := range outfits {
				if oIdx > 0 {
					kitSeparator(false)
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					setBtn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-oset-%d", keyPrefix, o.SetItemID)).
						Label(a.tf("common.view_item", "name", o.SetName)).
						Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)))
					setBtn.Children(func() {
						ui.Row().Style(style.Gap(9), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							a.drawGameIcon(o.SetIconID, false, 28, t.radius.md)
							drawPill(a.t("detail.outfit_set_badge"), pillAccent)
							ui.Text(o.SetName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
							numTextf("#%d", o.SetItemID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
						})
						ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(t.primary))
					})
					setID := o.SetItemID
					setBtn.OnClick(func() {
						onJumpItem(setID)
					})
					a.attachRecordContextMenu(setBtn, config.RecordKindItem, setID)

					if len(o.Pieces) > 0 {
						renderAlignedCardGrid(fmt.Sprintf("%s-oset-pieces-%d", keyPrefix, o.SetItemID), contentW, len(o.Pieces), 210, 6, 3, func(idx int) {
							p := o.Pieces[idx]
							if p.ItemID == selfItemID {
								kitBlock(ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 10), style.Gap(8), style.Align(style.Center)), toneCard).Children(func() {
									a.drawGameIcon(p.IconID, false, 22, t.radius.sm)
									ui.Text(p.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
								})
								return
							}
							pBtn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-oset-%d-p-%d", keyPrefix, o.SetItemID, p.ItemID)).
								Label(a.tf("common.view_item", "name", p.NameCn)).
								Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 10), style.Radius(t.radius.md), style.Gap(8), style.Align(style.Center)))
							pBtn.Children(func() {
								a.drawGameIcon(p.IconID, false, 22, t.radius.sm)
								ui.Text(p.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true), style.Shrink(1))
							})
							pid := p.ItemID
							pBtn.OnClick(func() {
								onJumpItem(pid)
							})
							a.attachRecordContextMenu(pBtn, config.RecordKindItem, pid)
						})
					}
				})
			}
		})
	})
}

// renderPaintingSection 渲染家具挂画的高清图鉴预览。
func (a *App) renderPaintingSection(paintingImageID int) {
	if paintingImageID <= 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.painting_title"), fmt.Sprintf("#%06d", paintingImageID), nil, func() {
		sig := a.bitmaps.GetIconSignal(a.service, a.win, paintingImageID, false)
		kitBlock(ui.Box().Style(style.Width(280), style.Height(210), style.Padding(8), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)), toneCard).Children(func() {
			if sig != nil {
				ui.DynamicOn(sig.Get, func(bmp *ui.Bitmap) {
					if bmp != nil {
						ui.Image(bmp).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
					} else {
						ui.Text(a.t("detail.painting_loading")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					}
				})
			}
		})
	})
}

// renderOrnamentSection 渲染时尚配饰的名称、图标与说明。
func (a *App) renderOrnamentSection(o *gamedata.OrnamentDetailInfo) {
	if o == nil {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.ornament_title"), fmt.Sprintf("#%d", o.ID), nil, func() {
		kitBlock(ui.Row().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(12), style.Align(style.Start)), toneCard).Children(func() {
			if o.IconID > 0 {
				a.drawGameIcon(o.IconID, false, 44, t.radius.lg)
			}
			ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				ui.Text(o.Name).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground))
				if o.Description != "" {
					ui.Text(o.Description).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
				}
			})
		})
	})
}

// renderFacewearSection 渲染面部配饰解锁的全部款式与配色列表。
func (a *App) renderFacewearSection(keyPrefix string, contentW float32, fw *gamedata.FacewearDetailInfo) {
	if fw == nil || len(fw.Variants) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.facewear_title"), a.tf("common.items_count", "count", strconv.Itoa(len(fw.Variants))), nil, func() {
		renderAlignedCardGrid(keyPrefix+"-facewear-grid", contentW, len(fw.Variants), 210, 8, 3, func(idx int) {
			v := fw.Variants[idx]
			kitBlock(ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(8, 10), style.Gap(9), style.Align(style.Center)), toneCard).Children(func() {
				if v.IconID > 0 {
					a.drawGameIcon(v.IconID, false, 32, t.radius.md)
				}
				ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					ui.Text(v.Name).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
					if v.Description != "" {
						ui.Text(v.Description).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
					}
				})
			})
		})
	})
}

// renderCompanyCraftRecipesSection 渲染物品作为部队合建成品的汇总材料清单。
func (a *App) renderCompanyCraftRecipesSection(keyPrefix string, contentW float32, list []gamedata.CompanyCraftRecipeDetail, onJumpItem func(int)) {
	if len(list) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("detail.fc_craft_title"), a.tf("common.items_count", "count", strconv.Itoa(len(list))), nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			for idx, rec := range list {
				if idx > 0 {
					kitSeparator(false)
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
						if rec.CategoryName != "" {
							drawPill(rec.CategoryName, pillAccent)
						}
						if rec.DraftName != "" {
							drawPill(a.tf("detail.fc_draft_req", "name", rec.DraftName), pillWarning)
						}
						numText(a.tf("detail.fc_parts_count", "count", strconv.Itoa(rec.TotalParts))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					})
					renderAlignedCardGrid(fmt.Sprintf("%s-fc-mat-%d", keyPrefix, rec.SequenceID), contentW, len(rec.Materials), 210, 6, 3, func(mIdx int) {
						m := rec.Materials[mIdx]
						btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-fcm-%d-%d", keyPrefix, rec.SequenceID, m.ItemID)).
							Label(a.tf("common.view_item", "name", m.NameCn)).
							Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 10), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)))
						btn.Children(func() {
							ui.Row().Style(style.Gap(7), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
								a.drawGameIcon(m.IconID, false, 22, t.radius.sm)
								ui.Text(m.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
							})
							numTextf("×%d", m.Amount).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.NoShrink(true))
						})
						mid := m.ItemID
						btn.OnClick(func() {
							onJumpItem(mid)
						})
						a.attachRecordContextMenu(btn, config.RecordKindItem, mid)
					})
				})
			}
		})
	})
}

// renderUsedInCompanyCraftsSection 渲染物品作为素材参与的部队合建成品列表。
func (a *App) renderUsedInCompanyCraftsSection(keyPrefix string, itemID int, contentW float32, list []gamedata.UsedInCompanyCraftItem, onJumpItem func(int)) {
	if len(list) == 0 {
		return
	}
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "used-fc", a.t("detail.used_fc_craft_title"), a.tf("common.items_count", "count", strconv.Itoa(len(list))), len(list), func() {
		renderAlignedCardGrid(keyPrefix+"-used-fc-grid", contentW, len(list), 220, 6, 3, func(idx int) {
			u := list[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-ufc-%d", keyPrefix, u.SequenceID)).
				Label(a.tf("common.view_item", "name", u.ResultNameCn)).
				Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)))
			btn.Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					a.drawGameIcon(u.ResultIconID, false, 26, t.radius.md)
					ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						ui.Text(u.ResultNameCn).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
						if u.CategoryName != "" {
							ui.Text(u.CategoryName).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
						}
					})
				})
				numTextf("×%d", u.Amount).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.NoShrink(true))
			})
			rid := u.ResultItemID
			btn.OnClick(func() {
				onJumpItem(rid)
			})
			a.attachRecordContextMenu(btn, config.RecordKindItem, rid)
		})
	})
}

// renderUsedInCompanyDraftsSection 渲染物品用于绘制部队合建图纸及对应解锁成品。
func (a *App) renderUsedInCompanyDraftsSection(keyPrefix string, itemID int, list []gamedata.CompanyCraftDraftUnlock, onJumpItem func(int)) {
	if len(list) == 0 {
		return
	}
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "used-fc-draft", a.t("detail.used_fc_draft_title"), a.tf("common.items_count", "count", strconv.Itoa(len(list))), len(list), func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for idx, d := range list {
				if idx > 0 {
					kitSeparator(false)
				}
				ui.Column().Key(fmt.Sprintf("%s-fcd-%d", keyPrefix, d.DraftID)).Style(style.Width(style.Fill), style.Padding(9, 2), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
						if d.CategoryName != "" {
							drawPill(d.CategoryName, pillNeutral)
						}
						ui.Text(d.DraftName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
					})
					if len(d.Materials) > 0 {
						ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							ui.Text(a.t("detail.fc_draft_mats")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
							for _, m := range d.Materials {
								btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-fcdm-%d-%d", keyPrefix, d.DraftID, m.ItemID)).
									Label(a.tf("common.view_item", "name", m.NameCn)).
									Style(style.Padding(2, 7), style.Radius(t.radius.md), style.Gap(5), style.Align(style.Center)))
								btn.Children(func() {
									a.drawGameIcon(m.IconID, false, 16, t.radius.xs)
									ui.Text(m.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true))
									numTextf("×%d", m.Amount).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
								})
								mid := m.ItemID
								btn.OnClick(func() { onJumpItem(mid) })
								a.attachRecordContextMenu(btn, config.RecordKindItem, mid)
							}
						})
					}
					if len(d.UnlockItems) > 0 {
						ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							ui.Text(a.t("detail.fc_draft_unlocks")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
							for _, u := range d.UnlockItems {
								btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-fcdu-%d-%d", keyPrefix, d.DraftID, u.ItemID)).
									Label(a.tf("common.view_item", "name", u.NameCn)).
									Style(style.Padding(2, 7), style.Radius(t.radius.md), style.Gap(5), style.Align(style.Center)))
								btn.Children(func() {
									a.drawGameIcon(u.IconID, false, 16, t.radius.xs)
									ui.Text(u.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true))
								})
								uid := u.ItemID
								btn.OnClick(func() { onJumpItem(uid) })
								a.attachRecordContextMenu(btn, config.RecordKindItem, uid)
							}
						})
					}
				})
			}
		})
	})
}

// renderUsedInShopsSection 渲染本物品作为兑换货币/素材可在特殊商店换取的物品列表。
func (a *App) renderUsedInShopsSection(keyPrefix string, itemID int, itemName string, uses []gamedata.ShopExchangeUse, onJumpItem func(int)) {
	if len(uses) == 0 {
		return
	}
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "used-shops", a.t("detail.used_exchange_title"), a.tf("common.items_count", "count", strconv.Itoa(len(uses))), len(uses), func() {
		lim := a.getItemListLimit(keyPrefix, itemID, "used-shops")
		showCount := min(len(uses), lim)
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for idx := 0; idx < showCount; idx++ {
				u := uses[idx]
				if idx > 0 {
					kitSeparator(false)
				}
				ui.Column().Key(fmt.Sprintf("%s-ushop-%d-%d", keyPrefix, u.ReceiveItemID, idx)).Style(style.Width(style.Fill), style.Padding(9, 2), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
						// 左侧：可换取的目标物品（可点击跳转）
						recvBtn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-ushop-recv-%d-%d", keyPrefix, u.ReceiveItemID, idx)).
							Label(a.tf("common.view_item", "name", u.ReceiveNameCn)).
							Style(style.Padding(4, 9), style.Radius(t.radius.md), style.Gap(7), style.Align(style.Center)))
						recvBtn.Children(func() {
							a.drawGameIcon(u.ReceiveIconID, u.ReceiveHQ, 22, t.radius.sm)
							ui.Text(u.ReceiveNameCn).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
							if u.ReceiveAmount > 1 {
								numTextf("×%d", u.ReceiveAmount).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
							}
							if u.ReceiveHQ {
								drawPill(a.t("common.hq"), pillWarning)
							}
						})
						recvID := u.ReceiveItemID
						recvBtn.OnClick(func() {
							onJumpItem(recvID)
						})
						a.attachRecordContextMenu(recvBtn, config.RecordKindItem, recvID)

						// 右侧：本次兑换全部所需消耗
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							for cIdx, c := range u.Costs {
								if c.ItemID == itemID || c.ItemID <= 1 || c.ItemID >= 100000 {
									ui.Row().Style(style.Padding(2, 4), style.Gap(4), style.Align(style.Center)).Children(func() {
										if c.IconID > 0 {
											a.drawGameIcon(c.IconID, false, 16, t.radius.xs)
										}
										ui.Text(c.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true))
										numTextf("×%s", formatInt(c.Amount)).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
									})
									continue
								}
								cBtn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-ushop-cost-%d-%d-%d", keyPrefix, u.ReceiveItemID, idx, cIdx)).
									Label(a.tf("common.view_item", "name", c.NameCn)).
									Style(style.Padding(2, 7), style.Radius(t.radius.md), style.Gap(4), style.Align(style.Center)))
								cBtn.Children(func() {
									if c.IconID > 0 {
										a.drawGameIcon(c.IconID, false, 16, t.radius.xs)
									}
									ui.Text(c.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true))
									numTextf("×%s", formatInt(c.Amount)).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
								})
								cid := c.ItemID
								cBtn.OnClick(func() {
									onJumpItem(cid)
								})
								a.attachRecordContextMenu(cBtn, config.RecordKindItem, cid)
							}
						})
					})

					if len(u.NPCs) > 0 {
						a.renderVendorNpcChips(fmt.Sprintf("%s-ushop-npc-%d-%d", keyPrefix, u.ReceiveItemID, idx), fmt.Sprintf("%s · %s", u.ShopName, itemName), "", u.NPCs)
					}
				})
			}
			if showCount < len(uses) {
				ui.Row().Style(style.Width(style.Fill), style.Padding(8, 0, 0, 0), style.Justify(style.Center)).Children(func() {
					kitButton(
						fmt.Sprintf("%s-ushop-more-%d", keyPrefix, itemID),
						a.tf("detail.show_more_items", "shown", strconv.Itoa(showCount), "total", strconv.Itoa(len(uses))),
						btnOpts{variant: btnOutline, size: btnSizeXs},
					).OnClick(func() {
						a.expandItemListLimit(keyPrefix, "used-shops", lim)
					})
				})
			}
		})
	})
}
