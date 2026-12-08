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

const (
	actionJobsDefaultWidth   float32 = 148
	actionJobsMinWidth       float32 = 132
	actionJobsMaxWidth       float32 = 220
	actionDetailDefaultWidth float32 = 316
	actionDetailMinWidth     float32 = 260
	actionDetailMaxWidth     float32 = 440
	actionGridMinWidth       float32 = 316
	actionSplitterGap        float32 = 8
)

func (a *App) actionRoleGroupLabel(group string) string {
	switch group {
	case gamedata.JobRoleTank:
		return a.t("actions.role_tank")
	case gamedata.JobRoleHealer:
		return a.t("actions.role_healer")
	case gamedata.JobRoleMelee:
		return a.t("actions.role_melee")
	case gamedata.JobRoleRanged:
		return a.t("actions.role_ranged")
	case gamedata.JobRoleCaster:
		return a.t("actions.role_caster")
	case gamedata.JobRoleLimited:
		return a.t("actions.role_limited")
	case gamedata.JobRoleCrafter:
		return a.t("actions.role_crafter")
	case gamedata.JobRoleGatherer:
		return a.t("actions.role_gatherer")
	default:
		return a.t("common.other")
	}
}

func (a *App) formatActionDuration(d100ms int, isCast bool) string {
	if d100ms <= 0 {
		if isCast {
			return a.t("actions.cast_instant")
		}
		return emptyPlaceholder
	}
	var num string
	if d100ms%10 == 0 {
		num = strconv.Itoa(d100ms / 10)
	} else {
		num = strconv.FormatFloat(float64(d100ms)/10.0, 'f', 1, 64)
	}
	return a.tf("actions.seconds_val", "sec", num)
}

func (a *App) formatActionRange(act *gamedata.JobActionEntry) string {
	if act == nil || act.Source == "craft" {
		return emptyPlaceholder
	}
	if act.EffectiveRange <= 0 {
		return a.t("actions.range_self")
	}
	return a.tf("actions.meters_val", "m", strconv.Itoa(act.EffectiveRange))
}

func (a *App) formatActionRadius(act *gamedata.JobActionEntry) string {
	if act == nil || act.Source == "craft" {
		return emptyPlaceholder
	}
	if act.EffectRange <= 0 {
		return a.t("actions.radius_single")
	}
	m := strconv.Itoa(act.EffectRange)
	switch act.CastType {
	case 2, 5:
		return a.tf("actions.radius_circle", "m", m)
	case 3:
		return a.tf("actions.radius_cone", "m", m)
	case 4, 8, 15:
		if act.XAxisModifier > 0 {
			return a.tf("actions.radius_line_val", "len", m, "wid", strconv.Itoa(act.XAxisModifier))
		}
		return a.tf("actions.radius_line_len", "len", m)
	case 7:
		return a.tf("actions.radius_ground", "m", m)
	case 10:
		return a.tf("actions.radius_donut", "m", m)
	case 11:
		return a.tf("actions.radius_cross", "m", m)
	default:
		return a.tf("actions.meters_val", "m", m)
	}
}

func (a *App) formatActionRowSubtitle(act gamedata.JobActionEntry) string {
	var parts []string
	if act.IsPvP {
		parts = append(parts, "PvP")
	}
	if act.ClassJobName != "" {
		parts = append(parts, act.ClassJobName)
	} else if act.IsRoleAction {
		parts = append(parts, a.t("actions.group_role"))
	} else if act.IsPvP {
		parts = append(parts, a.t("actions.pvp_group_common"))
	}
	if act.CategoryName != "" {
		parts = append(parts, act.CategoryName)
	}
	if len(parts) == 0 {
		return a.t("actions.title")
	}
	return strings.Join(parts, " · ")
}

func (a *App) formatActionRowMeta(act gamedata.JobActionEntry) string {
	if act.Level > 0 {
		return a.tf("actions.level_badge", "lv", strconv.Itoa(act.Level))
	}
	return "-"
}

func (a *App) renderActionListRow(key string, act gamedata.JobActionEntry, isSel, favorited bool) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).Label(act.NameCn).
		Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(10), style.Radius(t.radius.lg), style.Align(style.Center), style.Cursor(style.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		if act.IconID > 0 {
			a.drawGameIcon(act.IconID, false, 32, t.radius.md)
		} else {
			ui.Box().Style(style.Width(32), style.Height(32), style.Radius(t.radius.md), style.Background(t.tint(1)), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(icoAction).Style(style.Width(15), style.Height(15), style.TextColor(t.muted))
			})
		}
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(act.NameCn).Style(style.FontSize(t.text.sm), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					if a.isNewAction(act.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(style.Width(11), style.Height(11), style.TextColor(t.attention))
					}
					numTextf("#%d", act.ID).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text(a.formatActionRowSubtitle(act)).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				numText(a.formatActionRowMeta(act)).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
			})
		})
	})
	a.attachActionContextMenu(row, act)
	return row
}

func (a *App) hasActionFilter() bool {
	return strings.TrimSpace(a.actionSearchQ) != "" || a.actionNewOnly || a.actionCrossJob
}

func (a *App) resetActionFilters() {
	a.actionSearchQ = ""
	a.actionNewOnly = false
	a.actionCrossJob = false
	resetScroll(a.actionGridScroll)
}

