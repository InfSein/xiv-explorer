package uiapp

import (
	"fmt"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/exporter"
	"github.com/InfSein/xiv-explorer/internal/updater"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderMapModal 渲染原生游戏贴图坐标预览弹窗（含边界钳制，防止贴边标点被裁剪）。
func (a *App) renderMapModal() {
	if !a.mapOpen || a.mapMarker == nil {
		return
	}
	t := themeOf()
	m := a.mapMarker
	a.kitDialogBase(func() {
		a.mapOpen = false
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(580), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 18), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				area := fmt.Sprintf("%s · %s", m.RegionName, m.ZoneName)
				if m.PlaceName != "" && m.PlaceName != m.ZoneName {
					area += formatParenMeta(a.Language(), m.PlaceName)
				}
				ui.Text(area).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				numText(a.tf("map.subtitle_coords",
					"title", m.Title,
					"x", fmt.Sprintf("%.1f", m.CoordX),
					"y", fmt.Sprintf("%.1f", m.CoordY),
					"sub", m.Subtitle,
				)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			})
			kitIconButton("map-close-btn", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
				a.mapOpen = false
				a.markDirty()
			})
		})

		// 地图贴图与坐标定位标记（520×520，适配最小 640px 窗口高度）
		const mapSize float32 = 520
		ui.Box().Style(s.Width(s.Fill), s.Padding(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(mapSize), s.Height(mapSize), s.Radius(t.radius.lg), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Overflow(s.Clip)).Children(func() {
				mapSig := a.bitmaps.GetMapSignal(a.service, a.win, m.MapPath)
				ui.DynamicOn(func() mapBitmapState {
					if mapSig == nil {
						return mapBitmapState{}
					}
					return mapSig.Get()
				}, func(st mapBitmapState) {
					if st.bmp != nil {
						ui.Image(st.bmp).Fit(ui.Cover).Style(s.Width(mapSize), s.Height(mapSize))
					} else {
						ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							if st.loading {
								ui.Spinner().Style(s.FontSize(spinnerSizeLg), s.TextColor(t.primary)).Label(a.t("map.loading"))
								ui.Text(a.t("map.loading_desc")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
							} else {
								ui.Text(a.t("map.unavailable")).Style(s.FontSize(t.text.sm), s.TextColor(t.muted))
							}
						})
					}
				})

				// 钳制图钉与坐标标签位置，避免贴近边缘时被裁切出画布
				cx := min(max(float32(m.NormX)*mapSize, 16), mapSize-16)
				cy := min(max(float32(m.NormY)*mapSize, 16), mapSize-16)
				ui.Box().Style(s.Position(s.Absolute), s.Left(cx-13), s.Top(cy-13), s.Width(26), s.Height(26), s.Radius(13), s.Background(t.background), s.BorderWidth(2), s.BorderColor(t.primary), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(icoMapPin).Style(s.Width(14), s.Height(14), s.TextColor(t.danger))
				})

				const labelW float32 = 88
				lblX := min(max(cx-labelW/2, 8), mapSize-labelW-8)
				lblY := cy + 17
				if cy > mapSize-48 {
					lblY = cy - 39
				}
				ui.Box().Style(s.Position(s.Absolute), s.Left(lblX), s.Top(lblY), s.Width(labelW), s.Padding(2, 6), s.Radius(t.radius.sm), s.Background(t.foreground), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					numTextf("%.1f, %.1f", m.CoordX, m.CoordY).Style(s.FontSize(t.text.micro), s.FontWeight(600), s.TextColor(t.background), s.SingleLine(true))
				})
			})
		})
	})
}

