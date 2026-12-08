package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/snapshot"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var snapMgrFilterModes = []string{"all", "downloaded", "not_downloaded"}

var diffFilterModes = []string{"all", "added", "modified", "removed"}

var diffTextFilterModes = []string{"all", "modified", "removed"}

func (a *App) diffFilterLabels() []string {
	return []string{
		a.t("diff.filter_all"),
		a.t("diff.filter_added"),
		a.t("diff.filter_modified"),
		a.t("diff.filter_removed"),
	}
}

func (a *App) diffTextFilterLabels() []string {
	return []string{
		a.t("diff.filter_all"),
		a.t("diff.filter_modified"),
		a.t("diff.filter_removed"),
	}
}

var diffEntityModes = []string{"all", "item", "quest", "leve", "achievement", "duty", "mount", "companion", "tripletriad", "action", "bgm", "icon", "text"}

func (a *App) diffEntityLabels() []string {
	return []string{
		a.t("diff.entity_all"),
		a.t("diff.entity_item"),
		a.t("diff.entity_quest"),
		a.t("diff.entity_leve"),
		a.t("diff.entity_achievement"),
		a.t("diff.entity_duty"),
		a.t("diff.entity_mount"),
		a.t("diff.entity_companion"),
		a.t("diff.entity_tripletriad"),
		a.t("diff.entity_action"),
		a.t("diff.entity_bgm"),
		a.t("diff.entity_icon"),
		a.t("diff.entity_text"),
	}
}

const (
	diffColGap    float32 = 10
	diffColIDW    float32 = 68
	diffColNameW  float32 = 240
	diffColTypeW  float32 = 84
	diffColChgMin float32 = 140
)

func canInspectDiffEntry(entry backup.DiffItemEntry) bool {
	if entry.ChangeType == "removed" {
		return false
	}
	switch entry.EntityType {
	case "item", "quest", "leve", "achievement", "duty", "mount", "companion", "tripletriad", "action", "bgm", "icon":
		return true
	default:
		return false
	}
}

func (a *App) inspectDiffEntry(entry backup.DiffItemEntry) {
	if !canInspectDiffEntry(entry) {
		return
	}
	switch entry.EntityType {
	case "item":
		a.inspectItemFromOtherTab(entry.ID)
	case "quest":
		a.inspectQuestFromOtherTab(entry.ID)
	case "leve":
		a.inspectLeveFromOtherTab(entry.ID)
	case "achievement":
		a.inspectAchievementFromOtherTab(entry.ID, entry.RewardItemID)
	case "duty":
		a.inspectDutyFromOtherTab(entry.ID)
	case "mount":
		a.inspectMountFromOtherTab(entry.ID)
	case "companion":
		a.inspectCompanionFromOtherTab(entry.ID)
	case "tripletriad":
		a.inspectTripleTriadFromOtherTab(entry.ID)
	case "action":
		a.inspectActionFromOtherTab(entry.ID)
	case "bgm":
		a.inspectBGMFromOtherTab(entry.ID)
	case "icon":
		a.inspectIconFromOtherTab(entry.ID)
	}
}

func (a *App) hasDiffFilter() bool {
	return strings.TrimSpace(a.diffSearch) != "" ||
		a.diffFilter != "all" ||
		a.diffEntity != "all"
}

func (a *App) resetDiffFilters() {
	a.diffSearch = ""
	a.diffFilter = "all"
	a.diffEntity = "all"
	a.diffPage = 1
	a.refreshDiff()
}

