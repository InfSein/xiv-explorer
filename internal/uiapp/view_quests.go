package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) questScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("quests.scope_all")},
		{mode: "msq", label: a.t("quests.scope_msq")},
		{mode: "feature", label: a.t("quests.scope_feature")},
		{mode: "repeatable", label: a.t("quests.scope_repeatable")},
		{mode: "with_item", label: a.t("quests.scope_with_item")},
		{mode: "with_cutscene", label: a.t("quests.scope_with_cutscene")},
	}
}

func (a *App) renderQuestsView() {
	kitResizer("quest-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_quest_list"),
		func() { a.renderQuestListPane() },
		func() { a.renderQuestDetailPane() },
	)
}

func (a *App) hasQuestFilter() bool {
	return strings.TrimSpace(a.questQuery.Q) != "" ||
		a.questQuery.Filter != "all" ||
		a.questQuery.SectionID >= 0 ||
		a.questQuery.ExpansionID >= 0 ||
		a.questQuery.NewOnly
}

func (a *App) resetQuestFilters() {
	a.questQuery = gamedata.QuestSearchQuery{
		SectionID:   -1,
		ExpansionID: -1,
		Filter:      "all",
		Page:        1,
		PageSize:    30,
	}
	a.refreshQuests()
}

func (a *App) renderQuestListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 10, 12), style.Gap(8), style.BorderColor(t.border), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Baseline), style.Grow(1), style.Shrink(1)).Children(func() {
					ui.Text(a.t("quests.title")).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.questRes.Total))
					}).Style(style.FontFeatures("tnum"), style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				})
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasQuestFilter() {
							kitButton("quest-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetQuestFilters()
								a.markDirty()
							})
						}
					})
					secOpts := []selectOption[int]{{value: -1, label: a.t("quests.all_sections")}}
					if a.status != nil {
						for _, sec := range a.status.QuestSections {
							secOpts = append(secOpts, selectOption[int]{
								value: sec.ID,
								label: fmt.Sprintf("%s (%d)", sec.Name, sec.Count),
							})
						}
					}
					kitSelect("quest-sec-select", &a.questQuery.SectionID, secOpts, 136, 220, true, func() {
						a.questQuery.Page = 1
						a.refreshQuests()
						a.markDirty()
					})
				})
			})

			// 页面内置搜索栏
			a.renderPageSearchInput("quest-page-search", &a.questQuery.Q, a.t("search.quest_placeholder"), a.t("search.quest_label"), func() {
				a.questQuery.Page = 1
				a.refreshQuests()
			})

			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
				for _, f := range a.questScopeFilters() {
					active := a.questQuery.Filter == f.mode
					kitToggleChip("q-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.questQuery.Filter = f.mode
						a.questQuery.Page = 1
						a.refreshQuests()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("q-scope-latest-new", a.latestQuestCount(), a.questQuery.NewOnly, func() {
					a.questQuery.NewOnly = !a.questQuery.NewOnly
					a.questQuery.Page = 1
					a.refreshQuests()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				if len(a.questRes.Items) == 0 {
					kitEmpty(icoScroll, a.t("quests.empty_title"), a.t("quests.empty_desc"), func() {
						kitButton("quest-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetQuestFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("quest-list-scroll").TrackScroll(a.questListScroll).Style(style.Grow(1), style.Shrink(1)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(6, 8), style.Gap(2)).Children(func() {
							for _, q := range a.questRes.Items {
								isSel := q.ID == a.selectedQuestID
								fav := a.isFavorite(config.RecordKindQuest, q.ID)
								qid := q.ID
								a.renderQuestListRow(fmt.Sprintf("quest-row-%d", qid), q, isSel, fav, &a.scrollQuestListToID).OnClick(func() {
									a.selectQuest(qid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"quest-pg",
					a.questRes.Page,
					a.questRes.TotalPages,
					&a.questPageStr,
					func(next int) {
						a.questQuery.Page = next
						a.refreshQuests()
					},
				)
			})
		})
	})
}

// formatQuestRowType 生成任务列表行左下角的任务类型文本。
func (a *App) formatQuestRowType(q gamedata.QuestEntry) string {
	if q.IsMSQ {
		return a.t("quests.type_msq")
	}
	if q.GenreName != "" {
		return q.GenreName
	}
	if q.SectionName != "" {
		return q.SectionName
	}
	if q.IsFeature {
		return a.t("quests.type_feature")
	}
	if q.IsRepeatable {
		if q.RepeatIntervalLabel == a.t("gamedata.quest.repeat_daily") || q.RepeatIntervalLabel == "每日可重复" {
			return a.t("quests.type_daily")
		}
		if q.RepeatIntervalLabel == a.t("gamedata.quest.repeat_weekly") || q.RepeatIntervalLabel == "每周可重复" {
			return a.t("quests.type_weekly")
		}
		return a.t("quests.type_repeatable")
	}
	return a.t("quests.type_side")
}

// formatQuestRowMeta 生成任务列表行右下角的等级文本。
func formatQuestRowMeta(q gamedata.QuestEntry) string {
	if q.Level > 0 {
		return fmt.Sprintf("Lv.%d", q.Level)
	}
	return ""
}

// renderQuestListRow 绘制单条任务列表行（供「任务」页面与「收藏」任务标签页复用）。
func (a *App) renderQuestListRow(key string, q gamedata.QuestEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(10), style.Radius(t.radius.lg), style.Align(style.Center), style.Cursor(style.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	title := gamedata.CleanQuestTitle(q.NameCn)
	if title == "" {
		title = q.NameCn
	}
	row.Children(func() {
		a.drawGameIcon(q.IconID, false, 32, t.radius.md)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(title).Style(style.FontSize(t.text.sm), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					if a.isNewQuest(q.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(style.Width(11), style.Height(11), style.TextColor(t.attention))
					}
					numTextf("#%d", q.ID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(a.formatQuestRowType(q)).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				numText(formatQuestRowMeta(q)).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
			})
		})
	})
	a.attachQuestContextMenu(row, q)
	if scrollToID != nil && q.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		*scrollToID = 0
	}
	return row
}

type questDetailPaneOpts struct {
	keyPrefix        string
	showOpenInMain   bool
	quest            *gamedata.QuestEntry
	questText        *gamedata.QuestTextData
	textLoading      bool
	cutscenes        []gamedata.QuestCutsceneEntry
	cutscenesLoading bool
	summaryOpen      *bool
	dialogueOpen     *bool
	scroll           *ui.ScrollState
	onJumpItem       func(int)
	onJumpQuest      func(int)
	onJumpBGM        func(int)
}

func (a *App) renderQuestDetailPane() {
	a.renderQuestDetailWithOpts(questDetailPaneOpts{
		keyPrefix:        "wb-quest",
		quest:            a.selectedQuest,
		questText:        a.selectedQuestText,
		textLoading:      a.questTextLoading,
		cutscenes:        a.selectedQuestCutscenes,
		cutscenesLoading: a.questCutscenesLoading,
		summaryOpen:      &a.questSummaryOpen,
		dialogueOpen:     &a.questDialogueOpen,
		scroll:           a.questDetailScroll,
		onJumpItem:       a.inspectItemFromOtherTab,
		onJumpQuest:      a.jumpToQuest,
		onJumpBGM:        a.inspectBGMFromOtherTab,
	})
}

func (a *App) renderQuestDetailWithOpts(opts questDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Grow(1), style.Shrink(1), style.Height(style.Fill)).Children(func() {
		q := opts.quest
		if q == nil {
			kitEmpty(icoScroll, a.t("quests.detail_empty_title"), a.t("quests.detail_empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.inspectItemFromOtherTab
		}
		onJumpQuest := opts.onJumpQuest
		if onJumpQuest == nil {
			onJumpQuest = a.jumpToQuest
		}
		onJumpBGM := opts.onJumpBGM
		if onJumpBGM == nil {
			onJumpBGM = a.inspectBGMFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.questDetailScroll
		}
		summaryOpen := opts.summaryOpen
		if summaryOpen == nil {
			summaryOpen = &a.questSummaryOpen
		}
		dialogueOpen := opts.dialogueOpen
		if dialogueOpen == nil {
			dialogueOpen = &a.questDialogueOpen
		}

		ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 16), style.Gap(10), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				numText(a.tf("quests.id_header", "id", fmt.Sprintf("%d", q.ID), "internal", q.InternalID)).
					Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Shrink(1))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_quests"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectQuestFromOtherTab(q.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindQuest, q.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindQuest, q.ID)
					a.markDirty()
				})
				if q.ExpansionName != "" {
					drawPill(q.ExpansionName, pillNeutral)
				}
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MaxWidth(880), style.Gap(18)).Children(func() {
					// 1. 头部摘要（类型图标 + 中/日/英标题 + 元数据 + 任务专属徽章）
					a.renderQuestDetailHero(opts.keyPrefix, q)

					// 2. 任务详情图片（1128×360 横幅插图，参考网页排版紧随标题下方）
					a.renderQuestBannerImage(q)

					// 3. 报酬与解锁（数值概览 + 道具奖励 + 解锁奖励）
					a.renderQuestRewardsSection(q, onJumpItem)

					// 4. 任务概要与目的（成功解析时显示，默认折叠防剧透）
					a.renderQuestSummarySection(opts.keyPrefix, q, opts.questText, opts.textLoading, summaryOpen)

					// 5. 接取与交付 NPC 及地点坐标
					a.renderQuestNPCsSection(q)

					// 6. 接取条件与前置要求
					a.renderQuestRequirementsSection(q, onJumpQuest)

					// 7. 关联过场动画与所用 BGM（点击曲目直跳音乐页）
					a.renderQuestCutscenesSection(opts.keyPrefix, q, opts.cutscenes, opts.cutscenesLoading, onJumpBGM)

					// 8. 任务对话文本（成功解析时显示，默认折叠防剧透）
					a.renderQuestDialogueSection(opts.keyPrefix, q, opts.questText, dialogueOpen)
				})
			})
		})
	})
}

