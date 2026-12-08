package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) tripleTriadScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("tripletriad.scope_all")},
		{mode: "ex", label: a.t("tripletriad.scope_ex")},
		{mode: "with_opponent", label: a.t("tripletriad.scope_with_opponent")},
		{mode: "with_duty", label: a.t("tripletriad.scope_with_duty")},
		{mode: "sellable", label: a.t("tripletriad.scope_sellable")},
	}
}

func (a *App) renderTripleTriadView() {
	kitResizer("tt-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_tripletriad_list"),
		func() { a.renderTripleTriadListPane() },
		func() { a.renderTripleTriadDetailPane() },
	)
}

func (a *App) hasTripleTriadFilter() bool {
	return strings.TrimSpace(a.ttQuery.Q) != "" ||
		(a.ttQuery.Filter != "" && a.ttQuery.Filter != "all") ||
		a.ttQuery.Rarity > 0 ||
		a.ttQuery.CardTypeID >= 0 ||
		a.ttQuery.NewOnly
}

func (a *App) resetTripleTriadFilters() {
	a.ttQuery = gamedata.TripleTriadCardSearchQuery{
		CardTypeID: -1,
		Filter:     "all",
		Page:       1,
		PageSize:   30,
	}
	a.refreshTripleTriad()
}

func (a *App) renderTripleTriadListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("tripletriad.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.ttRes.Total))
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasTripleTriadFilter() {
							kitButton("tt-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetTripleTriadFilters()
								a.markDirty()
							})
						}
					})
					rarityOpts := []selectOption[int]{{value: 0, label: a.t("tripletriad.all_rarities")}}
					for r := 1; r <= 5; r++ {
						rarityOpts = append(rarityOpts, selectOption[int]{
							value: r,
							label: a.tf("tripletriad.rarity_val", "stars", fmt.Sprintf("%d", r)),
						})
					}
					kitSelect("tt-rarity-select", &a.ttQuery.Rarity, rarityOpts, 108, 160, true, func() {
						a.ttQuery.Page = 1
						a.refreshTripleTriad()
						a.markDirty()
					})
				})
			})

			a.renderPageSearchInput("tt-page-search", &a.ttQuery.Q, a.t("search.tripletriad_placeholder"), a.t("search.tripletriad_label"), func() {
				a.ttQuery.Page = 1
				a.refreshTripleTriad()
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, f := range a.tripleTriadScopeFilters() {
					active := a.ttQuery.Filter == f.mode
					kitToggleChip("tt-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.ttQuery.Filter = f.mode
						a.ttQuery.Page = 1
						a.refreshTripleTriad()
						a.markDirty()
					})
				}
				typeOpts := []selectOption[int]{
					{value: -1, label: a.t("tripletriad.all_types")},
					{value: 0, label: a.t("tripletriad.type_none")},
				}
				if a.status != nil {
					for _, ct := range a.status.TripleTriadCardTypes {
						typeOpts = append(typeOpts, selectOption[int]{
							value: ct.ID,
							label: fmt.Sprintf("%s (%d)", ct.Name, ct.Count),
						})
					}
				}
				kitSelect("tt-type-select", &a.ttQuery.CardTypeID, typeOpts, 112, 180, true, func() {
					a.ttQuery.Page = 1
					a.refreshTripleTriad()
					a.markDirty()
				})
				a.renderLatestFilterChip("tt-scope-latest-new", a.latestTripleTriadCount(), a.ttQuery.NewOnly, func() {
					a.ttQuery.NewOnly = !a.ttQuery.NewOnly
					a.ttQuery.Page = 1
					a.refreshTripleTriad()
				})
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.ttRes.Items) == 0 {
					kitEmpty(icoTripleTriad, a.t("tripletriad.empty_title"), a.t("tripletriad.empty_desc"), func() {
						kitButton("tt-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetTripleTriadFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("tt-list-scroll").TrackScroll(a.ttListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
							for _, card := range a.ttRes.Items {
								isSel := card.ID == a.selectedTTCardID
								fav := a.isFavorite(config.RecordKindTripleTriadCard, card.ID)
								cid := card.ID
								a.renderTripleTriadListRow(fmt.Sprintf("tt-row-%d", cid), card, isSel, fav, &a.scrollTTListToID).OnClick(func() {
									a.selectTripleTriadCard(cid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"tt-pg",
					a.ttRes.Page,
					a.ttRes.TotalPages,
					&a.ttPageStr,
					func(next int) {
						a.ttQuery.Page = next
						a.refreshTripleTriad()
					},
				)
			})
		})
	})
}