// computeActionLayoutWidths 根据容器真实宽度计算三栏安全宽度与网格列数，
// 确保 1366×768 默认一行 4 列且无空白，1024×640 最小窗口下三栏零溢出截断。
func computeActionLayoutWidths(totalW, prefJobsW, prefDetailW float32) (effJobsW, effDetailW, gridW float32, cols int) {
	if prefJobsW < actionJobsMinWidth {
		prefJobsW = actionJobsDefaultWidth
	}
	if prefDetailW < actionDetailMinWidth {
		prefDetailW = actionDetailDefaultWidth
	}
	effJobsW = min(max(prefJobsW, actionJobsMinWidth), actionJobsMaxWidth)
	effDetailW = min(max(prefDetailW, actionDetailMinWidth), actionDetailMaxWidth)

	const gaps = actionSplitterGap * 2
	if totalW > 0 {
		// 优先为中间网格保留至少 actionGridMinWidth；不足时依次优雅收窄右侧详情与左侧职业栏
		maxSideBudget := totalW - gaps - actionGridMinWidth
		if maxSideBudget < actionJobsMinWidth+actionDetailMinWidth {
			effJobsW = actionJobsMinWidth
			effDetailW = max(236, totalW-gaps-effJobsW-260)
		} else if effJobsW+effDetailW > maxSideBudget {
			overflow := (effJobsW + effDetailW) - maxSideBudget
			shrinkDetail := min(overflow, effDetailW-actionDetailMinWidth)
			effDetailW -= shrinkDetail
			overflow -= shrinkDetail
			if overflow > 0 {
				effJobsW = max(actionJobsMinWidth, effJobsW-overflow)
			}
		}
		gridW = max(200, totalW-gaps-effJobsW-effDetailW)
	} else {
		// 首帧尚未完成布局测量时按默认 1366 窗口净宽估算
		gridW = 634
	}

	switch {
	case gridW >= 540:
		cols = 4
	case gridW >= 390:
		cols = 3
	case gridW >= 250:
		cols = 2
	default:
		cols = 1
	}
	return effJobsW, effDetailW, gridW, cols
}

// renderRightSplitterGrip 绘制用于调节右侧固定栏宽度的反向竖向分隔握柄（向左拖拽加宽，向右拖拽收窄）。
func renderRightSplitterGrip(key any, size *float32, wSig *ui.Signal[float32], minW, maxW, width float32, label string) {
	t := themeOf()
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	var startWinX, startSize float32

	grip := ui.Box().Key(key).Role(ui.RoleSplitter).Label(label).Style(
		style.Width(width),
		style.NoShrink(true),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Cursor(style.CursorResizeEW),
	)
	grip.OnHover(func(in bool) { hovered.Set(in) })
	grip.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging.Set(true)
				startWinX = ev.Window.X
				startSize = *size
			}
		case ui.PointerMove:
			if dragging.Peek() {
				next := min(max(startSize-(ev.Window.X-startWinX), minW), maxW)
				*size = next
				if wSig != nil {
					wSig.Set(next)
				}
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging.Set(false)
		}
	})
	grip.Children(func() {
		ui.Show(func() bool { return hovered.Get() || dragging.Get() }, func() {
			ui.Box().Style(style.Width(gripWidth), style.Height(gripHeight), style.Radius(t.radius.full), style.Background(t.foreground.Alpha(0.24)))
		})
	})
}

// renderActionsView 渲染「数据 → 技能」三栏工作台：左侧职能分组职业栏 + 中央响应式四列网格 + 右侧可调宽技能详情面板。
func (a *App) renderActionsView() {
	if a.actionJobsW < actionJobsMinWidth {
		a.actionJobsW = actionJobsDefaultWidth
	}
	if a.actionDetailW < actionDetailMinWidth {
		a.actionDetailW = actionDetailDefaultWidth
	}

	jobsWSig := ui.NewSignal(a.actionJobsW)
	detailWSig := ui.NewSignal(a.actionDetailW)

	root := ui.Row().Key("action-view-root").Style(style.Grow(1), style.Shrink(1), style.Height(style.Fill), style.Align(style.Stretch))
	rootSize := root.Size()
	colsMemo := ui.NewMemo(func() int {
		_, _, _, cols := computeActionLayoutWidths(rootSize.Get().Width, jobsWSig.Get(), detailWSig.Get())
		return cols
	})

	root.Children(func() {
		ui.Column().Style(
			style.Width(func() style.Length {
				effJobsW, _, _, _ := computeActionLayoutWidths(rootSize.Get().Width, jobsWSig.Get(), detailWSig.Get())
				return style.Px(effJobsW)
			}),
			style.NoShrink(true),
			style.Height(style.Fill),
			style.Overflow(style.ClipX),
		).Children(func() {
			a.renderActionJobsPane()
		})
		renderSplitterGrip("action-jobs-grip", &a.actionJobsW, jobsWSig, actionJobsMinWidth, actionJobsMaxWidth, actionSplitterGap, a.t("shell.resize_action_jobs"))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Overflow(style.ClipX)).Children(func() {
			ui.DynamicOn(colsMemo.Get, func(cols int) {
				a.renderActionGridPane(cols)
			})
		})
		renderRightSplitterGrip("action-detail-grip", &a.actionDetailW, detailWSig, actionDetailMinWidth, actionDetailMaxWidth, actionSplitterGap, a.t("shell.resize_action_detail"))
		ui.Column().Style(
			style.Width(func() style.Length {
				_, effDetailW, _, _ := computeActionLayoutWidths(rootSize.Get().Width, jobsWSig.Get(), detailWSig.Get())
				return style.Px(effDetailW)
			}),
			style.NoShrink(true),
			style.Height(style.Fill),
			style.Overflow(style.ClipX),
		).Children(func() {
			a.renderActionDetailPane()
		})
	})
}

