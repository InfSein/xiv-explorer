package uiapp

import (
	"fmt"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/exporter"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) currentDiffExportQuery() backup.VersionDiffQuery {
	return backup.VersionDiffQuery{
		Region:     a.diffRegion,
		From:       a.diffFromVer,
		To:         a.diffToVer,
		Filter:     a.diffFilter,
		EntityType: a.diffEntity,
		Q:          a.diffSearch,
	}
}

// openDiffExportModal 打开版本对比导出弹窗，并按当前筛选分类智能预选默认导出模式与命名格式。
func (a *App) openDiffExportModal() {
	if a.diffRes == nil || a.diffRes.NeedsDownload || a.diffRes.TotalFiltered == 0 {
		return
	}
	a.langPopoverOpen = false
	a.statusPopoverOpen = false
	a.globalSearchOpen = false

	isRunning := a.diffExportProgress != nil && a.diffExportProgress.IsRunning
	if !isRunning {
		a.diffExportKind = exporter.DefaultDiffExportKind(a.diffEntity)
		a.diffExportIconNaming = exporter.DefaultDiffIconNaming(a.diffEntity)
		a.diffExportPreferHR1 = true
		if a.diffExportAudioFormat == "" {
			a.diffExportAudioFormat = exporter.DiffAudioOGG
		}
		if strings.TrimSpace(a.diffExportDirDraft) == "" {
			if strings.TrimSpace(a.cfg.DiffExportOutputDir) != "" {
				a.diffExportDirDraft = a.cfg.DiffExportOutputDir
			} else if strings.TrimSpace(a.cfg.IconExportOutputDir) != "" {
				a.diffExportDirDraft = a.cfg.IconExportOutputDir
			}
		}
		a.diffExportProgress = nil
		a.diffExportError = ""
	}
	a.diffExportOpen = true
}

func (a *App) persistDiffExportDir(dir string) {
	a.cfg.DiffExportOutputDir = strings.TrimSpace(dir)
	if strings.TrimSpace(a.dataDir) != "" {
		_ = config.SaveAppConfig(a.dataDir, a.cfg)
	}
}

func (a *App) buildDiffExportOptions(outPath string, toZip bool) exporter.DiffExportOptions {
	naming := a.diffExportIconNaming
	if a.diffEntity == "icon" {
		naming = exporter.DiffIconNamingIconID
	} else if naming == "" {
		naming = exporter.DefaultDiffIconNaming(a.diffEntity)
	}
	audioFmt := a.diffExportAudioFormat
	if audioFmt == "" {
		audioFmt = exporter.DiffAudioOGG
	}
	return exporter.DiffExportOptions{
		Query:           a.currentDiffExportQuery(),
		Kind:            a.diffExportKind,
		Lang:            a.Language(),
		PreferHR1:       a.diffExportPreferHR1,
		IconNaming:      naming,
		IncludeOldIcons: a.diffEntity == "icon" && a.diffExportIncludeOldIcon,
		AudioFormat:     audioFmt,
		ToZip:           toZip,
		OutputPath:      outPath,
	}
}

func (a *App) startDiffExportTask(opts exporter.DiffExportOptions) {
	if a.diffExporterSvc == nil {
		return
	}
	a.diffExportError = ""
	isFile := opts.ToZip || (opts.Kind != exporter.DiffExportIcons && opts.Kind != exporter.DiffExportAudio)
	revealed := false
	onUpdate := func(p exporter.DiffExportProgress) {
		cp := p
		a.dispatchUI(func() {
			a.diffExportProgress = &cp
			if !revealed && cp.IsCompleted && !cp.IsCancelled && cp.ErrorMessage == "" && strings.TrimSpace(cp.OutputPath) != "" {
				revealed = true
				a.revealExportedPath(cp.OutputPath, isFile)
			}
		})
	}
	if err := a.diffExporterSvc.StartExport(opts, onUpdate); err != nil {
		a.diffExportError = err.Error()
	}
}