func (a *App) renderQuestDetailHero(keyPrefix string, q *gamedata.QuestEntry) {
	t := themeOf()
	title := gamedata.CleanQuestTitle(q.NameCn)
	if title == "" {
		title = q.NameCn
	}

	ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
		a.drawGameIcon(q.IconID, false, 52, t.radius.xl)

		ui.Column().Style(style.Gap(6), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				a.renderDetailPrimaryNameWithCopy(keyPrefix, q.ID, title)
				if a.isNewQuest(q.ID) {
					a.drawLatestBadge()
				}
				numTextf("#%d", q.ID).Style(style.FontSize(t.text.xs), style.TextColor(t.muted)).Selectable()
			})
			a.renderDetailSecondaryNamesWithCopy(keyPrefix, q.ID, title, q.NameJa, q.NameEn)

			var meta []string
			if q.SectionName != "" {
				meta = append(meta, q.SectionName)
			}
			if q.CategoryName != "" && q.CategoryName != q.SectionName {
				meta = append(meta, q.CategoryName)
			}
			if q.GenreName != "" {
				meta = append(meta, q.GenreName)
			}
			if q.Level > 0 {
				lvlStr := fmt.Sprintf("Lv.%d", q.Level)
				if q.LevelMax > q.Level {
					lvlStr = fmt.Sprintf("Lv.%d~%d", q.Level, q.LevelMax)
				}
				meta = append(meta, lvlStr)
			}
			if q.ClassJobCategoryName != "" {
				meta = append(meta, q.ClassJobCategoryName)
			}
			if q.PlaceName != "" {
				meta = append(meta, q.PlaceName)
			}
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				if len(meta) > 0 {
					numText(strings.Join(meta, " · ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
				}
				if q.IsMSQ {
					drawPill(a.t("quests.type_msq"), pillWarning)
				}
				if q.IsFeature {
					drawPill(a.t("quests.type_feature"), pillAccent)
				}
				if q.IsRepeatable {
					lbl := q.RepeatIntervalLabel
					if lbl == "" {
						lbl = a.t("quests.badge_repeatable")
					}
					drawPill(lbl, pillPositive)
				}
				if q.HasLevelSync {
					drawPill(a.t("quests.badge_level_sync"), pillNeutral)
				}
				if q.IsJobFixed {
					drawPill(a.t("quests.badge_job_fixed"), pillNeutral)
				}
			})
		})

		if q.SpecialIconID > 0 {
			specSig := a.bitmaps.GetIconSignal(a.service, a.win, q.SpecialIconID, false)
			if specSig != nil {
				ui.DynamicOn(specSig.Get, func(bmp *ui.Bitmap) {
					if bmp != nil {
						ui.Box().Style(style.Width(60), style.Height(74), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Image(bmp).Fit(ui.Contain).Style(style.Width(60), style.Height(74))
						})
					}
				})
			}
		}
	})
}