func (a *App) renderDiffView() {
	t := themeOf()

	// 首次进入版本对比页面时自动静默同步 GitHub 快照目录，以便映射人类可读版本号（如 7.58）
	if a.win != nil && a.backupSvc != nil && !a.snapCatalogTried && !a.snapCatalogBusy {
		a.refreshSnapshotCatalog(false)
	}

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 顶部版本选择与 GitHub 快照管理栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(a.t("diff.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				// 同时配置了国服与国际服时，提供同服对比切换器（国服对国服、国际服对国际服）
				if a.versionStatus != nil && a.versionStatus.HasCN && a.versionStatus.HasGlobal {
					regModes := []string{snapshot.RegionCN, snapshot.RegionGlobal}
					regLabels := []string{a.t("shell.server_cn"), a.t("shell.server_global")}
					curIdx := 0
					if a.diffRegion == snapshot.RegionGlobal {
						curIdx = 1
					}
					kitSegmentedTabs("diff-region-switch", curIdx, regLabels, func(nextIdx int) {
						a.switchDiffRegion(regModes[nextIdx])
						a.markDirty()
					})
				}
				if a.versionStatus != nil {
					if curLabel := a.versionStatus.CurrentClientLabelForRegion(a.diffRegion); curLabel != "" {
						drawPill(curLabel, pillOutline)
					}
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				var backups []backup.VersionBackupMeta
				if a.versionStatus != nil {
					backups = a.versionStatus.BackupsForRegion(a.diffRegion)
				}
				ui.Text(a.t("diff.old_version")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				a.renderVersionSelect("diff-from", &a.diffFromVer, backups)
				ui.Icon(icoArrowRight).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(t.muted))
				ui.Text(a.t("diff.new_version")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				a.renderVersionSelect("diff-to", &a.diffToVer, backups)

				mgrLbl := a.t("diff.manage_snapshots")
				if a.snapDownID != "" {
					mgrLbl = a.t("diff.snap_downloading")
				}
				kitButton("diff-open-snap-mgr", mgrLbl, btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoDownload}).OnClick(func() {
					a.openSnapshotManager()
					a.markDirty()
				})
			})
		})

		// 若尚未从 GitHub 下载任何历史快照，直接展示引导下载面板
		if !a.diffBusy && (a.diffRes == nil || a.diffRes.NeedsDownload) {
			a.renderDiffNeedsDownloadView()
			return
		}

		// 2. 紧凑内联变更摘要条 + 筛选器
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			if a.diffError != "" {
				kitAlert(toneDanger, a.diffError)
			} else if a.diffNotice != "" {
				kitAlert(toneSuccess, a.diffNotice)
			}

			// 仅在实体总览视图展示非零汇总项，避免零值指标刷屏与图标/文本独立分区重复堆叠两层统计条
			if a.diffRes != nil && a.diffEntity != "icon" && a.diffEntity != "text" {
				sum := a.diffRes.Summary
				colTotal := sum.NewCollectableTurnInItems + sum.ModifiedCollectableItems
				type diffStatDef struct {
					label string
					val   int
					text  string
					col   s.Color
				}
				allStats := []diffStatDef{
					{a.t("diff.stat_added_items"), sum.AddedItems, "+" + formatInt(sum.AddedItems), t.successText},
					{a.t("diff.stat_modified_items"), sum.ModifiedItems, formatInt(sum.ModifiedItems), t.warningText},
					{a.t("diff.stat_collectables"), colTotal, formatInt(colTotal), t.infoText},
					{a.t("diff.stat_added_quests"), sum.AddedQuests, "+" + formatInt(sum.AddedQuests), t.successText},
					{a.t("diff.stat_added_leves"), sum.AddedLeves, "+" + formatInt(sum.AddedLeves), t.successText},
					{a.t("diff.stat_added_recipes"), sum.AddedRecipes, "+" + formatInt(sum.AddedRecipes), t.foreground},
					{a.t("diff.stat_added_achievements"), sum.AddedAchievements, "+" + formatInt(sum.AddedAchievements), t.infoText},
					{a.t("diff.stat_added_titles"), sum.AddedTitles, "+" + formatInt(sum.AddedTitles), t.foreground},
					{a.t("diff.stat_added_duties"), sum.AddedDuties, "+" + formatInt(sum.AddedDuties), t.successText},
					{a.t("diff.stat_modified_duties"), sum.ModifiedDuties, formatInt(sum.ModifiedDuties), t.warningText},
					{a.t("diff.stat_added_mounts"), sum.AddedMounts, "+" + formatInt(sum.AddedMounts), t.successText},
					{a.t("diff.stat_added_companions"), sum.AddedCompanions, "+" + formatInt(sum.AddedCompanions), t.successText},
					{a.t("diff.stat_added_tripletriad"), sum.AddedTripleTriadCards, "+" + formatInt(sum.AddedTripleTriadCards), t.successText},
					{a.t("diff.stat_added_actions"), sum.AddedActions, "+" + formatInt(sum.AddedActions), t.successText},
					{a.t("diff.stat_modified_actions"), sum.ModifiedActions, formatInt(sum.ModifiedActions), t.warningText},
					{a.t("diff.stat_added_bgms"), sum.AddedBGMs, "+" + formatInt(sum.AddedBGMs), t.successText},
					{a.t("diff.stat_modified_bgms"), sum.ModifiedBGMs, formatInt(sum.ModifiedBGMs), t.warningText},
				}
				var visibleStats []diffStatDef
				for _, st := range allStats {
					if st.val > 0 {
						visibleStats = append(visibleStats, st)
					}
				}
				if len(visibleStats) > 0 {
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(16), s.Align(s.Center), s.Wrap(true)), toneCard).Children(func() {
						for _, st := range visibleStats {
							drawCompactDiffStat(st.label, st.text, st.col)
						}
					})
				}
			}

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
					searchPH := a.t("search.diff_placeholder")
					if a.diffEntity == "text" {
						searchPH = a.t("diff.text_search_placeholder")
					}
					ui.Box().Style(s.Grow(1), s.MinWidth(220), s.MaxWidth(380)).Children(func() {
						a.renderPageSearchInput("diff-page-search", &a.diffSearch, searchPH, a.t("search.diff_label"), func() {
							a.diffPage = 1
							a.refreshDiff()
						})
					})
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasDiffFilter() {
							kitButton("diff-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetDiffFilters()
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					if a.diffRes != nil && !a.diffBusy {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							numText(a.tf("diff.total_filtered", "count", formatInt(a.diffRes.TotalFiltered))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							kitButton("diff-open-export", a.t("diff.export_btn"), btnOpts{
								variant:  btnOutline,
								size:     btnSizeSm,
								icon:     icoDownload,
								disabled: a.diffRes.TotalFiltered == 0 || a.diffExporterSvc == nil,
							}).OnClick(func() {
								a.openDiffExportModal()
								a.markDirty()
							})
						})
					}
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					activeFltModes := diffFilterModes
					activeFltLabels := a.diffFilterLabels()
					fltScope := "df-flt"
					if a.diffEntity == "text" {
						activeFltModes = diffTextFilterModes
						activeFltLabels = a.diffTextFilterLabels()
						fltScope = "df-flt-text"
					}
					fltIdx := 0
					for i, m := range activeFltModes {
						if m == a.diffFilter {
							fltIdx = i
							break
						}
					}
					kitSegmentedTabs(fltScope, fltIdx, activeFltLabels, func(nextIdx int) {
						a.diffFilter = activeFltModes[nextIdx]
						a.diffPage = 1
						a.refreshDiff()
						a.markDirty()
					})

					kitSeparator(true)

					entityLabels := a.diffEntityLabels()
					for i, m := range diffEntityModes {
						if m == "icon" {
							kitSeparator(true)
						}
						chipCount := ""
						if m == "icon" && a.diffRes != nil {
							tot := a.diffRes.Summary.AddedIcons + a.diffRes.Summary.ModifiedIcons + a.diffRes.Summary.RemovedIcons
							if tot > 0 {
								chipCount = formatInt(tot)
							}
						} else if m == "text" && a.diffRes != nil {
							tot := a.diffRes.Summary.ModifiedTexts + a.diffRes.Summary.RemovedTexts
							if tot > 0 {
								chipCount = formatInt(tot)
							}
						}
						kitToggleChip("df-ent-"+m, entityLabels[i], chipCount, a.diffEntity == m, nil).OnClick(func() {
							a.diffEntity = m
							if m == "text" && a.diffFilter == "added" {
								a.diffFilter = "all"
							}
							a.diffPage = 1
							resetScroll(a.diffScroll)
							a.refreshDiff()
							a.markDirty()
						})
					}
				})
			})
		})

		// 后台首次解析历史 .xivsnap 快照或扫描文本期间展示平滑加载指示
		if a.diffBusy {
			kitLoading(a.t("diff.computing_title"), a.t("diff.computing_desc"))
			return
		}

		// 3 & 4 & 5. 对比结果主体与底部分页栏（随 searchRev 局部刷新，保持顶部搜索框焦点）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if a.diffEntity == "icon" {
					a.renderIconDiffPartition()
				} else if a.diffEntity == "text" {
					a.renderTextDiffPartition()
				} else if a.diffEntity == "achievement" {
					a.renderAchievementDiffTable()
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(t.card), s.BorderColor(t.border), s.Gap(diffColGap), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
						ui.Text(a.t("diff.col_id")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffColIDW), s.NoShrink(true))
						ui.Text(a.t("diff.col_name")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffColNameW), s.NoShrink(true))
						ui.Text(a.t("diff.col_type")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffColTypeW), s.NoShrink(true), s.TextAlign(s.Center))
						ui.Text(a.t("diff.col_changes")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(diffColChgMin))
					})

					if a.diffRes == nil || len(a.diffRes.Items) == 0 {
						kitEmpty(icoCompare, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
					} else {
						ui.ScrollView().Key("diff-table-scroll").TrackScroll(a.diffScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Column().Style(s.Width(s.Fill)).Children(func() {
								for i, entry := range a.diffRes.Items {
									if i > 0 {
										kitSeparator(false).Style(s.Margin(0, 16))
									}
									hasLongDiff := entry.ChangeType == "modified" && hasLongTextFieldChange(entry.Changes)
									rowAlign := s.Center
									if hasLongDiff {
										rowAlign = s.Start
									}
									row := ui.Row().Key(fmt.Sprintf("df-row-%s-%d", entry.EntityType, entry.ID)).
										Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(diffColGap), s.Align(rowAlign), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast))
									row.Children(func() {
										dispName := entry.NameCn
										if entry.EntityType == "quest" {
											dispName = gamedata.CleanQuestTitle(dispName)
										}
										canJump := canInspectDiffEntry(entry)
										renderIDAndName := func(interactive bool) {
											ui.Column().Style(s.Width(diffColIDW), s.NoShrink(true), s.Align(s.Start), s.Gap(3)).Children(func() {
												numTextf("#%d", entry.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
												switch entry.EntityType {
												case "achievement":
													drawPill(a.t("diff.tag_achievement"), pillAccent)
												case "quest":
													drawPill(a.t("diff.tag_quest"), pillWarning)
												case "leve":
													drawPill(a.t("diff.tag_leve"), pillPositive)
												case "duty":
													drawPill(a.t("diff.tag_duty"), pillWarning)
												case "mount":
													drawPill(a.t("diff.tag_mount"), pillPositive)
												case "companion":
													drawPill(a.t("diff.tag_companion"), pillAccent)
												case "tripletriad":
													drawPill(a.t("diff.tag_tripletriad"), pillWarning)
												case "action":
													drawPill(a.t("diff.tag_action"), pillPositive)
												case "bgm":
													drawPill(a.t("diff.tag_bgm"), pillAccent)
												default:
													if entry.HasCollectableChange {
														drawPill(a.t("diff.tag_collectable"), pillAccent)
													}
												}
											})

											ui.Row().Style(s.Width(diffColNameW), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
												if entry.EntityType == "bgm" && entry.IconID <= 0 {
													ui.Box().Style(s.Width(26), s.Height(26), s.Radius(t.radius.md), s.Background(t.tint(1)), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
														ui.Icon(icoMusic).Style(s.Width(14), s.Height(14), s.TextColor(t.subdued))
													})
												} else {
													a.drawGameIcon(entry.IconID, false, 26, t.radius.md)
												}
												ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
													nameAttr := s.TextColor(t.foreground)
													if interactive {
														nameAttr = s.Of(s.TextColor(t.foreground), s.GroupHover(s.TextColor(t.primary)))
													}
													ui.Text(dispName).Style(s.FontSize(t.text.xs), s.FontWeight(500), nameAttr, s.SingleLine(true))
													ui.Text(entry.CategoryName).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
												})
											})
										}

										jumpW := diffColIDW + diffColGap + diffColNameW
										if canJump {
											ent := entry
											jumpBtn := ui.ButtonBase().Key(fmt.Sprintf("df-jump-%s-%d", ent.EntityType, ent.ID)).
												Label(a.tf("common.view_item", "name", dispName)).Group().Style(s.Width(jumpW), s.NoShrink(true), s.Gap(diffColGap), s.Padding(0), s.Justify(s.Start), s.Align(s.Center), s.Cursor(s.CursorPointer), colorTransition(motionFast))
											jumpBtn.Children(func() {
												renderIDAndName(true)
											})
											jumpBtn.OnClick(func() {
												a.inspectDiffEntry(ent)
												a.markDirty()
											})
										} else {
											ui.Row().Style(s.Width(jumpW), s.NoShrink(true), s.Gap(diffColGap), s.Align(s.Center)).Children(func() {
												renderIDAndName(false)
											})
										}

										ui.Row().Style(s.Width(diffColTypeW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
											switch entry.ChangeType {
											case "added":
												drawPill(a.t("diff.change_added"), pillPositive)
											case "modified":
												drawPill(a.t("diff.change_modified"), pillWarning)
											default:
												drawPill(a.t("diff.change_removed"), pillNegative)
											}
										})

										ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(diffColChgMin), s.Gap(8)).Children(func() {
											if entry.ChangeType == "added" && entry.EntityType == "achievement" {
												ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
													a.renderAddedAchievementInlineSummary(entry)
												})
												return
											}
											if entry.ChangeType != "modified" {
												return
											}
											a.renderDiffFieldChanges(fmt.Sprintf("%s-%d", entry.EntityType, entry.ID), entry.Changes)
										})
									})
									a.attachDiffEntryContextMenu(row, entry)
								}
							})
						})
					}
				}

				if a.diffRes != nil {
					a.renderWidePaginationBar(
						"diff-pg",
						a.diffRes.Page,
						a.diffRes.TotalPages,
						&a.diffPageStr,
						func(next int) {
							a.diffPage = next
							a.refreshDiff()
						},
					)
				}
			})
		})
	})
}