func (a *App) startDiffLocalBatchExportFlow() {
	dir := strings.TrimSpace(a.diffExportDirDraft)
	if dir == "" {
		a.diffExportError = a.t("diff_export.err_no_dir")
		return
	}
	a.persistDiffExportDir(dir)
	a.startDiffExportTask(a.buildDiffExportOptions(dir, false))
}

func (a *App) startDiffZipBatchExportFlow() {
	if a.diffExporterSvc == nil || a.win == nil {
		return
	}
	a.diffExportError = ""
	base := exporter.DefaultDiffExportBaseName(a.diffRes, a.diffEntity, a.diffFilter, a.diffExportKind)
	defaultName := base + ".zip"
	title := a.t("diff_export.zip_dialog_title")
	filterName := a.t("icon_export.zip_filter_name")
	optsTemplate := a.buildDiffExportOptions("", true)

	go func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultName,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: filterName, Extensions: []string{"zip"}}},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		a.dispatchUI(func() {
			optsTemplate.OutputPath = savePath
			a.startDiffExportTask(optsTemplate)
		})
	}()
}

func (a *App) startDiffSingleFileExportFlow() {
	if a.diffExporterSvc == nil || a.win == nil {
		return
	}
	a.diffExportError = ""
	ext := "csv"
	filterName := a.t("diff_export.filter_csv")
	switch a.diffExportKind {
	case exporter.DiffExportXLSX:
		ext = "xlsx"
		filterName = a.t("diff_export.filter_xlsx")
	case exporter.DiffExportJSON:
		ext = "json"
		filterName = a.t("diff_export.filter_json")
	case exporter.DiffExportMarkdown:
		ext = "md"
		filterName = a.t("diff_export.filter_md")
	case exporter.DiffExportNGABBCode:
		ext = "txt"
		filterName = a.t("diff_export.filter_nga")
	}
	base := exporter.DefaultDiffExportBaseName(a.diffRes, a.diffEntity, a.diffFilter, a.diffExportKind)
	defaultName := base + "." + ext
	title := a.t("diff_export.save_dialog_title")
	optsTemplate := a.buildDiffExportOptions("", false)

	go func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultName,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: filterName, Extensions: []string{ext}}},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		a.dispatchUI(func() {
			optsTemplate.OutputPath = savePath
			a.startDiffExportTask(optsTemplate)
		})
	}()
}

func (a *App) diffExportEntityLabel(entity string) string {
	switch entity {
	case "item":
		return a.t("diff.entity_item")
	case "quest":
		return a.t("diff.entity_quest")
	case "leve":
		return a.t("diff.entity_leve")
	case "achievement":
		return a.t("diff.entity_achievement")
	case "duty":
		return a.t("diff.entity_duty")
	case "mount":
		return a.t("diff.entity_mount")
	case "companion":
		return a.t("diff.entity_companion")
	case "tripletriad":
		return a.t("diff.entity_tripletriad")
	case "action":
		return a.t("diff.entity_action")
	case "bgm":
		return a.t("diff.entity_bgm")
	case "icon":
		return a.t("diff.entity_icon")
	case "text":
		return a.t("diff.entity_text")
	default:
		return a.t("diff.entity_all")
	}
}

func (a *App) diffExportFilterLabel(filter string) string {
	switch filter {
	case "added":
		return a.t("diff.filter_added")
	case "modified":
		return a.t("diff.filter_modified")
	case "removed":
		return a.t("diff.filter_removed")
	default:
		return a.t("diff.filter_all")
	}
}

