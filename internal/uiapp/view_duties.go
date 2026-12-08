package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dutyScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("duties.scope_all")},
		{mode: "dungeon", label: a.t("duties.scope_dungeon")},
		{mode: "trial", label: a.t("duties.scope_trial")},
		{mode: "raid", label: a.t("duties.scope_raid")},
		{mode: "highend", label: a.t("duties.scope_highend")},
		{mode: "duty_support", label: a.t("duties.scope_duty_support")},
		{mode: "pvp", label: a.t("duties.scope_pvp")},
	}
}

func (a *App) renderDutiesView() {
	kitResizer("duty-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_duty_list"),
		func() { a.renderDutyListPane() },
		func() { a.renderDutyDetailPane() },
	)
}

func (a *App) hasDutyFilter() bool {
	return strings.TrimSpace(a.dutyQuery.Q) != "" ||
		(a.dutyQuery.Filter != "" && a.dutyQuery.Filter != "all") ||
		a.dutyQuery.ContentTypeID > 0 ||
		a.dutyQuery.ExpansionID >= 0 ||
		a.dutyQuery.NewOnly
}

func (a *App) resetDutyFilters() {
	a.dutyQuery = gamedata.DutySearchQuery{
		Filter:      "all",
		ExpansionID: -1,
		Page:        1,
		PageSize:    30,
	}
	a.refreshDuties()
}

func (a *App) renderDutyListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("duties.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.dutyRes.Total))
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasDutyFilter() {
							kitButton("duty-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetDutyFilters()
								a.markDirty()
							})
						}
					})
					typeOpts := []selectOption[int]{{value: 0, label: a.t("duties.all_types")}}
					if a.status != nil {
						for _, dt := range a.status.DutyTypes {
							typeOpts = append(typeOpts, selectOption[int]{
								value: dt.ID,
								label: fmt.Sprintf("%s (%d)", dt.Name, dt.Count),
							})
						}
					}
					kitSelect("duty-type-select", &a.dutyQuery.ContentTypeID, typeOpts, 132, 220, true, func() {
						a.dutyQuery.Page = 1
						a.refreshDuties()
						a.markDirty()
					})
				})
			})

			// 页面内置搜索栏
			a.renderPageSearchInput("duty-page-search", &a.dutyQuery.Q, a.t("search.duty_placeholder"), a.t("search.duty_label"), func() {
				a.dutyQuery.Page = 1
				a.refreshDuties()
			})

			// 资料片筛选与快捷分类芯片
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, f := range a.dutyScopeFilters() {
					active := a.dutyQuery.Filter == f.mode
					kitToggleChip("d-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.dutyQuery.Filter = f.mode
						a.dutyQuery.Page = 1
						a.refreshDuties()
						a.markDirty()
					})
				}
				if a.status != nil && len(a.status.DutyExpansions) > 1 {
					expOpts := []selectOption[int]{{value: -1, label: a.t("duties.all_expansions")}}
					for _, ex := range a.status.DutyExpansions {
						expOpts = append(expOpts, selectOption[int]{
							value: ex.ID,
							label: fmt.Sprintf("%s (%d)", ex.Name, ex.Count),
						})
					}
					kitSelect("duty-exp-select", &a.dutyQuery.ExpansionID, expOpts, 118, 210, true, func() {
						a.dutyQuery.Page = 1
						a.refreshDuties()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("d-scope-latest-new", a.latestDutyCount(), a.dutyQuery.NewOnly, func() {
					a.dutyQuery.NewOnly = !a.dutyQuery.NewOnly
					a.dutyQuery.Page = 1
					a.refreshDuties()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.dutyRes.Items) == 0 {
					kitEmpty(icoDungeon, a.t("duties.empty_title"), a.t("duties.empty_desc"), func() {
						kitButton("duty-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetDutyFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("duty-list-scroll").TrackScroll(a.dutyListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
							for _, d := range a.dutyRes.Items {
								isSel := d.ID == a.selectedDutyID
								fav := a.isFavorite(config.RecordKindDuty, d.ID)
								did := d.ID
								a.renderDutyListRow(fmt.Sprintf("duty-row-%d", did), d, isSel, fav, &a.scrollDutyListToID).OnClick(func() {
									a.selectDuty(did)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"duty-pg",
					a.dutyRes.Page,
					a.dutyRes.TotalPages,
					&a.dutyPageStr,
					func(next int) {
						a.dutyQuery.Page = next
						a.refreshDuties()
					},
				)
			})
		})
	})
}

func (a *App) formatDutyRowSubtitle(d gamedata.DutyEntry) string {
	sub := nonEmptyStr(d.ContentTypeName, d.UICategoryName)
	if sub == "" {
		sub = a.t("duties.title")
	}
	if d.TotalPlayers > 0 {
		sub += " · " + a.tf("duties.players_short", "count", formatInt(d.TotalPlayers))
	}
	return sub
}

func formatDutyRowMeta(d gamedata.DutyEntry) string {
	var parts []string
	if d.ClassJobLevelRequired > 0 {
		parts = append(parts, fmt.Sprintf("Lv.%d", d.ClassJobLevelRequired))
	}
	if d.ItemLevelRequired > 0 {
		parts = append(parts, fmt.Sprintf("iLv %d", d.ItemLevelRequired))
	}
	return strings.Join(parts, " · ")
}

// renderDutyListRow 绘制单条副本列表行（供「副本」页面与「收藏」副本标签页复用）。
func (a *App) renderDutyListRow(key string, d gamedata.DutyEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center), s.Cursor(s.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		if d.IconID > 0 {
			a.drawGameIcon(d.IconID, false, 32, t.radius.md)
		} else {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(t.radius.md), s.Background(t.tint(1)), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoDungeon).Style(s.Width(15), s.Height(15), s.TextColor(t.muted))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(d.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.isNewDuty(d.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(s.Width(11), s.Height(11), s.TextColor(t.attention))
					}
					numTextf("#%d", d.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.formatDutyRowSubtitle(d)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				if meta := formatDutyRowMeta(d); meta != "" {
					numText(meta).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
				}
			})
		})
	})
	a.attachDutyContextMenu(row, d)
	if scrollToID != nil && d.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		*scrollToID = 0
	}
	return row
}

type dutyDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	duty           *gamedata.DutyEntry
	scroll         *ui.ScrollState
	onJumpItem     func(int)
	onJumpQuest    func(int)
	onJumpDuty     func(int)
	onJumpBGM      func(int)
}

func (a *App) renderDutyDetailPane() {
	a.renderDutyDetailWithOpts(dutyDetailPaneOpts{
		keyPrefix:   "wb-duty",
		duty:        a.selectedDuty,
		scroll:      a.dutyDetailScroll,
		onJumpItem:  a.inspectItemFromOtherTab,
		onJumpQuest: a.inspectQuestFromOtherTab,
		onJumpDuty:  a.jumpToDuty,
		onJumpBGM:   a.inspectBGMFromOtherTab,
	})
}

func (a *App) renderDutyDetailWithOpts(opts dutyDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
		d := opts.duty
		if d == nil {
			kitEmpty(icoDungeon, a.t("duties.detail_empty_title"), a.t("duties.detail_empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.inspectItemFromOtherTab
		}
		onJumpQuest := opts.onJumpQuest
		if onJumpQuest == nil {
			onJumpQuest = a.inspectQuestFromOtherTab
		}
		onJumpDuty := opts.onJumpDuty
		if onJumpDuty == nil {
			onJumpDuty = a.jumpToDuty
		}
		onJumpBGM := opts.onJumpBGM
		if onJumpBGM == nil {
			onJumpBGM = a.inspectBGMFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.dutyDetailScroll
		}

		// 顶部固定条：编号/代码 + 在主页面打开 + 收藏按钮 + 资料片标签
		ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				headerTxt := a.tf("duties.id_header", "id", fmt.Sprintf("%d", d.ID))
				if d.ShortCode != "" {
					headerTxt = a.tf("duties.id_header_code", "id", fmt.Sprintf("%d", d.ID), "code", d.ShortCode)
				}
				numText(headerTxt).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_duties"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectDutyFromOtherTab(d.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindDuty, d.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindDuty, d.ID)
					a.markDirty()
				})
				if d.ExpansionName != "" {
					drawPill(d.ExpansionName, pillNeutral)
				}
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880), s.Gap(18)).Children(func() {
					// 1. 头部摘要（图标 + 名称 + 副语言 + 分类/特性徽章）
					a.renderDutyDetailHero(opts.keyPrefix, d)

					// 2. 副本横幅插图（1128×360 / 376×120）
					a.renderDutyBannerImage(d)

					// 3. 副本简介
					a.renderDutyDescriptionSection(d)

					// 4. 参加条件、编队规模、规则特性与地图
					a.renderDutyRequirementsSection(opts.keyPrefix, d)

					// 5. 副本报酬（经验、金币、神典石与初见奖励）
					a.renderDutyRewardsSection(opts.keyPrefix, d, onJumpItem)

					// 6. 所属随机任务
					a.renderDutyRoulettesSection(d)

					// 7. 开放任务、前置副本与关联任务
					a.renderDutyLinksSection(opts.keyPrefix, d, onJumpQuest, onJumpDuty)

					// 8. 副本背景音乐与通关音乐
					a.renderDutyBGMsSection(opts.keyPrefix, d, onJumpBGM)
				})
			})
		})
	})
}