// diffEntryToAchievement 将版本对比中的成就差异记录转换为成就表格展示模型。
func diffEntryToAchievement(entry backup.DiffItemEntry) gamedata.AchievementEntry {
	ach := gamedata.AchievementEntry{
		ID:               entry.ID,
		NameCn:           entry.NameCn,
		NameEn:           entry.NameEn,
		NameJa:           entry.NameJa,
		DescriptionCn:    entry.DescriptionCn,
		Points:           entry.Points,
		IconID:           entry.IconID,
		KindName:         entry.AchKindName,
		CategoryName:     entry.AchCategoryName,
		TitleID:          entry.TitleID,
		TitleMasculineCn: entry.TitleMasculineCn,
		TitleFeminineCn:  entry.TitleFeminineCn,
		TitleNameJa:      entry.TitleNameJa,
		TitleNameEn:      entry.TitleNameEn,
		RewardItemID:     entry.RewardItemID,
		RewardItemNameCn: entry.RewardItemNameCn,
		RewardItemIconID: entry.RewardItemIconID,
	}
	if ach.KindName == "" && ach.CategoryName == "" {
		ach.CategoryName = entry.CategoryName
	}
	if ach.TitleID == 0 && entry.TitleNameCn != "" {
		ach.TitleID = 1
		ach.TitleMasculineCn = entry.TitleNameCn
	}
	return ach
}