func (a *App) renderQuestBannerImage(q *gamedata.QuestEntry) {
	if q.BannerIconID <= 0 {
		return
	}
	t := themeOf()
	sig := a.bitmaps.GetIconSignal(a.service, a.win, q.BannerIconID, false)
	if sig == nil {
		return
	}
	ui.DynamicOn(sig.Get, func(bmp *ui.Bitmap) {
		if bmp == nil {
			return
		}
		ui.Box().Style(style.Width(style.Fill), style.MaxWidth(564), style.AspectRatio(1128.0/360.0), style.Radius(t.radius.lg), style.BorderWidth(hairline), style.BorderColor(t.border), style.Background(t.card), style.Overflow(style.Clip)).Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	})
}

func (a *App) renderQuestRewardsSection(q *gamedata.QuestEntry, onJumpItem func(int)) {
	t := themeOf()

	gilStr := a.t("common.none")
	if q.GilReward > 0 {
		gilStr = a.tf("common.gil_amount", "amount", formatInt(q.GilReward))
	}
	expStr := a.t("common.none")
	if q.ExpReward > 0 {
		expStr = a.tf("common.exp_amount", "amount", formatInt(q.ExpReward))
	} else if q.ExpFactor > 0 {
		expStr = a.tf("quests.exp_factor", "factor", fmt.Sprintf("%d", q.ExpFactor))
	}
	extraLabel := a.t("quests.extra_currency_rep")
	var extraParts []string
	if q.CurrencyRewardName != "" && q.CurrencyRewardCount > 0 {
		extraParts = append(extraParts, fmt.Sprintf("%s ×%s", q.CurrencyRewardName, formatInt(q.CurrencyRewardCount)))
	}
	if q.TomestoneName != "" && q.TomestoneCount > 0 {
		extraParts = append(extraParts, fmt.Sprintf("%s ×%s", q.TomestoneName, formatInt(q.TomestoneCount)))
	}
	if q.ReputationReward > 0 {
		extraParts = append(extraParts, a.tf("quests.reputation_plus", "rep", formatInt(q.ReputationReward)))
	}
	extraVal := a.t("common.none")
	if len(extraParts) > 0 {
		extraVal = strings.Join(extraParts, " · ")
	}

	kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
		drawMetricSplitCell(a.t("quests.gil_reward"), gilStr, false)
		drawMetricSplitCell(a.t("quests.exp_reward"), expStr, true)
		drawMetricSplitCell(extraLabel, extraVal, true)
	})

	if len(q.RewardItems) > 0 {
		drawDetailSection(a.t("quests.item_rewards"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(q.RewardItems))), nil, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				for rIdx, ri := range q.RewardItems {
					btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("qrew-%d-%d-%d", q.ID, ri.ItemID, rIdx)).Label(a.tf("common.view_item", "name", ri.ItemName)).
						Style(style.MinWidth(230), style.Grow(1), style.Shrink(1), style.Padding(7, 10), style.Radius(t.radius.lg), style.Justify(style.SpaceBetween), style.Align(style.Center)))
					btn.Children(func() {
						ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							a.drawGameIcon(ri.IconID, ri.IsHQ, 26, t.radius.md)
							ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
								ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
									ui.Text(ri.ItemName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
									if ri.IsHQ {
										drawPill("HQ", pillWarning)
									}
								})
								sub := ri.GroupLabel
								if ri.ClassJobCategory != "" {
									sub += " · " + ri.ClassJobCategory
								}
								ui.Text(sub).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
							})
						})
						numTextf("×%d", ri.Count).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.infoText), style.SingleLine(true), style.NoShrink(true))
					})
					btn.OnClick(func() {
						onJumpItem(ri.ItemID)
					})
				}
			})
		})
	}

	if len(q.Unlocks) > 0 {
		drawDetailSection(a.t("quests.unlocks_title"), a.tf("common.items_count", "count", fmt.Sprintf("%d", len(q.Unlocks))), nil, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				for uIdx, u := range q.Unlocks {
					ui.Row().Key(fmt.Sprintf("qunl-%d-%d", q.ID, uIdx)).Style(style.Padding(6, 10), style.Radius(t.radius.md), style.Background(t.card), style.Gap(6), style.Align(style.Center)).Children(func() {
						if u.IconID > 0 {
							a.drawGameIcon(u.IconID, false, 20, t.radius.sm)
						}
						ui.Text(u.Label).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground))
					})
				}
			})
		})
	}
}

