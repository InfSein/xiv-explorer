package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var achFilterModes = []string{"all", "with_title", "with_item"}

func (a *App) achFilterLabels() []string {
	return []string{
		a.t("achievements.filter_all"),
		a.t("achievements.filter_title"),
		a.t("achievements.filter_item"),
	}
}

const (
	achColIDW     float32 = 50
	achColNameW   float32 = 198
	achColCatW    float32 = 62
	achColPointsW float32 = 126
	achColCondMin float32 = 48
	achColRewardW float32 = 213
	achColFavW    float32 = 34
)

func (a *App) hasAchievementFilter() bool {
	return strings.TrimSpace(a.achQuery.Q) != "" ||
		a.achQuery.KindID != 0 ||
		a.achQuery.CategoryID != 0 ||
		a.achQuery.Filter != "all" ||
		a.achQuery.NewOnly
}

func (a *App) resetAchievementFilters() {
	a.achQuery = gamedata.AchievementSearchQuery{Filter: "all", Page: 1, PageSize: 30}
	a.refreshAchievements()
	a.persistLastVisitedAchPage(1)
}

// allAchievementCategories 返回当前加载状态下的全部有效二级分类（兼容仅填充大类或扁平列表的测试数据）。
func (a *App) allAchievementCategories() []gamedata.AchievementCategoryInfo {
	if a.status == nil {
		return nil
	}
	if len(a.status.AchievementCategories) > 0 {
		return a.status.AchievementCategories
	}
	var out []gamedata.AchievementCategoryInfo
	for _, k := range a.status.AchievementKinds {
		out = append(out, k.Categories...)
	}
	return out
}

func (a *App) buildAchievementKindOptions() []selectOption[int] {
	opts := []selectOption[int]{{value: 0, label: a.t("achievements.all_kinds")}}
	if a.status == nil {
		return opts
	}
	opts[0].label = a.tf("achievements.all_kinds_count", "count", fmt.Sprintf("%d", len(a.status.AchievementKinds)))
	for _, k := range a.status.AchievementKinds {
		opts = append(opts, selectOption[int]{
			value: k.ID,
			label: fmt.Sprintf("%s (%d)", k.Name, k.Count),
		})
	}
	return opts
}

func (a *App) buildAchievementCategoryOptions() []selectOption[int] {
	opts := []selectOption[int]{{value: 0, label: a.t("achievements.all_cats")}}
	allCats := a.allAchievementCategories()
	if len(allCats) == 0 {
		return opts
	}

	var matched []gamedata.AchievementCategoryInfo
	for _, cat := range allCats {
		if a.achQuery.KindID == 0 || cat.KindID == a.achQuery.KindID {
			matched = append(matched, cat)
		}
	}
	opts[0].label = a.tf("achievements.all_cats_count", "count", fmt.Sprintf("%d", len(matched)))
	for _, cat := range matched {
		label := fmt.Sprintf("%s (%d)", cat.Name, cat.Count)
		// 未锁定大类时加上大类前缀，避免“整体”“战斗”等重名二级分类难以区分
		if a.achQuery.KindID == 0 && cat.KindName != "" {
			label = fmt.Sprintf("%s · %s (%d)", cat.KindName, cat.Name, cat.Count)
		}
		opts = append(opts, selectOption[int]{
			value: cat.ID,
			label: label,
		})
	}
	return opts
}

func (a *App) onAchievementKindChanged() {
	if a.achQuery.KindID == 0 {
		a.achQuery.CategoryID = 0
	} else if a.achQuery.CategoryID > 0 {
		belongs := false
		for _, cat := range a.allAchievementCategories() {
			if cat.ID == a.achQuery.CategoryID && cat.KindID == a.achQuery.KindID {
				belongs = true
				break
			}
		}
		if !belongs {
			a.achQuery.CategoryID = 0
		}
	}
	a.achQuery.Page = 1
	a.refreshAchievements()
}

func (a *App) onAchievementCategoryChanged() {
	if a.achQuery.CategoryID > 0 {
		for _, cat := range a.allAchievementCategories() {
			if cat.ID == a.achQuery.CategoryID && cat.KindID > 0 {
				a.achQuery.KindID = cat.KindID
				break
			}
		}
	}
	a.achQuery.Page = 1
	a.refreshAchievements()
}

