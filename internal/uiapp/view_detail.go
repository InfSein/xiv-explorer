package uiapp

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type itemDetailPaneOpts struct {
	keyPrefix       string
	showOpenInMain  bool
	detail          *gamedata.ItemDetail
	activeRecipeIdx *int
	scroll          *ui.ScrollState
	onJumpItem      func(int)
	onJumpQuest     func(int)
	onJumpLeve      func(int)
}

// renderItemDetailPane 渲染右侧详情阅读面板（扁平百科式排版：顶部分隔节标题 + 零嵌套卡片 + 克制语义标注）。
func (a *App) renderItemDetailPane() {
	a.renderItemDetailWithOpts(itemDetailPaneOpts{
		keyPrefix:       "wb-item",
		detail:          a.selectedDetail,
		activeRecipeIdx: &a.activeRecipeIdx,
		scroll:          a.detailScroll,
		onJumpItem:      a.jumpToItem,
		onJumpQuest:     a.inspectQuestFromOtherTab,
		onJumpLeve:      a.inspectLeveFromOtherTab,
	})
}

func (a *App) renderItemDetailWithOpts(opts itemDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Grow(1), style.Shrink(1), style.Height(style.Fill)).Children(func() {
		item := opts.detail
		if item == nil {
			kitEmpty(icoPackage, a.t("detail.empty_title"), a.t("detail.empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.jumpToItem
		}
		onJumpQuest := opts.onJumpQuest
		if onJumpQuest == nil {
			onJumpQuest = a.inspectQuestFromOtherTab
		}
		onJumpLeve := opts.onJumpLeve
		if onJumpLeve == nil {
			onJumpLeve = a.inspectLeveFromOtherTab
		}
		activeRecipeIdx := opts.activeRecipeIdx
		if activeRecipeIdx == nil {
			activeRecipeIdx = &a.activeRecipeIdx
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.detailScroll
		}

		isHQ := item.CanBeHQ && a.showHQ

		// 顶部工具条：常驻物品 ID 与基本信息 / 跳转主页面 + 收藏按钮
		ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 16), style.Gap(10), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Overflow(style.ClipX)).Children(func() {
				numText(a.tf("detail.item_id", "id", fmt.Sprintf("%d", item.ID))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_items"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectItemFromOtherTab(item.ID)
						a.markDirty()
					})
				}
				if item.CategoryName != "" {
					ui.Text("·").Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
					ui.Text(item.CategoryName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Shrink(1))
				}
				if item.ItemLevel > 0 {
					numText("· "+a.tf("detail.ilvl", "ilvl", fmt.Sprintf("%d", item.ItemLevel))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				orderBtn := kitButton(opts.keyPrefix+"-order-btn", a.t("detail.custom_order_btn"), btnOpts{
					variant: btnOutline,
					size:    btnSizeSm,
					icon:    icoSortOrder,
				})
				orderBtn.OnClick(func() {
					a.openItemOrderModal(item)
				})
				ui.Box().Style(style.Width(hairline), style.Height(16), style.Background(t.border), style.NoShrink(true))
				fav := a.isFavorite(config.RecordKindItem, item.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindItem, item.ID)
					a.markDirty()
				})
			})
		})

		// 主详情滚动阅读区
		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(20, 24, 32, 24)).Children(func() {
				contentCol := ui.Column().Key(opts.keyPrefix+"-content").Style(style.Width(style.Fill), style.MaxWidth(880), style.Gap(20))
				contentW := contentCol.Bounds().W
				contentCol.Children(func() {
					hasRecipes := len(item.Recipes) > 0
					hasUsedIn := len(item.UsedInRecipes) > 0
					hasFCCraft := len(item.CompanyCraftRecipes) > 0
					hasUsedFC := len(item.UsedInCompanyCrafts) > 0
					hasUsedFCDraft := len(item.UsedInCompanyDrafts) > 0
					hasGather := len(item.Gathering.Nodes) > 0 || len(item.Gathering.FishingSpots) > 0 || len(item.Gathering.Spearfishing) > 0
					hasShops := len(item.Shops) > 0
					hasUsedShops := len(item.UsedInShops) > 0
					hasRetainer := len(item.RetainerVentures) > 0
					hasColTurnIn := len(item.CollectableTurnIns) > 0
					hasColReward := len(item.CollectableRewards) > 0
					hasQuestSrc := len(item.RewardedFromQuests) > 0
					hasLeveTurnIn := len(item.TurnInForLeves) > 0
					hasLeveReward := len(item.RewardedFromLeves) > 0
					hasAch := len(item.RewardedFromAchievements) > 0
					hasSameModels := item.SameModels != nil && (len(item.SameModels.ExactSame) > 0 || len(item.SameModels.SubSame) > 0 || len(item.SameModels.BaseSame) > 0)

					a.renderDetailHero(opts.keyPrefix, item, isHQ, hasAch)

					needNoSource := !hasShops && !hasRecipes && !hasFCCraft && !hasUsedIn && !hasUsedFC && !hasUsedFCDraft && !hasUsedShops && !hasGather && !hasRetainer && !hasAch &&
						!hasColTurnIn && !hasColReward && !hasQuestSrc && !hasLeveTurnIn && !hasLeveReward && len(item.OutfitPieces) == 0
					noSourceRendered := false
					renderNoSource := func() {
						if !needNoSource || noSourceRendered {
							return
						}
						noSourceRendered = true
						ui.Row().Style(style.Width(style.Fill), style.Padding(16, 0, 0, 0), style.Gap(8), style.Align(style.Center), style.BorderColor(t.border), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
							ui.Icon(icoInfo).Style(style.Width(iconSm), style.Height(iconSm), style.NoShrink(true), style.TextColor(t.muted))
							ui.Text(a.t("detail.no_source")).
								Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.Grow(1), style.Shrink(1))
						})
					}

					order := a.itemDetailSectionOrder()
					for idx, secID := range order {
						switch secID {
						case itemSecEquipStats:
							if item.EquipmentStats != nil {
								a.renderEquipmentStatsSection(opts.keyPrefix, item.ID, contentW, item.EquipmentStats, item.CanBeHQ, isHQ)
							}
						case itemSecEquipAttrs:
							if item.EquipmentAttributes != nil {
								a.renderEquipmentAttrsSection(item.EquipmentAttributes)
							}
						case itemSecConsumable:
							if item.ConsumableEffect != nil {
								a.renderConsumableSection(opts.keyPrefix, contentW, item, isHQ)
							}
						case itemSecMateria:
							if item.MateriaEffect != nil {
								a.renderMateriaSection(item.MateriaEffect)
							}
						case itemSecWorkshopPart:
							if item.WorkshopPartStats != nil {
								a.renderWorkshopPartSection(item.WorkshopPartStats)
							}
						case itemSecPainting:
							if item.PaintingImageID > 0 {
								a.renderPaintingSection(item.PaintingImageID)
							}
						case itemSecOrnament:
							if item.OrnamentInfo != nil {
								a.renderOrnamentSection(item.OrnamentInfo)
							}
						case itemSecFacewear:
							if item.FacewearInfo != nil {
								a.renderFacewearSection(opts.keyPrefix, contentW, item.FacewearInfo)
							}
						case itemSecOutfitPieces:
							if len(item.OutfitPieces) > 0 {
								a.renderOutfitPiecesSection(opts.keyPrefix, contentW, item.OutfitPieces, onJumpItem)
							}
						case itemSecUnlocks:
							if item.UnlocksMountID > 0 || item.UnlocksCompanionID > 0 || item.UnlocksTripleTriadCardID > 0 || item.UnlocksOrchestrionID > 0 {
								a.renderItemUnlocksSection(opts.keyPrefix, item)
							}
						case itemSecCollectableTurnIns:
							if hasColTurnIn {
								a.renderCollectableTurnInsSection(opts.keyPrefix, item.ID, item.NameCn, item.CollectableTurnIns, onJumpItem)
							}
						case itemSecCollectableRewards:
							if hasColReward {
								a.renderCollectableRewardsSection(opts.keyPrefix, item.ID, contentW, item.NameCn, item.CollectableRewards, onJumpItem)
							}
						case itemSecAchievements:
							if hasAch {
								a.renderRewardAchievementsSection(opts.keyPrefix, item.ID, item.RewardedFromAchievements)
							}
						case itemSecQuests:
							if hasQuestSrc {
								a.renderQuestSourcesSection(opts.keyPrefix, item.ID, contentW, item.RewardedFromQuests, onJumpQuest)
							}
						case itemSecLeveTurnIns:
							if hasLeveTurnIn {
								a.renderLeveSourcesSection(opts.keyPrefix+"-leve-turnin", "leve-turnins", item.ID, contentW, a.t("detail.leve_turnins"), item.TurnInForLeves, true, onJumpLeve)
							}
						case itemSecLeveRewards:
							if hasLeveReward {
								a.renderLeveSourcesSection(opts.keyPrefix+"-leve-reward", "leve-rewards", item.ID, contentW, a.t("detail.leve_rewards"), item.RewardedFromLeves, false, onJumpLeve)
							}
						case itemSecShops:
							if hasShops {
								a.renderShopsSection(opts.keyPrefix, item.ID, item.NameCn, item.Shops, onJumpItem)
							}
						case itemSecRecipes:
							if hasRecipes {
								a.renderRecipesSection(opts.keyPrefix, item, activeRecipeIdx, onJumpItem)
							}
						case itemSecFCCraft:
							if hasFCCraft {
								a.renderCompanyCraftRecipesSection(opts.keyPrefix, contentW, item.CompanyCraftRecipes, onJumpItem)
							}
						case itemSecGathering:
							if hasGather {
								a.renderGatheringSections(opts.keyPrefix, item.ID, item.NameCn, item.Gathering)
							}
						case itemSecRetainer:
							if hasRetainer {
								a.renderRetainerSection(opts.keyPrefix, item.ID, item.RetainerVentures)
							}
						case itemSecUsedInRecipes:
							if hasUsedIn {
								a.renderUsedInRecipesSection(opts.keyPrefix, item.ID, contentW, item.UsedInRecipes, onJumpItem)
							}
						case itemSecUsedInFCCraft:
							if hasUsedFC {
								a.renderUsedInCompanyCraftsSection(opts.keyPrefix, item.ID, contentW, item.UsedInCompanyCrafts, onJumpItem)
							}
						case itemSecUsedInFCDraft:
							if hasUsedFCDraft {
								a.renderUsedInCompanyDraftsSection(opts.keyPrefix, item.ID, item.UsedInCompanyDrafts, onJumpItem)
							}
						case itemSecUsedInShops:
							if hasUsedShops {
								a.renderUsedInShopsSection(opts.keyPrefix, item.ID, item.NameCn, item.UsedInShops, onJumpItem)
							}
						case itemSecBelongsOutfits:
							if len(item.BelongsToOutfits) > 0 {
								a.renderBelongsToOutfitsSection(opts.keyPrefix, item.ID, contentW, item.BelongsToOutfits, onJumpItem)
							}
						case itemSecSameModels:
							if hasSameModels {
								a.renderSameModelsSection(opts.keyPrefix, item, onJumpItem)
							}
						case itemSecModelPreview:
							if item.ModelSpec != nil {
								// 当 3D 预览位于最后（其后无其他可见模块）时，先输出无来源提示以保持 3D 预览处于底部
								hasLaterVisible := false
								for _, nextID := range order[idx+1:] {
									if def, ok := itemDetailSectionDefByID[nextID]; ok && def.present != nil && def.present(item) {
										hasLaterVisible = true
										break
									}
								}
								if !hasLaterVisible {
									renderNoSource()
								}
								a.renderModelPreviewSection(opts.keyPrefix+"-m3d", fmt.Sprintf("item:%d", item.ID), item.NameCn, item.ModelSpec)
							}
						}
					}

					renderNoSource()
				})
			})
		})
	})
}