// renderAddedAchievementInlineSummary 在「全部」视图的变更内容列为新增成就展示点数、称号与奖励道具摘要。
func (a *App) renderAddedAchievementInlineSummary(entry backup.DiffItemEntry) {
	t := themeOf()
	ach := diffEntryToAchievement(entry)
	if ach.Points > 0 {
		numText(a.tf("backup.ach_points", "pts", formatInt(ach.Points))).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.subdued))
	}
	titleTxt := ach.TitleMasculineCn
	if titleTxt == "" {
		titleTxt = ach.TitleFeminineCn
	} else if ach.TitleFeminineCn != "" && ach.TitleFeminineCn != ach.TitleMasculineCn {
		titleTxt += " / " + ach.TitleFeminineCn
	}
	if titleTxt != "" {
		ui.Text(a.tf("achievements.title_format", "title", titleTxt)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.warningText), s.SingleLine(true))
	}
	if ach.RewardItemID > 0 && ach.RewardItemNameCn != "" {
		btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("df-ach-rew-%d", ach.ID)).Label(a.tf("common.view_item", "name", ach.RewardItemNameCn)).
			Style(s.Padding(2, 6), s.Radius(t.radius.md)))
		btn.Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				a.drawGameIcon(ach.RewardItemIconID, false, 16, t.radius.xs)
				ui.Text(ach.RewardItemNameCn).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.infoText), s.SingleLine(true))
			})
		})
		btn.OnClick(func() {
			a.inspectItemFromOtherTab(ach.RewardItemID)
		})
	}
	if ach.DescriptionCn != "" {
		ui.Text(ach.DescriptionCn).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
	}
}

const (
	diffAchColIDW   float32 = 58
	diffAchColNameW float32 = 190
)

// renderAchievementDiffTable 在版本对比「成就」分类下复用成就页面一致的表格结构，直接展示分类、点数、达成条件、称号与奖励道具。
func (a *App) renderAchievementDiffTable() {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Background(t.card), s.BorderColor(t.border), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		ui.Text(a.t("achievements.col_id")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffAchColIDW), s.NoShrink(true))
		ui.Text(a.t("achievements.col_name")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(diffAchColNameW), s.NoShrink(true))
		ui.Text(a.t("achievements.col_category")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColCatW), s.NoShrink(true))
		ui.Text(a.t("achievements.col_points")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColPointsW), s.NoShrink(true), s.TextAlign(s.Center))
		ui.Text(a.t("achievements.col_condition")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(achColCondMin))
		ui.Text(a.t("achievements.col_reward")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(achColRewardW), s.NoShrink(true))
		ui.Box().Style(s.Width(achColFavW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(icoStar).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(t.muted))
		})
	})

	if a.diffRes == nil || len(a.diffRes.Items) == 0 {
		kitEmpty(icoTrophy, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
		return
	}

	ui.ScrollView().Key("diff-ach-table-scroll").TrackScroll(a.diffScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, entry := range a.diffRes.Items {
				if i > 0 {
					kitSeparator(false).Style(s.Margin(0, 16))
				}
				ach := diffEntryToAchievement(entry)
				row := ui.Row().Key(fmt.Sprintf("df-ach-row-%d", ach.ID)).Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Align(s.Center), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast)).Selectable()
				row.Children(func() {
					// 1. ID 与变更类型徽章
					ui.Column().Style(s.Width(diffAchColIDW), s.NoShrink(true), s.Align(s.Start), s.Gap(3)).Children(func() {
						numTextf("#%d", ach.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						switch entry.ChangeType {
						case "added":
							drawPill(a.t("diff.change_added"), pillPositive)
						case "modified":
							drawPill(a.t("diff.change_modified"), pillWarning)
						default:
							drawPill(a.t("diff.change_removed"), pillNegative)
						}
					})

					// 2. 图标与成就名称（含副语言，非移除条目支持点击跳转成就页）
					ui.Row().Style(s.Width(diffAchColNameW), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
						a.drawGameIcon(ach.IconID, false, 28, t.radius.md)
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(ach.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
							for _, sec := range a.secondaryDataLines(ach.NameCn, ach.NameJa, ach.NameEn) {
								ui.Text(sec.text).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
							}
						})
					})

					// 3. 分类
					ui.Column().Style(s.Width(achColCatW), s.NoShrink(true), s.Gap(1)).Children(func() {
						if ach.KindName != "" {
							ui.Text(ach.KindName).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.SingleLine(true))
						}
						if ach.CategoryName != "" {
							ui.Text(ach.CategoryName).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						}
					})

					// 4. 点数
					numTextf("%d", ach.Points).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.Width(achColPointsW), s.NoShrink(true), s.TextAlign(s.Center), s.SingleLine(true))

					// 5. 达成条件（变更条目同时附加字段变更明细）
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(achColCondMin), s.Gap(5)).Children(func() {
						desc := ach.DescriptionCn
						if desc == "" {
							desc = emptyPlaceholder
						}
						ui.Text(desc).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
						if entry.ChangeType == "modified" && len(entry.Changes) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								a.renderDiffFieldChanges(fmt.Sprintf("ach-%d", entry.ID), entry.Changes)
							})
						}
					})

					// 6. 奖励称号与奖励道具（直接复用成就页单元格，展示称号、副语言与可直跳道具按钮）
					a.renderAchievementRewardCell(ach)

					// 7. 星标收藏按钮（已移除条目不提供收藏）
					ui.Box().Style(s.Width(achColFavW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						if entry.ChangeType == "removed" {
							return
						}
						fav := a.isFavorite(config.RecordKindAchievement, ach.ID)
						tip := a.tf("favorites.add_tip", "name", ach.NameCn)
						if fav {
							tip = a.tf("favorites.remove_tip", "name", ach.NameCn)
						}
						kitFavoriteStarIconButton(fmt.Sprintf("df-ach-fav-%d", ach.ID), tip, fav).OnClick(func() {
							a.toggleFavorite(config.RecordKindAchievement, ach.ID)
							a.markDirty()
						})
					})
				})
				a.attachDiffEntryContextMenu(row, entry)
			}
		})
	})
}

