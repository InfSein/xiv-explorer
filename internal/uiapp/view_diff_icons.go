package uiapp

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) loadDiffIconBitmap(blobKey string, thumbPNG []byte) *ui.Bitmap {
	if a.diffIconCache == nil {
		a.diffIconCache = make(map[string]*ui.Bitmap)
	}
	var cacheKey string
	switch {
	case blobKey != "":
		cacheKey = "blob:" + blobKey
	case len(thumbPNG) > 0:
		sum := md5.Sum(thumbPNG)
		cacheKey = "png:" + hex.EncodeToString(sum[:8])
	default:
		return nil
	}
	if bmp, ok := a.diffIconCache[cacheKey]; ok {
		return bmp
	}
	// 达到上限时仅按批驱逐最旧 25% 槽位，避免超过 800 条图标差异时在单帧渲染中途清零缓存引发震荡
	if len(a.diffIconCache) >= 1200 {
		removed := 0
		for k := range a.diffIconCache {
			delete(a.diffIconCache, k)
			removed++
			if removed >= 300 {
				break
			}
		}
	}

	var bmp *ui.Bitmap
	if len(thumbPNG) > 0 {
		if rgba, err := sqpack.DecodeIconBlobToRGBA(thumbPNG); err == nil && rgba != nil {
			bmp = ui.NewBitmap(rgba)
		}
	} else if blobKey != "" && a.backupSvc != nil {
		if rgba, err := a.backupSvc.ReadIconBlobImage(blobKey); err == nil && rgba != nil {
			bmp = ui.NewBitmap(rgba)
		}
	}
	a.diffIconCache[cacheKey] = bmp
	return bmp
}

func (a *App) loadDiffNewIconSignal(entry backup.DiffItemEntry) *ui.Signal[*ui.Bitmap] {
	if bmp := a.loadDiffIconBitmap(entry.NewBlobKey, entry.NewThumbPNG); bmp != nil {
		return ui.NewSignal(bmp)
	}
	if a.service != nil && entry.IconID >= 0 {
		if detail := a.service.GetIconDetail(entry.IconID); detail != nil {
			return a.iconTileCache.GetSignal(a.service, a.win, string(a.Language()), detail.ID, detail.DefaultVariant, detail.DefaultHR1)
		}
	}
	return nil
}

// renderIconDiffPartition 以独立分区平铺展示图标新增/移除及新旧对比卡片（不复用逐行文字表格）。
func (a *App) renderIconDiffPartition() {
	t := themeOf()
	if a.diffRes == nil {
		kitEmpty(icoImage, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
		return
	}
	sum := a.diffRes.Summary
	if !sum.IconDiffAvailable {
		fromName := nonEmptyStr(a.diffRes.FromDisplayName, a.diffRes.FromID)
		toName := nonEmptyStr(a.diffRes.ToDisplayName, a.diffRes.ToID)
		var desc string
		switch {
		case sum.IconMissingFrom && sum.IconMissingTo:
			desc = a.tf("diff.icon_missing_both_desc", "from", fromName, "to", toName)
		case sum.IconMissingFrom:
			desc = a.tf("diff.icon_missing_from_desc", "ver", fromName)
		case sum.IconMissingTo:
			desc = a.tf("diff.icon_missing_to_desc", "ver", toName)
		default:
			desc = a.t("diff.icon_missing_generic_desc")
		}
		kitEmpty(icoImage, a.t("diff.icon_missing_title"), desc, nil)
		return
	}
	if len(a.diffRes.Items) == 0 {
		kitEmpty(icoImage, a.t("diff.empty_title"), a.t("diff.empty_desc"), nil)
		return
	}

	var modified, added, removed []backup.DiffItemEntry
	for _, entry := range a.diffRes.Items {
		switch entry.ChangeType {
		case "modified":
			modified = append(modified, entry)
		case "added":
			added = append(added, entry)
		case "removed":
			removed = append(removed, entry)
		}
	}

	ui.ScrollView().Key("diff-icon-scroll").TrackScroll(a.diffScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(16)).Children(func() {
			// 分区概览汇总行（直接平铺文本与数字，避免顶部再套灰色横幅卡片）
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0), s.Gap(16), s.Align(s.Center), s.Wrap(true), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				ui.Text(a.t("diff.icon_partition_note")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				drawCompactDiffStat(a.t("diff.change_modified"), formatInt(sum.ModifiedIcons), t.warningText)
				drawCompactDiffStat(a.t("diff.change_added"), "+"+formatInt(sum.AddedIcons), t.successText)
				drawCompactDiffStat(a.t("diff.change_removed"), "-"+formatInt(sum.RemovedIcons), t.dangerText)
			})

			// 1. 变更图标：同时展示旧图与新图
			if len(modified) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
						ui.Text(a.t("diff.icon_section_modified")).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
						numText(formatInt(len(modified))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
						for _, entry := range modified {
							a.renderModifiedIconDiffCard(entry)
						}
					})
				})
			}

			// 2. 新增图标：直接平铺网格
			if len(added) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
						ui.Text(a.t("diff.icon_section_added")).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
						numText(formatInt(len(added))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						for _, entry := range added {
							a.renderTiledIconDiffCard(entry, true)
						}
					})
				})
			}

			// 3. 移除图标：直接平铺网格（展示从历史备份还原的旧图）
			if len(removed) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
						ui.Text(a.t("diff.icon_section_removed")).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
						numText(formatInt(len(removed))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						for _, entry := range removed {
							a.renderTiledIconDiffCard(entry, false)
						}
					})
				})
			}
		})
	})
}