func (a *App) renderItemUnlocksSection(keyPrefix string, item *gamedata.ItemDetail) {
	t := themeOf()
	drawDetailSection(a.t("detail.unlocks_section"), "", nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			renderUnlockRow := func(key, badge, name string, id, iconID int, fallback *ui.SVG, kind config.RecordKind, onClick func()) {
				btn := kitLinkSurface(ui.ButtonBase().Key(key).Label(name).
					Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)))
				btn.Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						if iconID > 0 {
							a.drawGameIcon(iconID, false, 28, t.radius.md)
						} else {
							ui.Box().Style(style.Width(28), style.Height(28), style.Radius(t.radius.md), style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
								ui.Icon(fallback).Style(style.Width(14), style.Height(14), style.TextColor(t.muted))
							})
						}
						drawPill(badge, pillNeutral)
						ui.Text(name).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
						numTextf("#%d", id).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
					})
					ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(t.primary))
				})
				btn.OnClick(func() {
					if onClick != nil {
						onClick()
						a.markDirty()
					}
				})
				if kind != "" && id > 0 {
					a.attachRecordContextMenu(btn, kind, id)
				}
			}

			if item.UnlocksMountID > 0 && item.UnlocksMountName != "" {
				renderUnlockRow(
					fmt.Sprintf("%s-unlock-mount-%d", keyPrefix, item.UnlocksMountID),
					a.t("detail.unlock_mount"),
					item.UnlocksMountName,
					item.UnlocksMountID,
					item.UnlocksMountIconID,
					icoMount,
					config.RecordKindMount,
					func() { a.inspectMountFromOtherTab(item.UnlocksMountID) },
				)
			}
			if item.UnlocksCompanionID > 0 && item.UnlocksCompanionName != "" {
				renderUnlockRow(
					fmt.Sprintf("%s-unlock-comp-%d", keyPrefix, item.UnlocksCompanionID),
					a.t("detail.unlock_companion"),
					item.UnlocksCompanionName,
					item.UnlocksCompanionID,
					item.UnlocksCompanionIconID,
					icoCompanion,
					config.RecordKindCompanion,
					func() { a.inspectCompanionFromOtherTab(item.UnlocksCompanionID) },
				)
			}
			if item.UnlocksTripleTriadCardID > 0 && item.UnlocksTripleTriadCardName != "" {
				renderUnlockRow(
					fmt.Sprintf("%s-unlock-tt-%d", keyPrefix, item.UnlocksTripleTriadCardID),
					a.t("detail.unlock_tripletriad"),
					item.UnlocksTripleTriadCardName,
					item.UnlocksTripleTriadCardID,
					item.UnlocksTripleTriadCardIconID,
					icoTripleTriad,
					config.RecordKindTripleTriadCard,
					func() { a.inspectTripleTriadFromOtherTab(item.UnlocksTripleTriadCardID) },
				)
			}
			if item.UnlocksOrchestrionID > 0 && item.UnlocksOrchestrionName != "" {
				renderUnlockRow(
					fmt.Sprintf("%s-unlock-orch-%d", keyPrefix, item.UnlocksOrchestrionID),
					a.t("detail.unlock_orchestrion"),
					item.UnlocksOrchestrionName,
					item.UnlocksOrchestrionID,
					0,
					icoMusic,
					config.RecordKindOrchestrion,
					func() { a.inspectMusicFromOtherTab(gamedata.MusicKindOrchestrion, item.UnlocksOrchestrionID) },
				)
			}
		})
	})
}

// renderInlineCopyButton 绘制紧跟在物品名称后的轻量纯图标复制按钮，点击即可复制对应语言文本。
func (a *App) renderInlineCopyButton(key, a11yLabel, text string, btnSizePx, icoSizePx float32) {
	c := ui.Current()
	if strings.TrimSpace(text) == "" {
		return
	}
	t := themeOf()
	copied := a.copiedKey == key && time.Now().Before(a.copiedUntil)
	ico := icoCopy
	tip := a.t("detail.copy_name")
	if copied {
		ico = icoCheck
		tip = a.t("detail.copied")
	}

	b := ui.ButtonBase().Key(key).Label(a11yLabel).Style(
		style.Width(btnSizePx), style.Height(btnSizePx), style.Radius(t.radius.sm),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		style.Cursor(style.CursorPointer), colorTransition(motionFast),
	)
	fg := t.muted
	if copied {
		fg = t.successText
	} else {
		b.Group().Style(
			style.Hover(style.Background(t.tint(1))),
			style.Pressed(style.Background(t.tint(2))),
		)
	}
	kitTooltip(b, tip)
	b.Children(func() {
		ic := ui.Icon(ico).Style(style.Width(icoSizePx), style.Height(icoSizePx), style.TextColor(fg))
		if !copied {
			ic.Style(style.GroupHover(style.TextColor(t.foreground)))
		}
	})
	b.OnClick(func() {
		c.WriteClipboard(text)
		a.copiedKey = key
		a.copiedUntil = time.Now().Add(1500 * time.Millisecond)
		a.markContentDirty()
	})
}

const itemDetailAutoCollapseLimit = 10

// renderItemMaybeCollapsibleSection 在物品详情某模块项目数超过阈值时自动折叠，供各来源与用途模块共用。
func (a *App) renderItemMaybeCollapsibleSection(

	keyPrefix string,
	itemID int,
	secKey, title, meta string,
	count int,
	body func(),
) {
	if count <= itemDetailAutoCollapseLimit {
		drawDetailSection(title, meta, nil, body)
		return
	}
	if a.itemFoldInitID == nil {
		a.itemFoldInitID = make(map[string]int)
	}
	if a.itemFoldOpen == nil {
		a.itemFoldOpen = make(map[string]bool)
	}
	if a.itemFoldInitID[keyPrefix] != itemID {
		prefix := keyPrefix + ":"
		for k := range a.itemFoldOpen {
			if strings.HasPrefix(k, prefix) {
				delete(a.itemFoldOpen, k)
			}
		}
		a.itemFoldInitID[keyPrefix] = itemID
	}
	stateKey := keyPrefix + ":" + secKey
	open := a.itemFoldOpen[stateKey]
	drawCollapsibleDetailSection(fmt.Sprintf("%s-fold-%s-%d", keyPrefix, secKey, itemID), title, meta, &open, "", "", func() {
		a.itemFoldOpen[stateKey] = open
		a.markContentDirty()
	}, body)
}

// renderDetailPrimaryNameWithCopy 绘制主标题并在右侧紧跟复制图标按钮（供各详情页复用）。
func (a *App) renderDetailPrimaryNameWithCopy(keyPrefix string, entityID int, name string) {
	t := themeOf()
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Text(name).Style(style.FontSize(t.text.xl), style.FontWeight(600), style.LetterSpacing(-0.3), style.TextColor(t.foreground)).Selectable()
		a.renderInlineCopyButton(fmt.Sprintf("%s-copy-primary-%d", keyPrefix, entityID), a.t("detail.copy_name"), name, 22, 13)
	})
}

// renderDetailSecondaryNamesWithCopy 绘制日文/英文等副语言名称及对应复制按钮（供各详情页复用）。
func (a *App) renderDetailSecondaryNamesWithCopy(keyPrefix string, entityID int, primary, nameJa, nameEn string) {
	t := themeOf()
	secLines := a.secondaryDataLines(primary, nameJa, nameEn)
	if len(secLines) == 0 {
		return
	}
	ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
		for _, sec := range secLines {
			ui.Row().Style(style.Gap(3), style.Align(style.Center)).Children(func() {
				ui.Textf("%s  %s", sec.badge, sec.text).Style(style.FontSize(t.text.xs), style.TextColor(t.muted)).Selectable()
				a.renderInlineCopyButton(

					fmt.Sprintf("%s-copy-%s-%d", keyPrefix, sec.badge, entityID),
					fmt.Sprintf("%s (%s)", a.t("detail.copy_name"), sec.badge),
					sec.text,
					20,
					11,
				)
			})
		}
	})
}