func (a *App) renderAchievementRewardCell(ach gamedata.AchievementEntry) {
	t := themeOf()
	hasTitle := ach.TitleID > 0 && (ach.TitleMasculineCn != "" || ach.TitleFeminineCn != "")
	hasItem := ach.RewardItemID > 0 && ach.RewardItemNameCn != ""

	ui.Column().Style(s.Width(achColRewardW), s.NoShrink(true), s.Gap(4)).Children(func() {
		if !hasTitle && !hasItem {
			ui.Text(emptyPlaceholder).Style(s.FontSize(t.text.xs), s.TextColor(t.idle))
			return
		}
		if hasTitle {
			titleTxt := ach.TitleMasculineCn
			if titleTxt == "" {
				titleTxt = ach.TitleFeminineCn
			} else if ach.TitleFeminineCn != "" && ach.TitleFeminineCn != ach.TitleMasculineCn {
				titleTxt += " / " + ach.TitleFeminineCn
			}
			ui.Text(a.tf("achievements.title_format", "title", titleTxt)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.warningText), s.SingleLine(true))
			for _, sec := range a.secondaryDataLines(titleTxt, ach.TitleNameJa, ach.TitleNameEn) {
				ui.Text(sec.text).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			}
		}
		if hasItem {
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("ach-rew-%d", ach.ID)).Label(a.tf("common.view_item", "name", ach.RewardItemNameCn)).
				Style(s.Width(s.Fill), s.Padding(4, 7), s.Radius(t.radius.md)))
			btn.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					a.drawGameIcon(ach.RewardItemIconID, false, 18, t.radius.xs)
					ui.Text(ach.RewardItemNameCn).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.infoText), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				})
			})
			btn.OnClick(func() {
				a.inspectItemFromOtherTab(ach.RewardItemID)
			})
		}
	})
}

func (a *App) renderAchievementsView() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 集成页头、页面内置搜索栏与筛选控制条（对齐统一页头规范）
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Baseline)).Children(func() {
					ui.Text(a.t("achievements.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					if a.status != nil {
						numText(a.tf("achievements.summary",
							"achs", formatInt(a.status.Stats.TotalAchievements),
							"titles", formatInt(a.status.Stats.TotalTitles),
							"cur", formatInt(a.achRes.Total),
						)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
					}
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasAchievementFilter() {
							kitButton("ach-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetAchievementFilters()
								a.markDirty()
							})
						}
					})

					kindOpts := a.buildAchievementKindOptions()
					kitSelect("ach-kind-select", &a.achQuery.KindID, kindOpts, 152, 204, true, func() {
						a.onAchievementKindChanged()
						a.markDirty()
					})

					catOpts := a.buildAchievementCategoryOptions()
					kitSelect("ach-cat-select", &a.achQuery.CategoryID, catOpts, 176, 244, true, func() {
						a.onAchievementCategoryChanged()
						a.markDirty()
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(220), s.MaxWidth(380)).Children(func() {
					a.renderPageSearchInput("ach-page-search", &a.achQuery.Q, a.t("search.ach_placeholder"), a.t("search.ach_label"), func() {
						a.achQuery.Page = 1
						a.refreshAchievements()
					})
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					curIdx := 0
					for i, m := range achFilterModes {
						if m == a.achQuery.Filter {
							curIdx = i
							break
						}
					}
					kitSegmentedTabs("ach-flt", curIdx, a.achFilterLabels(), func(nextIdx int) {
						a.achQuery.Filter = achFilterModes[nextIdx]
						a.achQuery.Page = 1
						a.refreshAchievements()
						a.markDirty()
					})
					a.renderLatestFilterChip("ach-flt-latest-new", a.latestAchievementCount(), a.achQuery.NewOnly, func() {
						a.achQuery.NewOnly = !a.achQuery.NewOnly
						a.achQuery.Page = 1
						a.refreshAchievements()
					})
				})
			})
		})

		// 2. 表头（紧凑列宽以兼容最小 1024px 窗口，避免挤占达成条件列）
		a.renderAchievementTableHeader()

		// 3 & 4. 成就列表行与分页底栏（随 searchRev 局部刷新，保持顶部搜索框焦点稳定）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.achRes.Items) == 0 {
					kitEmpty(icoTrophy, a.t("achievements.empty_title"), a.t("achievements.empty_desc"), func() {
						kitButton("ach-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetAchievementFilters()
							a.markDirty()
						})
					})
				} else {
					a.renderAchievementTableRows("ach", a.achRes.Items, a.achScroll, &a.scrollAchToID)
				}

				a.renderWidePaginationBar(
					"ach-pg",
					a.achRes.Page,
					a.achRes.TotalPages,
					&a.achPageStr,
					func(next int) {
						a.achQuery.Page = next
						a.refreshAchievements()
						if !a.hasAchievementFilter() {
							a.persistLastVisitedAchPage(a.achRes.Page)
						}
					},
				)
			})
		})
	})
}

