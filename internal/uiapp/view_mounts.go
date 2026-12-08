package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) mountScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("mounts.scope_all")},
		{mode: "multi_seat", label: a.t("mounts.scope_multi_seat")},
		{mode: "airborne", label: a.t("mounts.scope_airborne")},
		{mode: "with_action", label: a.t("mounts.scope_with_action")},
		{mode: "with_bgm", label: a.t("mounts.scope_with_bgm")},
		{mode: "with_item", label: a.t("mounts.scope_with_item")},
	}
}

func (a *App) renderMountsView() {
	kitResizer("mount-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_mount_list"),
		func() { a.renderMountListPane() },
		func() { a.renderMountDetailPane() },
	)
}

func (a *App) hasMountFilter() bool {
	return strings.TrimSpace(a.mountQuery.Q) != "" ||
		(a.mountQuery.Filter != "" && a.mountQuery.Filter != "all") ||
		a.mountQuery.NewOnly
}

func (a *App) resetMountFilters() {
	a.mountQuery = gamedata.MountSearchQuery{
		Filter:   "all",
		Page:     1,
		PageSize: 30,
	}
	a.refreshMounts()
}

func (a *App) renderMountListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("mounts.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.mountRes.Total))
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})
				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					if a.hasMountFilter() {
						kitButton("mount-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.resetMountFilters()
							a.markDirty()
						})
					}
				})
			})

			a.renderPageSearchInput("mount-page-search", &a.mountQuery.Q, a.t("search.mount_placeholder"), a.t("search.mount_label"), func() {
				a.mountQuery.Page = 1
				a.refreshMounts()
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, f := range a.mountScopeFilters() {
					active := a.mountQuery.Filter == f.mode
					kitToggleChip("m-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.mountQuery.Filter = f.mode
						a.mountQuery.Page = 1
						a.refreshMounts()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("m-scope-latest-new", a.latestMountCount(), a.mountQuery.NewOnly, func() {
					a.mountQuery.NewOnly = !a.mountQuery.NewOnly
					a.mountQuery.Page = 1
					a.refreshMounts()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.mountRes.Items) == 0 {
					kitEmpty(icoMount, a.t("mounts.empty_title"), a.t("mounts.empty_desc"), func() {
						kitButton("mount-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetMountFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("mount-list-scroll").TrackScroll(a.mountListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
							for _, m := range a.mountRes.Items {
								isSel := m.ID == a.selectedMountID
								fav := a.isFavorite(config.RecordKindMount, m.ID)
								mid := m.ID
								a.renderMountListRow(fmt.Sprintf("mount-row-%d", mid), m, isSel, fav, &a.scrollMountListToID).OnClick(func() {
									a.selectMount(mid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"mount-pg",
					a.mountRes.Page,
					a.mountRes.TotalPages,
					&a.mountPageStr,
					func(next int) {
						a.mountQuery.Page = next
						a.refreshMounts()
					},
				)
			})
		})
	})
}

func (a *App) formatMountRowSubtitle(m gamedata.MountEntry) string {
	var parts []string
	if m.RideBGM != nil && m.RideBGM.Title != "" {
		parts = append(parts, m.RideBGM.Title)
	} else if m.ItemName != "" {
		parts = append(parts, m.ItemName)
	}
	if len(parts) == 0 {
		return a.t("mounts.title")
	}
	return strings.Join(parts, " · ")
}

func (a *App) formatMountRowMeta(m gamedata.MountEntry) string {
	var parts []string
	if m.Seats > 1 {
		parts = append(parts, a.tf("mounts.seats_short", "count", formatInt(m.Seats)))
	}
	if len(m.Actions) > 0 {
		parts = append(parts, a.t("mounts.scope_with_action"))
	}
	return strings.Join(parts, " · ")
}

// renderMountListRow 绘制单条坐骑列表行（供「坐骑」页面与「收藏」坐骑标签页复用）。
func (a *App) renderMountListRow(key string, m gamedata.MountEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center), s.Cursor(s.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		if m.IconID > 0 {
			a.drawGameIcon(m.IconID, false, 32, t.radius.md)
		} else {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(t.radius.md), s.Background(t.tint(1)), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoMount).Style(s.Width(15), s.Height(15), s.TextColor(t.muted))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(m.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.isNewMount(m.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(s.Width(11), s.Height(11), s.TextColor(t.attention))
					}
					numTextf("#%d", m.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.formatMountRowSubtitle(m)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				if meta := a.formatMountRowMeta(m); meta != "" {
					numText(meta).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
				}
			})
		})
	})
	a.attachMountContextMenu(row, m)
	if scrollToID != nil && m.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		*scrollToID = 0
	}
	return row
}

type mountDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	mount          *gamedata.MountEntry
	scroll         *ui.ScrollState
	onJumpItem     func(int)
	onJumpBGM      func(int)
}

func (a *App) renderMountDetailPane() {
	a.renderMountDetailWithOpts(mountDetailPaneOpts{
		keyPrefix:  "wb-mount",
		mount:      a.selectedMount,
		scroll:     a.mountDetailScroll,
		onJumpItem: a.inspectItemFromOtherTab,
		onJumpBGM:  a.inspectBGMFromOtherTab,
	})
}

func (a *App) renderMountDetailWithOpts(opts mountDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
		m := opts.mount
		if m == nil {
			kitEmpty(icoMount, a.t("mounts.detail_empty_title"), a.t("mounts.detail_empty_desc"), nil)
			return
		}

		onJumpItem := opts.onJumpItem
		if onJumpItem == nil {
			onJumpItem = a.inspectItemFromOtherTab
		}
		onJumpBGM := opts.onJumpBGM
		if onJumpBGM == nil {
			onJumpBGM = a.inspectBGMFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.mountDetailScroll
		}

		// 顶部固定条
		ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				numText(a.tf("mounts.id_header", "id", fmt.Sprintf("%d", m.ID))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_mounts"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectMountFromOtherTab(m.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindMount, m.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindMount, m.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880), s.Gap(18)).Children(func() {
					a.renderMountHero(opts.keyPrefix, m)
					if spec := a.service.GetMountModelSpec(m.ID); spec != nil {
						a.renderModelPreviewSection(opts.keyPrefix+"-m3d", fmt.Sprintf("mount:%d", m.ID), m.NameCn, spec)
					}
					a.renderMountSpecsSection(m)
					a.renderMountLoreSection(m)
					a.renderMountItemSection(opts.keyPrefix, m, onJumpItem)
					a.renderMountBGMSection(opts.keyPrefix, m, onJumpBGM)
					a.renderMountActionsSection(m)
				})
			})
		})
	})
}

func (a *App) renderMountHero(keyPrefix string, m *gamedata.MountEntry) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
		if m.PortraitIconID > 0 {
			portraitSig := a.bitmaps.GetIconSignal(a.service, a.win, m.PortraitIconID, false)
			ui.DynamicOn(func() *ui.Bitmap {
				if portraitSig == nil {
					return nil
				}
				return portraitSig.Get()
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Box().Style(s.Width(128), s.Height(128), s.Radius(t.radius.xl), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				} else if m.IconID > 0 {
					a.drawGameIcon(m.IconID, false, 56, t.radius.xl)
				}
			})
		} else if m.IconID > 0 {
			a.drawGameIcon(m.IconID, false, 56, t.radius.xl)
		} else {
			ui.Box().Style(s.Width(56), s.Height(56), s.Radius(t.radius.xl), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoMount).Style(s.Width(24), s.Height(24), s.TextColor(t.muted))
			})
		}

		ui.Column().Style(s.Gap(6), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.renderDetailPrimaryNameWithCopy(keyPrefix, m.ID, m.NameCn)
				if a.isNewMount(m.ID) {
					a.drawLatestBadge()
				}
				numTextf("#%d", m.ID).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
			})

			a.renderDetailSecondaryNamesWithCopy(keyPrefix, m.ID, m.NameCn, m.NameJa, m.NameEn)

			if m.IsImmobile || m.HideHeadgear {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					if m.IsImmobile {
						drawPill(a.t("mounts.badge_immobile"), pillWarning)
					}
					if m.HideHeadgear {
						drawPill(a.t("mounts.badge_hide_headgear"), pillOutline)
					}
				})
			}
		})
	})
}