func (a *App) renderQuestNPCsSection(q *gamedata.QuestEntry) {
	if q.IssuerName == "" && q.IssuerLocation == nil && q.TargetName == "" && q.TargetLocation == nil {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("quests.npcs_title"), "", nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			if q.IssuerName != "" || q.IssuerLocation != nil {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						drawPill(a.t("quests.issuer_badge"), pillAccent)
						lbl := q.IssuerName
						if lbl == "" {
							lbl = fmt.Sprintf("NPC #%d", q.IssuerNpcID)
						}
						ui.Text(lbl).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
					})
					if q.IssuerLocation != nil {
						a.renderMapLocationBtn(fmt.Sprintf("q-issuer-map-%d", q.ID), gamedata.CleanQuestTitle(q.NameCn), a.tf("quests.issuer_point", "name", q.IssuerName), q.IssuerLocation)
					}
				})
			}
			if q.TargetName != "" || q.TargetLocation != nil {
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						drawPill(a.t("quests.target_badge"), pillPositive)
						lbl := q.TargetName
						if lbl == "" {
							lbl = fmt.Sprintf("NPC #%d", q.TargetNpcID)
						}
						ui.Text(lbl).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
					})
					if q.TargetLocation != nil {
						a.renderMapLocationBtn(fmt.Sprintf("q-target-map-%d", q.ID), gamedata.CleanQuestTitle(q.NameCn), a.tf("quests.target_point", "name", q.TargetName), q.TargetLocation)
					}
				})
			}
		})
	})
}