// renderItemQualityToggle 使用 FFXIV 游戏内 HQ 特殊字符渲染可点击切换按钮；切换为 NQ 时绘制左上到右下的斜线标记。
func (a *App) renderItemQualityToggle(key string) {
	t := themeOf()
	tip := a.t("detail.hq_toggle_to_nq")
	if !a.showHQ {
		tip = a.t("detail.hq_toggle_to_hq")
	}

	btn := ui.ButtonBase().Key(key).Label(tip).Style(
		style.Width(24), style.Height(22), style.Radius(t.radius.md),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
		style.Cursor(style.CursorPointer), colorTransition(motionFast),
	)
	fg := t.warningText
	if a.showHQ {
		btn.Style(
			style.Background(t.warningBg),
			style.BorderWidth(hairline), style.BorderColor(t.warningBorder),
			style.Hover(style.Background(t.tint(1.5))),
		)
	} else {
		fg = t.muted
		btn.Group().Style(
			style.Background(t.segTrack),
			style.BorderWidth(hairline), style.BorderColor(t.border),
			style.Hover(style.Background(t.tint(1.25))),
		)
		// 切换为 NQ 时使用斜线折线（Painter.Line 仅支持水平与垂直线）
		slashCol := t.foreground
		btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
			const pad float32 = 4.5
			p.StrokePolyline([][2]float32{
				{r.X + pad, r.Y + pad},
				{r.X + r.W - pad, r.Y + r.H - pad},
			}, 1.75, slashCol)
		})
	}
	kitTooltip(btn, tip)
	btn.Children(func() {
		tx := ui.Text(xivGlyphHQ).Style(style.Font(xivIconFont), style.FontSize(14), style.LineHeight(1.0), style.TextColor(fg))
		if !a.showHQ {
			tx.Style(style.GroupHover(style.TextColor(t.subdued)))
		}
	})
	btn.OnClick(func() {
		a.showHQ = !a.showHQ
		a.markContentDirty()
	})
}

// calcAlignedGridCols 按容器实测宽度计算等宽多列网格每行应容纳的列数。
func calcAlignedGridCols(availW, minItemW, gap float32, fallbackCols int) int {
	if availW <= 0 {
		return max(1, fallbackCols)
	}
	cols := int((availW + gap) / (minItemW + gap))
	if cols < 1 {
		return 1
	}
	return cols
}

// renderAlignedCardGrid 以等宽多列网格排布详情内卡片列表，通过占位格位确保未满尾行的元素宽度与满行完全对齐。
func renderAlignedCardGrid(key any, fallbackW float32, count int, minItemW, gap float32, fallbackCols int, renderItem func(idx int)) {
	if count <= 0 {
		return
	}
	grid := ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(gap))
	availW := grid.Bounds().W
	if availW <= 0 {
		availW = fallbackW
	}
	cols := calcAlignedGridCols(availW, minItemW, gap, fallbackCols)
	grid.Children(func() {
		for rowStart := 0; rowStart < count; rowStart += cols {
			rowEnd := min(rowStart+cols, count)
			ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.Stretch)).Children(func() {
				// 每个格位统一使用无内边距、无边框的外层容器占位，避免卡片自身 Padding/Border
				// 影响 flex-basis，确保尾行少于列数时元素宽度仍与满行严格一致。
				for i := rowStart; i < rowEnd; i++ {
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						renderItem(i)
					})
				}
				for pad := rowEnd - rowStart; pad < cols; pad++ {
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
				}
			})
		}
	})
}

func (a *App) renderDetailHero(keyPrefix string, item *gamedata.ItemDetail, isHQ bool, hasAch bool) {
	t := themeOf()
	ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
		// 图标、主标题、多语言名称与内联元数据行
		ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
			a.drawGameIcon(item.IconID, isHQ, 54, t.radius.xl)
			ui.Column().Style(style.Gap(6), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					a.renderDetailPrimaryNameWithCopy(keyPrefix, item.ID, item.NameCn)
					if a.isNewItem(item.ID) {
						a.drawLatestBadge()
					}
					if item.CanBeHQ {
						a.renderItemQualityToggle(fmt.Sprintf("%s-hq-toggle-%d", keyPrefix, item.ID))
					}
					numTextf("#%d", item.ID).Style(style.FontSize(t.text.xs), style.TextColor(t.muted)).Selectable()
				})

				a.renderDetailSecondaryNamesWithCopy(keyPrefix, item.ID, item.NameCn, item.NameJa, item.NameEn)

				// 结构化内联元数据行：类型图标 + 类型名称 + 其余纯排版元数据
				metaParts := []string{
					a.tf("detail.ilvl", "ilvl", fmt.Sprintf("%d", item.ItemLevel)),
				}
				if item.EquipLevel > 0 {
					metaParts = append(metaParts, a.tf("detail.equip_lv", "lv", fmt.Sprintf("%d", item.EquipLevel)))
				}
				if item.EquipSlotName != "" {
					metaParts = append(metaParts, item.EquipSlotName)
				}
				if item.ClassJobCategoryName != "" {
					metaParts = append(metaParts, item.ClassJobCategoryName)
				}
				if item.EquipmentAttributes != nil && item.EquipmentAttributes.EquipRestrictionText != "" {
					metaParts = append(metaParts, item.EquipmentAttributes.EquipRestrictionText)
				}
				if item.EquipmentStats != nil && item.EquipmentStats.ItemSeriesName != "" {
					metaParts = append(metaParts, item.EquipmentStats.ItemSeriesName)
				}

				// 仅将需要留意的限制/稀有标记作为克制小徽章，常规可交易/可市场静默内联
				type flagTag struct {
					label string
					kind  pillKind
				}
				var specialFlags []flagTag
				if !item.IsTradable {
					specialFlags = append(specialFlags, flagTag{a.t("detail.untradable"), pillNegative})
				}
				if !item.IsMarketable {
					specialFlags = append(specialFlags, flagTag{a.t("detail.unmarketable"), pillWarning})
				}
				if !item.IsSellable {
					specialFlags = append(specialFlags, flagTag{a.t("detail.unsellable"), pillNegative})
				}
				if item.IsIndisposable {
					specialFlags = append(specialFlags, flagTag{a.t("detail.indisposable"), pillNegative})
				}
				if item.IsUnique {
					specialFlags = append(specialFlags, flagTag{a.t("detail.unique"), pillWarning})
				}
				if item.IsCollectable {
					specialFlags = append(specialFlags, flagTag{a.t("detail.collectable"), pillAccent})
				}
				if item.CanAetherialReduce {
					specialFlags = append(specialFlags, flagTag{a.t("detail.aetherial_reduce"), pillNeutral})
				}
				if item.IsTradable && item.IsMarketable {
					metaParts = append(metaParts, a.t("detail.tradable_marketable"))
				} else if item.IsTradable {
					metaParts = append(metaParts, a.t("detail.tradable"))
				}

				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
					if item.CategoryName != "" {
						ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							if item.CategoryIconID > 0 {
								a.drawInlineGameIcon(item.CategoryIconID, t.text.xs, t.radius.xs)
							}
							ui.Text(item.CategoryName).Style(style.FontSize(t.text.xs), style.LineHeight(1.0), style.TextColor(t.subdued), style.SingleLine(true))
						})
					}
					if len(metaParts) > 0 {
						prefix := ""
						if item.CategoryName != "" {
							prefix = "· "
						}
						numText(prefix+strings.Join(metaParts, " · ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
					}
					for _, fl := range specialFlags {
						drawPill(fl.label, fl.kind)
					}
				})
			})
		})

		// 物品原文本说明（柔和无描边阅读块）
		if item.DescriptionCn != "" {
			kitBlock(ui.Box().Style(style.Width(style.Fill), style.Padding(10, 14)), toneCard).Children(func() {
				ui.Text(item.DescriptionCn).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
			})
		}

		// 核心参数概览条（单层轻底色 + 1px 竖线分隔）
		showRepair := item.IsEquipment && item.RepairClassJobName != ""
		thirdLabel := a.t("detail.obtain_methods")
		thirdValue := ""
		if showRepair {
			thirdLabel = a.t("detail.repair_job")
			thirdValue = item.RepairClassJobName
			if item.EquipmentAttributes != nil && item.EquipmentAttributes.RepairLevel > 0 {
				thirdValue += fmt.Sprintf(" Lv.%d+", item.EquipmentAttributes.RepairLevel)
			}
			if item.RepairItemName != "" {
				thirdValue += formatParenMeta(a.Language(), item.RepairItemName)
			}
		} else {
			var srcParts []string
			if item.IsGilShop {
				srcParts = append(srcParts, a.t("detail.src_gil"))
			}
			if item.IsSpecialShop {
				srcParts = append(srcParts, a.t("detail.src_special"))
			}
			if item.IsCraftable {
				srcParts = append(srcParts, a.t("detail.src_craft"))
			}
			if len(item.CompanyCraftRecipes) > 0 {
				srcParts = append(srcParts, a.t("detail.src_fc_craft"))
			}
			if item.IsGatherable {
				srcParts = append(srcParts, a.t("detail.src_gather"))
			}
			if item.IsRetainerVenture {
				srcParts = append(srcParts, a.t("detail.src_retainer"))
			}
			if len(item.CollectableTurnIns) > 0 {
				srcParts = append(srcParts, a.t("detail.src_collectable_turnin"))
			}
			if len(item.CollectableRewards) > 0 {
				srcParts = append(srcParts, a.t("detail.src_collectable_reward"))
			}
			if len(item.RewardedFromQuests) > 0 {
				srcParts = append(srcParts, a.t("detail.src_quest"))
			}
			if len(item.TurnInForLeves) > 0 || len(item.RewardedFromLeves) > 0 {
				srcParts = append(srcParts, a.t("detail.src_leve"))
			}
			if hasAch {
				srcParts = append(srcParts, a.t("detail.src_achievement"))
			}
			if len(srcParts) == 0 {
				thirdValue = a.t("detail.src_dungeon_event")
			} else {
				thirdValue = strings.Join(srcParts, " · ")
			}
		}

		sellStr := a.t("detail.unsellable")
		if item.IsSellable {
			sellPrice := item.PriceLow
			if isHQ && item.PriceLowHQ > 0 {
				sellPrice = item.PriceLowHQ
			}
			sellStr = a.tf("common.gil_amount", "amount", formatInt(sellPrice))
		}

		kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
			drawMetricSplitCell(a.t("detail.stack_size"), a.tf("common.count_pieces", "count", formatInt(item.StackSize)), false)
			drawMetricSplitCell(a.t("detail.sell_price"), sellStr, true)
			drawMetricSplitCell(thirdLabel, thirdValue, true)
			if item.ExpertDeliverySeals > 0 {
				drawMetricSplitCell(a.t("detail.expert_delivery"), a.tf("detail.gc_seals_amount", "amount", formatInt(item.ExpertDeliverySeals)), true)
			} else if item.TripleTriadSellMGP > 0 {
				drawMetricSplitCell(a.t("detail.tt_sell_mgp"), a.tf("detail.mgp_amount", "amount", formatInt(item.TripleTriadSellMGP)), true)
			}
		})

		// 非装备物品（如鱼类、家具）若支持分解或染色，补充一行轻量特性条
		if !item.IsEquipment && (item.CanDesynth || item.DyeCount > 0) {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Wrap(true), style.Align(style.Center)).Children(func() {
				if item.CanDesynth {
					desTxt := a.tf("detail.desynth_skill", "lv", strconv.Itoa(item.ItemLevel))
					if item.DesynthClassJobName != "" {
						desTxt = a.tf("detail.desynth_job_skill", "job", item.DesynthClassJobName, "lv", strconv.Itoa(item.ItemLevel))
					}
					ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
						ui.Icon(icoCheck).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.successText))
						numText(desTxt).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground))
					})
				}
				if item.DyeCount > 0 {
					ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
						ui.Icon(icoCheck).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.successText))
						ui.Text(a.formatDyeLabel(item.DyeCount)).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground))
					})
				}
			})
		}
	})
}