func (a *App) renderDutyDetailHero(keyPrefix string, d *gamedata.DutyEntry) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
		if d.IconID > 0 {
			a.drawGameIcon(d.IconID, false, 52, t.radius.xl)
		} else {
			ui.Box().Style(s.Width(52), s.Height(52), s.Radius(t.radius.xl), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoDungeon).Style(s.Width(24), s.Height(24), s.TextColor(t.muted))
			})
		}

		ui.Column().Style(s.Gap(6), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.renderDetailPrimaryNameWithCopy(keyPrefix, d.ID, d.NameCn)
				if a.isNewDuty(d.ID) {
					a.drawLatestBadge()
				}
				numTextf("#%d", d.ID).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
			})

			a.renderDetailSecondaryNamesWithCopy(keyPrefix, d.ID, d.NameCn, d.NameJa, d.NameEn)

			var meta []string
			if d.ContentTypeName != "" {
				meta = append(meta, d.ContentTypeName)
			}
			if d.UICategoryName != "" && d.UICategoryName != d.ContentTypeName {
				meta = append(meta, d.UICategoryName)
			}
			if d.PlaceName != "" && d.PlaceName != d.NameCn {
				meta = append(meta, d.PlaceName)
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if len(meta) > 0 {
					ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
				}
				if d.HighEndDuty || d.ContentTypeID == 28 || d.ContentTypeID == 37 {
					drawPill(a.t("duties.badge_highend"), pillNegative)
				}
				if d.IsPvP {
					drawPill(a.t("duties.badge_pvp"), pillWarning)
				}
				if d.HasDutySupport {
					drawPill(a.t("duties.badge_duty_support"), pillPositive)
				}
				if d.WeekRestriction > 0 {
					drawPill(a.t("duties.badge_weekly"), pillWarning)
				}
				if d.EchoStart > 0 || d.EchoDeath > 0 {
					lbl := a.t("duties.badge_echo")
					if d.EchoStart > 0 {
						lbl = a.tf("duties.badge_echo_start", "pct", fmt.Sprintf("%d", d.EchoStart))
					} else if d.EchoDeath > 0 {
						lbl = a.tf("duties.badge_echo_death", "pct", fmt.Sprintf("%d", d.EchoDeath))
					}
					drawPill(lbl, pillAccent)
				}
			})
		})
	})
}

func (a *App) renderDutyBannerImage(d *gamedata.DutyEntry) {
	if d.ImageID <= 0 {
		return
	}
	t := themeOf()
	sig := a.bitmaps.GetIconSignal(a.service, a.win, d.ImageID, false)
	if sig == nil {
		return
	}
	ui.DynamicOn(sig.Get, func(bmp *ui.Bitmap) {
		if bmp == nil {
			return
		}
		ui.Box().Style(s.Width(s.Fill), s.MaxWidth(564), s.AspectRatio(1128.0/360.0), s.Radius(t.radius.lg), s.BorderWidth(hairline), s.BorderColor(t.border), s.Background(t.card), s.Overflow(s.Clip)).Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

func (a *App) renderDutyDescriptionSection(d *gamedata.DutyEntry) {
	if strings.TrimSpace(d.Description) == "" {
		return
	}
	t := themeOf()
	kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16)), toneCard).Children(func() {
		ui.Text(d.Description).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.subdued)).Selectable()
	})
}

