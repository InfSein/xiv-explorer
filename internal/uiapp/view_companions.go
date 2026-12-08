package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) companionScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("companions.scope_all")},
		{mode: "aoe", label: a.t("companions.scope_aoe")},
		{mode: "gate", label: a.t("companions.scope_gate")},
		{mode: "eye", label: a.t("companions.scope_eye")},
		{mode: "shield", label: a.t("companions.scope_shield")},
		{mode: "arcana", label: a.t("companions.scope_arcana")},
	}
}

func (a *App) renderCompanionsView() {
	kitResizer("comp-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_companion_list"),
		func() { a.renderCompanionListPane() },
		func() { a.renderCompanionDetailPane() },
	)
}

func (a *App) hasCompanionFilter() bool {
	return strings.TrimSpace(a.companionQuery.Q) != "" ||
		(a.companionQuery.Filter != "" && a.companionQuery.Filter != "all") ||
		a.companionQuery.RaceID > 0 ||
		a.companionQuery.BehaviorID > 0 ||
		a.companionQuery.NewOnly
}

func (a *App) resetCompanionFilters() {
	a.companionQuery = gamedata.CompanionSearchQuery{
		Filter:   "all",
		Page:     1,
		PageSize: 30,
	}
	a.refreshCompanions()
}

func (a *App) renderCompanionListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 10, 12), style.Gap(8), style.BorderColor(t.border), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Baseline), style.Grow(1), style.Shrink(1)).Children(func() {
					ui.Text(a.t("companions.title")).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.companionRes.Total))
					}).Style(style.FontFeatures("tnum"), style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				})
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasCompanionFilter() {
							kitButton("comp-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetCompanionFilters()
								a.markDirty()
							})
						}
					})
					raceOpts := []selectOption[int]{{value: 0, label: a.t("companions.all_races")}}
					if a.status != nil {
						for _, r := range a.status.CompanionRaces {
							raceOpts = append(raceOpts, selectOption[int]{
								value: r.ID,
								label: fmt.Sprintf("%s (%d)", r.Name, r.Count),
							})
						}
					}
					kitSelect("comp-race-select", &a.companionQuery.RaceID, raceOpts, 118, 200, true, func() {
						a.companionQuery.Page = 1
						a.refreshCompanions()
						a.markDirty()
					})
				})
			})

			a.renderPageSearchInput("comp-page-search", &a.companionQuery.Q, a.t("search.companion_placeholder"), a.t("search.companion_label"), func() {
				a.companionQuery.Page = 1
				a.refreshCompanions()
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
				for _, f := range a.companionScopeFilters() {
					active := a.companionQuery.Filter == f.mode
					kitToggleChip("c-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.companionQuery.Filter = f.mode
						a.companionQuery.Page = 1
						a.refreshCompanions()
						a.markDirty()
					})
				}
				if a.status != nil && len(a.status.CompanionBehaviors) > 0 {
					behOpts := []selectOption[int]{{value: 0, label: a.t("companions.all_behaviors")}}
					for _, b := range a.status.CompanionBehaviors {
						behOpts = append(behOpts, selectOption[int]{
							value: b.ID,
							label: fmt.Sprintf("%s (%d)", b.Name, b.Count),
						})
					}
					kitSelect("comp-beh-select", &a.companionQuery.BehaviorID, behOpts, 110, 180, true, func() {
						a.companionQuery.Page = 1
						a.refreshCompanions()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("c-scope-latest-new", a.latestCompanionCount(), a.companionQuery.NewOnly, func() {
					a.companionQuery.NewOnly = !a.companionQuery.NewOnly
					a.companionQuery.Page = 1
					a.refreshCompanions()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				if len(a.companionRes.Items) == 0 {
					kitEmpty(icoCompanion, a.t("companions.empty_title"), a.t("companions.empty_desc"), func() {
						kitButton("comp-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetCompanionFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("comp-list-scroll").TrackScroll(a.companionListScroll).Style(style.Grow(1), style.Shrink(1)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(6, 8), style.Gap(2)).Children(func() {
							for _, comp := range a.companionRes.Items {
								isSel := comp.ID == a.selectedCompanionID
								fav := a.isFavorite(config.RecordKindCompanion, comp.ID)
								cid := comp.ID
								a.renderCompanionListRow(fmt.Sprintf("comp-row-%d", cid), comp, isSel, fav, &a.scrollCompanionListToID).OnClick(func() {
									a.selectCompanion(cid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"comp-pg",
					a.companionRes.Page,
					a.companionRes.TotalPages,
					&a.companionPageStr,
					func(next int) {
						a.companionQuery.Page = next
						a.refreshCompanions()
					},
				)
			})
		})
	})
}

func (a *App) formatCompanionRowSubtitle(comp gamedata.CompanionEntry) string {
	var parts []string
	if comp.RaceName != "" {
		parts = append(parts, comp.RaceName)
	}
	if comp.BehaviorName != "" {
		parts = append(parts, comp.BehaviorName)
	}
	if len(parts) == 0 {
		return a.t("companions.title")
	}
	return strings.Join(parts, " · ")
}

func formatCompanionRowMeta(comp gamedata.CompanionEntry) string {
	var parts []string
	if comp.Cost > 0 {
		parts = append(parts, fmt.Sprintf("Cost %d", comp.Cost))
	}
	if comp.HP > 0 {
		parts = append(parts, fmt.Sprintf("HP %d", comp.HP))
	}
	return strings.Join(parts, " · ")
}

// renderCompanionListRow 绘制单条宠物列表行（供「宠物」页面与「收藏」宠物标签页复用）。
func (a *App) renderCompanionListRow(key string, comp gamedata.CompanionEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(10), style.Radius(t.radius.lg), style.Align(style.Center), style.Cursor(style.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		if comp.IconID > 0 {
			a.drawGameIcon(comp.IconID, false, 32, t.radius.md)
		} else {
			ui.Box().Style(style.Width(32), style.Height(32), style.Radius(t.radius.md), style.Background(t.tint(1)), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(icoCompanion).Style(style.Width(15), style.Height(15), style.TextColor(t.muted))
			})
		}
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(comp.NameCn).Style(style.FontSize(t.text.sm), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					if a.isNewCompanion(comp.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(style.Width(11), style.Height(11), style.TextColor(t.attention))
					}
					numTextf("#%d", comp.ID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(a.formatCompanionRowSubtitle(comp)).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				if meta := formatCompanionRowMeta(comp); meta != "" {
					numText(meta).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
				}
			})
		})
	})
	a.attachCompanionContextMenu(row, comp)
	if scrollToID != nil && comp.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		*scrollToID = 0
	}
	return row
}

type companionDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	companion      *gamedata.CompanionEntry
	scroll         *ui.ScrollState
	onJumpItem     func(int)
}