func drawMetricSplitCell(label, value string, leftBorder bool) {
	t := themeOf()
	col := ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Padding(10, 14), style.Gap(3))
	if leftBorder {
		col.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
	}
	col.Children(func() {
		ui.Text(label).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		numText(value).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
	})
}

func (a *App) renderEquipmentStatsSection(keyPrefix string, itemID int, contentW float32, st *gamedata.EquipmentStats, canBeHQ bool, isHQ bool) {
	t := themeOf()
	meta := ""
	if st.MateriaSlotCount > 0 {
		meld := a.t("detail.meld_no")
		if st.IsAdvancedMeldingPermitted {
			meld = a.t("detail.meld_yes")
		}
		meta = a.tf("detail.materia_meta", "count", fmt.Sprintf("%d", st.MateriaSlotCount), "meld", meld)
	}
	drawDetailSection(a.t("detail.equip_stats"), meta, nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			type coreStat struct {
				label string
				val   string
				col   style.Color
			}
			var core []coreStat
			if st.DamagePhys > 0 {
				v := st.DamagePhys
				if isHQ && st.DamagePhysHQ > st.DamagePhys {
					v = st.DamagePhysHQ
				}
				core = append(core, coreStat{a.t("detail.phys_dmg"), fmt.Sprintf("%d", v), t.foreground})
			}
			if st.DamageMag > 0 {
				v := st.DamageMag
				if isHQ && st.DamageMagHQ > st.DamageMag {
					v = st.DamageMagHQ
				}
				core = append(core, coreStat{a.t("detail.mag_dmg"), fmt.Sprintf("%d", v), t.infoText})
			}
			if st.AutoAttack > 0 {
				v := st.AutoAttack
				if isHQ && st.AutoAttackHQ > st.AutoAttack {
					v = st.AutoAttackHQ
				}
				core = append(core, coreStat{a.t("detail.auto_attack"), fmt.Sprintf("%.2f", v), t.foreground})
			}
			if st.DelaySec > 0 {
				core = append(core, coreStat{a.t("detail.delay"), fmt.Sprintf("%.2fs", st.DelaySec), t.foreground})
			}
			if st.BlockRate > 0 {
				v := st.BlockRate
				if isHQ && st.BlockRateHQ > st.BlockRate {
					v = st.BlockRateHQ
				}
				core = append(core, coreStat{a.t("detail.block_rate"), fmt.Sprintf("%d", v), t.foreground})
			}
			if st.Block > 0 {
				v := st.Block
				if isHQ && st.BlockHQ > st.Block {
					v = st.BlockHQ
				}
				core = append(core, coreStat{a.t("detail.block_str"), fmt.Sprintf("%d", v), t.foreground})
			}
			if st.DefensePhys > 0 {
				v := st.DefensePhys
				if isHQ && st.DefensePhysHQ > st.DefensePhys {
					v = st.DefensePhysHQ
				}
				core = append(core, coreStat{a.t("detail.phys_def"), fmt.Sprintf("%d", v), t.foreground})
			}
			if st.DefenseMag > 0 {
				v := st.DefenseMag
				if isHQ && st.DefenseMagHQ > st.DefenseMag {
					v = st.DefenseMagHQ
				}
				core = append(core, coreStat{a.t("detail.mag_def"), fmt.Sprintf("%d", v), t.foreground})
			}

			if len(core) > 0 {
				kitBlock(ui.Row().Style(style.Width(style.Fill), style.Wrap(true)), toneCard).Children(func() {
					for i, s := range core {
						col := ui.Column().Style(style.MinWidth(130), style.Grow(1), style.Shrink(1), style.Padding(9, 14), style.Gap(2))
						if i > 0 {
							col.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
						}
						col.Children(func() {
							ui.Text(s.label).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
							numText(s.val).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(s.col))
						})
					}
				})
			}

			if st.SpecialBonus != nil {
				a.renderEquipmentSpecialBonusBlock(st.SpecialBonus)
			}

			if len(st.Bonuses) > 0 {
				renderAlignedCardGrid(keyPrefix+"-equip-bonuses-grid", contentW, len(st.Bonuses), 176, 8, 3, func(idx int) {
					b := st.Bonuses[idx]
					val := b.ValueNQ
					if isHQ {
						val = b.ValueHQ
					}
					ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 10), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Baseline), style.Gap(8), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
						ui.Text(b.Name).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true), style.Grow(1), style.Shrink(1))
						numTextf("+%d", val).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
					})
				})
			}

			if len(st.MeldCaps) > 0 {
				a.renderEquipmentMeldCapsTable(keyPrefix, itemID, canBeHQ, st.MeldCaps)
			}
		})
	})
}

func (a *App) renderEquipmentAttrsSection(attr *gamedata.EquipmentAttributes) {
	t := themeOf()
	meta := ""
	if attr.MeldLevel > 0 {
		meta = a.tf("detail.meld_level_meta", "lv", strconv.Itoa(attr.MeldLevel))
	}
	drawDetailSection(a.t("detail.equip_attrs"), meta, nil, func() {
		desynthTxt := a.t("detail.desynth_no")
		if attr.CanDesynth {
			if attr.DesynthClassJobName != "" && attr.DesynthSkillLevel > 0 {
				desynthTxt = a.tf("detail.desynth_job_skill", "job", attr.DesynthClassJobName, "lv", strconv.Itoa(attr.DesynthSkillLevel))
			} else if attr.DesynthClassJobName != "" {
				desynthTxt = a.tf("detail.desynth_job", "job", attr.DesynthClassJobName)
			} else {
				desynthTxt = a.t("detail.desynth_yes")
			}
		}
		dyeTxt := a.formatDyeLabel(attr.DyeCount)
		armoireTxt := a.t("detail.armoire_no")
		if attr.CanStoreInArmoire {
			armoireTxt = a.t("detail.armoire_yes")
			if attr.CabinetCategoryName != "" && attr.CabinetSubCategoryName != "" {
				armoireTxt = a.tf("detail.armoire_cat_sub", "cat", attr.CabinetCategoryName, "sub", attr.CabinetSubCategoryName)
			} else if attr.CabinetCategoryName != "" {
				armoireTxt = a.tf("detail.armoire_cat", "cat", attr.CabinetCategoryName)
			}
		}
		entries := []struct {
			text string
			pos  bool
		}{
			{boolText(attr.CanExtractMateria, a.t("detail.extract_yes"), a.t("detail.extract_no")), attr.CanExtractMateria},
			{boolText(attr.IsProjectable, a.t("detail.glamour_yes"), a.t("detail.glamour_no")), attr.IsProjectable},
			{desynthTxt, attr.CanDesynth},
			{dyeTxt, attr.DyeCount > 0},
			{boolText(attr.IsCrestWorthy, a.t("detail.crest_yes"), a.t("detail.crest_no")), attr.IsCrestWorthy},
			{boolText(attr.CanStoreInGlamourDresser, a.t("detail.dresser_yes"), a.t("detail.dresser_no")), attr.CanStoreInGlamourDresser},
			{armoireTxt, attr.CanStoreInArmoire},
		}

		// 以清爽无框内联清单呈现布尔特性，避免 7 个套娃卡片 + 7 个胶囊的视觉轰炸
		ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for _, e := range entries {
				ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
					if e.pos {
						ui.Icon(icoCheck).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.successText))
						ui.Text(e.text).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
					} else {
						ui.Text("–").Style(style.FontSize(t.text.xs), style.TextColor(t.idle), style.SingleLine(true))
						ui.Text(e.text).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
					}
				})
			}
		})
	})
}