func (a *App) renderMountSpecsSection(m *gamedata.MountEntry) {
	orderVal := a.t("mounts.unlisted")
	if m.Order >= 0 {
		orderVal = fmt.Sprintf("#%d", m.Order+1)
	}
	airVal := a.t("mounts.no")
	if m.IsAirborne {
		airVal = a.t("mounts.yes")
	}
	actVal := formatInt(len(m.Actions))

	drawDetailSection(a.t("mounts.section_specs"), "", nil, func() {
		kitBlock(ui.Row().Style(s.Width(s.Fill), s.Overflow(s.Clip)), toneCard).Children(func() {
			drawMetricSplitCell(a.t("mounts.kpi_seats"), a.tf("mounts.seats_val", "count", formatInt(m.Seats)), false)
			drawMetricSplitCell(a.t("mounts.kpi_order"), orderVal, true)
			drawMetricSplitCell(a.t("mounts.kpi_airborne"), airVal, true)
			drawMetricSplitCell(a.t("mounts.kpi_actions"), actVal, true)
		})
	})
}

func (a *App) renderMountLoreSection(m *gamedata.MountEntry) {
	if m.Description == "" && m.DescriptionEnhanced == "" && m.Tooltip == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("mounts.section_lore"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			// 基础说明与风味引言并排展示，风味引言宽度较小、位于右侧
			switch {
			case m.Description != "" && m.Tooltip != "":
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
					kitBlock(ui.Column().Style(s.Grow(5), s.Shrink(1), s.MinWidth(0), s.Padding(10, 14), s.Gap(4)), toneCard).Children(func() {
						ui.Text(a.t("mounts.lore_desc")).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.muted))
						ui.Text(m.Description).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.foreground)).Selectable()
					})
					kitBlock(ui.Column().Style(s.Grow(2), s.Shrink(1), s.MinWidth(180), s.Padding(10, 14), s.Gap(4)), toneCard).Children(func() {
						ui.Text(a.t("mounts.lore_tooltip")).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.muted))
						ui.Text(m.Tooltip).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.muted)).Selectable()
					})
				})
			case m.Description != "":
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("mounts.lore_desc")).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.muted))
					ui.Text(m.Description).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.foreground)).Selectable()
				})
			case m.Tooltip != "":
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("mounts.lore_tooltip")).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.muted))
					ui.Text(m.Tooltip).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.muted)).Selectable()
				})
			}
			if m.DescriptionEnhanced != "" && m.DescriptionEnhanced != m.Description {
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(4)), toneCard).Children(func() {
					ui.Text(a.t("mounts.lore_enhanced")).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.muted))
					ui.Text(m.DescriptionEnhanced).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.subdued)).Selectable()
				})
			}
		})
	})
}

func (a *App) renderMountItemSection(keyPrefix string, m *gamedata.MountEntry, onJumpItem func(int)) {
	if m.ItemID <= 0 || m.ItemName == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("mounts.section_item"), "", nil, func() {
		btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-item-%d", keyPrefix, m.ItemID)).
			Label(m.ItemName).Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)))
		btn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				a.drawGameIcon(m.ItemIconID, false, 28, t.radius.md)
				ui.Text(m.ItemName).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
				numTextf("#%d", m.ItemID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text(a.t("mounts.open_item")).Style(s.FontSize(t.text.xs), s.TextColor(t.primary), s.SingleLine(true))
				ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
			})
		})
		btn.OnClick(func() {
			if onJumpItem != nil {
				onJumpItem(m.ItemID)
				a.markDirty()
			}
		})
	})
}

func (a *App) renderMountBGMSection(keyPrefix string, m *gamedata.MountEntry, onJumpBGM func(int)) {
	if m.RideBGM == nil || m.RideBGM.BGMID <= 0 {
		return
	}
	t := themeOf()
	bgm := m.RideBGM
	drawDetailSection(a.t("mounts.section_bgm"), "", nil, func() {
		btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-bgm-%d", keyPrefix, bgm.BGMID)).
			Label(bgm.Title).Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
		btn.Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Icon(icoMusic).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.primary))
				ui.Text(bgm.Title).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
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
			if onJumpBGM != nil {
				onJumpBGM(bgm.BGMID)
				a.markDirty()
			}
		})
	})
}

func (a *App) renderMountActionsSection(m *gamedata.MountEntry) {
	if len(m.Actions) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("mounts.section_actions"), formatInt(len(m.Actions)), nil, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			for _, act := range m.Actions {
				kitBlock(ui.Row().Style(s.Padding(6, 10), s.Gap(8), s.Align(s.Center)), toneCard).Children(func() {
					if act.IconID > 0 {
						a.drawGameIcon(act.IconID, false, 24, t.radius.md)
					}
					ui.Text(act.Name).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
					numTextf("#%d", act.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			}
		})
	})
}
