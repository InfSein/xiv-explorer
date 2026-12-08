package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) leveScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("leves.scope_all")},
		{mode: "craft", label: a.t("leves.scope_craft")},
		{mode: "gathering", label: a.t("leves.scope_gathering")},
		{mode: "battle", label: a.t("leves.scope_battle")},
		{mode: "company", label: a.t("leves.scope_company")},
	}
}

func (a *App) renderLevesView() {
	kitResizer("leve-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_leve_list"),
		func() { a.renderLeveListPane() },
		func() { a.renderLeveDetailPane() },
	)
}

func (a *App) hasLeveFilter() bool {
	return strings.TrimSpace(a.leveQuery.Q) != "" ||
		a.leveQuery.Kind != "all" ||
		a.leveQuery.AssignmentTypeID > 0 ||
		a.leveQuery.NewOnly
}

func (a *App) resetLeveFilters() {
	a.leveQuery = gamedata.LeveSearchQuery{
		Kind:     "all",
		Page:     1,
		PageSize: 30,
	}
	a.refreshLeves()
}

func (a *App) renderLeveListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 10, 12), style.Gap(8), style.BorderColor(t.border), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Baseline), style.Grow(1), style.Shrink(1)).Children(func() {
					ui.Text(a.t("leves.title")).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.leveRes.Total))
					}).Style(style.FontFeatures("tnum"), style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				})
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasLeveFilter() {
							kitButton("leve-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetLeveFilters()
								a.markDirty()
							})
						}
					})
					typeOpts := []selectOption[int]{{value: 0, label: a.t("leves.all_roles")}}
					if a.status != nil {
						for _, at := range a.status.LeveAssignmentTypes {
							typeOpts = append(typeOpts, selectOption[int]{
								value: at.ID,
								label: fmt.Sprintf("%s (%d)", at.Name, at.Count),
							})
						}
					}
					kitSelect("leve-assign-select", &a.leveQuery.AssignmentTypeID, typeOpts, 136, 200, true, func() {
						a.leveQuery.Page = 1
						a.refreshLeves()
						a.markDirty()
					})
				})
			})

			// 页面内置搜索栏
			a.renderPageSearchInput("leve-page-search", &a.leveQuery.Q, a.t("search.leve_placeholder"), a.t("search.leve_label"), func() {
				a.leveQuery.Page = 1
				a.refreshLeves()
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
				for _, f := range a.leveScopeFilters() {
					active := a.leveQuery.Kind == f.mode
					kitToggleChip("l-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.leveQuery.Kind = f.mode
						a.leveQuery.Page = 1
						a.refreshLeves()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("l-scope-latest-new", a.latestLeveCount(), a.leveQuery.NewOnly, func() {
					a.leveQuery.NewOnly = !a.leveQuery.NewOnly
					a.leveQuery.Page = 1
					a.refreshLeves()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				if len(a.leveRes.Items) == 0 {
					kitEmpty(icoClipboard, a.t("leves.empty_title"), a.t("leves.empty_desc"), func() {
						kitButton("leve-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetLeveFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("leve-list-scroll").TrackScroll(a.leveListScroll).Style(style.Grow(1), style.Shrink(1)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(6, 8), style.Gap(2)).Children(func() {
							for _, lv := range a.leveRes.Items {
								isSel := lv.ID == a.selectedLeveID
								fav := a.isFavorite(config.RecordKindLeve, lv.ID)
								lid := lv.ID
								a.renderLeveListRow(fmt.Sprintf("leve-row-%d", lid), lv, isSel, fav, &a.scrollLeveListToID).OnClick(func() {
									a.selectLeve(lid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"leve-pg",
					a.leveRes.Page,
					a.leveRes.TotalPages,
					&a.levePageStr,
					func(next int) {
						a.leveQuery.Page = next
						a.refreshLeves()
					},
				)
			})
		})
	})
}

func leveKindPillKind(kind string) pillKind {
	switch kind {
	case "craft":
		return pillWarning
	case "gathering":
		return pillPositive
	case "company":
		return pillAccent
	default:
		return pillNeutral
	}
}

// renderLeveListRow 绘制单条理符列表行（供「理符」页面与「收藏」理符标签页复用）。
func (a *App) renderLeveListRow(key string, lv gamedata.LeveEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(10), style.Radius(t.radius.lg), style.Align(style.Center), style.Cursor(style.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	iconID := lv.AssignmentTypeIconID
	if iconID <= 0 {
		iconID = lv.IconCityState
	}
	row.Children(func() {
		a.drawGameIcon(iconID, false, 32, t.radius.md)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(lv.NameCn).Style(style.FontSize(t.text.sm), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					if a.isNewLeve(lv.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(style.Width(11), style.Height(11), style.TextColor(t.attention))
					}
					numTextf("#%d", lv.ID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
				sub := nonEmptyStr(lv.AssignmentTypeName, nonEmptyStr(lv.ClassJobCategoryName, lv.LeveKindLabel))
				ui.Text(sub).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				meta := ""
				if lv.ClassJobLevel > 0 {
					meta = fmt.Sprintf("Lv.%d", lv.ClassJobLevel)
				}
				numText(meta).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
			})
		})
	})
	a.attachLeveContextMenu(row, lv)
	if scrollToID != nil && lv.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		*scrollToID = 0
	}
	return row
}

type leveDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	leve           *gamedata.LeveEntry
	scroll         *ui.ScrollState
	onJumpItem     func(int)
}

func (a *App) renderLeveDetailPane() {
	a.renderLeveDetailWithOpts(leveDetailPaneOpts{
		keyPrefix:  "wb-leve",
		leve:       a.selectedLeve,
		scroll:     a.leveDetailScroll,
		onJumpItem: a.inspectItemFromOtherTab,
	})
}

func (a *App) renderLeveDetailWithOpts(opts leveDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Grow(1), style.Shrink(1), style.Height(style.Fill)).Children(func() {
		lv := opts.leve
		if lv == nil {
			kitEmpty(icoClipboard, a.t("leves.detail_empty_title"), a.t("leves.detail_empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.inspectItemFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.leveDetailScroll
		}

		ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 16), style.Gap(10), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				numText(a.tf("leves.id_header", "id", fmt.Sprintf("%d", lv.ID))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_leves"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectLeveFromOtherTab(lv.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindLeve, lv.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindLeve, lv.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MaxWidth(880), style.Gap(20)).Children(func() {
					iconID := lv.AssignmentTypeIconID
					if iconID <= 0 {
						iconID = lv.IconCityState
					}
					ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
						a.drawGameIcon(iconID, false, 52, t.radius.xl)
						ui.Column().Style(style.Gap(6), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
								a.renderDetailPrimaryNameWithCopy(opts.keyPrefix, lv.ID, lv.NameCn)
								if a.isNewLeve(lv.ID) {
									a.drawLatestBadge()
								}
								numTextf("#%d", lv.ID).Style(style.FontSize(t.text.xs), style.TextColor(t.muted)).Selectable()
							})
							a.renderDetailSecondaryNamesWithCopy(opts.keyPrefix, lv.ID, lv.NameCn, lv.NameJa, lv.NameEn)
							var meta []string
							meta = append(meta, lv.AssignmentTypeName)
							if lv.ClassJobLevel > 0 {
								meta = append(meta, fmt.Sprintf("Lv.%d", lv.ClassJobLevel))
							}
							if lv.ClassJobCategoryName != "" {
								meta = append(meta, lv.ClassJobCategoryName)
							}
							if lv.TownName != "" {
								meta = append(meta, a.tf("leves.town", "name", lv.TownName))
							}
							if lv.ClientName != "" {
								meta = append(meta, a.tf("leves.client", "name", lv.ClientName))
							}
							numText(strings.Join(meta, " · ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
						})
					})

					if lv.DescriptionCn != "" {
						kitBlock(ui.Box().Style(style.Width(style.Fill), style.Padding(10, 14)), toneCard).Children(func() {
							ui.Text(lv.DescriptionCn).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
						})
					}

					expStr := a.tf("common.exp_amount", "amount", formatInt(lv.ExpReward))
					if lv.ExpReward <= 0 {
						expStr = a.t("common.none")
					}
					gilStr := a.tf("common.gil_amount", "amount", formatInt(lv.GilReward))
					if lv.GilReward <= 0 {
						gilStr = a.t("common.none")
					}
					kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
						drawMetricSplitCell(a.t("leves.base_exp"), expStr, false)
						drawMetricSplitCell(a.t("leves.gil_reward"), gilStr, true)
						drawMetricSplitCell(a.t("leves.kind_label"), nonEmptyStr(lv.LeveKindLabel, emptyPlaceholder), true)
					})

					// 消耗与时限独立模块
					drawDetailSection(a.t("leves.cost_limit"), "", nil, func() {
						kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14)), toneCard).Children(func() {
							var lines []string
							if lv.TimeLimit > 0 {
								lines = append(lines, a.tf("leves.time_limit_line", "min", fmt.Sprintf("%d", lv.TimeLimit)))
							}
							lines = append(lines, a.tf("leves.allowance_line", "count", fmt.Sprintf("%d", max(1, lv.AllowanceCost))))
							numText(strings.Join(lines, "\n")).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
						})
					})

					// 接取与执行地点
					if lv.PlaceNameIssued != "" || lv.PlaceNameStart != "" || lv.LevemeteLocation != nil || lv.StartLocation != nil || lv.GatheringTargetLocation != nil {
						drawDetailSection(a.t("leves.locations_title"), "", nil, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
								if lv.PlaceNameIssued != "" || lv.LevemeteLocation != nil {
									ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
										ui.Text(a.tf("leves.issued_at", "name", nonEmptyStr(lv.PlaceNameIssued, a.t("leves.issued_fallback")))).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground))
										if lv.LevemeteLocation != nil {
											a.renderMapLocationBtn(fmt.Sprintf("lv-issued-map-%d", lv.ID), lv.NameCn, a.t("leves.map_issued_sub"), lv.LevemeteLocation)
										}
									})
								}
								if lv.PlaceNameStart != "" || lv.StartLocation != nil {
									ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
										zone := lv.PlaceNameStart
										if lv.PlaceNameStartZone != "" && lv.PlaceNameStartZone != zone {
											zone += " · " + lv.PlaceNameStartZone
										}
										ui.Text(a.tf("leves.target_zone", "name", nonEmptyStr(zone, a.t("leves.start_fallback")))).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground))
										if lv.StartLocation != nil {
											a.renderMapLocationBtn(fmt.Sprintf("lv-start-map-%d", lv.ID), lv.NameCn, a.t("leves.map_start_sub"), lv.StartLocation)
										}
									})
								}
								if lv.GatheringTargetLocation != nil {
									ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
										ui.Text(a.t("leves.gather_area")).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground))
										a.renderMapLocationBtn(fmt.Sprintf("lv-gath-map-%d", lv.ID), lv.NameCn, a.t("leves.map_gather_sub"), lv.GatheringTargetLocation)
									})
								}
							})
						})
					}

					// 制作理符交纳物品
					if len(lv.TurnInItems) > 0 {
						meta := ""
						if lv.CraftRepeats > 0 {
							meta = a.tf("leves.turnin_repeats", "repeats", fmt.Sprintf("%d", lv.CraftRepeats), "total", fmt.Sprintf("%d", 1+lv.CraftRepeats))
						}
						drawDetailSection(a.t("leves.turnin_title"), meta, nil, func() {
							ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
								for idx, ti := range lv.TurnInItems {
									btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("lv-turn-%d-%d", lv.ID, idx)).Label(a.tf("common.view_item", "name", ti.ItemName)).
										Style(style.MinWidth(240), style.Grow(1), style.Shrink(1), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
									btn.Children(func() {
										ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
											a.drawGameIcon(ti.IconID, false, 26, t.radius.md)
											ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
												ui.Text(ti.ItemName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true))
												if lv.CraftRepeats > 0 {
													numText(a.tf("leves.turnin_round_total", "per", fmt.Sprintf("%d", ti.Count), "total", fmt.Sprintf("%d", ti.Count*(1+lv.CraftRepeats)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
												}
											})
										})
										numTextf("×%d", ti.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
									})
									btn.OnClick(func() {
										onJumpItem(ti.ItemID)
									})
								}
							})
						})
					}

					// 采集/佣兵/军队目标明细
					hasDetails := lv.RuleName != "" || lv.FishingSpotName != "" || lv.SpearfishingPlaceName != "" ||
						len(lv.Objectives) > 0 || len(lv.CombatTargets) > 0 || len(lv.RequiredObjectiveItems) > 0
					if hasDetails {
						drawDetailSection(a.t("leves.rules_title"), lv.RuleName, nil, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
								if lv.FishingSpotName != "" {
									ui.Text(a.tf("leves.fishing_spot", "name", lv.FishingSpotName)).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
								}
								if lv.SpearfishingPlaceName != "" {
									ui.Text(a.tf("leves.spearfishing_spot", "name", lv.SpearfishingPlaceName)).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
								}
								for _, obj := range lv.Objectives {
									ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
										ui.Box().Style(style.Width(6), style.Height(18), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
											ui.Box().Style(style.Width(4), style.Height(4), style.Radius(t.radius.full), style.Background(t.idle))
										})
										ui.Text(obj).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued), style.Grow(1), style.Shrink(1))
									})
								}
								if len(lv.CombatTargets) > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
										for idx, ct := range lv.CombatTargets {
											ui.Row().Key(fmt.Sprintf("lv-bnpc-%d-%d", lv.ID, idx)).Style(style.Padding(5, 9), style.Radius(t.radius.md), style.Background(t.card), style.Gap(6), style.Align(style.Center)).Children(func() {
												ui.Text(ct.BNpcName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground))
												if ct.Level > 0 {
													numTextf("Lv.%d", ct.Level).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
												}
												if ct.Count > 0 {
													numTextf("×%d", ct.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText))
												}
											})
										}
									})
								}
								if len(lv.RequiredObjectiveItems) > 0 {
									ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
										for idx, oi := range lv.RequiredObjectiveItems {
											ui.Row().Key(fmt.Sprintf("lv-objitem-%d-%d", lv.ID, idx)).Style(style.Padding(5, 9), style.Radius(t.radius.md), style.Background(t.card), style.Gap(6), style.Align(style.Center)).Children(func() {
												ui.Text(oi.ItemName).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground))
												numTextf("×%d", oi.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText))
												if oi.DropRate > 0 {
													numTextf("%d%%", oi.DropRate).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
												}
											})
										}
									})
								}
							})
						})
					}

					// 概率奖励道具池
					if len(lv.RewardGroups) > 0 {
						drawDetailSection(a.t("leves.reward_pool_title"), a.tf("leves.reward_pool_meta", "count", fmt.Sprintf("%d", len(lv.RewardGroups))), nil, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
								for gIdx, grp := range lv.RewardGroups {
									if gIdx > 0 {
										kitSeparator(false)
									}
									ui.Column().Key(fmt.Sprintf("lv-rgrp-%d-%d", lv.ID, gIdx)).Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
										numText(a.tf("leves.drop_prob", "pct", fmt.Sprintf("%d", grp.ProbabilityPercent))).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground))
										ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true)).Children(func() {
											for iIdx, ri := range grp.Items {
												btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("lv-ritem-%d-%d-%d", lv.ID, gIdx, iIdx)).Label(a.tf("common.view_item", "name", ri.ItemName)).
													Style(style.Padding(4, 8), style.Radius(t.radius.md)))
												btn.Children(func() {
													ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
														a.drawGameIcon(ri.IconID, ri.IsHQ, 18, t.radius.xs)
														ui.Text(ri.ItemName).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground), style.SingleLine(true))
														if ri.IsHQ {
															drawPill("HQ", pillWarning)
														}
														numTextf("×%d", ri.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true))
													})
												})
												btn.OnClick(func() {
													onJumpItem(ri.ItemID)
												})
											}
										})
									})
								}
							})
						})
					}
				})
			})
		})
	})
}

func nonEmptyStr(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
