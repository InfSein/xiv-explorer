package uiapp

import (
	"slices"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 物品详情页所有支持自定义排序的模块稳定标识。
const (
	itemSecEquipStats         = "equip_stats"
	itemSecEquipAttrs         = "equip_attrs"
	itemSecConsumable         = "consumable"
	itemSecMateria            = "materia"
	itemSecWorkshopPart       = "workshop_part"
	itemSecPainting           = "painting"
	itemSecOrnament           = "ornament"
	itemSecFacewear           = "facewear"
	itemSecOutfitPieces       = "outfit_pieces"
	itemSecUnlocks            = "unlocks"
	itemSecCollectableTurnIns = "collectable_turnins"
	itemSecCollectableRewards = "collectable_rewards"
	itemSecAchievements       = "achievements"
	itemSecQuests             = "quests"
	itemSecLeveTurnIns        = "leve_turnins"
	itemSecLeveRewards        = "leve_rewards"
	itemSecShops              = "shops"
	itemSecRecipes            = "recipes"
	itemSecFCCraft            = "fc_craft"
	itemSecGathering          = "gathering"
	itemSecRetainer           = "retainer"
	itemSecUsedInRecipes      = "used_in_recipes"
	itemSecUsedInFCCraft      = "used_in_fc_craft"
	itemSecUsedInFCDraft      = "used_in_fc_draft"
	itemSecUsedInShops        = "used_in_shops"
	itemSecBelongsOutfits     = "belongs_outfits"
	itemSecSameModels         = "same_models"
	itemSecModelPreview       = "model_preview"
)

type itemDetailSectionDef struct {
	id       string
	labelKey string
	present  func(item *gamedata.ItemDetail) bool
}

var itemDetailSectionDefs = []itemDetailSectionDef{
	{itemSecEquipStats, "detail.order_sec.equip_stats", func(it *gamedata.ItemDetail) bool { return it.EquipmentStats != nil }},
	{itemSecEquipAttrs, "detail.order_sec.equip_attrs", func(it *gamedata.ItemDetail) bool { return it.EquipmentAttributes != nil }},
	{itemSecConsumable, "detail.order_sec.consumable", func(it *gamedata.ItemDetail) bool { return it.ConsumableEffect != nil }},
	{itemSecMateria, "detail.order_sec.materia", func(it *gamedata.ItemDetail) bool { return it.MateriaEffect != nil }},
	{itemSecWorkshopPart, "detail.order_sec.workshop_part", func(it *gamedata.ItemDetail) bool { return it.WorkshopPartStats != nil }},
	{itemSecPainting, "detail.order_sec.painting", func(it *gamedata.ItemDetail) bool { return it.PaintingImageID > 0 }},
	{itemSecOrnament, "detail.order_sec.ornament", func(it *gamedata.ItemDetail) bool { return it.OrnamentInfo != nil }},
	{itemSecFacewear, "detail.order_sec.facewear", func(it *gamedata.ItemDetail) bool { return it.FacewearInfo != nil }},
	{itemSecOutfitPieces, "detail.order_sec.outfit_pieces", func(it *gamedata.ItemDetail) bool { return len(it.OutfitPieces) > 0 }},
	{itemSecUnlocks, "detail.order_sec.unlocks", func(it *gamedata.ItemDetail) bool {
		return it.UnlocksMountID > 0 || it.UnlocksCompanionID > 0 || it.UnlocksTripleTriadCardID > 0 || it.UnlocksOrchestrionID > 0
	}},
	{itemSecCollectableTurnIns, "detail.order_sec.collectable_turnins", func(it *gamedata.ItemDetail) bool { return len(it.CollectableTurnIns) > 0 }},
	{itemSecCollectableRewards, "detail.order_sec.collectable_rewards", func(it *gamedata.ItemDetail) bool { return len(it.CollectableRewards) > 0 }},
	{itemSecAchievements, "detail.order_sec.achievements", func(it *gamedata.ItemDetail) bool { return len(it.RewardedFromAchievements) > 0 }},
	{itemSecQuests, "detail.order_sec.quests", func(it *gamedata.ItemDetail) bool { return len(it.RewardedFromQuests) > 0 }},
	{itemSecLeveTurnIns, "detail.order_sec.leve_turnins", func(it *gamedata.ItemDetail) bool { return len(it.TurnInForLeves) > 0 }},
	{itemSecLeveRewards, "detail.order_sec.leve_rewards", func(it *gamedata.ItemDetail) bool { return len(it.RewardedFromLeves) > 0 }},
	{itemSecShops, "detail.order_sec.shops", func(it *gamedata.ItemDetail) bool { return len(it.Shops) > 0 }},
	{itemSecRecipes, "detail.order_sec.recipes", func(it *gamedata.ItemDetail) bool { return len(it.Recipes) > 0 }},
	{itemSecFCCraft, "detail.order_sec.fc_craft", func(it *gamedata.ItemDetail) bool { return len(it.CompanyCraftRecipes) > 0 }},
	{itemSecGathering, "detail.order_sec.gathering", func(it *gamedata.ItemDetail) bool {
		return len(it.Gathering.Nodes) > 0 || len(it.Gathering.FishingSpots) > 0 || len(it.Gathering.Spearfishing) > 0
	}},
	{itemSecRetainer, "detail.order_sec.retainer", func(it *gamedata.ItemDetail) bool { return len(it.RetainerVentures) > 0 }},
	{itemSecUsedInRecipes, "detail.order_sec.used_in_recipes", func(it *gamedata.ItemDetail) bool { return len(it.UsedInRecipes) > 0 }},
	{itemSecUsedInFCCraft, "detail.order_sec.used_in_fc_craft", func(it *gamedata.ItemDetail) bool { return len(it.UsedInCompanyCrafts) > 0 }},
	{itemSecUsedInFCDraft, "detail.order_sec.used_in_fc_draft", func(it *gamedata.ItemDetail) bool { return len(it.UsedInCompanyDrafts) > 0 }},
	{itemSecUsedInShops, "detail.order_sec.used_in_shops", func(it *gamedata.ItemDetail) bool { return len(it.UsedInShops) > 0 }},
	{itemSecBelongsOutfits, "detail.order_sec.belongs_outfits", func(it *gamedata.ItemDetail) bool { return len(it.BelongsToOutfits) > 0 }},
	{itemSecSameModels, "detail.order_sec.same_models", func(it *gamedata.ItemDetail) bool {
		return it.SameModels != nil && (len(it.SameModels.ExactSame) > 0 || len(it.SameModels.SubSame) > 0 || len(it.SameModels.BaseSame) > 0)
	}},
	{itemSecModelPreview, "detail.order_sec.model_preview", func(it *gamedata.ItemDetail) bool { return it.ModelSpec != nil }},
}

var itemDetailSectionDefByID = func() map[string]itemDetailSectionDef {
	m := make(map[string]itemDetailSectionDef, len(itemDetailSectionDefs))
	for _, d := range itemDetailSectionDefs {
		m[d.id] = d
	}
	return m
}()

// defaultItemDetailSectionOrder 返回物品详情各模块的默认排列顺序副本。
func defaultItemDetailSectionOrder() []string {
	out := make([]string, len(itemDetailSectionDefs))
	for i, d := range itemDetailSectionDefs {
		out[i] = d.id
	}
	return out
}

// normalizeItemDetailSectionOrder 校验并归一化用户保存的模块顺序：过滤未知与重复项，并将缺失的新增模块按默认顺序补齐。
func normalizeItemDetailSectionOrder(saved []string) []string {
	out := make([]string, 0, len(itemDetailSectionDefs))
	seen := make(map[string]bool, len(itemDetailSectionDefs))
	for _, id := range saved {
		if _, ok := itemDetailSectionDefByID[id]; !ok || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, d := range itemDetailSectionDefs {
		if !seen[d.id] {
			seen[d.id] = true
			out = append(out, d.id)
		}
	}
	return out
}

func (a *App) itemDetailSectionOrder() []string {
	return normalizeItemDetailSectionOrder(a.cfg.ItemDetailSectionOrder)
}

func (a *App) isDefaultItemDetailSectionOrder() bool {
	return slices.Equal(a.itemDetailSectionOrder(), defaultItemDetailSectionOrder())
}

func (a *App) saveItemDetailSectionOrder(order []string) {
	norm := normalizeItemDetailSectionOrder(order)
	if slices.Equal(norm, defaultItemDetailSectionOrder()) {
		a.cfg.ItemDetailSectionOrder = nil
	} else {
		a.cfg.ItemDetailSectionOrder = norm
	}
	if a.dataDir != "" {
		_ = config.SaveAppConfig(a.dataDir, a.cfg)
	}
	a.markContentDirty()
	a.markModalDirty()
}

// reorderItemDetailSection 将指定索引的模块拖拽移动到目标索引位置并持久化。
func (a *App) reorderItemDetailSection(fromIdx, toIdx int) bool {
	order := a.itemDetailSectionOrder()
	if fromIdx < 0 || fromIdx >= len(order) || toIdx < 0 || toIdx >= len(order) || fromIdx == toIdx {
		return false
	}
	moved := order[fromIdx]
	next := make([]string, 0, len(order))
	if fromIdx < toIdx {
		next = append(next, order[:fromIdx]...)
		next = append(next, order[fromIdx+1:toIdx+1]...)
		next = append(next, moved)
		next = append(next, order[toIdx+1:]...)
	} else {
		next = append(next, order[:toIdx]...)
		next = append(next, moved)
		next = append(next, order[toIdx:fromIdx]...)
		next = append(next, order[fromIdx+1:]...)
	}
	a.saveItemDetailSectionOrder(next)
	return true
}

func (a *App) resetItemDetailSectionOrder() {
	a.saveItemDetailSectionOrder(nil)
}

func (a *App) openItemOrderModal(activeItem *gamedata.ItemDetail) {
	a.itemOrderModalOpen = true
	a.itemOrderContextItem = activeItem
	a.markModalDirty()
}

func (a *App) closeItemOrderModal() {
	a.itemOrderModalOpen = false
	a.itemOrderContextItem = nil
	a.markModalDirty()
}

const (
	itemOrderPadY    float32 = 10
	itemOrderRowH    float32 = 34
	itemOrderRowGap  float32 = 4
	itemOrderRowStep float32 = itemOrderRowH + itemOrderRowGap
)

// renderItemDetailOrderModal 渲染物品详情模块拖拽排序弹窗，支持直接按住上下拖拽、边缘自动滚屏与恢复默认。
func (a *App) renderItemDetailOrderModal() {
	if !a.itemOrderModalOpen {
		return
	}
	t := themeOf()
	order := a.itemDetailSectionOrder()
	isDefault := a.isDefaultItemDetailSectionOrder()
	activeItem := a.itemOrderContextItem
	if activeItem == nil {
		activeItem = a.selectedDetail
	}

	// 拖拽过程中的交互态完全由局部 Signal 驱动，避免重建节点导致指针捕获中断
	dragIdxSig := ui.NewSignal(-1)
	targetIdxSig := ui.NewSignal(-1)
	hoverIdxSig := ui.NewSignal(-1)

	a.kitDialogBase(func() {
		a.closeItemOrderModal()
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(t.scrim))
		applyOverlaySurface(panel.Style(style.Width(480), style.Radius(t.radius.x2l), style.Overflow(style.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(style.Width(style.Fill), style.Padding(16, 20, 12, 20), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Start), style.Gap(12), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Column().Style(style.Gap(3), style.Grow(1), style.Shrink(1)).Children(func() {
				ui.Text(a.t("detail.order_modal_title")).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground))
				ui.Text(a.t("detail.order_modal_desc")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
			})
			kitIconButton("item-order-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
				a.closeItemOrderModal()
			})
		})

		// 可滚动拖拽排序列表
		if a.itemOrderScroll == nil {
			a.itemOrderScroll = ui.NewScrollState()
		}
		sv := ui.ScrollView().Key("item-order-scroll").TrackScroll(a.itemOrderScroll).Style(style.Width(style.Fill), style.MaxHeight(420))
		sv.Children(func() {
			listBox := ui.Column().Key("item-order-list").Style(
				style.Width(style.Fill),
				style.Padding(itemOrderPadY, 16),
				style.Gap(itemOrderRowGap),
				style.Dynamic(func() style.Attr {
					if dragIdxSig.Get() >= 0 {
						return style.Cursor(style.CursorGrabbing)
					}
					return style.Cursor(style.CursorGrab)
				}),
			)

			// 根据指针窗口坐标 + 当前滚动偏移计算精确命中行索引
			rowIndexAtWindowY := func(winY float32) int {
				svRect := sv.Bounds()
				contentY := winY - svRect.Y + a.itemOrderScroll.Y() - itemOrderPadY
				idx := int(contentY / itemOrderRowStep)
				if idx < 0 {
					return 0
				}
				if idx >= len(order) {
					return len(order) - 1
				}
				return idx
			}

			listBox.OnHover(func(in bool) {
				if !in && dragIdxSig.Peek() < 0 {
					hoverIdxSig.Set(-1)
				}
			})

			listBox.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 || len(order) == 0 {
						return
					}
					idx := rowIndexAtWindowY(ev.Window.Y)
					dragIdxSig.Set(idx)
					targetIdxSig.Set(idx)

				case ui.PointerMove:
					dragIdx := dragIdxSig.Peek()
					if dragIdx < 0 {
						hoverIdxSig.Set(rowIndexAtWindowY(ev.Window.Y))
						return
					}
					// 拖拽至滚动区域上下边缘时自动平滑滚屏，方便跨屏拖拽长列表
					svRect := sv.Bounds()
					const edgeZone float32 = 42
					const scrollStep float32 = 16
					if svRect.H > 0 {
						curScroll := a.itemOrderScroll.Y()
						if ev.Window.Y < svRect.Y+edgeZone && curScroll > 0 {
							a.itemOrderScroll.ScrollTo(0, max(0, curScroll-scrollStep))
						} else if ev.Window.Y > svRect.Y+svRect.H-edgeZone {
							maxY := a.itemOrderScroll.MaxY()
							if curScroll < maxY {
								a.itemOrderScroll.ScrollTo(0, min(maxY, curScroll+scrollStep))
							}
						}
					}
					targetIdxSig.Set(rowIndexAtWindowY(ev.Window.Y))

				case ui.PointerRelease:
					fromIdx := dragIdxSig.Peek()
					toIdx := targetIdxSig.Peek()
					dragIdxSig.Set(-1)
					targetIdxSig.Set(-1)
					if fromIdx >= 0 && toIdx >= 0 && fromIdx != toIdx {
						a.reorderItemDetailSection(fromIdx, toIdx)
					}

				case ui.PointerCancel:
					dragIdxSig.Set(-1)
					targetIdxSig.Set(-1)
				}
			})

			// 在拖拽目标落点位置绘制主色插入指示线（带左侧定位圆点），拖拽过程零布局抖动
			indicatorCol := t.primary
			listBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
				d := dragIdxSig.Peek()
				tgt := targetIdxSig.Peek()
				if d < 0 || tgt < 0 || d == tgt {
					return
				}
				lineIdx := tgt
				if tgt > d {
					lineIdx = tgt + 1
				}
				lineY := r.Y + itemOrderPadY + float32(lineIdx)*itemOrderRowStep - itemOrderRowGap/2
				p.Fill(ui.Rect{X: r.X + 16, Y: lineY - 3, W: 6, H: 6}, indicatorCol, 3)
				p.Fill(ui.Rect{X: r.X + 20, Y: lineY - 1, W: max(0, r.W-36), H: 2}, indicatorCol, 1)
			})
			ui.Effect(func() {
				_ = dragIdxSig.Get()
				_ = targetIdxSig.Get()
				listBox.Repaint()
			})

			listBox.Children(func() {
				for idx, secID := range order {
					def, ok := itemDetailSectionDefByID[secID]
					if !ok {
						continue
					}
					rowIdx := idx
					present := activeItem != nil && def.present != nil && def.present(activeItem)
					secTitle := a.t(def.labelKey)

					baseBg := t.card
					if present {
						baseBg = t.tint(0.9)
					}
					dragBg := t.primary.Alpha(0.10)
					hoverBg := t.tint(1.35)

					row := ui.Row().Key("item-order-row-"+secID).Style(
						style.Width(style.Fill),
						style.Height(itemOrderRowH),
						style.Padding(0, 10),
						style.Radius(t.radius.md),
						style.BorderWidth(hairline),
						style.Justify(style.SpaceBetween),
						style.Align(style.Center),
						style.Gap(8),
						style.Dynamic(func() style.Attr {
							d := dragIdxSig.Get()
							if d == rowIdx {
								return style.Of(
									style.Background(dragBg),
									style.BorderColor(t.primary),
								)
							}
							if d < 0 && hoverIdxSig.Get() == rowIdx {
								return style.Of(
									style.Background(hoverBg),
									style.BorderColor(t.border),
								)
							}
							return style.Of(
								style.Background(baseBg),
								style.BorderColor(t.border),
							)
						}),
					)

					row.Children(func() {
						ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							ui.Icon(icoGripVertical).Style(
								style.Width(14), style.Height(14), style.NoShrink(true),
								style.Dynamic(func() style.Attr {
									if dragIdxSig.Get() == rowIdx {
										return style.TextColor(t.primary)
									}
									return style.TextColor(t.muted)
								}),
							)
							numTextf("%02d", rowIdx+1).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.Width(20), style.NoShrink(true))
							ui.Text(secTitle).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
							if present {
								drawPill(a.t("detail.order_present_badge"), pillAccent)
							}
						})
					})
				}
			})
		})

		// 底部操作栏：恢复默认 + 完成
		ui.Row().Style(style.Width(style.Fill), style.Padding(12, 20), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			kitButton("item-order-reset", a.t("detail.order_reset_btn"), btnOpts{
				variant:  btnOutline,
				size:     btnSizeSm,
				icon:     icoRefresh,
				disabled: isDefault,
			}).OnClick(func() {
				a.resetItemDetailSectionOrder()
			})
			kitButton("item-order-done", a.t("common.done"), btnOpts{
				variant: btnDefault,
				size:    btnSizeSm,
			}).OnClick(func() {
				a.closeItemOrderModal()
			})
		})
	})
}