func (a *App) renderCompanionDetailPane() {
	a.renderCompanionDetailWithOpts(companionDetailPaneOpts{
		keyPrefix:  "wb-comp",
		companion:  a.selectedCompanion,
		scroll:     a.companionDetailScroll,
		onJumpItem: a.inspectItemFromOtherTab,
	})
}

func (a *App) renderCompanionDetailWithOpts(opts companionDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Grow(1), style.Shrink(1), style.Height(style.Fill)).Children(func() {
		comp := opts.companion
		if comp == nil {
			kitEmpty(icoCompanion, a.t("companions.detail_empty_title"), a.t("companions.detail_empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.inspectItemFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.companionDetailScroll
		}

		// 顶部固定条
		ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 16), style.Gap(10), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				numText(a.tf("companions.id_header", "id", fmt.Sprintf("%d", comp.ID))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_companions"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectCompanionFromOtherTab(comp.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindCompanion, comp.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindCompanion, comp.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MaxWidth(880), style.Gap(18)).Children(func() {
					a.renderCompanionHero(opts.keyPrefix, comp)
					if spec := a.service.GetCompanionModelSpec(comp.ID); spec != nil {
						a.renderModelPreviewSection(opts.keyPrefix+"-m3d", fmt.Sprintf("comp:%d", comp.ID), comp.NameCn, spec)
					}
					a.renderCompanionVerminionSection(comp)
					a.renderCompanionSkillSection(comp)
					a.renderCompanionLoreSection(comp)
					a.renderCompanionItemSection(opts.keyPrefix, comp, onJumpItem)
				})
			})
		})
	})
}

func (a *App) renderCompanionHero(keyPrefix string, comp *gamedata.CompanionEntry) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Start)).Children(func() {
		if comp.PortraitIconID > 0 {
			portraitSig := a.bitmaps.GetIconSignal(a.service, a.win, comp.PortraitIconID, false)
			ui.DynamicOn(func() *ui.Bitmap {
				if portraitSig == nil {
					return nil
				}
				return portraitSig.Get()
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Box().Style(style.Width(128), style.Height(128), style.Radius(t.radius.xl), style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
						ui.Image(bmp).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
					})
				} else if comp.IconID > 0 {
					a.drawGameIcon(comp.IconID, false, 56, t.radius.xl)
				}
			})
		} else if comp.IconID > 0 {
			a.drawGameIcon(comp.IconID, false, 56, t.radius.xl)
		} else {
			ui.Box().Style(style.Width(56), style.Height(56), style.Radius(t.radius.xl), style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(icoCompanion).Style(style.Width(24), style.Height(24), style.TextColor(t.muted))
			})
		}

		ui.Column().Style(style.Gap(6), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				a.renderDetailPrimaryNameWithCopy(keyPrefix, comp.ID, comp.NameCn)
				if a.isNewCompanion(comp.ID) {
					a.drawLatestBadge()
				}
				numTextf("#%d", comp.ID).Style(style.FontSize(t.text.xs), style.TextColor(t.muted)).Selectable()
			})

			a.renderDetailSecondaryNamesWithCopy(keyPrefix, comp.ID, comp.NameCn, comp.NameJa, comp.NameEn)

			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				if comp.RaceName != "" {
					drawPill(comp.RaceName, pillNeutral)
				}
				if comp.BehaviorName != "" {
					drawPill(comp.BehaviorName, pillOutline)
				}
				if comp.HasAreaAttack {
					drawPill(a.t("companions.tag_aoe"), pillAccent)
				} else if comp.HP > 0 {
					drawPill(a.t("companions.tag_single"), pillOutline)
				}
			})
		})
	})
}