func (a *App) renderModifiedIconDiffCard(entry backup.DiffItemEntry) {
	t := themeOf()
	code := fmt.Sprintf("%06d", entry.IconID)
	card := ui.ButtonBase().Key(fmt.Sprintf("df-ic-mod-%d", entry.ID)).
		Label("#"+code).Style(
		s.Width(212),
		s.Padding(10),
		s.Radius(t.radius.lg),
		s.Background(t.card),
		s.BorderWidth(hairline),
		s.BorderColor(t.border),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(t.accentSoft), s.BorderColor(t.accentBorder)),
		colorTransition(motionFast),
	)

	oldBmp := a.loadDiffIconBitmap(entry.OldBlobKey, entry.OldThumbPNG)
	newSig := a.loadDiffNewIconSignal(entry)

	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				numTextf("#%s", code).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				drawPill(entry.IconVariantSummary, pillWarning)
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				// 旧图标槽（仅用轻语义底色区分，不再在卡片内再画嵌套边框）
				ui.Column().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(52), s.Height(52), s.Radius(t.radius.md), s.Background(t.delBg), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip)).Children(func() {
						if oldBmp != nil {
							ui.Image(oldBmp).Fit(ui.Contain).Style(s.Width(44), s.Height(44))
						} else {
							ui.Icon(icoImage).Style(s.Width(18), s.Height(18), s.TextColor(t.muted))
						}
					})
					ui.Text(a.t("diff.icon_prev_label")).Style(s.FontSize(t.text.micro), s.TextColor(t.delText))
				})

				ui.Icon(icoArrowRight).Style(s.Width(14), s.Height(14), s.TextColor(t.muted))

				// 新图标槽
				ui.Column().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(52), s.Height(52), s.NoShrink(true), s.Radius(t.radius.md), s.Background(t.insBg), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip)).Children(func() {
						ui.DynamicOn(func() *ui.Bitmap {
							if newSig == nil {
								return nil
							}
							return newSig.Get()
						}, func(bmp *ui.Bitmap) {
							if bmp != nil {
								ui.Image(bmp).Fit(ui.Contain).Style(s.Width(44), s.Height(44), s.NoShrink(true))
							} else {
								ui.Icon(icoImage).Style(s.Width(18), s.Height(18), s.TextColor(t.muted))
							}
						})
					})
					ui.Text(a.t("diff.icon_new_label")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.insText))
				})
			})
		})
	})

	card.OnClick(func() {
		a.inspectIconFromOtherTab(entry.ID)
	})
}

func (a *App) renderTiledIconDiffCard(entry backup.DiffItemEntry, isAdded bool) {
	t := themeOf()
	code := fmt.Sprintf("%06d", entry.IconID)
	keyPrefix := "df-ic-rem-"
	tagTxt := "-" + a.t("diff.change_removed")
	tagCol := t.dangerText
	var bmpSig *ui.Signal[*ui.Bitmap]
	if isAdded {
		keyPrefix = "df-ic-add-"
		tagTxt = "+" + a.t("diff.change_added")
		tagCol = t.successText
		bmpSig = a.loadDiffNewIconSignal(entry)
	} else if oldBmp := a.loadDiffIconBitmap(entry.OldBlobKey, entry.OldThumbPNG); oldBmp != nil {
		bmpSig = ui.NewSignal(oldBmp)
	}

	tile := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s%d", keyPrefix, entry.ID)).
		Label("#"+code).Style(s.Width(84), s.Padding(8, 6), s.Radius(t.radius.lg)))

	tile.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(t.radius.md), s.Background(t.card), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip)).Children(func() {
				ui.DynamicOn(func() *ui.Bitmap {
					if bmpSig == nil {
						return nil
					}
					return bmpSig.Get()
				}, func(bmp *ui.Bitmap) {
					if bmp != nil {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(42), s.Height(42), s.NoShrink(true))
					} else {
						ui.Icon(icoImage).Style(s.Width(18), s.Height(18), s.TextColor(t.muted))
					}
				})
			})
			numText(code).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
			ui.Text(tagTxt).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(tagCol), s.SingleLine(true))
		})
	})

	tile.OnClick(func() {
		if isAdded {
			a.inspectIconFromOtherTab(entry.ID)
		} else {
			a.openIconBlobLightbox("#"+code, a.t("diff.change_removed")+" · "+entry.CategoryName, entry.OldBlobKey, entry.OldThumbPNG)
		}
	})
}