func (a *App) renderQuestRequirementsSection(q *gamedata.QuestEntry, onJumpQuest func(int)) {
	hasReqs := len(q.PreviousQuestIDs) > 0 || len(q.QuestLockIDs) > 0 || len(q.InstanceContentNames) > 0 ||
		q.ClassJobRequiredName != "" || q.GrandCompanyName != "" || q.BeastTribeName != "" || q.MountRequiredName != "" || q.IsHouseRequired
	if !hasReqs {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("quests.reqs_title"), "", nil, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			if len(q.PreviousQuestIDs) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
					lbl := a.t("quests.prev_all")
					if q.PreviousQuestJoin == 1 {
						lbl = a.t("quests.prev_any")
					}
					ui.Text(lbl).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					for idx, pqID := range q.PreviousQuestIDs {
						pqName := gamedata.CleanQuestTitle(q.PreviousQuestNames[idx])
						btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("pq-%d-%d", q.ID, pqID)).Label(a.tf("common.view_quest", "name", pqName)).
							Style(style.Padding(4, 9), style.Radius(t.radius.md)))
						btn.Children(func() {
							ui.Text(pqName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.infoText))
						})
						btn.OnClick(func() {
							onJumpQuest(pqID)
						})
					}
				})
			}
			if len(q.QuestLockIDs) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
					ui.Text(a.t("quests.lock_quests")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					for idx, lID := range q.QuestLockIDs {
						lName := gamedata.CleanQuestTitle(q.QuestLockNames[idx])
						btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("qlock-%d-%d", q.ID, lID)).Label(a.tf("common.view_quest", "name", lName)).
							Style(style.Padding(4, 9), style.Radius(t.radius.md)))
						btn.Children(func() {
							ui.Text(lName).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.infoText))
						})
						btn.OnClick(func() {
							onJumpQuest(lID)
						})
					}
				})
			}
			var extraConds []string
			if q.ClassJobRequiredName != "" {
				extraConds = append(extraConds, a.tf("quests.req_job", "name", q.ClassJobRequiredName))
			}
			if q.GrandCompanyName != "" {
				extraConds = append(extraConds, a.tf("quests.req_gc", "name", q.GrandCompanyName))
			}
			if q.BeastTribeName != "" {
				s := a.tf("quests.req_tribe", "name", q.BeastTribeName)
				if q.BeastReputationRank != "" {
					s += " · " + q.BeastReputationRank
				}
				extraConds = append(extraConds, s)
			}
			if q.MountRequiredName != "" {
				extraConds = append(extraConds, a.tf("quests.req_mount", "name", q.MountRequiredName))
			}
			if q.IsHouseRequired {
				extraConds = append(extraConds, a.t("quests.req_house"))
			}
			for _, inst := range q.InstanceContentNames {
				extraConds = append(extraConds, a.tf("quests.req_instance", "name", inst))
			}
			if len(extraConds) > 0 {
				ui.Text(strings.Join(extraConds, "   ·   ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued))
			}
		})
	})
}