func (a *App) renderActionJobsPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(10, 10), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderColor(t.border), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Text(a.t("actions.jobs_header")).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
			numText(formatInt(len(a.actionJobs))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		})

		if len(a.actionJobs) == 0 {
			kitEmpty(icoAction, a.t("actions.empty_title"), a.t("actions.empty_desc"), nil)
			return
		}

		ui.ScrollView().Key("action-jobs-scroll").TrackScroll(a.actionJobsScroll).Style(style.Grow(1), style.Shrink(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(6, 5, 12, 5), style.Gap(1)).Children(func() {
				lastGroup := ""
				for _, job := range a.actionJobs {
					if job.RoleGroup != lastGroup {
						topPad := float32(8)
						if lastGroup == "" {
							topPad = 2
						}
						ui.Text(a.actionRoleGroupLabel(job.RoleGroup)).
							Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted), style.Padding(topPad, 7, 3, 7), style.SingleLine(true))
						lastGroup = job.RoleGroup
					}
					isSel := !a.actionCrossJob && job.ID == a.selectedActionJobID
					row := ui.ButtonBase().Key(fmt.Sprintf("act-job-%d", job.ID)).
						Label(job.NameCn).AccessSelected(isSel).Group().
						Style(style.Width(style.Fill), style.Height(28), style.Padding(0, 7), style.Gap(7), style.Radius(t.radius.md), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer), kitListRowStyle(isSel), colorTransition(motionFast))
					row.Children(func() {
						a.drawGameIcon(job.IconID, false, 18, t.radius.sm)
						var textAttr style.Attr
						if isSel {
							textAttr = style.Of(style.FontWeight(600), style.TextColor(t.foreground))
						} else {
							textAttr = style.Of(style.FontWeight(400), style.TextColor(t.subdued), style.GroupHover(style.TextColor(t.foreground)))
						}
						ui.Text(job.NameCn).Style(style.FontSize(t.text.xs), textAttr, style.SingleLine(true), style.Grow(1), style.Shrink(1))
					})
					if a.scrollActionJobToID == job.ID {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
						a.scrollActionJobToID = 0
					}
					row.OnClick(func() {
						a.actionCrossJob = false
						a.selectActionJob(job.ID, true)
						a.markDirty()
					})
				}
			})
		})
	})
}

func (a *App) renderActionGridPane(cols int) {
	t := themeOf()
	roster := a.selectedActionRoster()

	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// 紧凑双层顶栏：第 1 行职业头卡 + PvE/PvP 切换，第 2 行子标签 + 搜索与跨职业筛选
		ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 10, 12), style.Gap(8), style.BorderColor(t.border), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			// 第一行：当前职业头卡 + PvE/PvP 切换器
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8), style.Wrap(true)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(140)).Children(func() {
					if a.actionCrossJob || roster == nil {
						ui.Icon(icoAction).Style(style.Width(18), style.Height(18), style.TextColor(t.primary), style.NoShrink(true))
						ui.Text(a.t("actions.title")).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
					} else {
						a.drawGameIcon(roster.Job.IconID, false, 24, t.radius.md)
						ui.Column().Style(style.Gap(1), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
							ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
								ui.Text(roster.Job.NameCn).Style(style.FontSize(t.text.base), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
								ui.Text(roster.Job.Abbreviation).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted), style.SingleLine(true))
							})
							if sec := a.secondaryDataLines(roster.Job.NameCn, roster.Job.NameJa, roster.Job.NameEn); len(sec) > 0 {
								var parts []string
								for _, s := range sec {
									parts = append(parts, s.text)
								}
								ui.Text(strings.Join(parts, " / ")).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
							}
						})
					}
				})

				if !a.actionCrossJob && roster != nil {
					ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						modeIdx := 0
						if a.actionMode == "pvp" {
							modeIdx = 1
						}
						if roster.Job.HasPvP {
							kitSegmentedTabs("action-mode-seg", modeIdx, []string{
								a.t("actions.mode_pve"),
								a.t("actions.mode_pvp"),
							}, func(next int) {
								if next == 1 {
									a.actionMode = "pvp"
								} else {
									a.actionMode = "pve"
								}
								resetScroll(a.actionGridScroll)
								a.ensureActionSelectionForCurrentView(true)
								a.markDirty()
							})
						} else {
							drawPill(a.t("actions.mode_pve"), pillOutline)
						}

						kitButton("action-export-btn", a.t("actions_export.btn"), btnOpts{
							variant: btnOutline,
							size:    btnSizeSm,
							icon:    icoDownload,
						}).OnClick(func() {
							a.openActionExportModal()
							a.markDirty()
						})
					})
				}
			})

			// 第二行：左侧 PvE 子标签 + 右侧搜索框与跨职业/最新筛选（窄屏自动优雅换行）
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				if !a.actionCrossJob && roster != nil && a.actionMode != "pvp" {
					a.renderPvESubTabBar(roster)
				}

				ph := a.t("search.action_placeholder")
				if a.actionCrossJob {
					ph = a.t("search.action_all_placeholder")
				}
				ui.Box().Style(style.Grow(1), style.MinWidth(150)).Children(func() {
					a.renderPageSearchInput("action-page-search", &a.actionSearchQ, ph, a.t("search.action_label"), func() {
						resetScroll(a.actionGridScroll)
					})
				})
				kitToggleChip("action-cross-job-chip", a.t("actions.cross_job_toggle"), "", a.actionCrossJob, nil).OnClick(func() {
					a.actionCrossJob = !a.actionCrossJob
					resetScroll(a.actionGridScroll)
					a.markDirty()
				})
				a.renderLatestFilterChip("action-scope-latest-new", a.latestActionCount(), a.actionNewOnly, func() {
					a.actionNewOnly = !a.actionNewOnly
					resetScroll(a.actionGridScroll)
				})
				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					if a.hasActionFilter() {
						kitButton("action-reset-btn", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.resetActionFilters()
							a.markDirty()
						})
					}
				})
			})
		})

		// 主内容区（随 searchRev 局部刷新，保持顶部技能搜索框焦点）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.ScrollView().Key("action-grid-scroll").TrackScroll(a.actionGridScroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(12, 12, 24, 12), style.Gap(14)).Children(func() {
					if a.actionCrossJob {
						a.renderCrossJobActionResults(cols)
						return
					}
					if roster == nil {
						kitEmpty(icoAction, a.t("actions.empty_title"), a.t("actions.empty_desc"), nil)
						return
					}
					if a.actionMode == "pvp" {
						a.renderPvPActionSections(roster, cols)
					} else {
						a.renderPvEActionSections(roster, cols)
					}
				})
			})
		})
	})
}