// renderExportModal 渲染全量 CSV 导出弹窗（内置滚动保护，适配最小 640px 窗口高度）。
func (a *App) renderExportModal() {
	if !a.exportOpen {
		return
	}
	t := themeOf()
	isRunning := a.exportProgress != nil && a.exportProgress.IsRunning
	selectedCodes := a.selectedExportLangCodes()
	totalSheets := a.exportTotalShts
	if totalSheets <= 0 {
		totalSheets = 7900
	}
	totalTasks := totalSheets * len(selectedCodes)

	a.kitDialogBase(func() {
		if !isRunning {
			a.exportOpen = false
		}
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(600), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 20, 12, 20), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text(a.t("export.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground))
				numText(a.tf("export.subtitle", "sheets", formatInt(totalSheets), "tasks", formatInt(totalTasks))).
					Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
			})
			kitIconButton("exp-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: isRunning}).OnClick(func() {
				a.exportOpen = false
				a.markDirty()
			})
		})

		// 主体内容（限高可滚动，保证在 640px 窗口高度下底部操作条始终可见）
		ui.ScrollView().Key("exp-body-scroll").Style(s.Width(s.Fill), s.MaxHeight(440)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4, 20, 16, 20), s.Gap(16)).Children(func() {
				// 语言选择网格
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Text(a.t("export.langs_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(5, s.Fr(1))), s.Gap(8)).Children(func() {
						for _, lang := range exporter.AllSupportedLangs {
							avail := a.exporterSvc != nil && a.exporterSvc.IsLangAvailable(lang.Code)
							selected := avail && a.exportLangs[lang.Code]
							btn := ui.ButtonBase().Key("exp-lang-"+lang.Code).Label(lang.Label).Disabled(!avail || isRunning).DimDisabled(false).
								Style(s.Padding(8, 6), s.Radius(t.radius.lg), s.Cursor(s.CursorPointer), colorTransition(motionFast))
							switch {
							case !avail:
								btn.Style(s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Opacity(0.55))
							case selected:
								btn.Style(s.Background(t.accentSoft), s.BorderWidth(strokeWidth), s.BorderColor(t.primary))
							default:
								btn.Style(s.Background(t.background), s.BorderWidth(hairline), s.BorderColor(t.border), s.Hover(s.Background(t.hover)))
							}
							btn.Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
									fg := t.subdued
									if selected {
										fg = t.infoText
									}
									ui.Text(lang.Code+"/").Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(fg))
									ui.Text(lang.Label).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground))
									srv := lang.ServerLabel(a.Language())
									if !avail {
										srv = a.t("export.server_unset")
									}
									ui.Text(srv).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
								})
							})
							if avail && !isRunning {
								langCode := lang.Code
								selCopy := selected
								btn.OnClick(func() {
									if !(selCopy && len(selectedCodes) <= 1) {
										a.exportLangs[langCode] = !selCopy
										a.markModalDirty()
									}
								})
							}
						}
					})
				})

				// 本地解包输出目录
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8)), toneCard).Children(func() {
					ui.Text(a.t("export.output_dir")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Grow(1), s.Shrink(1)).Children(func() {
							kitInput("exp-dir-input", &a.exportDirDraft, kitInputOpts{
								placeholder: a.t("export.output_placeholder"),
								label:       a.t("export.output_dir"),
								size:        btnSizeMd,
								disabled:    isRunning,
								clearable:   true,
							})
						})
						kitButton("exp-dir-browse", a.t("common.browse_short"), btnOpts{variant: btnOutline, size: btnSizeMd, icon: icoFolder, disabled: isRunning}).OnClick(func() {
							cur := a.exportDirDraft
							a.pickDirectoryAsync(a.t("export.dialog_dir_title"), cur, func(picked string) {
								a.exportDirDraft = picked
								a.persistExportDir(picked)
							})
							a.markDirty()
						})
					})
					ui.Text(a.t("export.dir_hint")).
						Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
				})

				// 实时进度面板
				if a.exportProgress != nil {
					p := a.exportProgress
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8)), toneCard).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
							statusTxt := a.t("export.status_idle")
							statusCol := t.muted
							switch {
							case p.IsRunning:
								statusTxt = a.tf("export.status_running", "lang", p.CurrentLang, "sheet", p.CurrentSheet)
								statusCol = t.foreground
							case p.IsCompleted:
								statusTxt = a.tf("export.status_done", "path", p.OutputPath)
								statusCol = t.successText
							case p.IsCancelled:
								statusTxt = a.t("export.status_cancelled")
								statusCol = t.warningText
							case p.ErrorMessage != "":
								statusTxt = a.tf("export.status_failed", "err", p.ErrorMessage)
								statusCol = t.dangerText
							}
							ui.Text(statusTxt).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(statusCol), s.SingleLine(true), s.Grow(1), s.Shrink(1))
							numTextf("%d%%", p.Percent).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.NoShrink(true))
						})
						kitProgressBar(float32(p.Percent))
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							numText(a.tf("export.processed", "done", formatInt(p.ProcessedTasks), "total", formatInt(p.TotalTasks))).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
							if p.ErrorCount > 0 {
								numText(a.tf("export.skipped", "count", fmt.Sprintf("%d", p.ErrorCount))).Style(s.FontSize(t.text.micro), s.TextColor(t.dangerText))
							}
						})
					})
				}

				if a.exportError != "" {
					kitAlert(toneDanger, a.exportError)
				}
			})
		})

		// 底部操作条
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			if isRunning {
				kitButton("exp-cancel-btn", a.t("export.cancel_task"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					if a.exporterSvc != nil {
						a.exporterSvc.Cancel()
					}
					a.markDirty()
				})
			} else {
				kitButton("exp-close-bottom", a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.exportOpen = false
					a.markDirty()
				})
			}

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				kitButton("exp-zip-btn", a.t("export.zip_btn"), btnOpts{variant: btnOutline, size: btnSizeSm, disabled: isRunning || len(selectedCodes) == 0}).OnClick(func() {
					a.startSaveZipFlow(selectedCodes)
					a.markDirty()
				})
				canLocal := !isRunning && len(selectedCodes) > 0 && strings.TrimSpace(a.exportDirDraft) != ""
				kitButton("exp-local-btn", a.t("export.local_btn"), btnOpts{variant: btnDefault, size: btnSizeSm, disabled: !canLocal}).OnClick(func() {
					a.startLocalUnpackFlow(selectedCodes)
					a.markDirty()
				})
			})
		})
	})
}