func (a *App) renderConsumableSection(keyPrefix string, contentW float32, item *gamedata.ItemDetail, isHQ bool) {
	t := themeOf()
	ce := item.ConsumableEffect
	durTxt := a.tf("detail.dur_sec", "sec", ce.DurationSec)
	if ce.DurationSec/60 > 0 {
		durTxt = a.tf("detail.dur_min", "min", ce.DurationSec/60)
	}
	meta := a.tf("detail.consumable_meta", "dur", durTxt)
	if ce.CooldownSec > 0 {
		cd := ce.CooldownSec
		if isHQ {
			cd = ce.CooldownHQSec
		}
		meta += a.tf("detail.consumable_recast", "sec", cd)
	}
	var trailing func()
	if ce.ExpBonusPercent > 0 {
		expTxt := a.tf("detail.exp_bonus", "pct", ce.ExpBonusPercent)
		trailing = func() {
			drawPill(expTxt, pillPositive)
		}
	}

	sectionTitle := a.t("detail.consumable_title_food")
	if ce.TypeName == a.t("gamedata.consume_med") || ce.TypeName == "药品" || ce.TypeName == "Medicine" || ce.TypeName == "薬品" {
		sectionTitle = a.t("detail.consumable_title_med")
	}

	drawDetailSection(sectionTitle, meta, trailing, func() {
		renderAlignedCardGrid(keyPrefix+"-consumable-grid", contentW, len(ce.Params), 200, 8, 3, func(idx int) {
			p := ce.Params[idx]
			val, mx, thresh := p.ValueNQ, p.MaxNQ, p.ThresholdNQ
			if isHQ {
				val, mx, thresh = p.ValueHQ, p.MaxHQ, p.ThresholdHQ
			}
			mainStr := fmt.Sprintf("+%d", val)
			if p.IsRelative {
				mainStr = a.tf("detail.consumable_cap", "val", val, "max", mx)
			}
			kitBlock(ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(10, 12), style.Gap(3)), toneCard).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Baseline), style.Gap(8)).Children(func() {
					ui.Text(p.Name).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
					numText(mainStr).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
				})
				if p.IsRelative && thresh > 0 {
					numText(a.tf("detail.consumable_threshold", "val", formatInt(thresh))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				}
			})
		})
	})
}

func (a *App) renderRewardAchievementsSection(keyPrefix string, itemID int, achs []gamedata.AchievementEntry) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "ach-rewards", a.t("detail.ach_rewards"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(achs))), len(achs), func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for i, ach := range achs {
				if i > 0 {
					kitSeparator(false)
				}
				achRow := ui.Row().Style(style.Width(style.Fill), style.Padding(9, 2), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10))
				achRow.Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						a.drawGameIcon(ach.IconID, false, 30, t.radius.md)
						ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							ui.Row().Style(style.Gap(8), style.Align(style.Baseline), style.Wrap(true)).Children(func() {
								ui.Text(ach.NameCn).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
								numText(a.tf("detail.ach_points_meta", "id", fmt.Sprintf("%d", ach.ID), "pts", fmt.Sprintf("%d", ach.Points))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
							})
							ui.Text(ach.DescriptionCn).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
						})
					})
					ui.Textf("%s · %s", ach.KindName, ach.CategoryName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.NoShrink(true), style.SingleLine(true))
				})
				a.attachAchievementContextMenu(achRow, ach, true)
			}
		})
	})
}

func shopTypePillKind(shopType string) pillKind {
	switch shopType {
	case "special":
		return pillAccent
	case "gc":
		return pillWarning
	case "fcc":
		return pillPositive
	default:
		return pillNeutral
	}
}

func (a *App) renderShopsSection(keyPrefix string, itemID int, itemName string, shops []gamedata.ShopPurchaseSource, onJumpItem func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "shops", a.t("detail.shops"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(shops))), len(shops), func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for sIdx, shop := range shops {
				if sIdx > 0 {
					kitSeparator(false)
				}
				// 自适应双行紧凑结构：杜绝窄屏下固定列宽溢出的问题
				ui.Column().Key(fmt.Sprintf("shop-%d-%d", shop.ShopID, sIdx)).Style(style.Width(style.Fill), style.Padding(10, 2), style.Gap(7)).Children(func() {
					// 第一行：商店类型 + 名称 + 产出数量 + 兑换消耗
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							drawPill(shop.ShopTypeLabel, shopTypePillKind(shop.ShopType))
							ui.Text(shop.ShopName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
							numText(a.tf("detail.shop_receive", "count", fmt.Sprintf("%d", shop.ReceiveAmount))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
							if shop.ReceiveHQ {
								drawPill(a.t("common.hq"), pillWarning)
							}
						})

						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							for cIdx, cost := range shop.Costs {
								canJump := cost.ItemID > 1 && cost.ItemID < 100000
								if !canJump {
									// 不可跳转的基础货币（如金币使用游戏特殊字符图标）渲染为纯图文，避免伪按钮困惑
									ui.Row().Key(fmt.Sprintf("cost-plain-%d-%d-%d", shop.ShopID, sIdx, cIdx)).
										Style(style.Padding(2, 4), style.Gap(5), style.Align(style.Center)).Children(func() {
										if cost.ItemID == 1 {
											numText(a.tf("common.gil_amount", "amount", formatInt(cost.Amount))).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
											return
										}
										if cost.IconID > 0 {
											a.drawGameIcon(cost.IconID, false, 18, t.radius.xs)
										}
										ui.Text(cost.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true))
										numTextf("×%s", formatInt(cost.Amount)).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
									})
									continue
								}
								btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("cost-%d-%d-%d", shop.ShopID, sIdx, cIdx)).
									Label(a.tf("common.view_item", "name", cost.NameCn)).
									Style(style.Padding(3, 8), style.Radius(t.radius.md)))
								btn.Children(func() {
									ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
										if cost.IconID > 0 {
											a.drawGameIcon(cost.IconID, false, 18, t.radius.xs)
										}
										ui.Text(cost.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true))
										numTextf("×%s", formatInt(cost.Amount)).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
									})
								})
								costID := cost.ItemID
								btn.OnClick(func() {
									onJumpItem(costID)
								})
								a.attachRecordContextMenu(btn, config.RecordKindItem, costID)
							}
						})
					})

					// 第二行：售卖 NPC 与坐标按钮
					a.renderVendorNpcChips(fmt.Sprintf("npcmap-%d-%d", shop.ShopID, sIdx), fmt.Sprintf("%s · %s", shop.ShopName, itemName), a.t("detail.shop_generic_npc"), shop.NPCs)
				})
			}
		})
	})
}

func (a *App) renderMapLocationBtn(key, title, subtitle string, loc *gamedata.MapLocationPoint) {
	if loc == nil {
		return
	}
	t := themeOf()
	locTxt := loc.ZoneName
	if loc.PlaceName != "" && loc.PlaceName != loc.ZoneName {
		locTxt = loc.ZoneName + " · " + loc.PlaceName
	}
	if loc.MapPath != "" {
		coordLbl := fmt.Sprintf("%s (%.1f, %.1f)", locTxt, loc.CoordX, loc.CoordY)
		btn := kitLinkSurface(ui.ButtonBase().Key(key).Label(a.tf("common.view_map", "coord", coordLbl)).
			Style(style.Height(24), style.Padding(0, 8), style.Radius(t.radius.md), style.Gap(5), style.Align(style.Center)))
		btn.Children(func() {
			ui.Icon(icoMapPin).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.infoText))
			ui.Text(locTxt).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true))
			numTextf("%.1f, %.1f", loc.CoordX, loc.CoordY).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.infoText), style.SingleLine(true))
		})
		btn.OnClick(func() {
			a.openMap(MapMarkerData{
				Title:      title,
				Subtitle:   subtitle,
				RegionName: loc.RegionName,
				ZoneName:   loc.ZoneName,
				PlaceName:  loc.PlaceName,
				MapPath:    loc.MapPath,
				CoordX:     loc.CoordX,
				CoordY:     loc.CoordY,
				NormX:      loc.NormX,
				NormY:      loc.NormY,
			})
		})
		return
	}
	ui.Text(locTxt).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
}

func (a *App) renderVendorNpcChips(keyPrefix, subtitle, emptyHint string, npcs []gamedata.ShopVendorNpc) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		if len(npcs) == 0 {
			if emptyHint != "" {
				ui.Text(emptyHint).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
			}
			return
		}
		maxShow := min(6, len(npcs))
		for _, npc := range npcs[:maxShow] {
			txt := npc.NpcName
			if npc.ZoneName != "" {
				txt += " · " + npc.ZoneName
			}
			if npc.MapPath != "" {
				coordLbl := fmt.Sprintf("%s  (%.1f, %.1f)", txt, npc.CoordX, npc.CoordY)
				btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-%d", keyPrefix, npc.NpcID)).
					Label(a.tf("common.view_map", "coord", coordLbl)).
					Style(style.Height(24), style.Padding(0, 8), style.Radius(t.radius.md), style.Gap(5), style.Align(style.Center)))
				btn.Children(func() {
					ui.Icon(icoMapPin).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.infoText))
					ui.Text(txt).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true))
					numTextf("%.1f, %.1f", npc.CoordX, npc.CoordY).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.infoText), style.SingleLine(true))
				})
				btn.OnClick(func() {
					title := npc.NpcName
					if npc.NpcTitle != "" {
						title += " <" + npc.NpcTitle + ">"
					}
					a.openMap(MapMarkerData{
						Title:      title,
						Subtitle:   subtitle,
						RegionName: npc.RegionName,
						ZoneName:   npc.ZoneName,
						PlaceName:  npc.PlaceName,
						MapPath:    npc.MapPath,
						CoordX:     npc.CoordX,
						CoordY:     npc.CoordY,
						NormX:      npc.NormX,
						NormY:      npc.NormY,
					})
				})
			} else {
				ui.Text(txt).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
			}
		}
		if len(npcs) > maxShow {
			numText(a.tf("detail.more_npcs", "count", fmt.Sprintf("%d", len(npcs)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
		}
	})
}