func (a *App) formatDutyPartyComposition(d *gamedata.DutyEntry) (string, string) {
	if d.TotalPlayers <= 0 {
		return a.t("common.none"), ""
	}
	mainStr := a.tf("duties.players_val", "count", formatInt(d.TotalPlayers))
	if d.FreePartyZone {
		// 自由编组公共区（如优雷卡、博兹雅、新月岛、金碟巨豆中心、虚景跳跳乐等）：
		// 展示副本区总人数上限与单队组队上限，而非将最大小队槽位数与单队人数相乘。
		if d.MembersPerParty > 1 && d.MembersPerParty < d.TotalPlayers {
			mainStr = a.tf("duties.free_zone_val",
				"total", formatInt(d.TotalPlayers),
				"per", formatInt(d.MembersPerParty),
			)
		}
	} else if d.PartyCount > 1 && d.MembersPerParty > 0 && d.PartyCount*d.MembersPerParty == d.TotalPlayers {
		mainStr = a.tf("duties.alliance_val",
			"parties", formatInt(d.PartyCount),
			"per", formatInt(d.MembersPerParty),
			"total", formatInt(d.TotalPlayers),
		)
	}
	return mainStr, ""
}

func (a *App) renderDutyRequirementsSection(keyPrefix string, d *gamedata.DutyEntry) {
	t := themeOf()

	lvlStr := a.t("common.none")
	lvlSub := ""
	if d.ClassJobLevelRequired > 0 {
		lvlStr = fmt.Sprintf("Lv.%d", d.ClassJobLevelRequired)
		if d.ClassJobLevelSync > 0 && d.ClassJobLevelSync != d.ClassJobLevelRequired {
			lvlSub = a.tf("duties.level_sync", "lv", fmt.Sprintf("%d", d.ClassJobLevelSync))
		}
	}

	ilvlStr := a.t("common.none")
	ilvlSub := ""
	if d.ItemLevelRequired > 0 {
		ilvlStr = fmt.Sprintf("iLv %d", d.ItemLevelRequired)
	}
	if d.ItemLevelSync > 0 {
		syncLbl := a.tf("duties.ilvl_sync", "ilvl", fmt.Sprintf("%d", d.ItemLevelSync))
		if d.FixedItemLevelSync {
			syncLbl = a.tf("duties.ilvl_fixed_sync", "ilvl", fmt.Sprintf("%d", d.ItemLevelSync))
		}
		if d.ItemLevelRequired > 0 {
			ilvlSub = syncLbl
		} else {
			ilvlStr = syncLbl
		}
	}

	partyStr, partySub := a.formatDutyPartyComposition(d)

	timeStr := a.t("common.none")
	if d.TimeLimitMin > 0 {
		timeStr = a.tf("duties.time_limit_val", "min", formatInt(d.TimeLimitMin))
	}

	lvlVal := lvlStr
	if lvlSub != "" {
		lvlVal += " (" + lvlSub + ")"
	}
	ilvlVal := ilvlStr
	if ilvlSub != "" {
		ilvlVal += " · " + ilvlSub
	}
	partyVal := partyStr
	if partySub != "" {
		partyVal += " · " + partySub
	}

	drawDetailSection(a.t("duties.section_requirements"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			kitBlock(ui.Row().Style(s.Width(s.Fill), s.Overflow(s.Clip)), toneCard).Children(func() {
				drawMetricSplitCell(a.t("duties.kpi_level"), lvlVal, false)
				drawMetricSplitCell(a.t("duties.kpi_ilvl"), ilvlVal, true)
				drawMetricSplitCell(a.t("duties.kpi_party"), partyVal, true)
				drawMetricSplitCell(a.t("duties.kpi_time"), timeStr, true)
			})

			type ruleBadge struct {
				label string
				kind  pillKind
			}
			var rulePills []ruleBadge
			if d.AllowUndersized {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_undersized"), pillOutline})
			} else {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_no_undersized"), pillNeutral})
			}
			if d.AllowMinimumIL {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_min_il"), pillOutline})
			}
			if d.AllowExplorerMode {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_explorer"), pillOutline})
			}
			if d.AllowReplacement {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_replacement"), pillOutline})
			}
			if d.AllowPhoenixDown {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_phoenix"), pillOutline})
			}
			if d.DutyRecorderAllowed {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_recorder"), pillOutline})
			}
			if d.AllowAllianceReg {
				rulePills = append(rulePills, ruleBadge{a.t("duties.rule_alliance_reg"), pillOutline})
			}

			if d.AcceptClassJobCategory != "" || len(rulePills) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if d.AcceptClassJobCategory != "" {
						ui.Text(a.tf("duties.accept_jobs", "jobs", d.AcceptClassJobCategory)).
							Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
					}
					for _, rb := range rulePills {
						drawPill(rb.label, rb.kind)
					}
				})
			}

			if d.MapLocation != nil || d.RegionName != "" || d.ZoneName != "" {
				var locParts []string
				if d.RegionName != "" {
					locParts = append(locParts, d.RegionName)
				}
				if d.ZoneName != "" && d.ZoneName != d.RegionName {
					locParts = append(locParts, d.ZoneName)
				}
				if d.PlaceName != "" && d.PlaceName != d.ZoneName {
					locParts = append(locParts, d.PlaceName)
				}
				if len(locParts) > 0 || d.MapLocation != nil {
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(10), s.Justify(s.SpaceBetween), s.Align(s.Center)), toneCard).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
							ui.Icon(icoMapPin).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.muted))
							locTxt := strings.Join(locParts, " · ")
							if locTxt == "" {
								locTxt = d.NameCn
							}
							ui.Text(locTxt).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
							if d.TerritoryID > 0 {
								numTextf("Territory #%d", d.TerritoryID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
							}
						})
						if d.MapLocation != nil && d.MapLocation.MapPath != "" {
							kitButton(fmt.Sprintf("%s-map-%d", keyPrefix, d.ID), a.t("duties.view_map"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
								a.openMap(MapMarkerData{
									Title:      d.NameCn,
									Subtitle:   d.ContentTypeName,
									RegionName: d.MapLocation.RegionName,
									ZoneName:   d.MapLocation.ZoneName,
									PlaceName:  d.MapLocation.PlaceName,
									MapPath:    d.MapLocation.MapPath,
									CoordX:     d.MapLocation.CoordX,
									CoordY:     d.MapLocation.CoordY,
									NormX:      d.MapLocation.NormX,
									NormY:      d.MapLocation.NormY,
								})
								a.markDirty()
							})
						}
					})
				}
			}
		})
	})
}