func (a *App) renderPvESubTabBar(roster *gamedata.JobSkillRoster) {
	jobTotal := len(roster.PvEBaseActions) + len(roster.PvEJobActions)
	type subDef struct {
		key   string
		label string
		count int
	}
	tabs := []subDef{
		{key: "job", label: a.t("actions.subtab_job"), count: jobTotal},
	}
	if len(roster.PvERoleActions) > 0 {
		tabs = append(tabs, subDef{key: "role", label: a.t("actions.subtab_role"), count: len(roster.PvERoleActions)})
	}
	if len(roster.PvETraits) > 0 {
		tabs = append(tabs, subDef{key: "trait", label: a.t("actions.subtab_trait"), count: len(roster.PvETraits)})
	}

	// 若当前子标签在切换职业后不存在（如生产职业无职能技能），自动回退至 "job"
	valid := false
	for _, tb := range tabs {
		if tb.key == a.actionPvESubTab {
			valid = true
			break
		}
	}
	if !valid {
		a.actionPvESubTab = "job"
	}

	ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		for _, tb := range tabs {
			active := a.actionPvESubTab == tb.key
			kitToggleChip("action-subtab-"+tb.key, tb.label, formatInt(tb.count), active, nil).OnClick(func() {
				if a.actionPvESubTab != tb.key {
					a.actionPvESubTab = tb.key
					resetScroll(a.actionGridScroll)
					if tb.key == "trait" && len(roster.PvETraits) > 0 {
						a.selectActionTrait(roster.PvETraits[0])
					} else {
						a.ensureActionSelectionForCurrentView(false)
					}
				}
				a.markDirty()
			})
		}
	})
}

func (a *App) filterActionIDsInCurrentView(ids []int, qLower string, numericID int) []gamedata.JobActionEntry {
	if a.service == nil || len(ids) == 0 {
		return nil
	}
	out := make([]gamedata.JobActionEntry, 0, len(ids))
	for _, id := range ids {
		act := a.service.GetActionDetail(id, a.selectedActionJobID)
		if act == nil {
			continue
		}
		if a.actionNewOnly && !a.isNewAction(act.ID) {
			continue
		}
		if qLower != "" {
			if numericID > 0 && act.ID == numericID {
				out = append(out, *act)
				continue
			}
			if !matchActionKeyword(*act, qLower) {
				continue
			}
		}
		out = append(out, *act)
	}
	return out
}

func matchActionKeyword(act gamedata.JobActionEntry, qLower string) bool {
	for _, s := range []string{act.NameCn, act.NameZh, act.NameEn, act.NameJa, act.Description, act.CategoryName} {
		if s != "" && strings.Contains(strings.ToLower(s), qLower) {
			return true
		}
	}
	return false
}

func matchTraitKeyword(tr gamedata.JobTraitEntry, qLower string, numericID int) bool {
	if numericID > 0 && tr.ID == numericID {
		return true
	}
	for _, s := range []string{tr.NameCn, tr.NameZh, tr.NameEn, tr.NameJa, tr.Description} {
		if s != "" && strings.Contains(strings.ToLower(s), qLower) {
			return true
		}
	}
	return false
}

func (a *App) renderPvEActionSections(roster *gamedata.JobSkillRoster, cols int) {
	qRaw := strings.TrimSpace(a.actionSearchQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)

	switch a.actionPvESubTab {
	case "role":
		items := a.filterActionIDsInCurrentView(roster.PvERoleActions, qLower, numID)
		if len(items) == 0 {
			a.renderActionEmptyState()
			return
		}
		a.renderActionCardSection("pve-role", a.t("actions.group_role"), items, cols, false)

	case "trait":
		var matched []gamedata.JobTraitEntry
		for _, tr := range roster.PvETraits {
			if qLower != "" && !matchTraitKeyword(tr, qLower, numID) {
				continue
			}
			matched = append(matched, tr)
		}
		if len(matched) == 0 {
			a.renderActionEmptyState()
			return
		}
		a.renderTraitCardSection(matched, cols)

	default:
		baseItems := a.filterActionIDsInCurrentView(roster.PvEBaseActions, qLower, numID)
		jobItems := a.filterActionIDsInCurrentView(roster.PvEJobActions, qLower, numID)
		if len(baseItems) == 0 && len(jobItems) == 0 {
			a.renderActionEmptyState()
			return
		}
		if len(baseItems) > 0 {
			title := a.tf("actions.group_base_class", "job", roster.Job.ParentNameCn)
			if roster.Job.ParentNameCn == "" {
				title = a.t("actions.group_class_skills")
			}
			a.renderActionCardSection("pve-base", title, baseItems, cols, false)
		}
		if len(jobItems) > 0 {
			title := a.t("actions.group_job_skills")
			if roster.Job.ParentID == 0 && (roster.Job.RoleGroup == gamedata.JobRoleCrafter || roster.Job.RoleGroup == gamedata.JobRoleGatherer) {
				title = a.t("actions.group_class_skills")
			}
			a.renderActionCardSection("pve-job", title, jobItems, cols, false)
		}
	}
}