func collectableKindPill(kind string) pillKind {
	switch kind {
	case "satisfaction":
		return pillWarning
	case "hwd":
		return pillPositive
	default:
		return pillAccent
	}
}

func (a *App) renderCollectableTurnInsSection(keyPrefix string, itemID int, itemName string, list []gamedata.CollectableTurnInSource, onJumpItem func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "col-turnins", a.t("detail.col_turnin_title"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(list))), len(list), func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			for idx, src := range list {
				if idx > 0 {
					kitSeparator(false)
				}
				ui.Column().Key(fmt.Sprintf("colturn-%d-%d", src.ShopID, idx)).Style(style.Width(style.Fill), style.Padding(10, 2), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							drawPill(src.SourceLabel, collectableKindPill(src.SourceKind))
							ui.Text(src.ShopName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
							if src.GroupName != "" {
								ui.Text(src.GroupName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
							}
							if src.IsBonus {
								drawPill(a.t("detail.col_bonus"), pillWarning)
							}
						})
						var metas []string
						if src.LevelMin > 0 && src.LevelMax > src.LevelMin {
							metas = append(metas, fmt.Sprintf("Lv.%d~%d", src.LevelMin, src.LevelMax))
						} else if src.LevelMin > 0 {
							metas = append(metas, fmt.Sprintf("Lv.%d", src.LevelMin))
						}
						if src.Stars > 0 {
							metas = append(metas, a.tf("common.stars", "stars", fmt.Sprintf("%d", src.Stars)))
						}
						if src.RequiredQuestName != "" {
							metas = append(metas, a.tf("detail.col_req_quest", "name", src.RequiredQuestName))
						}
						if len(metas) > 0 {
							numText(strings.Join(metas, " · ")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
						}
					})

					if len(src.Tiers) > 0 {
						kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
							for ti, tier := range src.Tiers {
								cell := ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Padding(8, 10), style.Gap(4))
								if ti > 0 {
									cell.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
								}
								cell.Children(func() {
									numText(a.tf("detail.col_tier_val", "tier", tier.Label, "val", fmt.Sprintf("%d", tier.MinCollectability))).
										Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))

									if tier.RewardItemID > 0 && tier.RewardAmount > 0 {
										btn := ui.ButtonBase().Key(fmt.Sprintf("coltier-%d-%d-%d", src.ShopID, idx, ti)).
											Label(a.tf("common.view_item", "name", tier.RewardItemName)).Style(
											style.Padding(2, 4), style.Radius(t.radius.sm),
											style.Cursor(style.CursorPointer), colorTransition(motionFast),
											style.Hover(style.Background(t.tint(1.5))),
										)
										btn.Children(func() {
											ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
												if tier.RewardItemIconID > 0 {
													a.drawGameIcon(tier.RewardItemIconID, false, 18, t.radius.xs)
												}
												ui.Text(tier.RewardItemName).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
												numTextf("×%d", tier.RewardAmount).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
											})
										})
										rewItemID := tier.RewardItemID
										btn.OnClick(func() {
											onJumpItem(rewItemID)
										})
										a.attachRecordContextMenu(btn, config.RecordKindItem, rewItemID)
									}

									var extras []string
									if tier.SecondaryItemID > 0 && tier.SecondaryAmount > 0 {
										extras = append(extras, fmt.Sprintf("%s ×%d", tier.SecondaryItemName, tier.SecondaryAmount))
									}
									if tier.GilReward > 0 {
										extras = append(extras, a.tf("common.gil_amount", "amount", formatInt(tier.GilReward)))
									}
									if tier.Satisfaction > 0 {
										extras = append(extras, a.tf("detail.col_satisfaction_up", "val", fmt.Sprintf("%d", tier.Satisfaction)))
									}
									if tier.ExpReward > 0 {
										extras = append(extras, a.tf("common.exp_amount", "amount", formatInt(tier.ExpReward)))
									} else if tier.ExpRatio > 0 {
										extras = append(extras, a.tf("detail.col_exp_ratio", "ratio", fmt.Sprintf("%d", tier.ExpRatio)))
									}
									if tier.Points > 0 {
										extras = append(extras, a.tf("detail.col_points", "pts", fmt.Sprintf("%d", tier.Points)))
									}
									if len(extras) > 0 {
										numText(strings.Join(extras, " · ")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
									}
								})
							}
						})
					}

					a.renderVendorNpcChips(fmt.Sprintf("colnpc-%d-%d", src.ShopID, idx), src.ShopName+" · "+itemName, "", src.NPCs)
				})
			}
		})
	})
}

func (a *App) renderCollectableRewardsSection(keyPrefix string, itemID int, contentW float32, itemName string, list []gamedata.CollectableRewardSource, onJumpItem func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "col-rewards", a.t("detail.col_reward_title"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(list))), len(list), func() {
		renderAlignedCardGrid(keyPrefix+"-colrew-grid", contentW, len(list), 250, 8, 2, func(idx int) {
			rew := list[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("colrew-%d-%d", rew.TurnInItemID, idx)).
				Label(a.tf("common.view_item", "name", rew.TurnInItemName)).Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
			btn.Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					a.drawGameIcon(rew.TurnInItemIconID, false, 26, t.radius.md)
					ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						ui.Text(rew.TurnInItemName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
						sub := rew.ShopName
						if rew.MinCollectability > 0 {
							sub += a.tf("detail.col_min_val", "val", fmt.Sprintf("%d", rew.MinCollectability))
						}
						numText(sub).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
					})
				})
				amtStr := fmt.Sprintf("%d / %d / %d", rew.RewardLow, rew.RewardMid, rew.RewardHigh)
				if rew.RewardLow == rew.RewardHigh {
					amtStr = fmt.Sprintf("×%d", rew.RewardHigh)
				}
				numText(amtStr).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
			})
			turnInID := rew.TurnInItemID
			btn.OnClick(func() {
				onJumpItem(turnInID)
			})
			a.attachRecordContextMenu(btn, config.RecordKindItem, turnInID)
		})
	})
}

func (a *App) renderQuestSourcesSection(keyPrefix string, itemID int, contentW float32, quests []gamedata.ItemQuestSource, onJumpQuest func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "quest-sources", a.t("detail.quest_rewards"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(quests))), len(quests), func() {
		renderAlignedCardGrid(keyPrefix+"-qsrc-grid", contentW, len(quests), 240, 8, 2, func(idx int) {
			qs := quests[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("item-qsrc-%d-%d", qs.QuestID, idx)).
				Label(a.tf("common.view_quest", "name", qs.NameCn)).Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
			btn.Children(func() {
				ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					ui.Text(gamedata.CleanQuestTitle(qs.NameCn)).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
					sub := qs.GroupLabel
					if qs.GenreName != "" {
						sub = qs.GenreName + " · " + sub
					}
					if qs.Level > 0 {
						sub = fmt.Sprintf("Lv.%d · %s", qs.Level, sub)
					}
					numText(sub).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
				numTextf("×%d", qs.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
			})
			questID := qs.QuestID
			btn.OnClick(func() {
				onJumpQuest(questID)
			})
			a.attachRecordContextMenu(btn, config.RecordKindQuest, questID)
		})
	})
}

func (a *App) renderLeveSourcesSection(keyPrefix, secKey string, itemID int, contentW float32, title string, leves []gamedata.ItemLeveSource, isTurnIn bool, onJumpLeve func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, secKey, title, a.tf("common.items_count", "count", fmt.Sprintf("%d", len(leves))), len(leves), func() {
		renderAlignedCardGrid(keyPrefix+"-lsrc-grid", contentW, len(leves), 240, 8, 2, func(idx int) {
			ls := leves[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("item-lsrc-%t-%d-%d", isTurnIn, ls.LeveID, idx)).
				Label(a.tf("common.view_leve", "name", ls.NameCn)).Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
			btn.Children(func() {
				ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					ui.Text(ls.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
					sub := fmt.Sprintf("Lv.%d · %s", ls.Level, ls.AssignmentTypeName)
					numText(sub).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
				right := fmt.Sprintf("×%d", ls.Count)
				if !isTurnIn && ls.ProbabilityPercent > 0 {
					right = fmt.Sprintf("×%d (%d%%)", ls.Count, ls.ProbabilityPercent)
				}
				numText(right).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
			})
			leveID := ls.LeveID
			btn.OnClick(func() {
				onJumpLeve(leveID)
			})
			a.attachRecordContextMenu(btn, config.RecordKindLeve, leveID)
		})
	})
}