// renderDiffNeedsDownloadView 在用户尚未下载任何 GitHub 历史快照时展示清晰引导与一键下载入口。
func (a *App) renderDiffNeedsDownloadView() {
	t := themeOf()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32, 24), s.Gap(14)).Children(func() {
		ui.Icon(icoDownload).Style(s.Width(24), s.Height(24), s.TextColor(t.idle))
		ui.Column().Style(s.Align(s.Center), s.Gap(6), s.MaxWidth(440)).Children(func() {
			ui.Text(a.t("diff.need_download_title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.TextAlign(s.Center))
			ui.Text(a.t("diff.need_download_desc")).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.muted), s.TextAlign(s.Center))
		})
		if a.snapMgrError != "" {
			ui.Box().Style(s.MaxWidth(460), s.Width(s.Fill)).Children(func() {
				kitAlert(toneDanger, a.snapMgrError)
			})
		}
		if a.snapDownID != "" {
			ui.Box().Style(s.MaxWidth(460), s.Width(s.Fill)).Children(func() {
				a.renderSnapshotDownloadProgressCard()
			})
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			kitButton("diff-empty-open-mgr", a.t("diff.open_manager_btn"), btnOpts{variant: btnDefault, size: btnSizeMd, icon: icoDownload}).OnClick(func() {
				a.openSnapshotManager()
				a.markDirty()
			})
			refLbl := a.t("diff.snap_refresh_catalog")
			if a.snapCatalogBusy {
				refLbl = a.t("diff.snap_refreshing")
			}
			kitButton("diff-empty-refresh-cat", refLbl, btnOpts{variant: btnOutline, size: btnSizeMd, icon: icoRefresh, disabled: a.snapCatalogBusy}).OnClick(func() {
				a.refreshSnapshotCatalog(true)
				a.markDirty()
			})
		})
	})
}

const (
	snapMgrModalW      float32 = 660
	snapMgrModalH      float32 = 520
	snapMgrColSizeW    float32 = 96
	snapMgrColStatusW  float32 = 88
	snapMgrColActionsW float32 = 68
)