func (a *App) renderPvPActionSections(roster *gamedata.JobSkillRoster, cols int) {
	if !roster.Job.HasPvP {
		kitEmpty(icoAction, a.t("actions.pvp_unavailable_title"), a.t("actions.pvp_unavailable_desc"), func() {
			kitButton("action-back-pve", a.t("actions.mode_pve"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
				a.actionMode = "pve"
				a.ensureActionSelectionForCurrentView(false)
				a.markDirty()
			})
		})
		return
	}

	if roster.Job.PvPHastePercent > 0 {
		kitAlert(toneInfo, a.tf("actions.pvp_haste_notice",
			"job", roster.Job.NameCn,
			"pct", strconv.Itoa(roster.Job.PvPHastePercent),
		))
	}

	qRaw := strings.TrimSpace(a.actionSearchQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)

	genItems := a.filterActionIDsInCurrentView(roster.PvPGeneralActions, qLower, numID)
	lbItems := a.filterActionIDsInCurrentView(roster.PvPLimitBreakActions, qLower, numID)
	comItems := a.filterActionIDsInCurrentView(roster.PvPCommonActions, qLower, numID)
	roleItems := a.filterActionIDsInCurrentView(roster.PvPRoleActions, qLower, numID)

	if len(genItems) == 0 && len(lbItems) == 0 && len(comItems) == 0 && len(roleItems) == 0 {
		a.renderActionEmptyState()
		return
	}
	if len(genItems) > 0 {
		a.renderActionCardSection("pvp-gen", a.t("actions.pvp_group_general"), genItems, cols, false)
	}
	if len(lbItems) > 0 {
		a.renderActionCardSection("pvp-lb", a.t("actions.pvp_group_limitbreak"), lbItems, cols, false)
	}
	if len(comItems) > 0 {
		a.renderActionCardSection("pvp-com", a.t("actions.pvp_group_common"), comItems, cols, false)
	}
	if len(roleItems) > 0 {
		a.renderActionCardSection("pvp-role", a.t("actions.pvp_group_role"), roleItems, cols, false)
	}
}

func (a *App) renderCrossJobActionResults(cols int) {
	if a.service == nil {
		return
	}
	res := a.service.SearchActions(gamedata.ActionSearchQuery{
		Q:       a.actionSearchQ,
		Mode:    "all",
		NewOnly: a.actionNewOnly,
	})
	if res.Total == 0 {
		a.renderActionEmptyState()
		return
	}
	items := res.Items
	const maxDisplay = 200
	capped := len(items) > maxDisplay
	if capped {
		items = items[:maxDisplay]
	}
	title := a.tf("actions.cross_job_results", "count", formatInt(res.Total))
	a.renderActionCardSection("cross-all", title, items, cols, true)
	if capped {
		kitAlert(toneInfo, a.tf("actions.cross_job_capped",
			"shown", formatInt(maxDisplay),
			"total", formatInt(res.Total),
		))
	}
}

func (a *App) renderActionEmptyState() {
	kitEmpty(icoAction, a.t("actions.empty_title"), a.t("actions.empty_desc"), func() {
		if a.hasActionFilter() {
			kitButton("action-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
				a.resetActionFilters()
				a.markDirty()
			})
		}
	})
}

// renderActionCardSection 使用按行等宽铺满的网格渲染技能卡片（默认一行 4 个、尾行透明补位，零右侧留白）。
func (a *App) renderActionCardSection(secKey, title string, items []gamedata.JobActionEntry, cols int, showJobMeta bool) {
	if cols < 1 {
		cols = 1
	}
	t := themeOf()
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Baseline)).Children(func() {
			ui.Text(title).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
			numText(a.tf("common.items_count", "count", formatInt(len(items)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		})

		ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			for rowStart := 0; rowStart < len(items); rowStart += cols {
				rowEnd := min(rowStart+cols, len(items))
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Stretch)).Children(func() {
					// 每个格位统一使用无内边距、无边框的外层容器占位，避免卡片自身的 Padding/Border
					// 抬高 flex-basis，从而确保未满行（1/2/3 张卡片）与满行卡片宽度完全一致。
					for i := rowStart; i < rowEnd; i++ {
						act := items[i]
						isSel := a.selectedActionTrait == nil && a.selectedActionID == act.ID
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
							a.renderActionCard(fmt.Sprintf("act-card-%s-%d", secKey, act.ID), act, isSel, showJobMeta)
						})
					}
					for pad := rowEnd - rowStart; pad < cols; pad++ {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
					}
				})
			}
		})
	})
}

func (a *App) renderActionCard(key string, act gamedata.JobActionEntry, isSel bool, showJobMeta bool) {
	t := themeOf()
	card := ui.ButtonBase().Key(key).Label(act.NameCn).AccessSelected(isSel).
		Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 8), style.Gap(7), style.Radius(t.radius.md), style.Align(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(hairline), style.BorderColor(t.border), colorTransition(motionFast))
	if isSel {
		card.Style(style.Background(t.tint(1.85)), style.BorderColor(t.primary))
	} else {
		card.Style(style.Background(t.card), style.Hover(style.Background(t.tint(1.1))))
	}

	card.Children(func() {
		if act.IconID > 0 {
			a.drawGameIcon(act.IconID, false, 30, t.radius.md)
		} else {
			ui.Box().Style(style.Width(30), style.Height(30), style.Radius(t.radius.md), style.Background(t.tint(1)), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(icoAction).Style(style.Width(14), style.Height(14), style.TextColor(t.muted))
			})
		}

		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			fw := 500
			if isSel {
				fw = 600
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(3), style.Align(style.Center)).Children(func() {
				ui.Text(act.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
				if a.isNewAction(act.ID) {
					a.drawLatestBadge()
				}
			})

			var metaParts []string
			if showJobMeta {
				if act.IsPvP {
					metaParts = append(metaParts, "PvP")
				}
				if act.ClassJobName != "" {
					metaParts = append(metaParts, act.ClassJobName)
				} else if act.IsRoleAction {
					metaParts = append(metaParts, a.t("actions.badge_role"))
				}
			} else {
				if act.AozNumber > 0 {
					metaParts = append(metaParts, fmt.Sprintf("#%03d", act.AozNumber))
				} else if act.Level > 0 {
					metaParts = append(metaParts, a.tf("actions.level_short", "lv", strconv.Itoa(act.Level)))
				}
				if act.IsDerived {
					metaParts = append(metaParts, a.t("actions.badge_derived"))
				} else if act.CategoryName != "" && act.Level == 0 && act.AozNumber == 0 {
					metaParts = append(metaParts, act.CategoryName)
				}
			}
			metaText := "-"
			if len(metaParts) > 0 {
				metaText = strings.Join(metaParts, " · ")
			}
			numText(metaText).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		})
	})

	a.attachActionContextMenu(card, act)
	if a.scrollActionCardToID == act.ID {
		card.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		a.scrollActionCardToID = 0
	}
	card.OnClick(func() {
		a.selectAction(act.ID, true)
	})
}