func (a *App) diffExportIconExampleName() string {
	if a.diffEntity == "icon" || a.diffExportIconNaming == exporter.DiffIconNamingIconID {
		if a.diffRes != nil {
			for _, it := range a.diffRes.Items {
				if it.IconID > 0 || (it.EntityType == "icon" && it.IconID >= 0) {
					return fmt.Sprintf("%06d.png", it.IconID)
				}
			}
		}
		return "026290.png"
	}
	if a.diffRes != nil {
		for _, it := range a.diffRes.Items {
			if it.IconID > 0 {
				return exporter.FormatDiffIconFileName(it, a.diffEntity, a.diffExportIconNaming, false)
			}
		}
	}
	if a.diffEntity == "all" {
		return "item_44099_Name.png"
	}
	return "44099_Name.png"
}

func (a *App) diffExportAudioExampleName() string {
	ext := ".ogg"
	if a.diffExportAudioFormat == exporter.DiffAudioSCD {
		ext = ".scd"
	}
	if a.diffRes != nil {
		for _, it := range a.diffRes.Items {
			if it.EntityType == "bgm" && it.ChangeType != "removed" && it.File != "" {
				name := exporter.SanitizeFileName(it.NameCn)
				if name != "" {
					return fmt.Sprintf("%d_%s%s", it.ID, name, ext)
				}
				return fmt.Sprintf("%d%s", it.ID, ext)
			}
		}
	}
	return "1024_BGM" + ext
}