func formatTripleTriadStars(rarity int) string {
	if rarity <= 0 {
		return ""
	}
	return strings.Repeat("★", rarity)
}

func tripleTriadListIconID(card gamedata.TripleTriadCardEntry) int {
	if card.PortraitIconID > 0 {
		return card.PortraitIconID
	}
	return card.IconID
}

func (a *App) formatTripleTriadRowSubtitle(card gamedata.TripleTriadCardEntry) string {
	var parts []string
	if stars := formatTripleTriadStars(card.Rarity); stars != "" {
		parts = append(parts, stars)
	}
	if card.CardTypeName != "" {
		parts = append(parts, card.CardTypeName)
	}
	return strings.Join(parts, " · ")
}

func formatTripleTriadSidesCompact(card gamedata.TripleTriadCardEntry) string {
	return fmt.Sprintf("%s/%s/%s/%s",
		gamedata.FormatTripleTriadValue(card.Top),
		gamedata.FormatTripleTriadValue(card.Right),
		gamedata.FormatTripleTriadValue(card.Bottom),
		gamedata.FormatTripleTriadValue(card.Left),
	)
}

// renderTripleTriadListRow 绘制单条幻卡列表行（供「幻卡」页面与「收藏」幻卡标签页复用）。
func (a *App) renderTripleTriadListRow(key string, card gamedata.TripleTriadCardEntry, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center), s.Cursor(s.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		if iconID := tripleTriadListIconID(card); iconID > 0 {
			a.drawGameIcon(iconID, false, 32, t.radius.md)
		} else {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(t.radius.md), s.Background(t.tint(1)), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoTripleTriad).Style(s.Width(15), s.Height(15), s.TextColor(t.muted))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(card.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.isNewTripleTriadCard(card.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(s.Width(11), s.Height(11), s.TextColor(t.attention))
					}
					badge := card.CardNumberLabel
					if badge == "" {
						badge = fmt.Sprintf("#%d", card.ID)
					}
					numText(badge).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.formatTripleTriadRowSubtitle(card)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				numText(formatTripleTriadSidesCompact(card)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
			})
		})
	})
	a.attachTripleTriadContextMenu(row, card)
	if scrollToID != nil && card.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		*scrollToID = 0
	}
	return row
}

type tripleTriadDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	card           *gamedata.TripleTriadCardEntry
	scroll         *ui.ScrollState
	onJumpItem     func(int)
	onJumpQuest    func(int)
	onJumpDuty     func(int)
	onJumpAch      func(int, int)
}

func (a *App) renderTripleTriadDetailPane() {
	a.renderTripleTriadDetailWithOpts(tripleTriadDetailPaneOpts{
		keyPrefix:   "wb-tt",
		card:        a.selectedTTCard,
		scroll:      a.ttDetailScroll,
		onJumpItem:  a.inspectItemFromOtherTab,
		onJumpQuest: a.inspectQuestFromOtherTab,
		onJumpDuty:  a.inspectDutyFromOtherTab,
		onJumpAch:   a.inspectAchievementFromOtherTab,
	})
}

func (a *App) renderTripleTriadDetailWithOpts(opts tripleTriadDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
		card := opts.card
		if card == nil {
			kitEmpty(icoTripleTriad, a.t("tripletriad.detail_empty_title"), a.t("tripletriad.detail_empty_desc"), nil)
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
			onJumpDuty = a.inspectDutyFromOtherTab
		}
		onJumpAch := opts.onJumpAch
		if onJumpAch == nil {
			onJumpAch = a.inspectAchievementFromOtherTab
		}
		scroll := opts.scroll
		if scroll == nil {
			scroll = a.ttDetailScroll
		}

		// 顶部固定条
		ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				headerTxt := a.tf("tripletriad.id_header", "id", fmt.Sprintf("%d", card.ID))
				if card.CardNumberLabel != "" {
					headerTxt = a.tf("tripletriad.id_header_no", "id", fmt.Sprintf("%d", card.ID), "no", card.CardNumberLabel)
				}
				numText(headerTxt).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_tripletriad"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectTripleTriadFromOtherTab(card.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				fav := a.isFavorite(config.RecordKindTripleTriadCard, card.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(config.RecordKindTripleTriadCard, card.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 32, 24)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880), s.Gap(18)).Children(func() {
					a.renderTripleTriadHero(opts.keyPrefix, card)
					a.renderTripleTriadLoreSection(card)
					a.renderTripleTriadItemSection(opts.keyPrefix, card, onJumpItem)
					a.renderTripleTriadAcquisitionSection(opts.keyPrefix, card, onJumpItem, onJumpQuest, onJumpDuty, onJumpAch)
					a.renderTripleTriadOpponentsSection(opts.keyPrefix, card, onJumpQuest)
				})
			})
		})
	})
}