func (a *App) selectedExportLangCodes() []string {
	var out []string
	for _, lang := range exporter.AllSupportedLangs {
		if a.exportLangs[lang.Code] && a.exporterSvc != nil && a.exporterSvc.IsLangAvailable(lang.Code) {
			out = append(out, lang.Code)
		}
	}
	return out
}

func (a *App) persistExportDir(dir string) {
	a.cfg.ExportOutputDir = strings.TrimSpace(dir)
	a.saveConfigAsync()
}

func (a *App) startLocalUnpackFlow(langs []string) {
	if a.exporterSvc == nil {
		return
	}
	dir := strings.TrimSpace(a.exportDirDraft)
	if dir == "" {
		a.exportError = a.t("export.err_no_dir")
		return
	}
	a.exportError = ""
	a.persistExportDir(dir)

	revealed := false
	onUpdate := func(p exporter.ExportProgress) {
		cp := p
		a.dispatchUI(func() {
			a.exportProgress = &cp
			if !revealed && cp.IsCompleted && !cp.IsCancelled && cp.ErrorMessage == "" && strings.TrimSpace(cp.OutputPath) != "" {
				revealed = true
				a.revealExportedPath(cp.OutputPath, false)
			}
		})
	}

	if err := a.exporterSvc.StartUnpackToLocalDirectory(dir, langs, nil, onUpdate); err != nil {
		a.exportError = err.Error()
	}
}

func (a *App) startSaveZipFlow(langs []string) {
	if a.exporterSvc == nil || a.win == nil {
		return
	}
	a.exportError = ""
	defaultName := fmt.Sprintf("ffxiv-csv-all-%s.zip", time.Now().Format("20060102-150405"))
	langsCopy := append([]string(nil), langs...)
	// 在 UI 线程提前捕获窗口与文案，避免后台协程并发访问 a.win / a.lang 引发数据竞争
	parentWin := a.win
	dialogTitle := a.t("export.zip_dialog_title")
	filterName := a.t("export.zip_filter_name")
	go func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parentWin,
			Title:       dialogTitle,
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: filterName, Extensions: []string{"zip"}}},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		a.dispatchUI(func() {
			revealed := false
			onUpdate := func(p exporter.ExportProgress) {
				cp := p
				a.dispatchUI(func() {
					a.exportProgress = &cp
					if !revealed && cp.IsCompleted && !cp.IsCancelled && cp.ErrorMessage == "" && strings.TrimSpace(cp.OutputPath) != "" {
						revealed = true
						a.revealExportedPath(cp.OutputPath, true)
					}
				})
			}
			if err := a.exporterSvc.StartExportToZipFile(savePath, langsCopy, nil, onUpdate); err != nil {
				a.exportError = err.Error()
			}
		})
	}()
}