// renderDiffExportModal 绘制「版本对比」统一导出弹窗（支持图标高清批量 PNG、物品图标按编号_名称导出、BGM 音频批量导出与 XLSX/CSV/JSON/Markdown/NGA BBSCODE 报告）。
func (a *App) renderDiffExportModal() {
	isRunning := a.diffExportProgress != nil && a.diffExportProgress.IsRunning
	if !a.diffExportOpen && !isRunning {
		return
	}
	t := themeOf()

	fromDisp := a.diffFromVer
	toDisp := a.diffToVer
	totalFiltered := 0
	if a.diffRes != nil {
		if a.diffRes.FromDisplayName != "" {
			fromDisp = a.diffRes.FromDisplayName
		}
		if a.diffRes.ToDisplayName != "" {
			toDisp = a.diffRes.ToDisplayName
		}
		totalFiltered = a.diffRes.TotalFiltered
	}

	// 确保当前选中的导出方式对当前分类有效
	if a.diffExportKind == exporter.DiffExportIcons && !exporter.DiffEntitySupportsIcons(a.diffEntity) {
		a.diffExportKind = exporter.DefaultDiffExportKind(a.diffEntity)
	}
	if a.diffExportKind == exporter.DiffExportAudio && !exporter.DiffEntitySupportsAudio(a.diffEntity) {
		a.diffExportKind = exporter.DefaultDiffExportKind(a.diffEntity)
	}
	if a.diffExportKind == "" {
		a.diffExportKind = exporter.DefaultDiffExportKind(a.diffEntity)
	}

	isBatchKind := a.diffExportKind == exporter.DiffExportIcons || a.diffExportKind == exporter.DiffExportAudio

	a.kitDialogBase(func() {
		if !isRunning {
			a.diffExportOpen = false
		}
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(580), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 1. 弹窗标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 20, 12, 20), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Text(a.t("diff_export.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				var sub string
				if q := strings.TrimSpace(a.diffSearch); q != "" {
					sub = a.tf("diff_export.subtitle_with_q",
						"from", fromDisp,
						"to", toDisp,
						"entity", a.diffExportEntityLabel(a.diffEntity),
						"filter", a.diffExportFilterLabel(a.diffFilter),
						"q", q,
						"count", formatInt(totalFiltered),
					)
				} else {
					sub = a.tf("diff_export.subtitle",
						"from", fromDisp,
						"to", toDisp,
						"entity", a.diffExportEntityLabel(a.diffEntity),
						"filter", a.diffExportFilterLabel(a.diffFilter),
						"count", formatInt(totalFiltered),
					)
				}
				numText(sub).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
			})
			kitIconButton("diff-exp-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: isRunning}).OnClick(func() {
				a.diffExportOpen = false
				a.markDirty()
			})
		})

		// 2. 可滚动配置区域（兼容 640px 最小窗口高度）
		ui.ScrollView().Key("diff-exp-body-scroll").Style(s.Width(s.Fill), s.MaxHeight(410)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14, 20, 16, 20), s.Gap(14)).Children(func() {
				// 导出内容类型选择
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.t("diff_export.kind_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
						if exporter.DiffEntitySupportsIcons(a.diffEntity) {
							lbl := a.t("diff_export.kind_icons")
							if a.diffEntity == "item" {
								lbl = a.t("diff_export.kind_item_icons")
							}
							kitToggleChip("diff-exp-kind-icons", lbl, "", a.diffExportKind == exporter.DiffExportIcons, nil).OnClick(func() {
								if !isRunning {
									a.diffExportKind = exporter.DiffExportIcons
									a.diffExportError = ""
									a.markModalDirty()
								}
							})
						}
						if exporter.DiffEntitySupportsAudio(a.diffEntity) {
							kitToggleChip("diff-exp-kind-audio", a.t("diff_export.kind_audio"), "", a.diffExportKind == exporter.DiffExportAudio, nil).OnClick(func() {
								if !isRunning {
									a.diffExportKind = exporter.DiffExportAudio
									a.diffExportError = ""
									a.markModalDirty()
								}
							})
						}
						kitToggleChip("diff-exp-kind-xlsx", a.t("diff_export.kind_xlsx"), "", a.diffExportKind == exporter.DiffExportXLSX, nil).OnClick(func() {
							if !isRunning {
								a.diffExportKind = exporter.DiffExportXLSX
								a.diffExportError = ""
								a.markModalDirty()
							}
						})
						kitToggleChip("diff-exp-kind-csv", a.t("diff_export.kind_csv"), "", a.diffExportKind == exporter.DiffExportCSV, nil).OnClick(func() {
							if !isRunning {
								a.diffExportKind = exporter.DiffExportCSV
								a.diffExportError = ""
								a.markModalDirty()
							}
						})
						kitToggleChip("diff-exp-kind-json", a.t("diff_export.kind_json"), "", a.diffExportKind == exporter.DiffExportJSON, nil).OnClick(func() {
							if !isRunning {
								a.diffExportKind = exporter.DiffExportJSON
								a.diffExportError = ""
								a.markModalDirty()
							}
						})
						kitToggleChip("diff-exp-kind-md", a.t("diff_export.kind_markdown"), "", a.diffExportKind == exporter.DiffExportMarkdown, nil).OnClick(func() {
							if !isRunning {
								a.diffExportKind = exporter.DiffExportMarkdown
								a.diffExportError = ""
								a.markModalDirty()
							}
						})
						kitToggleChip("diff-exp-kind-nga", a.t("diff_export.kind_nga"), "", a.diffExportKind == exporter.DiffExportNGABBCode, nil).OnClick(func() {
							if !isRunning {
								a.diffExportKind = exporter.DiffExportNGABBCode
								a.diffExportError = ""
								a.markModalDirty()
							}
						})
					})
				})

				// 按导出类型展示专属选项
				switch a.diffExportKind {
				case exporter.DiffExportIcons:
					// 清晰度选项：默认优先高清 (HD)，无高清回退标准图
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(a.t("diff_export.res_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							kitToggleChip("diff-exp-res-hd", a.t("diff_export.res_hd_first"), "", a.diffExportPreferHR1, nil).OnClick(func() {
								if !isRunning {
									a.diffExportPreferHR1 = true
									a.markModalDirty()
								}
							})
							kitToggleChip("diff-exp-res-std", a.t("diff_export.res_std_only"), "", !a.diffExportPreferHR1, nil).OnClick(func() {
								if !isRunning {
									a.diffExportPreferHR1 = false
									a.markModalDirty()
								}
							})
						})
					})

					// 命名规则与实时示例
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8)), toneCard).Children(func() {
						ui.Text(a.t("diff_export.naming_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						if a.diffEntity != "icon" {
							idNameLbl := a.t("diff_export.naming_id_name")
							if a.diffEntity == "item" {
								idNameLbl = a.t("diff_export.naming_item_id_name")
							}
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
								kitToggleChip("diff-exp-name-idname", idNameLbl, "", a.diffExportIconNaming == exporter.DiffIconNamingEntityIDName, nil).OnClick(func() {
									if !isRunning {
										a.diffExportIconNaming = exporter.DiffIconNamingEntityIDName
										a.markModalDirty()
									}
								})
								kitToggleChip("diff-exp-name-iconid", a.t("diff_export.naming_icon_id"), "", a.diffExportIconNaming == exporter.DiffIconNamingIconID, nil).OnClick(func() {
									if !isRunning {
										a.diffExportIconNaming = exporter.DiffIconNamingIconID
										a.markModalDirty()
									}
								})
							})
						}
						numText(a.tf("diff_export.naming_preview", "example", a.diffExportIconExampleName())).
							Style(s.FontSize(t.text.xs), s.TextColor(t.foreground))

						if a.diffEntity == "icon" && (a.diffFilter == "all" || a.diffFilter == "modified") {
							kitToggleChip("diff-exp-old-icons", a.t("diff_export.include_old_icons"), "", a.diffExportIncludeOldIcon, nil).OnClick(func() {
								if !isRunning {
									a.diffExportIncludeOldIcon = !a.diffExportIncludeOldIcon
									a.markModalDirty()
								}
							})
						}
					})

				case exporter.DiffExportAudio:
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(a.t("diff_export.audio_format_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							kitToggleChip("diff-exp-aud-ogg", a.t("diff_export.audio_ogg"), "", a.diffExportAudioFormat != exporter.DiffAudioSCD, nil).OnClick(func() {
								if !isRunning {
									a.diffExportAudioFormat = exporter.DiffAudioOGG
									a.markModalDirty()
								}
							})
							kitToggleChip("diff-exp-aud-scd", a.t("diff_export.audio_scd"), "", a.diffExportAudioFormat == exporter.DiffAudioSCD, nil).OnClick(func() {
								if !isRunning {
									a.diffExportAudioFormat = exporter.DiffAudioSCD
									a.markModalDirty()
								}
							})
						})
					})
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.audio_naming_hint", "example", a.diffExportAudioExampleName())).
							Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
					})

				case exporter.DiffExportXLSX:
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.report_xlsx_desc", "count", formatInt(totalFiltered))).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.subdued))
					})
				case exporter.DiffExportCSV:
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.report_csv_desc", "count", formatInt(totalFiltered))).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.subdued))
					})
				case exporter.DiffExportJSON:
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.report_json_desc", "count", formatInt(totalFiltered))).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.subdued))
					})
				case exporter.DiffExportMarkdown:
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.report_md_desc", "count", formatInt(totalFiltered))).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.subdued))
					})
				case exporter.DiffExportNGABBCode:
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(4)), toneCard).Children(func() {
						numText(a.tf("diff_export.report_nga_desc", "count", formatInt(totalFiltered))).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.subdued))
					})
				}

				// 批量资源导出时展示本地输出目录选择
				if isBatchKind {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(a.t("diff_export.output_dir")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Box().Style(s.Grow(1), s.Shrink(1)).Children(func() {
								kitInput("diff-exp-dir-input", &a.diffExportDirDraft, kitInputOpts{
									placeholder: a.t("diff_export.output_placeholder"),
									label:       a.t("diff_export.output_dir"),
									size:        btnSizeMd,
									disabled:    isRunning,
									clearable:   true,
								})
							})
							kitButton("diff-exp-dir-browse", a.t("common.browse_short"), btnOpts{
								variant:  btnOutline,
								size:     btnSizeMd,
								icon:     icoFolder,
								disabled: isRunning,
							}).OnClick(func() {
								cur := a.diffExportDirDraft
								a.pickDirectoryAsync(a.t("diff_export.dialog_dir_title"), cur, func(picked string) {
									a.diffExportDirDraft = picked
									a.persistDiffExportDir(picked)
								})
								a.markDirty()
							})
						})
						ui.Text(a.t("diff_export.dir_hint")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
					})
				}

				if a.diffExportError != "" {
					kitAlert(toneDanger, a.diffExportError)
				}
			})
		})

		// 3. 实时导出进度条（固定于底栏上方，防止被滚动折叠）
		if a.diffExportProgress != nil {
			p := a.diffExportProgress
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 20), s.Gap(6), s.Background(t.card), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
					statusTxt := a.t("diff_export.status_idle")
					statusCol := t.muted
					switch {
					case p.IsRunning:
						statusTxt = a.t("diff_export.status_running")
						statusCol = t.primary
					case p.IsCancelled:
						statusTxt = a.t("diff_export.status_cancelled")
						statusCol = t.warningText
					case p.IsCompleted:
						statusTxt = a.tf("diff_export.status_done", "path", p.OutputPath)
						statusCol = t.successText
					case p.ErrorMessage != "":
						statusTxt = p.ErrorMessage
						statusCol = t.dangerText
					}
					ui.Text(statusTxt).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(statusCol), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					ui.Row().Style(s.Gap(8), s.Align(s.Baseline), s.NoShrink(true)).Children(func() {
						if p.TotalTasks > 0 {
							numText(a.tf("diff_export.progress_count",
								"done", formatInt(p.ProcessedTasks),
								"total", formatInt(p.TotalTasks),
							)).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
						}
						numTextf("%d%%", p.Percent).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground))
					})
				})

				pct := min(max(p.Percent, 0), 100)
				done := float32(pct)
				if p.IsRunning && done < 2 {
					done = 2
				}
				kitProgressBar(done)

				if p.IsRunning && p.CurrentFile != "" {
					ui.Text(p.CurrentFile).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
				if p.IsCompleted || p.IsCancelled {
					if p.SkippedCount > 0 || p.ErrorCount > 0 {
						numText(a.tf("diff_export.progress_summary",
							"ok", formatInt(p.SuccessCount),
							"skipped", formatInt(p.SkippedCount),
							"err", formatInt(p.ErrorCount),
						)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
					}
				}
			})
		}

		// 4. 底部操作条
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			if isRunning {
				kitButton("diff-exp-cancel-btn", a.t("diff_export.cancel_task"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					if a.diffExporterSvc != nil {
						a.diffExporterSvc.Cancel()
					}
					a.markDirty()
				})
			} else {
				kitButton("diff-exp-close-bottom", a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.diffExportOpen = false
					a.markDirty()
				})
			}

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				canExport := !isRunning && totalFiltered > 0 && a.diffExporterSvc != nil
				if isBatchKind {
					kitButton("diff-exp-zip-btn", a.t("diff_export.zip_btn"), btnOpts{
						variant:  btnOutline,
						size:     btnSizeSm,
						disabled: !canExport,
					}).OnClick(func() {
						a.startDiffZipBatchExportFlow()
						a.markDirty()
					})
					canLocal := canExport && strings.TrimSpace(a.diffExportDirDraft) != ""
					kitButton("diff-exp-local-btn", a.t("diff_export.local_btn"), btnOpts{
						variant:  btnDefault,
						size:     btnSizeSm,
						icon:     icoDownload,
						disabled: !canLocal,
					}).OnClick(func() {
						a.startDiffLocalBatchExportFlow()
						a.markDirty()
					})
				} else {
					kitButton("diff-exp-save-btn", a.t("diff_export.save_file_btn"), btnOpts{
						variant:  btnDefault,
						size:     btnSizeSm,
						icon:     icoDownload,
						disabled: !canExport,
					}).OnClick(func() {
						a.startDiffSingleFileExportFlow()
						a.markDirty()
					})
				}
			})
		})
	})
}