// renderTraitCardSection 与技能列表保持完全一致的四列等宽网格卡片排布。
func (a *App) renderTraitCardSection(traits []gamedata.JobTraitEntry, cols int) {
	if cols < 1 {
		cols = 1
	}
	t := themeOf()
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Baseline)).Children(func() {
			ui.Text(a.t("actions.group_traits")).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground), style.SingleLine(true))
			numText(a.tf("common.items_count", "count", formatInt(len(traits)))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
		})

		ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
			for rowStart := 0; rowStart < len(traits); rowStart += cols {
				rowEnd := min(rowStart+cols, len(traits))
				ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Stretch)).Children(func() {
					// 与技能网格一致：使用统一无边距外层格位保证满行与未满行卡片宽度严格相等
					for i := rowStart; i < rowEnd; i++ {
						tr := traits[i]
						isSel := a.selectedActionTrait != nil && a.selectedActionTrait.ID == tr.ID
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
							a.renderTraitCard(fmt.Sprintf("act-trait-%d", tr.ID), tr, isSel)
						})
					}
					for pad := rowEnd - rowStart; pad < cols; pad++ {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
					}
				})
			}
		})
	})
}

func (a *App) renderTraitCard(key string, tr gamedata.JobTraitEntry, isSel bool) {
	t := themeOf()
	card := ui.ButtonBase().Key(key).Label(tr.NameCn).AccessSelected(isSel).
		Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.Padding(6, 8), style.Gap(7), style.Radius(t.radius.md), style.Align(style.Center), style.Cursor(style.CursorPointer), style.BorderWidth(hairline), style.BorderColor(t.border), colorTransition(motionFast))
	if isSel {
		card.Style(style.Background(t.tint(1.85)), style.BorderColor(t.primary))
	} else {
		card.Style(style.Background(t.card), style.Hover(style.Background(t.tint(1.1))))
	}

	card.Children(func() {
		if tr.IconID > 0 {
			a.drawGameIcon(tr.IconID, false, 30, t.radius.md)
		} else {
			ui.Box().Style(style.Width(30), style.Height(30), style.Radius(t.radius.md), style.Background(t.tint(1)), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				ui.Icon(icoAction).Style(style.Width(14), style.Height(14), style.TextColor(t.muted))
			})
		}

		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			fw := 500
			if isSel {
				fw = 600
			}
			ui.Text(tr.NameCn).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(t.foreground), style.SingleLine(true))
			if tr.Level > 0 {
				numText(a.tf("actions.level_short", "lv", strconv.Itoa(tr.Level))).Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.SingleLine(true))
			}
		})
	})

	a.attachTraitContextMenu(card, tr)
	card.OnClick(func() {
		a.selectActionTrait(tr)
	})
}

type actionDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	contextJobID   int
	action         *gamedata.JobActionEntry
	trait          *gamedata.JobTraitEntry
	scroll         *ui.ScrollState
	onJumpQuest    func(int)
	onJumpAction   func(int)
	onSwitchJob    func(int)
}

func (a *App) renderActionDetailPane() {
	a.renderActionDetailWithOpts(actionDetailPaneOpts{
		keyPrefix:    "wb-action",
		contextJobID: a.selectedActionJobID,
		action:       a.selectedAction,
		trait:        a.selectedActionTrait,
		scroll:       a.actionDetailScroll,
		onJumpQuest:  a.inspectQuestFromOtherTab,
		onJumpAction: func(id int) { a.inspectActionFromOtherTab(id) },
		onSwitchJob: func(jobID int) {
			a.actionCrossJob = false
			a.selectActionJob(jobID, true)
		},
	})
}