func (a *App) renderAchievementTableHeader() {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(t.card), s.BorderColor(t.border), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Text(a.t("achievements.col_id")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColIDW), s.NoShrink(true), s.TextAlign(s.End))
		ui.Text(a.t("achievements.col_name")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColNameW), s.NoShrink(true))
		ui.Text(a.t("achievements.col_category")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColCatW), s.NoShrink(true))
		ui.Text(a.t("achievements.col_points")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColPointsW), s.NoShrink(true), s.TextAlign(s.Center))
		ui.Text(a.t("achievements.col_condition")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(achColCondMin))
		ui.Text(a.t("achievements.col_reward")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColRewardW), s.NoShrink(true))
		ui.Box().Style(s.Width(achColFavW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(icoStar).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(t.muted))
		})
	})
}

func (a *App) renderAchievementTableRows(

	keyPrefix string,
	items []gamedata.AchievementEntry,
	scroll *ui.ScrollState,
	scrollToID *int,
) {
	t := themeOf()
	ui.ScrollView().Key(keyPrefix+"-table-scroll").TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
		// 每行独立启用文字框选，确保行内文字仍可自由复制且右键准确触发该行的上下文菜单
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, ach := range items {
				if i > 0 {
					kitSeparator(false).Style(s.Margin(0, 16))
				}
				row := ui.Row().Key(fmt.Sprintf("%s-row-%d", keyPrefix, ach.ID)).Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Align(s.Center), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast)).Selectable()
				row.Children(func() {
					numTextf("#%d", ach.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.Width(achColIDW), s.NoShrink(true), s.TextAlign(s.End), s.SingleLine(true))

					ui.Row().Style(s.Width(achColNameW), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
						a.drawGameIcon(ach.IconID, false, 28, t.radius.md)
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
								ui.Text(ach.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
								if a.isNewAchievement(ach.ID) {
									a.drawLatestBadge()
								}
							})
							for _, sec := range a.secondaryDataLines(ach.NameCn, ach.NameJa, ach.NameEn) {
								ui.Text(sec.text).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
							}
						})
					})

					// 分类：清爽双行纯文本，不再每行贴灰色药丸
					ui.Column().Style(s.Width(achColCatW), s.NoShrink(true), s.Gap(1)).Children(func() {
						ui.Text(ach.KindName).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.SingleLine(true))
						ui.Text(ach.CategoryName).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
					})

					numTextf("%d", ach.Points).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.Width(achColPointsW), s.NoShrink(true), s.TextAlign(s.Center), s.SingleLine(true))

					desc := ach.DescriptionCn
					if desc == "" {
						desc = emptyPlaceholder
					}
					ui.Text(desc).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.Grow(1), s.Shrink(1), s.MinWidth(achColCondMin))

					a.renderAchievementRewardCell(ach)

					ui.Box().Style(s.Width(achColFavW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						fav := a.isFavorite(config.RecordKindAchievement, ach.ID)
						tip := a.tf("favorites.add_tip", "name", ach.NameCn)
						if fav {
							tip = a.tf("favorites.remove_tip", "name", ach.NameCn)
						}
						kitFavoriteStarIconButton(fmt.Sprintf("%s-fav-%d", keyPrefix, ach.ID), tip, fav).OnClick(func() {
							a.toggleFavorite(config.RecordKindAchievement, ach.ID)
							a.markDirty()
						})
					})
				})
				a.attachAchievementContextMenu(row, ach, true)
				if scrollToID != nil && ach.ID == *scrollToID {
					row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
					*scrollToID = 0
				}
			}
		})
	})
}