// renderSnapshotManagerModal 渲染 GitHub 统一版本快照下载与本地缓存管理弹窗（固定高度、原生表格布局，切换栏目不抖动）。
func (a *App) renderSnapshotManagerModal() {
	if !a.snapMgrOpen {
		return
	}
	t := themeOf()
	a.kitDialogBase(func() {
		a.snapMgrOpen = false
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		// 固定宽高并撑满内部纵向布局，确保切换全部/已下载/未下载或加载空态时弹窗高度始终恒定
		applyOverlaySurface(panel.Style(s.Width(snapMgrModalW), s.Height(snapMgrModalH), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		var allItems []backup.VersionBackupMeta
		if a.versionStatus != nil {
			allItems = a.versionStatus.RemoteVersions
		}
		var downloadedCnt int
		var downloadedBytes int64
		for _, it := range allItems {
			if it.Downloaded {
				downloadedCnt++
				downloadedBytes += it.Size
			}
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// 1. 紧凑单行顶栏：标题 + 已识别客户端范围，右侧刷新与关闭
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(14, 20), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
					ui.Text(a.t("diff.snap_mgr_title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					if summary := a.detectedClientsSummaryText(); summary != "" {
						numText(a.tf("diff.snap_client_scope", "clients", summary)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
					}
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					refLbl := a.t("diff.snap_refresh_catalog")
					if a.snapCatalogBusy {
						refLbl = a.t("diff.snap_refreshing")
					}
					kitButton("snap-mgr-refresh", refLbl, btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoRefresh, disabled: a.snapCatalogBusy}).OnClick(func() {
						a.refreshSnapshotCatalog(true)
						a.markDirty()
					})
					kitIconButton("snap-mgr-close", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
						a.snapMgrOpen = false
						a.markDirty()
					})
				})
			})

			// 2. 筛选工具条：左侧分段切换（全部 / 已下载 / 未下载），右侧本地缓存汇总
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 20), s.Gap(12), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				curTabIdx := 0
				for i, mode := range snapMgrFilterModes {
					if mode == a.snapMgrFilter {
						curTabIdx = i
						break
					}
				}
				tabLabels := []string{
					a.t("diff.snap_tab_all"),
					a.t("diff.snap_tab_downloaded"),
					a.t("diff.snap_tab_not_downloaded"),
				}
				kitSegmentedTabs("snap-mgr-filter", curTabIdx, tabLabels, func(nextIdx int) {
					a.snapMgrFilter = snapMgrFilterModes[nextIdx]
					resetScroll(a.snapMgrScroll)
					a.markDirty()
				})

				if len(allItems) > 0 {
					var storageText string
					if downloadedCnt > 0 {
						storageText = a.tf("diff.snap_storage_summary",
							"downloaded", formatInt(downloadedCnt),
							"total", formatInt(len(allItems)),
							"size", formatSnapshotSize(downloadedBytes),
						)
					} else {
						storageText = a.tf("diff.snap_storage_summary_empty", "total", formatInt(len(allItems)))
					}
					numText(storageText).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			// 3. 固定表头行（对齐版本、大小、状态与操作列）
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(7, 20), s.Gap(12), s.Background(t.card), s.BorderColor(t.border), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				ui.Text(a.t("diff.snap_col_version")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				ui.Text(a.t("diff.snap_col_size")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(snapMgrColSizeW), s.NoShrink(true), s.TextAlign(s.End))
				ui.Text(a.t("diff.snap_col_status")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(snapMgrColStatusW), s.NoShrink(true))
				ui.Text(a.t("diff.snap_col_actions")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.muted), s.Width(snapMgrColActionsW), s.NoShrink(true), s.TextAlign(s.End))
			})

			// 4. 固定伸缩主体区域：加载、空态与滚动列表共享同一容器高度
			ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
				if a.snapCatalogBusy && len(allItems) == 0 {
					kitLoading(a.t("diff.snap_refreshing"), "")
					return
				}
				if len(allItems) == 0 {
					kitEmpty(icoDownload, a.t("diff.snap_empty_catalog"), a.t("diff.snap_empty_catalog_desc"), nil)
					return
				}

				items := make([]backup.VersionBackupMeta, 0, len(allItems))
				for _, it := range allItems {
					switch a.snapMgrFilter {
					case "downloaded":
						if !it.Downloaded {
							continue
						}
					case "not_downloaded":
						if it.Downloaded {
							continue
						}
					}
					items = append(items, it)
				}
				if len(items) == 0 {
					emptyTitle := a.t("diff.snap_empty_filtered_downloaded")
					if a.snapMgrFilter == "not_downloaded" {
						emptyTitle = a.t("diff.snap_empty_filtered_not_downloaded")
					}
					kitEmpty(icoDownload, emptyTitle, "", nil)
					return
				}

				st := a.versionStatus
				ui.ScrollView().Key("snap-mgr-scroll").TrackScroll(a.snapMgrScroll).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for i, item := range items {
							if i > 0 {
								kitSeparator(false).Style(s.Margin(0, 20))
							}
							sameAsClient := false
							canDownload := false
							if st != nil {
								if st.HasCN {
									if st.CNVersion != "" && item.CNVersion == st.CNVersion {
										sameAsClient = true
									}
									if item.HasRemoteCN {
										canDownload = true
									}
								}
								if st.HasGlobal {
									if st.GlobalVersion != "" && item.GlobalVersion == st.GlobalVersion {
										sameAsClient = true
									}
									if item.HasRemoteGlobal {
										canDownload = true
									}
								}
							}
							isDownloading := a.snapDownID == item.Patch

							row := ui.Row().Key("snap-item-"+item.Patch).Style(s.Width(s.Fill), s.Padding(10, 20), s.Gap(12), s.Align(s.Center), s.Hover(s.Background(t.tint(0.85))), colorTransition(motionFast))
							row.Children(func() {
								// 列 1：版本号、当前客户端同版标注与构建号/日期
								ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
										numText(item.DisplayName).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
										if sameAsClient {
											drawPill(a.t("diff.snap_same_as_client"), pillAccent)
										}
									})
									var subParts []string
									if item.Version != "" {
										subParts = append(subParts, item.Version)
									}
									if len(item.CreatedAt) >= 10 {
										subParts = append(subParts, item.CreatedAt[:10])
									}
									if len(subParts) > 0 {
										numText(strings.Join(subParts, " · ")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
									}
								})

								// 列 2：快照体积（等宽右对齐）
								ui.Column().Style(s.Width(snapMgrColSizeW), s.NoShrink(true), s.Align(s.End), s.Gap(2)).Children(func() {
									sizeStr := "–"
									if item.Size > 0 {
										sizeStr = formatSnapshotSize(item.Size)
									}
									numText(sizeStr).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.SingleLine(true))
									if item.NeedsSupplement && item.DownloadSize > 0 {
										numText(a.tf("diff.snap_remaining_size", "size", formatSnapshotSize(item.DownloadSize))).
											Style(s.FontSize(t.text.micro), s.TextColor(t.warningText), s.SingleLine(true))
									}
								})

								// 列 3：状态（克制状态点 + 文案，避免整列彩色胶囊堆砌）
								ui.Row().Style(s.Width(snapMgrColStatusW), s.NoShrink(true), s.Gap(6), s.Align(s.Center)).Children(func() {
									switch {
									case item.Downloaded:
										drawStatusDot(t.success)
										ui.Text(a.t("diff.snap_downloaded")).Style(s.FontSize(t.text.xs), s.TextColor(t.successText), s.SingleLine(true))
									case item.NeedsSupplement:
										drawStatusDot(t.attention)
										ui.Text(a.t("diff.snap_needs_supplement")).Style(s.FontSize(t.text.xs), s.TextColor(t.warningText), s.SingleLine(true))
									default:
										drawStatusDot(t.idle)
										ui.Text(a.t("diff.snap_status_not_downloaded")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
									}
								})

								// 列 4：行级操作（克制描边图标下载按钮 + 红色删除图标按钮）
								ui.Row().Style(s.Width(snapMgrColActionsW), s.NoShrink(true), s.Gap(6), s.Justify(s.End), s.Align(s.Center)).Children(func() {
									if item.Downloaded {
										kitIconButton("snap-del-"+item.Patch, icoTrash, a.t("diff.snap_delete"), btnOpts{
											variant:  btnDanger,
											size:     btnSizeSm,
											disabled: a.snapDownID != "",
										}).OnClick(func() {
											a.deleteLocalSnapshot(item.Patch, item.DisplayName)
											a.markDirty()
										})
									} else if item.NeedsSupplement {
										dlTip := a.t("diff.snap_supplement")
										if isDownloading {
											dlTip = a.t("diff.snap_downloading")
										}
										kitIconButton("snap-dl-"+item.Patch, icoDownload, dlTip, btnOpts{
											variant:  btnOutline,
											size:     btnSizeSm,
											disabled: a.snapDownID != "" || !canDownload,
										}).OnClick(func() {
											a.startSnapshotDownload(item.Patch, item.DisplayName)
											a.markDirty()
										})
										kitIconButton("snap-del-"+item.Patch, icoTrash, a.t("diff.snap_delete"), btnOpts{
											variant:  btnDanger,
											size:     btnSizeSm,
											disabled: a.snapDownID != "",
										}).OnClick(func() {
											a.deleteLocalSnapshot(item.Patch, item.DisplayName)
											a.markDirty()
										})
									} else {
										dlTip := a.t("diff.snap_download")
										if isDownloading {
											dlTip = a.t("diff.snap_downloading")
										}
										kitIconButton("snap-dl-"+item.Patch, icoDownload, dlTip, btnOpts{
											variant:  btnOutline,
											size:     btnSizeSm,
											disabled: a.snapDownID != "" || !canDownload,
										}).OnClick(func() {
											a.startSnapshotDownload(item.Patch, item.DisplayName)
											a.markDirty()
										})
									}
								})
							})
						}
					})
				})
			})

			// 5. 固定底栏：统一承载下载进度、错误/完成反馈或静态说明与关闭按钮，避免插入横幅导致列表跳动
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 20), s.Gap(12), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
					switch {
					case a.snapDownID != "":
						a.renderSnapshotFooterDownloadStatus()
					case a.snapMgrError != "":
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(icoAlertCircle).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.danger))
							ui.Text(a.snapMgrError).Style(s.FontSize(t.text.xs), s.TextColor(t.dangerText), s.SingleLine(true), s.Grow(1), s.Shrink(1))
						})
					case a.snapMgrNotice != "":
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(icoCheck).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.successText))
							ui.Text(a.snapMgrNotice).Style(s.FontSize(t.text.xs), s.TextColor(t.successText), s.SingleLine(true), s.Grow(1), s.Shrink(1))
						})
					default:
						ui.Text(a.t("diff.snap_footer_hint")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
					}
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.snapDownID != "" {
						kitButton("snap-dl-cancel-footer", a.t("diff.snap_cancel_download"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.cancelSnapshotDownload()
							a.markDirty()
						})
					}
					kitButton("snap-mgr-done", a.t("common.close"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
						a.snapMgrOpen = false
						a.markDirty()
					})
				})
			})
		})
	})
}