func (a *App) renderActionDetailWithOpts(opts actionDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.actionDetailScroll
		}
		if opts.trait != nil {
			a.renderTraitDetailContent(opts.keyPrefix, opts.trait, scroll, opts.onJumpQuest)
			return
		}
		act := opts.action
		if act == nil {
			kitEmpty(icoAction, a.t("actions.detail_empty_title"), a.t("actions.detail_empty_desc"), nil)
			return
		}

		displayAct := *act
		if a.service != nil && opts.contextJobID > 0 {
			if fresh := a.service.GetActionDetail(act.ID, opts.contextJobID); fresh != nil {
				displayAct = *fresh
			}
		}

		onJumpQuest := opts.onJumpQuest
		if onJumpQuest == nil {
			onJumpQuest = a.inspectQuestFromOtherTab
		}
		onJumpAction := opts.onJumpAction
		if onJumpAction == nil {
			onJumpAction = a.inspectActionFromOtherTab
		}

		// 顶部固定条
		ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 12), style.Gap(8), style.BorderColor(t.border), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				numText(a.tf("actions.id_header", "id", strconv.Itoa(displayAct.ID))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_actions"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectActionFromOtherTab(displayAct.ID)
						a.markDirty()
					})
				} else if a.actionCrossJob && displayAct.PrimaryJobID > 0 && opts.onSwitchJob != nil {
					if roster := a.service.GetJobSkillRoster(displayAct.PrimaryJobID); roster != nil {
						kitButton(opts.keyPrefix+"-switch-job", a.tf("actions.switch_to_job", "job", roster.Job.NameCn), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
							opts.onSwitchJob(displayAct.PrimaryJobID)
							a.inspectActionFromOtherTab(displayAct.ID)
							a.markDirty()
						})
					}
				}
			})

			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindAction, displayAct.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindAction, displayAct.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(14, 14, 24, 14), style.Gap(14)).Children(func() {
				// 1. 头部：技能图标 + 名称 + 副语言 + 胶囊标签
				ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
					if displayAct.IconID > 0 {
						a.drawGameIcon(displayAct.IconID, false, 44, t.radius.lg)
					} else {
						ui.Box().Style(style.Width(44), style.Height(44), style.Radius(t.radius.lg), style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
							ui.Icon(icoAction).Style(style.Width(20), style.Height(20), style.TextColor(t.muted))
						})
					}
					ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
							a.renderDetailPrimaryNameWithCopy(opts.keyPrefix, displayAct.ID, displayAct.NameCn)
							if a.isNewAction(displayAct.ID) {
								a.drawLatestBadge()
							}
						})
						a.renderDetailSecondaryNamesWithCopy(opts.keyPrefix, displayAct.ID, displayAct.NameCn, displayAct.NameJa, displayAct.NameEn)
						var metaParts []string
						if displayAct.CategoryName != "" {
							metaParts = append(metaParts, displayAct.CategoryName)
						}
						if displayAct.Level > 0 {
							metaParts = append(metaParts, a.tf("actions.level_badge", "lv", strconv.Itoa(displayAct.Level)))
						}
						hasPills := displayAct.IsPvP || displayAct.IsRoleAction || displayAct.IsDerived || displayAct.IsSpecialist
						if len(metaParts) > 0 || hasPills {
							ui.Row().Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
								if len(metaParts) > 0 {
									numText(strings.Join(metaParts, " · ")).Style(style.FontSize(t.text.xs), style.TextColor(t.subdued)).Selectable()
								}
								if displayAct.IsPvP {
									drawPill(a.t("actions.badge_pvp"), pillWarning)
								}
								if displayAct.IsRoleAction {
									drawPill(a.t("actions.badge_role"), pillAccent)
								}
								if displayAct.IsDerived {
									drawPill(a.t("actions.badge_derived"), pillOutline)
								}
								if displayAct.IsSpecialist {
									drawPill(a.t("actions.badge_specialist"), pillPositive)
								}
							})
						}
					})
				})

				// 2. 核心战斗参数卡片（咏唱 / 复唱 CD / 消耗 / 距离 / 范围）
				a.renderActionMetricsBlock(&displayAct)

				// 3. 技能说明
				if displayAct.Description != "" {
					drawDetailSection(a.t("actions.section_desc"), "", nil, func() {
						kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12)), toneCard).Children(func() {
							ui.Text(displayAct.Description).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
						})
					})
				}

				// 4. 青魔法师专属图鉴信息
				if displayAct.AozNumber > 0 || displayAct.AozLore != "" {
					drawDetailSection(a.t("actions.section_aoz"), "", nil, func() {
						kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(6)), toneCard).Children(func() {
							ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
								if displayAct.AozNumber > 0 {
									drawPill(a.tf("actions.aoz_no", "num", fmt.Sprintf("%03d", displayAct.AozNumber)), pillAccent)
								}
								if displayAct.AozRank > 0 {
									drawPill(a.tf("common.stars", "stars", strconv.Itoa(displayAct.AozRank)), pillOutline)
								}
							})
							if displayAct.AozLore != "" {
								ui.Text(displayAct.AozLore).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.muted)).Selectable()
							}
						})
					})
				}

				// 5. 关联与解锁（任务 / 连击 / 衍生来源 / 可衍生为 / 升级替换 / 适用职业）
				a.renderActionRelationsSection(opts.keyPrefix, &displayAct, onJumpQuest, onJumpAction)
			})
		})
	})
}

func (a *App) renderActionMetricsBlock(act *gamedata.JobActionEntry) {
	t := themeOf()
	castStr := a.formatActionDuration(act.CastTime100ms, true)
	recastStr := a.formatActionDuration(act.RecastTime100ms, false)
	costStr := act.CostLabel
	if costStr == "" {
		costStr = a.t("common.none")
	}
	rangeStr := a.formatActionRange(act)
	radiusStr := a.formatActionRadius(act)

	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
			drawMetricSplitCell(a.t("actions.kpi_cast"), castStr, false)
			drawMetricSplitCell(a.t("actions.kpi_recast"), recastStr, true)
			drawMetricSplitCell(a.t("actions.kpi_cost"), costStr, true)
		})

		if act.Source != "craft" {
			kitBlock(ui.Row().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
				drawMetricSplitCell(a.t("actions.kpi_range"), rangeStr, false)
				drawMetricSplitCell(a.t("actions.kpi_radius"), radiusStr, true)
			})
		}

		if act.MaxCharges > 1 {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				drawPill(a.tf("actions.charges_badge", "count", strconv.Itoa(act.MaxCharges)), pillAccent)
				if act.CooldownGroup > 0 {
					numTextf("CD #%d", act.CooldownGroup).Style(style.FontSize(t.text.micro), style.TextColor(t.muted))
				}
			})
		}
	})
}