// renderQuestCollapsibleSection 绘制防剧透默认折叠区块（仅保留清晰顶部细线与可点击标题行）。
func (a *App) renderQuestCollapsibleSection(key, title, countMeta string, open *bool, body func()) {
	drawCollapsibleDetailSection(key, title, countMeta, open, a.t("quests.spoiler_collapsed"), a.t("quests.spoiler_expanded"), a.markContentDirty, body)
}

func (a *App) renderQuestSummarySection(keyPrefix string, q *gamedata.QuestEntry, qt *gamedata.QuestTextData, textLoading bool, summaryOpen *bool) {
	if qt == nil {
		if textLoading {
			t := themeOf()
			ui.Row().Style(style.Width(style.Fill), style.Padding(14, 0, 0, 0), style.Gap(8), style.Align(style.Center), style.BorderColor(t.border), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				ui.Spinner().Style(style.FontSize(spinnerSizeMd), style.TextColor(t.primary)).Label(a.t("quests.loading_text"))
				ui.Text(a.t("quests.loading_text_desc")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
			})
		}
		return
	}
	if len(qt.Journals) == 0 && len(qt.Objectives) == 0 {
		return
	}

	t := themeOf()
	var metaParts []string
	if len(qt.Journals) > 0 {
		metaParts = append(metaParts, a.tf("quests.summary_journals_meta", "count", fmt.Sprintf("%d", len(qt.Journals))))
	}
	if len(qt.Objectives) > 0 {
		metaParts = append(metaParts, a.tf("quests.summary_objectives_meta", "count", fmt.Sprintf("%d", len(qt.Objectives))))
	}

	a.renderQuestCollapsibleSection(fmt.Sprintf("%s-summary-fold-%d", keyPrefix, q.ID), a.t("quests.summary_title"), strings.Join(metaParts, " · "), summaryOpen, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			if len(qt.Journals) > 0 {
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Text(a.t("quests.journals_heading")).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.subdued))
					for idx, jText := range qt.Journals {
						kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(6)), toneCard).Children(func() {
							if len(qt.Journals) > 1 {
								lbl := a.tf("quests.journal_step", "step", fmt.Sprintf("%d", idx+1))
								if idx == 0 {
									lbl = a.t("quests.journal_start")
								}
								drawPill(lbl, pillNeutral)
							}
							ui.Text(jText).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
						})
					}
				})
			}

			if len(qt.Objectives) > 0 {
				ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
					ui.Text(a.t("quests.objectives_heading")).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.subdued))
					kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 14), style.Gap(6)), toneCard).Children(func() {
						for idx, obj := range qt.Objectives {
							ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
								numTextf("%d.", idx+1).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.muted), style.Width(18), style.NoShrink(true))
								ui.Text(obj).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground), style.Grow(1), style.Shrink(1)).Selectable()
							})
						}
					})
				})
			}
		})
	})
}