func (a *App) renderCompanionVerminionSection(comp *gamedata.CompanionEntry) {
	if comp.HP <= 0 && comp.Cost <= 0 && comp.Attack <= 0 && comp.Defense <= 0 && comp.Speed <= 0 {
		return
	}
	drawDetailSection(a.t("companions.section_verminion"), "", nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
				drawMetricSplitCell(a.t("companions.kpi_cost"), formatInt(comp.Cost), false)
				drawMetricSplitCell(a.t("companions.kpi_hp"), formatInt(comp.HP), true)
				drawMetricSplitCell(a.t("companions.kpi_atk"), formatInt(comp.Attack), true)
				drawMetricSplitCell(a.t("companions.kpi_def"), formatInt(comp.Defense), true)
				spdVal := emptyPlaceholder
				if comp.Speed > 0 {
					spdVal = strings.Repeat("★", comp.Speed)
				}
				drawMetricSplitCell(a.t("companions.kpi_spd"), spdVal, true)
			})

			var strengths []string
			if comp.StrengthGate {
				strengths = append(strengths, a.t("companions.str_gate"))
			}
			if comp.StrengthEye {
				strengths = append(strengths, a.t("companions.str_eye"))
			}
			if comp.StrengthShield {
				strengths = append(strengths, a.t("companions.str_shield"))
			}
			if comp.StrengthArcana {
				strengths = append(strengths, a.t("companions.str_arcana"))
			}
			if len(strengths) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
					for _, s := range strengths {
						drawPill(s, pillPositive)
					}
				})
			}
		})
	})
}

func (a *App) renderCompanionSkillSection(comp *gamedata.CompanionEntry) {
	if comp.SpecialActionName == "" && comp.SpecialActionDescription == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("companions.section_skill"), "", nil, func() {
		kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(6)), toneCard).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				ui.Text(comp.SpecialActionName).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground)).Selectable()
				if comp.SkillTypeName != "" {
					drawPill(comp.SkillTypeName, pillAccent)
				}
				if comp.SkillCost > 0 {
					drawPill(a.tf("companions.skill_cost", "cost", formatInt(comp.SkillCost)), pillOutline)
				}
			})
			if comp.SpecialActionDescription != "" {
				ui.Text(comp.SpecialActionDescription).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
			}
		})
	})
}

func (a *App) renderCompanionLoreSection(comp *gamedata.CompanionEntry) {
	if comp.Description == "" && comp.DescriptionEnhanced == "" && comp.Tooltip == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("companions.section_lore"), "", nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			// 基础说明与风味引言并排展示，风味引言宽度较小、位于右侧
			switch {
			case comp.Description != "" && comp.Tooltip != "":
				ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Stretch)).Children(func() {
					kitBlock(ui.Column().Style(style.Grow(5), style.Shrink(1), style.MinWidth(0), style.Padding(10, 14), style.Gap(4)), toneCard).Children(func() {
						ui.Text(a.t("companions.lore_desc")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted))
						ui.Text(comp.Description).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
					})
					kitBlock(ui.Column().Style(style.Grow(2), style.Shrink(1), style.MinWidth(180), style.Padding(10, 14), style.Gap(4)), toneCard).Children(func() {
						ui.Text(a.t("companions.lore_tooltip")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted))
						ui.Text(comp.Tooltip).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.muted)).Selectable()
					})
				})
			case comp.Description != "":
				kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("companions.lore_desc")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted))
					ui.Text(comp.Description).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
				})
			case comp.Tooltip != "":
				kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("companions.lore_tooltip")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted))
					ui.Text(comp.Tooltip).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.muted)).Selectable()
				})
			}
			if comp.DescriptionEnhanced != "" && comp.DescriptionEnhanced != comp.Description {
				kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("companions.lore_enhanced")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted))
					ui.Text(comp.DescriptionEnhanced).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
				})
			}
		})
	})
}

func (a *App) renderCompanionItemSection(keyPrefix string, comp *gamedata.CompanionEntry, onJumpItem func(int)) {
	if comp.ItemID <= 0 || comp.ItemName == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("companions.section_item"), "", nil, func() {
		btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-item-%d", keyPrefix, comp.ItemID)).
			Label(comp.ItemName).Style(style.Width(style.Fill), style.Padding(8, 12), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)))
		btn.Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				a.drawGameIcon(comp.ItemIconID, false, 28, t.radius.md)
				ui.Text(comp.ItemName).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
				numTextf("#%d", comp.ItemID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
			})
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				ui.Text(a.t("companions.open_item")).Style(style.FontSize(t.text.xs), style.TextColor(t.primary), style.SingleLine(true))
				ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.TextColor(t.primary))
			})
		})
		btn.OnClick(func() {
			if onJumpItem != nil {
				onJumpItem(comp.ItemID)
				a.markDirty()
			}
		})
	})
}