func (a *App) renderActionRelationsSection(keyPrefix string, act *gamedata.JobActionEntry, onJumpQuest func(int), onJumpAction func(int)) {
	hasLinks := act.UnlockQuestID > 0 || act.ActionComboID > 0 || act.PreviousActionID > 0 ||
		len(act.DerivedActions) > 0 || act.UpgradesFromID > 0 || act.UpgradesToID > 0
	if !hasLinks && act.ClassJobCategory == "" {
		return
	}
	t := themeOf()

	// 仅含「适用职业」而无任何可跳转关联时，采用轻量分割元数据行，避免孤立嵌套卡片
	if !hasLinks {
		ui.Column().Style(style.Width(style.Fill), style.Padding(10, 2, 0, 2), style.Gap(3), style.BorderColor(t.border), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			ui.Text(a.t("actions.rel_jobs")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted), style.SingleLine(true))
			ui.Text(act.ClassJobCategory).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
		})
		return
	}

	renderLinkRow := func(rowKey, label, targetName string, onClick func()) {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(label).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true), style.NoShrink(true))
			if onClick != nil {
				kitButton(rowKey, targetName, btnOpts{variant: btnGhost, size: btnSizeXs, icon: icoChevronRight}).OnClick(func() {
					onClick()
					a.markDirty()
				})
			} else {
				ui.Text(targetName).Style(style.FontSize(t.text.xs), style.TextColor(t.foreground)).Selectable()
			}
		})
	}

	drawDetailSection(a.t("actions.section_relations"), "", nil, func() {
		kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(8)), toneCard).Children(func() {
			if act.UnlockQuestID > 0 && act.UnlockQuestName != "" {
				renderLinkRow(keyPrefix+"-rel-quest", a.t("actions.rel_unlock_quest"), act.UnlockQuestName, func() {
					onJumpQuest(act.UnlockQuestID)
				})
			}
			if act.ActionComboID > 0 && act.ActionComboName != "" {
				var fn func()
				if a.service != nil && a.service.GetActionDetail(act.ActionComboID, 0) != nil {
					fn = func() { onJumpAction(act.ActionComboID) }
				}
				renderLinkRow(keyPrefix+"-rel-combo", a.t("actions.rel_combo"), act.ActionComboName, fn)
			}
			if act.PreviousActionID > 0 && act.PreviousActionName != "" {
				var fn func()
				if a.service != nil && a.service.GetActionDetail(act.PreviousActionID, 0) != nil {
					fn = func() { onJumpAction(act.PreviousActionID) }
				}
				renderLinkRow(keyPrefix+"-rel-prev", a.t("actions.rel_derived_from"), act.PreviousActionName, fn)
			}
			for _, drv := range act.DerivedActions {
				drvID := drv.ID
				var fn func()
				if a.service != nil && a.service.GetActionDetail(drvID, 0) != nil {
					fn = func() { onJumpAction(drvID) }
				}
				renderLinkRow(fmt.Sprintf("%s-rel-drv-%d", keyPrefix, drvID), a.t("actions.rel_derived_to"), drv.Name, fn)
			}
			if act.UpgradesFromID > 0 && act.UpgradesFromName != "" {
				var fn func()
				if a.service != nil && a.service.GetActionDetail(act.UpgradesFromID, 0) != nil {
					fn = func() { onJumpAction(act.UpgradesFromID) }
				}
				renderLinkRow(keyPrefix+"-rel-from", a.t("actions.rel_upgrades_from"), act.UpgradesFromName, fn)
			}
			if act.UpgradesToID > 0 && act.UpgradesToName != "" {
				var fn func()
				if a.service != nil && a.service.GetActionDetail(act.UpgradesToID, 0) != nil {
					fn = func() { onJumpAction(act.UpgradesToID) }
				}
				renderLinkRow(keyPrefix+"-rel-to", a.t("actions.rel_upgrades_to"), act.UpgradesToName, fn)
			}
			if act.ClassJobCategory != "" {
				ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
					ui.Text(a.t("actions.rel_jobs")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
					ui.Text(act.ClassJobCategory).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
				})
			}
		})
	})
}

func (a *App) renderTraitDetailContent(keyPrefix string, tr *gamedata.JobTraitEntry, scroll *ui.ScrollState, onJumpQuest func(int)) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.Height(42), style.Padding(0, 12), style.Gap(8), style.BorderColor(t.border), style.Align(style.Center), style.BorderWidth(0, 0, hairline, 0)).Children(func() {
		numText(a.tf("actions.trait_id_header", "id", strconv.Itoa(tr.ID))).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
	})

	ui.ScrollView().Key(keyPrefix+"-trait-scroll").TrackScroll(scroll).Style(style.Grow(1), style.Shrink(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(14, 14, 24, 14), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
				if tr.IconID > 0 {
					a.drawGameIcon(tr.IconID, false, 44, t.radius.lg)
				} else {
					ui.Box().Style(style.Width(44), style.Height(44), style.Radius(t.radius.lg), style.Background(t.card), style.BorderWidth(hairline), style.BorderColor(t.border), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						ui.Icon(icoAction).Style(style.Width(20), style.Height(20), style.TextColor(t.muted))
					})
				}
				ui.Column().Style(style.Gap(4), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					a.renderDetailPrimaryNameWithCopy(keyPrefix+"-trait", tr.ID, tr.NameCn)
					a.renderDetailSecondaryNamesWithCopy(keyPrefix+"-trait", tr.ID, tr.NameCn, tr.NameJa, tr.NameEn)
					ui.Row().Style(style.Gap(4), style.Wrap(true), style.Align(style.Center)).Children(func() {
						drawPill(a.t("actions.group_traits"), pillAccent)
						if tr.Level > 0 {
							drawPill(a.tf("actions.level_badge", "lv", strconv.Itoa(tr.Level)), pillOutline)
						}
					})
				})
			})

			if tr.Description != "" {
				drawDetailSection(a.t("actions.section_trait_desc"), "", nil, func() {
					kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12)), toneCard).Children(func() {
						ui.Text(tr.Description).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
					})
				})
			}

			if tr.UnlockQuestID > 0 && tr.UnlockQuestName != "" {
				drawDetailSection(a.t("actions.section_relations"), "", nil, func() {
					kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(8)), toneCard).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
							ui.Text(a.t("actions.rel_unlock_quest")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
							if onJumpQuest != nil {
								kitButton(keyPrefix+"-trait-quest", tr.UnlockQuestName, btnOpts{variant: btnGhost, size: btnSizeXs, icon: icoChevronRight}).OnClick(func() {
									onJumpQuest(tr.UnlockQuestID)
									a.markDirty()
								})
							}
						})
						if tr.ClassJobCategory != "" {
							ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
								ui.Text(a.t("actions.rel_jobs")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.SingleLine(true))
								ui.Text(tr.ClassJobCategory).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.foreground)).Selectable()
							})
						}
					})
				})
			} else if tr.ClassJobCategory != "" {
				ui.Column().Style(style.Width(style.Fill), style.Padding(10, 2, 0, 2), style.Gap(3), style.BorderColor(t.border), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
					ui.Text(a.t("actions.rel_jobs")).Style(style.FontSize(t.text.micro), style.FontWeight(600), style.TextColor(t.muted), style.SingleLine(true))
					ui.Text(tr.ClassJobCategory).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.subdued)).Selectable()
				})
			}
		})
	})
}