func (a *App) renderRecipesSection(keyPrefix string, item *gamedata.ItemDetail, activeRecipeIdx *int, onJumpItem func(int)) {
	t := themeOf()
	if *activeRecipeIdx >= len(item.Recipes) {
		*activeRecipeIdx = 0
	}
	cur := item.Recipes[*activeRecipeIdx]
	var curTree *gamedata.RecipeTreeNode
	if *activeRecipeIdx < len(item.RecipeTrees) {
		curTree = &item.RecipeTrees[*activeRecipeIdx]
	} else if len(item.RecipeTrees) > 0 {
		curTree = &item.RecipeTrees[0]
	}

	stars := strings.Repeat("★", max(0, cur.Stars))
	if a.Language() == i18n.LangEN && stars != "" {
		stars = " " + stars
	}
	jobSummary := a.tf("detail.recipe_job_summary",
		"job", cur.CraftJobName,
		"lv", strconv.Itoa(cur.RecipeLevel),
		"stars", stars,
	)

	trailing := func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			numText(jobSummary).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
			numTextf("Recipe #%d", cur.ID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		})
	}

	drawDetailSection(a.t("detail.recipes_title"), "", trailing, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			if len(item.Recipes) > 1 {
				labels := make([]string, len(item.Recipes))
				for i, r := range item.Recipes {
					labels[i] = r.CraftJobName
				}
				kitSegmentedTabs(fmt.Sprintf("%s-rec-%d", keyPrefix, item.ID), *activeRecipeIdx, labels, func(nextIdx int) {
					*activeRecipeIdx = nextIdx
					a.markDirty()
				})
			}

			// 产出倍增与特殊配方标记行
			if cur.ResultAmount > 1 || cur.SecretRecipeBookName != "" || cur.IsSpecializationRequired || cur.IsExpert || cur.CanQuickSynth {
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
					if cur.ResultAmount > 1 {
						numText(a.tf("detail.recipe_yield", "count", cur.ResultAmount)).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.successText))
					}
					if cur.SecretRecipeBookName != "" {
						drawPill(a.tf("detail.recipe_book", "name", cur.SecretRecipeBookName), pillWarning)
					}
					if cur.IsSpecializationRequired {
						drawPill(a.t("detail.recipe_specialist"), pillNegative)
					}
					if cur.IsExpert {
						drawPill(a.t("detail.recipe_expert"), pillWarning)
					}
					if cur.CanQuickSynth {
						ui.Text(a.t("detail.recipe_quick_synth")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
					}
				})
			}

			// 6 项制作参数：单层轻底色自适应流式指标条（窄屏优雅折行，绝不挤爆）
			reqCraftLabel := a.t("detail.recipe_sug_craft")
			reqCraftVal := cur.SuggestedCraftsmanship
			if cur.RequiredCraftsmanship > 0 {
				reqCraftLabel = a.t("detail.recipe_req_craft")
				reqCraftVal = cur.RequiredCraftsmanship
			}
			reqCtrlStr := emptyPlaceholder
			if cur.RequiredControl > 0 {
				reqCtrlStr = fmt.Sprintf("%d", cur.RequiredControl)
			}
			metrics := []struct {
				label string
				val   string
				col   style.Color
			}{
				{a.t("detail.recipe_difficulty"), fmt.Sprintf("%d", cur.Difficulty), t.foreground},
				{a.t("detail.recipe_quality"), fmt.Sprintf("%d", cur.Quality), t.infoText},
				{a.t("detail.recipe_durability"), fmt.Sprintf("%d", cur.Durability), t.successText},
				{reqCraftLabel, fmt.Sprintf("%d", reqCraftVal), t.foreground},
				{a.t("detail.recipe_req_ctrl"), reqCtrlStr, t.foreground},
				{a.t("detail.recipe_init_qual"), fmt.Sprintf("%d%%", cur.MaterialQualityFactor), t.foreground},
			}
			kitBlock(ui.Row().Style(style.Width(style.Fill), style.Wrap(true)), toneCard).Children(func() {
				for i, m := range metrics {
					cell := ui.Column().Style(style.MinWidth(94), style.Grow(1), style.Shrink(1), style.Padding(8, 12), style.Gap(2))
					if i > 0 {
						cell.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
					}
					cell.Children(func() {
						ui.Text(m.label).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
						numText(m.val).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(m.col), style.SingleLine(true))
					})
				}
			})

			// 制作材料与子配方分解树
			if curTree != nil {
				ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Padding(2, 0)).Children(func() {
						ui.Text(a.t("detail.recipe_materials")).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.muted))
						crysSig := a.boolSig(&a.showRecipeCrystals)
						sw := ui.SwitchBase(crysSig).Key(fmt.Sprintf("%s-show-crystals-%d", keyPrefix, item.ID)).
							Label(a.t("detail.show_crystals")).Style(style.Cursor(style.CursorPointer), style.NoShrink(true))
						sw.OnChange(func() {
							a.showRecipeCrystals = crysSig.Peek()
							a.markContentDirty()
						})
						sw.Children(func() {
							ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
								ui.Text(a.t("detail.show_crystals")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
								trBg := t.input
								trJustify := style.Start
								thumb := t.background
								switch {
								case a.showRecipeCrystals:
									trBg = t.primary
									trJustify = style.End
									thumb = t.primaryText
								case t.dark:
									thumb = t.foreground
								}
								tr := ui.Row().Style(
									style.Width(32), style.Height(18), style.NoShrink(true),
									style.Padding(2), style.Radius(t.radius.full),
									style.Background(trBg), style.Justify(trJustify), colorTransition(motionFast),
								)
								tr.Children(func() {
									ui.Box().Style(style.Width(14), style.Height(14), style.Radius(t.radius.full), style.Background(thumb), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: motionFast, Ease: ui.EaseOut}, Position: true}))
								})
							})
						})
					})
					for idx, ch := range curTree.Children {
						a.renderRecipeTreeNode(ch, 1, 0, fmt.Sprintf("rt-%d-%d", cur.ID, idx), onJumpItem)
					}
					if a.showRecipeCrystals {
						for idx, cry := range curTree.Crystals {
							a.renderCrystalRow(cry, 1, fmt.Sprintf("rc-%d-%d", cur.ID, idx), onJumpItem)
						}
					}
				})
			}
		})
	})
}

func (a *App) renderRecipeTreeNode(node gamedata.RecipeTreeNode, parentCrafts int, depth int, keyPath string, onJumpItem func(int)) {
	t := themeOf()
	totalNeeded := node.AmountPerCraft * parentCrafts
	yield := max(1, node.YieldPerCraft)
	craftsNeeded := max(1, (totalNeeded+yield-1)/yield)

	ui.Column().Key(keyPath).Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
		row := ui.ButtonBase().Key(keyPath+"-btn").Label(node.NameCn).Style(
			style.Width(style.Fill), style.Padding(6, 10), style.Radius(t.radius.md),
			style.Background(t.card), style.Justify(style.SpaceBetween), style.Align(style.Center),
			style.Cursor(style.CursorPointer), colorTransition(motionFast),
			style.Hover(style.Background(t.tint(1.5))),
		)
		row.Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				a.drawGameIcon(node.IconID, false, 22, t.radius.sm)
				ui.Text(node.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
				if node.CraftJobName != "" {
					numTextf("%s Lv.%d%s", node.CraftJobName, node.RecipeLevel, formatStarsForLang(a.Language(), node.Stars)).
						Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				} else if node.IsGatherable {
					ui.Text(a.t("detail.gatherable")).Style(style.FontSize(t.text.micro), style.TextColor(t.successText), style.SingleLine(true))
				}
			})
			numTextf("×%d", totalNeeded).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
		})
		nodeItemID := node.ItemID
		row.OnClick(func() {
			onJumpItem(nodeItemID)
		})
		a.attachRecordContextMenu(row, config.RecordKindItem, nodeItemID)

		if len(node.Children) > 0 || (a.showRecipeCrystals && len(node.Crystals) > 0) {
			ui.Column().Style(style.Width(style.Fill), style.Margin(0, 0, 0, 14), style.Padding(0, 0, 0, 10), style.Gap(3), style.BorderColor(t.border), style.BorderWidth(0, 0, 0, hairline)).Children(func() {
				for idx, ch := range node.Children {
					a.renderRecipeTreeNode(ch, craftsNeeded, depth+1, fmt.Sprintf("%s-c%d", keyPath, idx), onJumpItem)
				}
				if a.showRecipeCrystals {
					for idx, cry := range node.Crystals {
						a.renderCrystalRow(cry, craftsNeeded, fmt.Sprintf("%s-k%d", keyPath, idx), onJumpItem)
					}
				}
			})
		}
	})
}

func (a *App) renderCrystalRow(cry gamedata.RecipeCrystalNode, crafts int, key string, onJumpItem func(int)) {
	t := themeOf()
	row := ui.ButtonBase().Key(key).Label(cry.NameCn).Style(
		style.Width(style.Fill), style.Padding(5, 10), style.Radius(t.radius.md),
		style.Justify(style.SpaceBetween), style.Align(style.Center),
		style.Cursor(style.CursorPointer), colorTransition(motionFast),
		style.Hover(style.Background(t.tint(1.25))),
	)
	row.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			a.drawGameIcon(cry.IconID, false, 18, t.radius.xs)
			ui.Text(cry.NameCn).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.SingleLine(true))
		})
		numTextf("×%d", cry.Amount*crafts).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.muted), style.SingleLine(true))
	})
	cryItemID := cry.ItemID
	row.OnClick(func() {
		onJumpItem(cryItemID)
	})
	a.attachRecordContextMenu(row, config.RecordKindItem, cryItemID)
}