func (a *App) renderTripleTriadHero(keyPrefix string, card *gamedata.TripleTriadCardEntry) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
		if card.PortraitIconID > 0 {
			portraitSig := a.bitmaps.GetIconSignal(a.service, a.win, card.PortraitIconID, false)
			ui.DynamicOn(func() *ui.Bitmap {
				if portraitSig == nil {
					return nil
				}
				return portraitSig.Get()
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Box().Style(s.Width(120), s.Height(152), s.Radius(t.radius.xl), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				} else if card.IconID > 0 {
					a.drawGameIcon(card.IconID, false, 52, t.radius.xl)
				}
			})
		} else if card.IconID > 0 {
			a.drawGameIcon(card.IconID, false, 52, t.radius.xl)
		} else {
			ui.Box().Style(s.Width(52), s.Height(52), s.Radius(t.radius.xl), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoTripleTriad).Style(s.Width(24), s.Height(24), s.TextColor(t.muted))
			})
		}

		ui.Column().Style(s.Gap(8), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.renderDetailPrimaryNameWithCopy(keyPrefix, card.ID, card.NameCn)
				if a.isNewTripleTriadCard(card.ID) {
					a.drawLatestBadge()
				}
				numTextf("#%d", card.ID).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
			})

			a.renderDetailSecondaryNamesWithCopy(keyPrefix, card.ID, card.NameCn, card.NameJa, card.NameEn)

			// 纯文本元信息与稀缺标记，避免和下方属性条重复堆叠多枚胶囊
			var metaParts []string
			if card.Rarity > 0 {
				metaParts = append(metaParts, a.tf("tripletriad.rarity_val", "stars", fmt.Sprintf("%d", card.Rarity)))
			}
			if card.CardTypeName != "" {
				metaParts = append(metaParts, card.CardTypeName)
			}
			if card.SaleValue > 0 {
				metaParts = append(metaParts, a.tf("tripletriad.mgp_val", "amount", formatInt(card.SaleValue)))
			} else {
				metaParts = append(metaParts, a.t("tripletriad.unsellable"))
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if len(metaParts) > 0 {
					numText(strings.Join(metaParts, " · ")).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued)).Selectable()
				}
				if card.UIPriority > 0 {
					drawPill(a.t("tripletriad.badge_ex"), pillAccent)
				}
			})

			// 十字四向数值直接排布（上 / 左 右 / 下）
			a.renderTripleTriadCompass(card)
		})
	})
}

func (a *App) renderTripleTriadCompass(card *gamedata.TripleTriadCardEntry) {
	t := themeOf()
	renderNum := func(val int) {
		valTxt := gamedata.FormatTripleTriadValue(val)
		col := t.foreground
		if val == 10 {
			col = t.primary
		}
		ui.Box().Style(s.Width(24), s.Height(22), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			numText(valTxt).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(col), s.SingleLine(true))
		})
	}

	ui.Row().Style(s.Padding(4, 0, 0, 0)).Children(func() {
		kitBlock(ui.Column().Style(s.Width(104), s.Padding(6, 10), s.Gap(2), s.Align(s.Center)), toneCard).Children(func() {
			renderNum(card.Top)
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				renderNum(card.Left)
				renderNum(card.Right)
			})
			renderNum(card.Bottom)
		})
	})
}

func (a *App) renderTripleTriadLoreSection(card *gamedata.TripleTriadCardEntry) {
	if strings.TrimSpace(card.Description) == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("tripletriad.section_lore"), "", nil, func() {
		kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16)), toneCard).Children(func() {
			ui.Text(card.Description).Style(s.FontSize(t.text.sm), s.LineHeight(lineProse), s.TextColor(t.subdued)).Selectable()
		})
	})
}