func (a *App) renderSnapshotFooterDownloadStatus() {
	t := themeOf()
	var pct float32
	if a.snapDownTotal > 0 {
		pct = min(max(float32(a.snapDownBytes)*100/float32(a.snapDownTotal), 2), 100)
	} else {
		pct = 15
	}
	sizeInfo := formatSnapshotSize(a.snapDownBytes)
	if a.snapDownTotal > 0 {
		sizeInfo = fmt.Sprintf("%s / %s (%.0f%%)", formatSnapshotSize(a.snapDownBytes), formatSnapshotSize(a.snapDownTotal), pct)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Spinner().Style(s.FontSize(spinnerSizeSm), s.TextColor(t.primary))
				ui.Text(a.tf("diff.snap_downloading_title", "name", a.snapDownName)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
			})
			numText(sizeInfo).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
		})
		kitProgressBar(pct)
	})
}

func (a *App) detectedClientsSummaryText() string {
	if a.versionStatus == nil {
		return ""
	}
	var parts []string
	if a.versionStatus.HasCN {
		ver := a.versionStatus.CNPatch
		if ver == "" {
			ver = a.versionStatus.CNVersion
		}
		if ver == "" {
			ver = a.t("diff.live_label")
		}
		parts = append(parts, a.tf("diff.snap_client_item", "region", a.t("shell.server_cn"), "ver", ver))
	}
	if a.versionStatus.HasGlobal {
		ver := a.versionStatus.GlobalPatch
		if ver == "" {
			ver = a.versionStatus.GlobalVersion
		}
		if ver == "" {
			ver = a.t("diff.live_label")
		}
		parts = append(parts, a.tf("diff.snap_client_item", "region", a.t("shell.server_global"), "ver", ver))
	}
	return strings.Join(parts, " · ")
}

func (a *App) renderSnapshotDownloadProgressCard() {
	t := themeOf()
	var pct float32
	if a.snapDownTotal > 0 {
		pct = min(max(float32(a.snapDownBytes)*100/float32(a.snapDownTotal), 2), 100)
	} else {
		pct = 15
	}
	sizeInfo := formatSnapshotSize(a.snapDownBytes)
	if a.snapDownTotal > 0 {
		sizeInfo = fmt.Sprintf("%s / %s (%.0f%%)", formatSnapshotSize(a.snapDownBytes), formatSnapshotSize(a.snapDownTotal), pct)
	}

	kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8)), toneCard).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Spinner().Style(s.FontSize(spinnerSizeMd), s.TextColor(t.primary))
				ui.Text(a.tf("diff.snap_downloading_title", "name", a.snapDownName)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				numText(sizeInfo).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				kitButton("snap-dl-cancel", a.t("diff.snap_cancel_download"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
					a.cancelSnapshotDownload()
					a.markDirty()
				})
			})
		})
		kitProgressBar(pct)
	})
}