func (a *App) renderQuestDialogueSection(keyPrefix string, q *gamedata.QuestEntry, qt *gamedata.QuestTextData, dialogueOpen *bool) {
	if qt == nil || len(qt.Dialogues) == 0 {
		return
	}
	t := themeOf()
	meta := a.tf("quests.dialogue_meta", "count", fmt.Sprintf("%d", len(qt.Dialogues)))

	a.renderQuestCollapsibleSection(fmt.Sprintf("%s-dialogue-fold-%d", keyPrefix, q.ID), a.t("quests.dialogue_title"), meta, dialogueOpen, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			for _, line := range qt.Dialogues {
				padL := float32(14)
				if line.Kind == "answer" {
					padL = 28
				}
				kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(9, 14, 9, padL), style.Gap(5)), toneCard).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						switch line.Kind {
						case "system":
							drawPill(line.Speaker, pillAccent)
						case "question":
							drawPill(line.Speaker, pillWarning)
						case "answer":
							drawPill(line.Speaker, pillOutline)
						case "battle":
							drawPill(line.Speaker, pillNegative)
						default:
							ui.Text(line.Speaker).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
						}
					})
					ui.Text(line.Text).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
				})
			}
		})
	})
}

func (a *App) renderQuestCutscenesSection(keyPrefix string, q *gamedata.QuestEntry, cutscenes []gamedata.QuestCutsceneEntry, loading bool, onJumpBGM func(int)) {
	if q == nil || len(q.Cutscenes) == 0 {
		return
	}
	t := themeOf()
	meta := a.tf("quests.cutscenes_meta", "count", formatInt(len(q.Cutscenes)))
	drawDetailSection(a.t("quests.cutscenes_title"), meta, nil, func() {
		if loading {
			ui.Row().Style(style.Width(style.Fill), style.Padding(4, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Spinner().Style(style.FontSize(spinnerSizeMd), style.TextColor(t.primary)).Label(a.t("quests.loading_cutscenes"))
				ui.Text(a.t("quests.loading_cutscenes")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
			})
			return
		}
		list := cutscenes
		if list == nil && a.service != nil {
			list = a.service.GetQuestCutscenes(q.ID)
		}
		if len(list) == 0 {
			list = make([]gamedata.QuestCutsceneEntry, len(q.Cutscenes))
			for i, ref := range q.Cutscenes {
				list[i] = gamedata.QuestCutsceneEntry{
					CutsceneID: ref.CutsceneID,
					Path:       ref.Path,
					Source:     ref.Source,
				}
			}
		}

		ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			for idx, cs := range list {
				if idx > 0 {
					kitSeparator(false)
				}
				shortName := gamedata.ExtractCutsceneShortName(cs.Path)
				if shortName == "" {
					shortName = fmt.Sprintf("Cutscene #%d", cs.CutsceneID)
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							drawPill(a.tf("quests.cutscene_index", "index", formatInt(idx+1)), pillNeutral)
							ui.Text(shortName).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground)).Selectable()
						})
						numTextf("#%d · %s", cs.CutsceneID, cs.Path).Style(style.FontSize(t.text.micro), style.TextColor(t.muted)).Selectable()
					})

					if len(cs.BGMs) == 0 {
						msg := a.t("quests.cutscene_no_bgm")
						if cs.MissingCutb {
							msg = a.t("quests.cutscene_missing")
						}
						ui.Text(msg).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
						return
					}

					ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
						for bIdx, bgm := range cs.BGMs {
							btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-qcs-%d-%d-%d-%d", keyPrefix, q.ID, cs.CutsceneID, idx, bIdx)).
								Label(fmt.Sprintf("%s #%d", bgm.Title, bgm.BGMID)).
								Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(t.radius.md), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)))
							btn.Children(func() {
								ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
									ui.Icon(icoMusic).Style(style.Width(iconXs), style.Height(iconXs), style.NoShrink(true), style.TextColor(t.primary))
									ui.Text(bgm.Title).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Shrink(1))
									if bgm.SubTitle != "" {
										ui.Text(bgm.SubTitle).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.Shrink(1))
									}
									if bgm.Source == "lua" {
										drawPill(a.t("quests.cutscene_src_lua"), pillAccent)
									}
									numTextf("#%d", bgm.BGMID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
								})
								ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
									ui.Text(a.t("quests.cutscene_jump_bgm")).Style(style.FontSize(t.text.xs), style.TextColor(t.primary), style.SingleLine(true))
									ui.Icon(icoArrowRight).Style(style.Width(12), style.Height(12), style.TextColor(t.primary))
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
		})
	})
}