func (a *App) renderGatheringSections(keyPrefix string, itemID int, itemName string, g gamedata.GatheringMethodDetail) {
	t := themeOf()
	now := time.Now()

	// 1. 采矿 / 园艺采集点
	if len(g.Nodes) > 0 {
		a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "gather-nodes", a.t("detail.gather_nodes"), a.tf("detail.gather_places_count", "count", len(g.Nodes)), len(g.Nodes), func() {
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				for idx, node := range g.Nodes {
					if idx > 0 {
						kitSeparator(false)
					}
					ui.Column().Key(fmt.Sprintf("gnode-%d-%d", node.PointID, idx)).Style(style.Width(style.Fill), style.Padding(9, 2), style.Gap(5)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
							ui.Row().Style(style.Gap(9), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
								a.drawGameIcon(node.GatheringTypeIconID, false, 28, t.radius.md)
								ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
									ui.Row().Style(style.Gap(8), style.Align(style.Baseline), style.Wrap(true)).Children(func() {
										ui.Textf("%s · %s", node.DisciplineName, node.GatheringTypeName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
										numTextf("Lv.%d%s", node.NodeLevel, formatStarsForLang(a.Language(), node.Stars)).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.successText))
									})
									ui.Textf("%s · %s · %s", node.RegionName, node.ZoneName, node.PlaceName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
								})
							})
							if node.MapPath != "" {
								kitButton(fmt.Sprintf("gnode-map-%d-%d", node.PointID, idx), fmt.Sprintf("%.1f, %.1f", node.CoordX, node.CoordY), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
									a.openMap(MapMarkerData{
										Title:      fmt.Sprintf("%s (%s Lv.%d)", itemName, node.DisciplineName, node.NodeLevel),
										Subtitle:   node.GatheringTypeName,
										RegionName: node.RegionName,
										ZoneName:   node.ZoneName,
										PlaceName:  node.PlaceName,
										MapPath:    node.MapPath,
										CoordX:     node.CoordX,
										CoordY:     node.CoordY,
										NormX:      node.NormX,
										NormY:      node.NormY,
									})
									a.markDirty()
								})
							}
						})

						if node.FolkloreBookName != "" || node.IsHidden || node.IsEphemeral || node.IsTimed {
							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, 37), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
								if node.IsTimed {
									ts := gamedata.EvaluateGatheringWindowsForLang(node.TimeWindows, now, a.Language())
									var winStrs []string
									for _, w := range node.TimeWindows {
										winStrs = append(winStrs, fmt.Sprintf("%s–%s", w.StartET, w.EndET))
									}
									dotCol := t.attention
									statusCol := t.warningText
									if ts.IsActive {
										dotCol = t.success
										statusCol = t.successText
									}
									ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
										drawStatusDot(dotCol)
										numText("ET "+strings.Join(winStrs, " / ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
										numText(ts.StatusText).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(statusCol))
									})
								}
								if node.FolkloreBookName != "" {
									drawPill(a.tf("detail.folklore", "name", node.FolkloreBookName), pillWarning)
								}
								if node.IsHidden {
									drawPill(a.t("detail.hidden"), pillNeutral)
								}
								if node.IsEphemeral {
									drawPill(a.t("detail.ephemeral"), pillAccent)
								}
							})
						}
					})
				}
			})
		})
	}

	// 2. 捕鱼人垂钓钓场
	if len(g.FishingSpots) > 0 {
		a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "fishing-spots", a.t("detail.fishing_spots"), a.tf("detail.gather_places_count", "count", len(g.FishingSpots)), len(g.FishingSpots), func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				if g.FishingSpots[0].FishGuideText != "" {
					kitBlock(ui.Box().Style(style.Width(style.Fill), style.Padding(9, 12)), toneCard).Children(func() {
						ui.Text(g.FishingSpots[0].FishGuideText).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
					})
				}
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					for idx, sp := range g.FishingSpots {
						if idx > 0 {
							kitSeparator(false)
						}
						ui.Row().Key(fmt.Sprintf("fspot-%d", sp.SpotID)).Style(style.Width(style.Fill), style.Padding(8, 2), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
							ui.Row().Style(style.Gap(9), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
								a.drawGameIcon(62018, false, 26, t.radius.md)
								ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
									ui.Row().Style(style.Gap(8), style.Align(style.Baseline), style.Wrap(true)).Children(func() {
										ui.Text(sp.PlaceName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
										numTextf("Lv.%d · %s", sp.Level, sp.CategoryName).Style(style.FontSize(t.text.xs), style.TextColor(t.infoText))
									})
									sub := fmt.Sprintf("%s · %s", sp.RegionName, sp.ZoneName)
									if sp.FolkloreBookName != "" {
										sub += a.tf("detail.need_folklore", "name", sp.FolkloreBookName)
									}
									ui.Text(sub).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
								})
							})
							if sp.MapPath != "" {
								kitButton(fmt.Sprintf("fspot-map-%d", sp.SpotID), fmt.Sprintf("%.1f, %.1f", sp.CoordX, sp.CoordY), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
									a.openMap(MapMarkerData{
										Title:      a.tf("detail.map_fishing_title", "item", itemName, "place", sp.PlaceName),
										Subtitle:   fmt.Sprintf("Lv.%d %s", sp.Level, sp.CategoryName),
										RegionName: sp.RegionName,
										ZoneName:   sp.ZoneName,
										PlaceName:  sp.PlaceName,
										MapPath:    sp.MapPath,
										CoordX:     sp.CoordX,
										CoordY:     sp.CoordY,
										NormX:      sp.NormX,
										NormY:      sp.NormY,
									})
									a.markDirty()
								})
							}
						})
					}
				})
			})
		})
	}

	// 3. 刺鱼渔场
	if len(g.Spearfishing) > 0 {
		a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "spearfishing", a.t("detail.spearfishing"), a.tf("detail.gather_places_count", "count", len(g.Spearfishing)), len(g.Spearfishing), func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				if g.Spearfishing[0].Description != "" {
					kitBlock(ui.Box().Style(style.Width(style.Fill), style.Padding(9, 12)), toneCard).Children(func() {
						ui.Text(g.Spearfishing[0].Description).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
					})
				}
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					for idx, sf := range g.Spearfishing {
						if idx > 0 {
							kitSeparator(false)
						}
						ui.Row().Key(fmt.Sprintf("sf-%d", sf.NotebookID)).Style(style.Width(style.Fill), style.Padding(8, 2), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
							ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
								ui.Row().Style(style.Gap(8), style.Align(style.Baseline)).Children(func() {
									ui.Text(sf.PlaceName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
									numTextf("Lv.%d", sf.Level).Style(style.FontSize(t.text.xs), style.TextColor(t.infoText))
								})
								ui.Textf("%s · %s", sf.RegionName, sf.ZoneName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
							})
							if sf.MapPath != "" {
								kitButton(fmt.Sprintf("sf-map-%d", sf.NotebookID), fmt.Sprintf("%.1f, %.1f", sf.CoordX, sf.CoordY), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
									a.openMap(MapMarkerData{
										Title:      a.tf("detail.map_spearfishing_title", "item", itemName, "place", sf.PlaceName),
										Subtitle:   a.tf("detail.map_spearfishing_sub", "lv", sf.Level),
										RegionName: sf.RegionName,
										ZoneName:   sf.ZoneName,
										PlaceName:  sf.PlaceName,
										MapPath:    sf.MapPath,
										CoordX:     sf.CoordX,
										CoordY:     sf.CoordY,
										NormX:      sf.NormX,
										NormY:      sf.NormY,
									})
									a.markDirty()
								})
							}
						})
					}
				})
			})
		})
	}
}

func venturePillKind(t string) pillKind {
	switch t {
	case "hunt":
		return pillWarning
	case "botany":
		return pillPositive
	case "fishing":
		return pillAccent
	default:
		return pillNeutral
	}
}

func (a *App) tierStatName(statType string) string {
	switch statType {
	case "ilvl":
		return a.t("detail.stat_ilvl")
	case "gathering":
		return a.t("detail.stat_gathering")
	default:
		return a.t("detail.stat_perception")
	}
}

func (a *App) formatCompactTierReq(tier gamedata.RetainerVentureTier) string {
	if tier.RequiredStat <= 0 {
		return a.t("detail.tier_base")
	}
	return fmt.Sprintf("≥ %d", tier.RequiredStat)
}

func (a *App) renderRetainerSection(keyPrefix string, itemID int, ventures []gamedata.RetainerVentureSource) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "retainer", a.t("detail.retainer_title"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(ventures))), len(ventures), func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			for i, v := range ventures {
				if i > 0 {
					kitSeparator(false)
				}
				ui.Column().Key(fmt.Sprintf("ret-%d", v.TaskID)).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Wrap(true), style.Gap(8)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							drawPill(v.VentureTypeLabel, venturePillKind(v.VentureType))
							ui.Text(v.TaskName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
							ui.Text(v.ClassJobCategoryName).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
							if v.RequiresLogUnlock {
								drawPill(a.t("detail.retainer_unlock"), pillNeutral)
							}
						})
						statLabel := ""
						if len(v.Tiers) > 0 {
							statLabel = a.tf("detail.retainer_tier_prefix", "stat", a.tierStatName(v.Tiers[0].StatType))
						}
						numText(a.tf("detail.retainer_meta",
							"stat", statLabel,
							"lv", v.RetainerLevel,
							"min", v.DurationMinutes,
							"cost", v.VentureCost,
							"exp", formatInt(v.Experience))).
							Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					})

					// 单层 5 档紧凑分隔条（无套娃小框，窄屏不截断）
					if len(v.Tiers) > 0 {
						kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
							for ti, tier := range v.Tiers {
								cell := ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Padding(7, 10), style.Gap(2))
								if ti > 0 {
									cell.Style(style.BorderWidth(0, 0, 0, hairline), style.BorderColor(t.border))
								}
								cell.Children(func() {
									numText(a.formatCompactTierReq(tier)).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
									numTextf("×%d", tier.Quantity).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
								})
							}
						})
					}
				})
			}
		})
	})
}

func (a *App) renderUsedInRecipesSection(keyPrefix string, itemID int, contentW float32, used []gamedata.UsedInRecipeItem, onJumpItem func(int)) {
	t := themeOf()
	a.renderItemMaybeCollapsibleSection(keyPrefix, itemID, "used-in", a.t("detail.used_in"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(used))), len(used), func() {
		renderAlignedCardGrid(keyPrefix+"-used-grid", contentW, len(used), 210, 6, 3, func(idx int) {
			u := used[idx]
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("used-%d", u.RecipeID)).Label(u.ResultNameCn).
				Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
			btn.Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					a.drawGameIcon(u.ResultIconID, false, 26, t.radius.md)
					ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						ui.Text(u.ResultNameCn).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
						numTextf("%s Lv.%d%s", u.CraftJobName, u.RecipeLevel, formatStarsForLang(a.Language(), u.Stars)).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
					})
				})
				numTextf("×%d", u.AmountRequired).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
			})
			resItemID := u.ResultItemID
			btn.OnClick(func() {
				onJumpItem(resItemID)
			})
			a.attachRecordContextMenu(btn, config.RecordKindItem, resItemID)
		})
	})
}

func boolText(b bool, t, f string) string {
	if b {
		return t
	}
	return f
}