func (a *App) renderDutyRewardsSection(keyPrefix string, d *gamedata.DutyEntry, onJumpItem func(int)) {
	totalExp := d.ClearExp + d.BossExpTotal + d.FinalBossExp
	hasRewards := totalExp > 0 || d.ClearGil > 0 || d.NewPlayerBonusExp > 0 || d.NewPlayerBonusGil > 0 ||
		len(d.TomestoneRewards) > 0 || len(d.BonusTomestoneRewards) > 0
	if !hasRewards {
		return
	}
	t := themeOf()

	drawDetailSection(a.t("duties.section_rewards"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			type metricPair struct {
				label string
				value string
			}
			var metrics []metricPair
			if d.ClearExp > 0 {
				metrics = append(metrics, metricPair{label: a.t("duties.reward_clear_exp"), value: formatInt(d.ClearExp)})
			}
			if d.BossExpTotal+d.FinalBossExp > 0 {
				metrics = append(metrics, metricPair{label: a.t("duties.reward_boss_exp"), value: formatInt(d.BossExpTotal + d.FinalBossExp)})
			}
			if d.ClearGil > 0 {
				metrics = append(metrics, metricPair{label: a.t("duties.reward_clear_gil"), value: a.tf("common.gil_amount", "amount", formatInt(d.ClearGil))})
			}
			if d.NewPlayerBonusExp > 0 {
				metrics = append(metrics, metricPair{label: a.t("duties.reward_bonus_exp"), value: formatInt(d.NewPlayerBonusExp)})
			}
			if d.NewPlayerBonusGil > 0 {
				metrics = append(metrics, metricPair{label: a.t("duties.reward_bonus_gil"), value: a.tf("common.gil_amount", "amount", formatInt(d.NewPlayerBonusGil))})
			}
			if len(metrics) > 0 {
				kitBlock(ui.Row().Style(s.Width(s.Fill), s.Overflow(s.Clip)), toneCard).Children(func() {
					for i, m := range metrics {
						drawMetricSplitCell(m.label, m.value, i > 0)
					}
				})
			}

			renderCurrencyGroup := func(title string, list []gamedata.DutyCurrencyReward, tag string) {
				if len(list) == 0 {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(title).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						for idx, r := range list {
							renderInner := func() {
								a.drawGameIcon(r.IconID, false, 24, t.radius.md)
								ui.Text(r.ItemName).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
								numTextf("×%s", formatInt(r.Amount)).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.primary), s.SingleLine(true))
							}
							if r.ItemID > 0 && onJumpItem != nil {
								btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-curr-%s-%d-%d", keyPrefix, tag, r.ItemID, idx)).
									Label(a.tf("common.view_item", "name", r.ItemName)).
									Style(s.Padding(6, 10), s.Radius(t.radius.md), s.Gap(8), s.Align(s.Center)))
								btn.Children(renderInner)
								btn.OnClick(func() {
									onJumpItem(r.ItemID)
								})
							} else {
								kitBlock(ui.Row().Style(s.Padding(6, 10), s.Gap(8), s.Align(s.Center)), toneCard).Children(renderInner)
							}
						}
					})
				})
			}

			renderCurrencyGroup(a.t("duties.reward_tomestones"), d.TomestoneRewards, "clear")
			renderCurrencyGroup(a.t("duties.reward_bonus_tomestones"), d.BonusTomestoneRewards, "bonus")
		})
	})
}