func (a *App) renderTripleTriadItemSection(keyPrefix string, card *gamedata.TripleTriadCardEntry, onJumpItem func(int)) {
	if card.ItemID <= 0 || card.ItemName == "" {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("tripletriad.section_item"), "", nil, func() {
		btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-item-%d", keyPrefix, card.ItemID)).
			Label(card.ItemName).Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)))
		btn.Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				a.drawGameIcon(card.ItemIconID, false, 28, t.radius.md)
				ui.Text(card.ItemName).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
				numTextf("#%d", card.ItemID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
			})
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text(a.t("tripletriad.open_item")).Style(s.FontSize(t.text.xs), s.TextColor(t.primary), s.SingleLine(true))
				ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
			})
		})
		btn.OnClick(func() {
			if onJumpItem != nil {
				onJumpItem(card.ItemID)
				a.markDirty()
			}
		})
	})
}

func (a *App) renderTripleTriadAcquisitionSection(

	keyPrefix string,
	card *gamedata.TripleTriadCardEntry,
	onJumpItem, onJumpQuest, onJumpDuty func(int),
	onJumpAch func(int, int),
) {
	if card.AcquisitionLabel == "" && card.AcquisitionTargetName == "" && card.UnlockQuestID <= 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("tripletriad.section_acquisition"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			if card.AcquisitionLabel != "" || card.AcquisitionTargetName != "" {
				canJump := (card.AcquisitionTargetKind == "duty" && card.AcquisitionTargetID > 0 && onJumpDuty != nil) ||
					(card.AcquisitionTargetKind == "item" && card.AcquisitionTargetID > 0 && onJumpItem != nil) ||
					(card.AcquisitionTargetKind == "achievement" && card.AcquisitionTargetID > 0 && onJumpAch != nil)

				renderContent := func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						if card.AcquisitionIconID > 0 {
							a.drawGameIcon(card.AcquisitionIconID, false, 24, t.radius.sm)
						}
						if card.AcquisitionLabel != "" {
							drawPill(card.AcquisitionLabel, pillNeutral)
						}
						if card.AcquisitionTargetName != "" {
							ui.Text(card.AcquisitionTargetName).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
						}
						if card.AcquisitionLocation != nil && card.AcquisitionLocation.ZoneName != "" {
							locTxt := card.AcquisitionLocation.ZoneName
							if card.AcquisitionLocation.CoordX > 0 || card.AcquisitionLocation.CoordY > 0 {
								locTxt += fmt.Sprintf(" (%.1f, %.1f)", card.AcquisitionLocation.CoordX, card.AcquisitionLocation.CoordY)
							}
							numText(locTxt).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
						}
					})
				}

				if canJump {
					btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-acq-%d", keyPrefix, card.ID)).
						Label(nonEmptyStr(card.AcquisitionTargetName, card.AcquisitionLabel)).
						Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
					btn.Children(func() {
						renderContent()
						ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(t.primary))
					})
					btn.OnClick(func() {
						switch card.AcquisitionTargetKind {
						case "duty":
							onJumpDuty(card.AcquisitionTargetID)
						case "item":
							onJumpItem(card.AcquisitionTargetID)
						case "achievement":
							onJumpAch(card.AcquisitionTargetID, 0)
						}
					})
				} else {
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Justify(s.SpaceBetween), s.Align(s.Center)), toneCard).Children(func() {
						renderContent()
						if card.AcquisitionLocation != nil && card.AcquisitionLocation.MapPath != "" {
							kitButton(fmt.Sprintf("%s-acq-map-%d", keyPrefix, card.ID), a.t("tripletriad.view_map"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
								a.openMap(MapMarkerData{
									Title:      nonEmptyStr(card.AcquisitionTargetName, card.NameCn),
									Subtitle:   card.AcquisitionLabel,
									RegionName: card.AcquisitionLocation.RegionName,
									ZoneName:   card.AcquisitionLocation.ZoneName,
									PlaceName:  card.AcquisitionLocation.PlaceName,
									MapPath:    card.AcquisitionLocation.MapPath,
									CoordX:     card.AcquisitionLocation.CoordX,
									CoordY:     card.AcquisitionLocation.CoordY,
									NormX:      card.AcquisitionLocation.NormX,
									NormY:      card.AcquisitionLocation.NormY,
								})
								a.markDirty()
							})
						}
					})
				}
			}

			if card.UnlockQuestID > 0 && card.UnlockQuestName != "" {
				btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-uq-%d", keyPrefix, card.UnlockQuestID)).
					Label(card.UnlockQuestName).Style(s.Width(s.Fill), s.Padding(6, 10), s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
				btn.Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						if card.UnlockQuestIconID > 0 {
							a.drawGameIcon(card.UnlockQuestIconID, false, 20, t.radius.sm)
						}
						drawPill(a.t("tripletriad.unlock_quest"), pillOutline)
						ui.Text(card.UnlockQuestName).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
						numTextf("#%d", card.UnlockQuestID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
					})
					ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(t.primary))
				})
				btn.OnClick(func() {
					if onJumpQuest != nil {
						onJumpQuest(card.UnlockQuestID)
						a.markDirty()
					}
				})
			}
		})
	})
}