// renderUpdateModal 渲染用户主动检查更新、下载进度与重启提醒弹窗。
func (a *App) renderUpdateModal() {
	c := ui.Current()
	if !a.updateModalOpen {
		return
	}
	t := themeOf()
	isDownloading := a.updateState == updateDownloading
	curVer := strings.TrimPrefix(strings.TrimSpace(a.appVersion), "v")
	if curVer == "" {
		curVer = "0.0.0"
	}

	canSelfUpdate := false
	var disableReason updater.SelfUpdateDisableReason
	if a.updaterClient != nil {
		canSelfUpdate, disableReason = a.updaterClient.CanSelfUpdate()
	}

	a.kitDialogBase(func() {
		if !isDownloading {
			a.closeUpdateModal()
		}
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(500), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 20, 12, 20), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
				if bmp := appLogoBitmap(); bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(34), s.Height(34), s.NoShrink(true))
				}
				ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("update.modal_title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground))
						switch a.updateState {
						case updateAvailable:
							drawPill(a.t("update.available_badge"), pillAccent)
						case updateReady:
							drawPill(a.t("update.ready_badge"), pillPositive)
						}
					})
					numText(a.tf("update.current_version", "version", curVer)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				})
			})
			kitIconButton("upd-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: isDownloading}).OnClick(func() {
				a.closeUpdateModal()
				a.markDirty()
			})
		})

		// 主体内容
		ui.ScrollView().Key("upd-body-scroll").Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(12)).Children(func() {
				switch a.updateState {
				case updateChecking:
					ui.Row().Style(s.Width(s.Fill), s.Padding(12, 4), s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Spinner().Style(s.FontSize(spinnerSizeLg), s.TextColor(t.primary)).Label(a.t("update.checking"))
						ui.Text(a.t("update.checking")).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground))
					})

				case updateUpToDate:
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Align(s.Start)), toneSuccess).Children(func() {
						ui.Icon(icoCheck).Style(s.Width(iconMd), s.Height(iconMd), s.Margin(2, 0, 0, 0), s.NoShrink(true))
						ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Text(a.t("update.up_to_date_title")).Style(s.FontSize(t.text.sm), s.FontWeight(600))
							numText(a.tf("update.up_to_date_desc", "version", curVer)).Style(s.FontSize(t.text.xs))
						})
					})
					if a.updateRelease != nil && a.updateRelease.Version != "" {
						kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)), toneCard).Children(func() {
							numText(a.tf("update.latest_tag_meta", "version", a.updateRelease.Version)).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
							if !a.updateRelease.PublishedAt.IsZero() {
								numText(a.tf("update.published_at", "date", a.updateRelease.PublishedAt.Local().Format("2006-01-02"))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
							}
						})
					}

				case updateAvailable:
					if rel := a.updateRelease; rel != nil {
						kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(6)), toneCard).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(a.tf("update.available_title", "version", rel.Version)).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground), s.Grow(1), s.Shrink(1))
								numText(a.tf("update.version_arrow", "from", curVer, "to", rel.Version)).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.infoText), s.NoShrink(true))
							})
							var metaParts []string
							if rel.AssetSize > 0 {
								metaParts = append(metaParts, a.tf("update.package_size", "size", formatByteSize(rel.AssetSize)))
							}
							if !rel.PublishedAt.IsZero() {
								metaParts = append(metaParts, a.tf("update.published_at", "date", rel.PublishedAt.Local().Format("2006-01-02")))
							}
							if len(metaParts) > 0 {
								numText(strings.Join(metaParts, " · ")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
							}
						})

						notes := updater.FormatReleaseNotes(rel.Notes)
						if notes == "" {
							notes = a.t("update.notes_empty")
						}
						kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(6)), toneOutline).Children(func() {
							ui.Text(a.t("update.release_notes")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
							ui.ScrollView().Key("upd-notes-scroll").Style(s.Width(s.Fill), s.MaxHeight(168)).Children(func() {
								ui.Text(notes).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.foreground)).Selectable()
							})
						})

						if !canSelfUpdate {
							var msg string
							switch disableReason {
							case updater.DisableReasonDev:
								msg = a.t("update.disabled_dev")
							case updater.DisableReasonPlatform:
								msg = a.t("update.disabled_platform")
							default:
								msg = a.t("update.disabled_permission")
							}
							kitAlert(toneWarning, msg)
						}
					}

				case updateDownloading:
					targetVer := ""
					if a.updateRelease != nil {
						targetVer = a.updateRelease.Version
					}
					phaseText := a.updatePhaseLabel()
					pct := 0
					if a.updateDownTotal > 0 {
						pct = int(min(100, (a.updateDownBytes*100)/a.updateDownTotal))
					} else if a.updatePhase == updater.PhaseExtracting {
						pct = 88
					} else if a.updatePhase == updater.PhaseReplacing {
						pct = 96
					}

					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(10)), toneCard).Children(func() {
						ui.Text(a.tf("update.downloading_title", "version", targetVer)).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(phaseText).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued), s.SingleLine(true), s.Grow(1), s.Shrink(1))
							numTextf("%d%%", pct).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.NoShrink(true))
						})
						kitProgressBar(float32(max(4, pct)))
						if a.updateDownTotal > 0 {
							numText(a.tf("update.download_progress_bytes",
								"done", formatByteSize(a.updateDownBytes),
								"total", formatByteSize(a.updateDownTotal),
							)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
						}
					})

				case updateReady:
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Align(s.Start)), toneSuccess).Children(func() {
						ui.Icon(icoCheck).Style(s.Width(iconMd), s.Height(iconMd), s.Margin(2, 0, 0, 0), s.NoShrink(true))
						ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Text(a.tf("update.ready_title", "version", a.updateReadyVer)).Style(s.FontSize(t.text.sm), s.FontWeight(600))
							ui.Text(a.t("update.ready_desc")).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse))
						})
					})
					if a.updateRelease != nil && strings.TrimSpace(a.updateRelease.Notes) != "" {
						kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(6)), toneOutline).Children(func() {
							ui.Text(a.t("update.release_notes")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
							ui.ScrollView().Key("upd-ready-notes-scroll").Style(s.Width(s.Fill), s.MaxHeight(148)).Children(func() {
								ui.Text(updater.FormatReleaseNotes(a.updateRelease.Notes)).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.foreground)).Selectable()
							})
						})
					}

				case updateError:
					kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Align(s.Start)), toneDanger).Children(func() {
						ui.Icon(icoAlertCircle).Style(s.Width(iconMd), s.Height(iconMd), s.Margin(2, 0, 0, 0), s.NoShrink(true))
						ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Text(a.t("update.error_title")).Style(s.FontSize(t.text.sm), s.FontWeight(600))
							ui.Text(a.t("update.error_desc")).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse))
						})
					})
					if strings.TrimSpace(a.updateErrorMsg) != "" {
						kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
							ui.Text(a.tf("update.error_detail", "err", a.updateErrorMsg)).Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.muted)).Selectable()
						})
					}
				}
			})
		})

		// 底部操作条
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			if a.updateState == updateAvailable || a.updateState == updateUpToDate || a.updateState == updateError {
				kitButton("upd-open-rel", a.t("update.btn_open_release"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					c.OpenURL(a.releasePageURL())
					a.markDirty()
				})
			} else {
				ui.Box()
			}

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				switch a.updateState {
				case updateChecking:
					kitButton("upd-cancel-chk", a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
						a.closeUpdateModal()
						a.markDirty()
					})
				case updateUpToDate:
					kitButton("upd-recheck", a.t("update.btn_check_again"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoRefresh}).OnClick(func() {
						a.startManualUpdateCheck()
						a.markDirty()
					})
					kitButton("upd-ok-latest", a.t("common.close"), btnOpts{variant: btnDefault, size: btnSizeSm}).OnClick(func() {
						a.closeUpdateModal()
						a.markDirty()
					})
				case updateAvailable:
					if canSelfUpdate {
						kitButton("upd-later", a.t("update.btn_later"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.closeUpdateModal()
							a.markDirty()
						})
						kitButton("upd-install", a.t("update.btn_download_install"), btnOpts{variant: btnDefault, size: btnSizeSm, icon: icoDownload}).OnClick(func() {
							a.startManualUpdateInstall()
							a.markDirty()
						})
					} else {
						kitButton("upd-close-disabled", a.t("common.close"), btnOpts{variant: btnDefault, size: btnSizeSm}).OnClick(func() {
							a.closeUpdateModal()
							a.markDirty()
						})
					}
				case updateDownloading:
					// 下载与文件替换中禁止误关弹窗
				case updateReady:
					kitButton("upd-restart-later", a.t("update.btn_restart_later"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
						a.closeUpdateModal()
						a.markDirty()
					})
					kitButton("upd-restart-now", a.t("update.btn_restart_now"), btnOpts{variant: btnDefault, size: btnSizeSm, icon: icoRefresh}).OnClick(func() {
						a.restartForUpdate()
						a.markDirty()
					})
				case updateError:
					kitButton("upd-err-close", a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
						a.closeUpdateModal()
						a.markDirty()
					})
					kitButton("upd-retry", a.t("update.btn_retry"), btnOpts{variant: btnDefault, size: btnSizeSm, icon: icoRefresh}).OnClick(func() {
						a.startManualUpdateCheck()
						a.markDirty()
					})
				}
			})
		})
	})
}

func (a *App) updatePhaseLabel() string {
	switch a.updatePhase {
	case updater.PhaseVerifying:
		return a.t("update.phase_verifying")
	case updater.PhaseExtracting:
		return a.t("update.phase_extracting")
	case updater.PhaseReplacing:
		return a.t("update.phase_replacing")
	default:
		return a.t("update.phase_downloading")
	}
}

func formatByteSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}