func (a *App) renderDutyRoulettesSection(d *gamedata.DutyEntry) {
	if len(d.Roulettes) == 0 {
		return
	}
	drawDetailSection(a.t("duties.section_roulettes"), formatInt(len(d.Roulettes)), nil, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, r := range d.Roulettes {
				drawPill(r, pillOutline)
			}
		})
	})
}

func (a *App) renderDutyLinksSection(keyPrefix string, d *gamedata.DutyEntry, onJumpQuest, onJumpDuty func(int)) {
	if len(d.UnlockQuests) == 0 && len(d.PrerequisiteDuties) == 0 && len(d.RelatedQuests) == 0 {
		return
	}
	t := themeOf()

	renderLinkGroup := func(title string, refs []gamedata.DutyLinkRef, kind string, onJump func(int)) {
		if len(refs) == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(title).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for idx, ref := range refs {
					btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-link-%s-%d-%d", keyPrefix, kind, ref.ID, idx)).
						Label(ref.Name).Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
					btn.Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
							if ref.IconID > 0 {
								a.drawGameIcon(ref.IconID, false, 22, t.radius.sm)
							}
							ui.Text(ref.Name).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
							numTextf("#%d", ref.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
						})
						ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(t.primary))
					})
					btn.OnClick(func() {
						if onJump != nil {
							onJump(ref.ID)
							a.markDirty()
						}
					})
				}
			})
		})
	}

	drawDetailSection(a.t("duties.section_links"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			renderLinkGroup(a.t("duties.unlock_quests"), d.UnlockQuests, "uq", onJumpQuest)
			renderLinkGroup(a.t("duties.prereq_duties"), d.PrerequisiteDuties, "pd", onJumpDuty)
			renderLinkGroup(a.t("duties.related_quests"), d.RelatedQuests, "rq", onJumpQuest)
		})
	})
}

func (a *App) renderDutyBGMsSection(keyPrefix string, d *gamedata.DutyEntry, onJumpBGM func(int)) {
	if len(d.BGMs) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("duties.section_bgms"), formatInt(len(d.BGMs)), nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for idx, bgm := range d.BGMs {
				btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-bgm-%d-%d", keyPrefix, bgm.BGMID, idx)).
					Label(fmt.Sprintf("%s #%d", bgm.Title, bgm.BGMID)).
					Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
				btn.Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						ui.Icon(icoMusic).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.primary))
						if bgm.Role != "" {
							drawPill(bgm.Role, pillNeutral)
						}
						ui.Text(bgm.Title).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
						if bgm.SubTitle != "" {
							ui.Text(bgm.SubTitle).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
						}
						numTextf("#%d", bgm.BGMID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
					})
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Text(a.t("quests.cutscene_jump_bgm")).Style(s.FontSize(t.text.xs), s.TextColor(t.primary), s.SingleLine(true))
						ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
					})
				})
				btn.OnClick(func() {
					if bgm.BGMID > 0 && onJumpBGM != nil {
						onJumpBGM(bgm.BGMID)
						a.markDirty()
					}
				})
			}
		})
	})
}