// renderDiffFieldChanges 绘制结构化字段前后变更明细（供通用实体与成就表格复用）。
func isLongTextFieldChange(chg backup.ItemFieldChange) bool {
	if chg.Field == "description" {
		return true
	}
	if strings.Contains(chg.Before, "\n") || strings.Contains(chg.After, "\n") {
		return true
	}
	return len([]rune(chg.Before)) > 48 || len([]rune(chg.After)) > 48
}

func hasLongTextFieldChange(changes []backup.ItemFieldChange) bool {
	for _, chg := range changes {
		if isLongTextFieldChange(chg) {
			return true
		}
	}
	return false
}

func (a *App) renderDiffFieldChanges(entryKey string, changes []backup.ItemFieldChange) {
	t := themeOf()
	var shortChanges []backup.ItemFieldChange
	var longChanges []backup.ItemFieldChange
	for _, chg := range changes {
		if isLongTextFieldChange(chg) {
			longChanges = append(longChanges, chg)
		} else {
			shortChanges = append(shortChanges, chg)
		}
	}

	if len(shortChanges) > 0 {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, chg := range shortChanges {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(chg.Label).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
					ui.Box().Style(s.Padding(1, 4), s.Radius(t.radius.xs), s.Background(t.delBg)).Children(func() {
						numText(chg.Before).Style(s.FontSize(t.text.micro), s.TextColor(t.delText), s.Strikethrough(true))
					})
					ui.Icon(icoArrowRight).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
					ui.Box().Style(s.Padding(1, 4), s.Radius(t.radius.xs), s.Background(t.insBg)).Children(func() {
						numText(chg.After).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.insText))
					})
				})
			}
		})
	}

	for idx, chg := range longChanges {
		expKey := fmt.Sprintf("fld-%s-%s-%d", entryKey, chg.Field, idx)
		expanded := a.diffTextExpanded != nil && a.diffTextExpanded[expKey]
		bSpans, aSpans := backup.ComputeInlineTextDiffSpans(chg.Before, chg.After)
		dispB, dispBSpans, truncB := sliceTextSnippet(chg.Before, bSpans, diffTextSnipLimit, expanded)
		dispA, dispASpans, truncA := sliceTextSnippet(chg.After, aSpans, diffTextSnipLimit, expanded)
		truncated := truncB || truncA

		ui.Column().Key(expKey).Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(chg.Label).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.SingleLine(true))
				if truncated || expanded {
					lbl := a.t("text_search.expand_text")
					if expanded {
						lbl = a.t("text_search.collapse_text")
					}
					kitButton("df-fld-exp-"+expKey, lbl, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						if a.diffTextExpanded == nil {
							a.diffTextExpanded = make(map[string]bool)
						}
						a.diffTextExpanded[expKey] = !expanded
						a.markDirty()
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch)).Children(func() {
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(120)).Children(func() {
					renderTextDiffCell(dispB, dispBSpans, true, t)
				})
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(120)).Children(func() {
					renderTextDiffCell(dispA, dispASpans, false, t)
				})
			})
		})
	}
}

func formatSnapshotSize(sz int64) string {
	switch {
	case sz >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(sz)/(1024*1024))
	case sz >= 1024:
		return fmt.Sprintf("%.0f KB", float64(sz)/1024)
	case sz > 0:
		return fmt.Sprintf("%d B", sz)
	default:
		return "0 B"
	}
}

func drawCompactDiffStat(label, value string, valColor s.Color) {
	t := themeOf()
	ui.Row().Style(s.Gap(5), s.Align(s.Baseline)).Children(func() {
		ui.Text(label).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
		numText(value).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(valColor), s.SingleLine(true))
	})
}

func (a *App) renderVersionSelect(key string, val *string, backups []backup.VersionBackupMeta) {
	t := themeOf()
	sig := ui.NewSignal(*val)
	sel := ui.SelectBase(sig)
	labelFor := func(v string) string {
		for _, b := range backups {
			if b.ID == v {
				return b.DisplayName
			}
		}
		if v != "" && v != backup.LiveVersionID {
			return v
		}
		return a.t("diff.select_snapshot")
	}

	trig := sel.Trigger.Key(key).Style(
		s.Height(28),
		s.Width(204),
		s.Padding(0, 8, 0, 10),
		s.Radius(t.radius.md),
		s.Background(t.background),
		s.Hover(s.Background(t.hover)),
		s.BorderWidth(strokeWidth),
		s.BorderColor(t.input),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
		s.Gap(6),
		s.Cursor(s.CursorPointer),
		colorTransition(motionFast),
	)
	trig.Children(func() {
		ui.Text(func() string { return labelFor(sig.Get()) }).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground), s.FontFeatures("tnum"), s.SingleLine(true), s.Grow(1), s.Shrink(1))
		ui.Icon(icoChevronDown).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.muted))
	})
	trig.OnChange(func() {
		*val = sig.Peek()
		a.diffPage = 1
		a.refreshDiff()
		a.markDirty()
	})

	sel.Popup(func(panel ui.Element) {
		applyOverlaySurface(panel.Style(s.Margin(4, 0, 0, 0), s.Padding(4), s.Radius(t.radius.lg), s.MaxHeight(280), s.Width(284)), shadowOverlay)
		ui.ScrollView().Key("vsel-scr-" + key).Style(s.Shrink(1)).Children(func() {
			for _, b := range backups {
				bk := b
				row := sel.Item(bk.ID).Label(bk.DisplayName).Style(
					s.MinHeight(34),
					s.Padding(4, 8),
					s.Radius(t.radius.md),
					s.Justify(s.SpaceBetween),
					s.Align(s.Center),
					s.Gap(6),
					s.Focused(s.Background(t.tint(1.25))),
					s.Hover(s.Background(t.tint(1.25))),
				)
				row.Children(func() {
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							numText(bk.DisplayName).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
							if bk.IsLive {
								drawPill(a.t("diff.snap_current_client_tag"), pillPositive)
							}
						})
						if bk.Version != "" {
							numText(bk.Version).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						}
					})
					ui.Show(func() bool { return sig.Get() == bk.ID }, func() {
						ui.Icon(icoCheck).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.primary))
					})
				})
			}
		})
	})
}