func (a *App) renderTripleTriadOpponentsSection(keyPrefix string, card *gamedata.TripleTriadCardEntry, onJumpQuest func(int)) {
	if len(card.Opponents) == 0 {
		return
	}
	t := themeOf()
	drawDetailSection(a.t("tripletriad.section_opponents"), formatInt(len(card.Opponents)), nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for idx, opp := range card.Opponents {
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(6)), toneCard).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Wrap(true)).Children(func() {
							ui.Text(opp.NpcName).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground)).Selectable()
							if opp.NpcTitle != "" {
								ui.Text(opp.NpcTitle).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
							}
							if opp.Fee > 0 {
								drawPill(a.tf("tripletriad.opp_fee", "fee", formatInt(opp.Fee)), pillNeutral)
							}
							if opp.StartTime > 0 || opp.EndTime > 0 {
								drawPill(a.tf("tripletriad.opp_time", "start", fmt.Sprintf("%02d", opp.StartTime), "end", fmt.Sprintf("%02d", opp.EndTime)), pillWarning)
							}
						})
						if opp.Location != nil && opp.Location.MapPath != "" {
							kitButton(fmt.Sprintf("%s-opp-map-%d-%d", keyPrefix, opp.NpcID, idx), a.t("tripletriad.view_map"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoMapPin}).OnClick(func() {
								a.openMap(MapMarkerData{
									Title:      opp.NpcName,
									Subtitle:   opp.NpcTitle,
									RegionName: opp.Location.RegionName,
									ZoneName:   opp.Location.ZoneName,
									PlaceName:  opp.Location.PlaceName,
									MapPath:    opp.Location.MapPath,
									CoordX:     opp.Location.CoordX,
									CoordY:     opp.Location.CoordY,
									NormX:      opp.Location.NormX,
									NormY:      opp.Location.NormY,
								})
								a.markDirty()
							})
						}
					})

					if opp.Location != nil && opp.Location.ZoneName != "" {
						locTxt := opp.Location.ZoneName
						if opp.Location.CoordX > 0 || opp.Location.CoordY > 0 {
							locTxt += fmt.Sprintf(" (X: %.1f, Y: %.1f)", opp.Location.CoordX, opp.Location.CoordY)
						}
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Icon(icoMapPin).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
							numText(locTxt).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued), s.SingleLine(true))
						})
					}

					if len(opp.Rules) > 0 || opp.UsesRegionalRules {
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
							for _, rule := range opp.Rules {
								drawPill(rule, pillOutline)
							}
							if opp.UsesRegionalRules {
								drawPill(a.t("tripletriad.opp_regional"), pillAccent)
							}
						})
					}

					if opp.PreviousQuestID > 0 && opp.PreviousQuestName != "" {
						qBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-opp-q-%d-%d", keyPrefix, opp.NpcID, idx)).
							Label(opp.PreviousQuestName).Style(s.Padding(2, 0), s.Gap(4), s.Align(s.Center), s.Cursor(s.CursorPointer))
						qBtn.Children(func() {
							ui.Text(a.tf("tripletriad.opp_prereq", "name", opp.PreviousQuestName)).Style(s.FontSize(t.text.xs), s.TextColor(t.primary))
							ui.Icon(icoArrowRight).Style(s.Width(11), s.Height(11), s.TextColor(t.primary))
						})
						qBtn.OnClick(func() {
							if onJumpQuest != nil {
								onJumpQuest(opp.PreviousQuestID)
								a.markDirty()
							}
						})
					}
				})
			}
		})
	})
}
