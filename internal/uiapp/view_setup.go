package uiapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pathDiagnosisStatus uint8

const (
	pathEmpty pathDiagnosisStatus = iota
	pathValid
	pathInvalid
)

type pathDiagnosis struct {
	status         pathDiagnosisStatus
	cleanPath      string
	version        string
	rootPath       string
	pickedGameDir  bool
	detail         string
	suggestedPath  string
	suggestedLabel string
}

type cachedPathDiag struct {
	diag      pathDiagnosis
	checkedAt time.Time
}

const pathDiagTTL = 800 * time.Millisecond

func normalizeUserPathInput(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

func normalizeDroppedPath(raw string) string {
	s := normalizeUserPathInput(raw)
	if s == "" {
		return ""
	}
	if st, err := os.Stat(s); err == nil && !st.IsDir() {
		return filepath.Dir(s)
	}
	return s
}

func (a *App) invalidatePathDiag() {
	if a.pathDiagCache != nil {
		clear(a.pathDiagCache)
	}
}

func (a *App) diagnosePathCached(raw string) pathDiagnosis {
	norm := normalizeUserPathInput(raw)
	if norm == "" {
		return pathDiagnosis{status: pathEmpty}
	}
	if a.pathDiagCache == nil {
		a.pathDiagCache = make(map[string]cachedPathDiag)
	}
	cacheKey := string(a.Language()) + "\x00" + norm
	now := time.Now()
	if cached, ok := a.pathDiagCache[cacheKey]; ok && now.Sub(cached.checkedAt) < pathDiagTTL {
		return cached.diag
	}
	diag := a.diagnoseClientPath(norm)
	a.pathDiagCache[cacheKey] = cachedPathDiag{diag: diag, checkedAt: now}
	return diag
}

// diagnoseClientPath 以严格只读方式校验目录，并在路径有误时生成玩家可理解的恢复建议。
func (a *App) diagnoseClientPath(rawPath string) pathDiagnosis {
	cleaned := normalizeUserPathInput(rawPath)
	if cleaned == "" {
		return pathDiagnosis{status: pathEmpty}
	}
	cleaned = filepath.Clean(cleaned)

	if info, err := config.ValidateClientPath(cleaned, ""); err == nil && info != nil {
		pickedGame := !strings.EqualFold(filepath.Clean(info.RootPath), cleaned)
		return pathDiagnosis{
			status:        pathValid,
			cleanPath:     cleaned,
			version:       info.Version,
			rootPath:      info.RootPath,
			pickedGameDir: pickedGame,
		}
	}

	st, statErr := os.Stat(cleaned)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return pathDiagnosis{
				status:    pathInvalid,
				cleanPath: cleaned,
				detail:    a.t("setup.diag_not_found"),
			}
		}
		if errors.Is(statErr, os.ErrPermission) {
			return pathDiagnosis{
				status:    pathInvalid,
				cleanPath: cleaned,
				detail:    a.t("setup.diag_permission"),
			}
		}
		return pathDiagnosis{
			status:    pathInvalid,
			cleanPath: cleaned,
			detail:    a.t("setup.diag_unreadable"),
		}
	}

	// 用户选择了可执行文件等单个文件时，尝试向上定位游戏根目录
	if !st.IsDir() {
		parent := filepath.Dir(cleaned)
		for _, cand := range []string{parent, filepath.Dir(parent)} {
			if info, err := config.ValidateClientPath(cand, ""); err == nil && info != nil {
				return pathDiagnosis{
					status:         pathInvalid,
					cleanPath:      cleaned,
					detail:         a.t("setup.diag_file_found"),
					suggestedPath:  info.RootPath,
					suggestedLabel: filepath.Base(info.RootPath),
				}
			}
		}
		return pathDiagnosis{
			status:    pathInvalid,
			cleanPath: cleaned,
			detail:    a.t("setup.diag_file_invalid"),
		}
	}

	// 情况 1：用户点进了过深的子目录（如 boot、sdo、sqpack 等）
	parent := filepath.Dir(cleaned)
	grand := filepath.Dir(parent)
	for _, cand := range []string{parent, grand} {
		if cand == "" || cand == cleaned {
			continue
		}
		if info, err := config.ValidateClientPath(cand, ""); err == nil && info != nil {
			base := strings.ToLower(filepath.Base(cleaned))
			parentBase := strings.ToLower(filepath.Base(parent))
			msg := a.t("setup.diag_sub_folder")
			switch {
			case base == "boot" || base == "sdo" || base == "rail_files":
				msg = a.t("setup.diag_boot_folder")
			case base == "sqpack" || parentBase == "sqpack":
				msg = a.t("setup.diag_deep_folder")
			}
			return pathDiagnosis{
				status:         pathInvalid,
				cleanPath:      cleaned,
				detail:         msg,
				suggestedPath:  info.RootPath,
				suggestedLabel: filepath.Base(info.RootPath),
			}
		}
	}

	// 情况 2：用户只选到了外层父目录（如 D:\Games 或 Steam\common），只读探测直接子目录
	entries, readErr := os.ReadDir(cleaned)
	if readErr != nil {
		if errors.Is(readErr, os.ErrPermission) {
			return pathDiagnosis{
				status:    pathInvalid,
				cleanPath: cleaned,
				detail:    a.t("setup.diag_dir_perm"),
			}
		}
		return pathDiagnosis{
			status:    pathInvalid,
			cleanPath: cleaned,
			detail:    a.t("setup.diag_dir_unreadable"),
		}
	}

	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		checked++
		if checked > 50 {
			break
		}
		subPath := filepath.Join(cleaned, entry.Name())
		if info, err := config.ValidateClientPath(subPath, ""); err == nil && info != nil {
			return pathDiagnosis{
				status:         pathInvalid,
				cleanPath:      cleaned,
				detail:         a.tf("setup.diag_parent_found", "name", entry.Name()),
				suggestedPath:  info.RootPath,
				suggestedLabel: entry.Name(),
			}
		}
	}

	return pathDiagnosis{
		status:    pathInvalid,
		cleanPath: cleaned,
		detail:    a.t("setup.diag_missing_game"),
	}
}

func (a *App) friendlyConfigError(err error, cfg config.AppConfig) string {
	if errors.Is(err, config.ErrNoClientConfigured) {
		return a.t("setup.err_none")
	}
	if cn := normalizeUserPathInput(cfg.CNPath); cn != "" {
		if d := a.diagnoseClientPath(cn); d.status == pathInvalid {
			return a.tf("setup.err_cn", "detail", d.detail)
		}
	}
	if gl := normalizeUserPathInput(cfg.GlobalPath); gl != "" {
		if d := a.diagnoseClientPath(gl); d.status == pathInvalid {
			return a.tf("setup.err_global", "detail", d.detail)
		}
	}
	return a.t("setup.err_generic")
}

// renderLanguageSegmentedBar 绘制 简体中文 / 日本語 / English 三语言切换分段控件。
func (a *App) renderLanguageSegmentedBar(keyPrefix string, compact bool) {
	t := themeOf()
	curLang := a.Language()
	h := float32(28)
	padX := float32(10)
	if compact {
		h = 26
		padX = 8
	}
	ui.Row().Key(keyPrefix+"-track").Style(style.Padding(3), style.Gap(3), style.Radius(t.radius.md), style.Background(t.segTrack), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		for _, opt := range i18n.SupportedLangs {
			active := curLang == opt.Code
			btn := ui.ButtonBase().Key(keyPrefix+"-"+string(opt.Code)).Label(opt.Autonym).Style(
				style.Height(h), style.Padding(0, padX, 0, padX), style.Radius(t.radius.sm),
				style.Justify(style.Center), style.Align(style.Center),
				style.Cursor(style.CursorPointer), colorTransition(motionFast),
			)
			if active {
				btn.Style(style.Background(t.segActive), style.BorderWidth(hairline), style.BorderColor(t.border))
			} else {
				btn.Group().Style(style.Hover(style.Background(t.tint(0.75))))
			}
			btn.Children(func() {
				fg := t.muted
				fw := 500
				if active {
					fg = t.foreground
					fw = 600
				}
				tx := ui.Text(opt.Autonym).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.SingleLine(true))
				if !active {
					tx.Style(style.GroupHover(style.TextColor(t.subdued)))
				}
			})
			optCode := opt.Code
			btn.OnClick(func() {
				if !active {
					a.SetLanguage(optCode)
					a.markDirty()
				}
			})
		}
	})
}

func (a *App) renderSetupLanguageBar() {
	t := themeOf()
	hintKey := "lang.secondary_hint_" + string(a.Language())
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Text(a.t(hintKey)).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.Shrink(1), style.SingleLine(true))
		a.renderLanguageSegmentedBar("setup-lang", true)
	})
}

// renderSetupView 渲染初次启动选目录页：单画布聚焦布局、语言设置、区服模式引导、拖拽填入与非术语化纠错。
func (a *App) renderSetupView() {
	c := ui.Current()
	t := themeOf()
	a.renderBareTitleBar(true)

	panelMinH := func() float32 {
		vh := c.Size().Get().Height
		tbH := max(titleBarHeight, c.TitleBar().Get().Height) + globalControlBarHeight
		return max(float32(0), vh-tbH-10)
	}

	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Padding(0, 8, 8, 8)).Children(func() {
		kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.ScrollView().Key("setup-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MinHeight(panelMinH), style.Justify(style.Center), style.Align(style.Center), style.Padding(28, 32)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.MaxWidth(600), style.Gap(22)).Children(func() {
						// 0. 欢迎界面语言设置栏（首次打开自动匹配系统语言，也支持直接手动切换）
						a.renderSetupLanguageBar()

						// 1. 核心任务标题与一句话说明
						ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Center)).Children(func() {
							if bmp := appLogoBitmap(); bmp != nil {
								ui.Image(bmp).Fit(ui.Contain).Style(style.Width(48), style.Height(48), style.NoShrink(true))
							}
							ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(6)).Children(func() {
								ui.Text(a.t("setup.title")).Style(style.FontSize(t.text.x3l), style.FontWeight(600), style.LetterSpacing(-0.3), style.TextColor(t.foreground))
								ui.Text(a.t("setup.subtitle")).
									Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.muted))
							})
						})

						// 2. 区服使用方式选择（明确单服与双服差异，消除“是否都要填”的困惑）
						a.renderSetupModeSelector()

						// 3. 按当前选择的区服模式展示对应目录输入区
						showCN := a.setupMode != setupModeGlobal
						showGlobal := a.setupMode != setupModeCN

						var cnDiag, glDiag pathDiagnosis
						if showCN {
							cnDiag = a.diagnosePathCached(a.draftCNPath)
						}
						if showGlobal {
							glDiag = a.diagnosePathCached(a.draftGlobalPath)
						}

						kitCard(ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
							if showCN {
								a.renderSetupPathBlock(

									"setup-cn",
									a.t("setup.cn_dir_title"),
									a.t("setup.cn_dir_placeholder"),
									a.t("setup.cn_dir_guide"),
									&a.draftCNPath,
									a.t("setup.cn_dialog_title"),
									cnDiag,
								)
							}
							if showCN && showGlobal {
								kitSeparator(false).Style(style.Margin(0, 16))
							}
							if showGlobal {
								a.renderSetupPathBlock(

									"setup-global",
									a.t("setup.global_dir_title"),
									a.t("setup.global_dir_placeholder"),
									a.t("setup.global_dir_guide"),
									&a.draftGlobalPath,
									a.t("setup.global_dialog_title"),
									glDiag,
								)
							}
						})

						if a.draftError != "" {
							kitAlert(toneDanger, a.draftError)
						}

						// 4. 底部确认状态与主行动按钮
						cnReady := !showCN || cnDiag.status == pathValid
						glReady := !showGlobal || glDiag.status == pathValid
						canSubmit := cnReady && glReady

						summaryTxt, summaryCol := a.setupSubmitSummary(t, showCN, showGlobal, cnDiag, glDiag)
						ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
							numText(summaryTxt).Style(style.FontSize(t.text.xs), style.TextColor(summaryCol), style.Grow(1), style.Shrink(1))

							kitButton("setup-start-btn", a.t("setup.start_btn"), btnOpts{
								variant:  btnDefault,
								size:     btnSizeMd,
								disabled: !canSubmit,
							}).OnClick(func() {
								submitCN := ""
								submitGL := ""
								if showCN {
									submitCN = a.draftCNPath
								}
								if showGlobal {
									submitGL = a.draftGlobalPath
								}
								a.SaveAndReloadPaths(submitCN, submitGL)
								a.markDirty()
							})
						})

						// 5. 静默底栏：配置保存位置
						ui.Row().Style(style.Width(style.Fill), style.Padding(14, 0, 0, 0), style.BorderColor(t.border), style.BorderWidth(hairline, 0, 0, 0)).Children(func() {
							ui.Text(a.tf("setup.config_path", "path", config.ConfigFilePath(a.dataDir))).
								Style(style.FontSize(t.text.micro), style.TextColor(t.muted), style.Grow(1), style.Shrink(1)).Selectable()
						})
					})
				})
			})
		})
	})
}

func (a *App) renderSetupModeSelector() {
	t := themeOf()
	type modeOption struct {
		mode  setupServerMode
		label string
		desc  string
	}
	options := []modeOption{
		{
			mode:  setupModeCN,
			label: a.t("setup.mode_cn"),
			desc:  a.t("setup.mode_cn_desc"),
		},
		{
			mode:  setupModeGlobal,
			label: a.t("setup.mode_global"),
			desc:  a.t("setup.mode_global_desc"),
		},
		{
			mode:  setupModeBoth,
			label: a.t("setup.mode_both"),
			desc:  a.t("setup.mode_both_desc"),
		},
	}

	activeDesc := options[0].desc
	for _, opt := range options {
		if opt.mode == a.setupMode {
			activeDesc = opt.desc
			break
		}
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Text(a.t("setup.mode_heading")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))

		ui.Row().Key("setup-mode-track").Style(style.Width(style.Fill), style.Padding(3), style.Gap(3), style.Radius(t.radius.lg), style.Background(t.segTrack), style.Align(style.Center)).Children(func() {
			for _, opt := range options {
				active := a.setupMode == opt.mode
				btn := ui.ButtonBase().Key(fmt.Sprintf("setup-mode-%d", opt.mode)).Label(opt.label).Style(
					style.Grow(1), style.Height(30), style.Padding(0, 12, 0, 12), style.Radius(t.radius.md),
					style.Justify(style.Center), style.Align(style.Center),
					style.Cursor(style.CursorPointer), colorTransition(motionFast),
				)
				if active {
					btn.Style(style.Background(t.segActive), style.BorderWidth(hairline), style.BorderColor(t.border))
				} else {
					btn.Group().Style(style.Hover(style.Background(t.tint(0.75))))
				}
				btn.Children(func() {
					fg := t.muted
					fw := 500
					if active {
						fg = t.foreground
						fw = 600
					}
					tx := ui.Text(opt.label).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.SingleLine(true))
					if !active {
						tx.Style(style.GroupHover(style.TextColor(t.subdued)))
					}
				})
				optMode := opt.mode
				btn.OnClick(func() {
					if !active {
						a.setupMode = optMode
						a.setupModeTouched = true
						a.draftError = ""
						a.markDirty()
					}
				})
			}
		})

		ui.Text(activeDesc).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.muted))
	})
}

func (a *App) renderSetupPathBlock(

	keyPrefix string,
	title string,
	placeholder string,
	emptyGuide string,
	val *string,
	dialogTitle string,
	diag pathDiagnosis,
) {
	t := themeOf()

	dragOver := ui.NewSignal(false)
	dropWrap := ui.Column().Key(keyPrefix+"-drop").Style(
		style.Width(style.Fill), style.Padding(16, 18), style.Gap(10),
		colorTransition(motionFast),
		style.Background(func() style.Color {
			if dragOver.Get() {
				return t.accentSoft
			}
			return style.Color{}
		}),
	)
	dropWrap.OnFileDragOver(func(over bool) {
		dragOver.Set(over)
	})
	dropWrap.OnFileDrop(func(dropped []string) {
		if len(dropped) > 0 {
			if picked := normalizeDroppedPath(dropped[0]); picked != "" {
				*val = picked
				a.strSig(val).Set(picked)
				a.draftError = ""
				a.draftNotice = ""
				a.invalidatePathDiag()
				a.markDirty()
			}
		}
	})

	dropWrap.Children(func() {
		// 标题行：右侧仅在路径有误或拖入时提示，校验通过统一由输入框下方就地反馈
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(title).Style(style.FontSize(t.text.sm), style.FontWeight(600), style.TextColor(t.foreground))
			switch diag.status {
			case pathInvalid:
				drawPill(a.t("setup.pill_invalid"), pillNegative)
			case pathEmpty:
				ui.Show(dragOver.Get, func() {
					drawPill(a.t("setup.pill_drop"), pillAccent)
				})
			}
		})

		// 输入框 + 系统文件夹选择按钮
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Grow(1), style.Shrink(1)).Children(func() {
				kitInput(keyPrefix+"-input", val, kitInputOpts{
					placeholder: placeholder,
					label:       title,
					size:        btnSizeMd,
					clearable:   true,
					sig:         a.strSig(val),
				}).OnChange(func() {
					a.draftError = ""
					a.draftNotice = ""
					a.invalidatePathDiag()
					a.markDirty()
				})
			})
			kitButton(keyPrefix+"-browse", a.t("common.browse"), btnOpts{
				variant: btnOutline,
				size:    btnSizeMd,
				icon:    icoFolder,
			}).OnClick(func() {
				cur := normalizeUserPathInput(*val)
				a.pickDirectoryAsync(dialogTitle, cur, func(picked string) {
					*val = picked
					a.draftError = ""
					a.draftNotice = ""
					a.invalidatePathDiag()
				})
				a.markDirty()
			})
		})

		// 上下文反馈行：未填时给玩家易懂引导；有效时确认版本；无效时明确告知原因与一键改选
		switch diag.status {
		case pathValid:
			msg := a.tf("setup.valid_msg", "version", diag.version)
			if diag.pickedGameDir {
				msg = a.tf("setup.valid_auto_root", "root", diag.rootPath, "version", diag.version)
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Icon(icoCheck).Style(style.Width(iconSm), style.Height(iconSm), style.NoShrink(true), style.TextColor(t.successText))
				numText(msg).Style(style.FontSize(t.text.xs), style.TextColor(t.successText), style.Grow(1), style.Shrink(1))
			})
		case pathInvalid:
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Start), style.Grow(1), style.Shrink(1)).Children(func() {
					ui.Icon(icoAlertCircle).Style(style.Width(iconSm), style.Height(iconSm), style.Margin(2, 0, 0, 0), style.NoShrink(true), style.TextColor(t.dangerText))
					ui.Text(diag.detail).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.dangerText), style.Grow(1), style.Shrink(1))
				})
				if diag.suggestedPath != "" {
					btnText := a.tf("setup.fix_btn", "name", diag.suggestedLabel)
					kitButton(keyPrefix+"-fix-btn", btnText, btnOpts{variant: btnSecondary, size: btnSizeXs}).OnClick(func() {
						*val = diag.suggestedPath
						a.draftError = ""
						a.draftNotice = ""
						a.invalidatePathDiag()
						a.markDirty()
					})
				}
			})
		default:
			ui.Text(emptyGuide).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.muted))
		}
	})
}

func (a *App) setupSubmitSummary(t uiTokens, showCN, showGlobal bool, cnDiag, glDiag pathDiagnosis) (string, style.Color) {
	switch {
	case showCN && showGlobal:
		if cnDiag.status == pathValid && glDiag.status == pathValid {
			return a.tf("setup.summary_both_ready", "cn", cnDiag.version, "global", glDiag.version), t.subdued
		}
		return a.t("setup.summary_both_wait"), t.muted
	case showCN:
		if cnDiag.status == pathValid {
			return a.tf("setup.summary_cn_ready", "cn", cnDiag.version), t.subdued
		}
		return a.t("setup.summary_cn_wait"), t.muted
	default:
		if glDiag.status == pathValid {
			langLabel := i18n.OptionOf(a.Language()).Autonym
			if a.Language() == i18n.LangZH {
				langLabel = i18n.OptionOf(i18n.LangEN).Autonym
			}
			return a.tf("setup.summary_global_ready", "global", glDiag.version, "lang", langLabel), t.subdued
		}
		return a.t("setup.summary_global_wait"), t.muted
	}
}

// renderLoadingView 渲染清晰、可预期的加载等待页：显示客户端版本、实时分表进度与真实三阶段状态。
func (a *App) renderLoadingView() {
	c := ui.Current()
	t := themeOf()
	a.renderBareTitleBar(true)

	panelMinH := func() float32 {
		vh := c.Size().Get().Height
		tbH := max(titleBarHeight, c.TitleBar().Get().Height) + globalControlBarHeight
		return max(float32(0), vh-tbH-10)
	}

	// 计算基于真实阶段的进度百分比（0~98%）
	var pct float32
	switch a.loadStage {
	case loadStageSheets:
		if a.loadSheetsTotal > 0 {
			pct = 75 * float32(a.loadSheetsDone) / float32(a.loadSheetsTotal)
		} else {
			pct = 8
		}
	case loadStageIndices:
		totalIdx := max(1, a.loadIndexTotal)
		pct = 75 + 23*float32(a.loadIndexStep)/float32(totalIdx)
	}
	pct = min(max(pct, 4), 98)

	elapsedSec := 0.0
	if !a.loadStartedAt.IsZero() {
		elapsedSec = time.Since(a.loadStartedAt).Seconds()
	}

	var clientParts []string
	if a.loadingCNVer != "" {
		clientParts = append(clientParts, a.t("shell.server_cn")+" v"+a.loadingCNVer)
	}
	if a.loadingGlobalVer != "" {
		clientParts = append(clientParts, a.t("shell.server_global")+" v"+a.loadingGlobalVer)
	}
	clientSummary := strings.Join(clientParts, " · ")

	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Padding(0, 8, 8, 8)).Children(func() {
		kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.ScrollView().Key("loading-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MinHeight(panelMinH), style.Justify(style.Center), style.Align(style.Center), style.Padding(28, 32)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.MaxWidth(480), style.Gap(20)).Children(func() {
						// 1. 顶部标题与旋转指示
						ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
								ui.Spinner().Style(style.FontSize(spinnerSizeLg), style.TextColor(t.primary)).Label(a.t("loading.spinner"))
								ui.Text(a.t("loading.title")).Style(style.FontSize(t.text.xl), style.FontWeight(600), style.TextColor(t.foreground))
							})
							if clientSummary != "" {
								numText(clientSummary).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
							}
						})

						// 2. 真实进度条与当前操作说明
						ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12)).Children(func() {
								statusTxt := a.loadingStatusTxt
								if statusTxt == "" {
									statusTxt = a.t("loading.preparing")
								}
								ui.Text(statusTxt).Style(style.FontSize(t.text.xs), style.FontWeight(500), style.TextColor(t.foreground), style.SingleLine(true), style.Grow(1), style.Shrink(1))
								numTextf("%.0f%% · %.1fs", pct, elapsedSec).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.NoShrink(true))
							})

							kitProgressBar(pct)
						})

						// 3. 三阶段真实进度清单
						sheetsMeta := a.t("loading.waiting")
						switch {
						case a.loadStage > loadStageSheets && a.loadSheetsTotal > 0:
							sheetsMeta = a.tf("loading.done_count", "total", fmt.Sprintf("%d", a.loadSheetsTotal))
						case a.loadStage > loadStageSheets:
							sheetsMeta = a.t("loading.done")
						case a.loadSheetsTotal > 0:
							sheetsMeta = a.tf("loading.sheets_progress", "done", fmt.Sprintf("%d", a.loadSheetsDone), "total", fmt.Sprintf("%d", a.loadSheetsTotal))
						default:
							sheetsMeta = a.t("loading.reading")
						}

						indicesMeta := a.t("loading.waiting")
						switch {
						case a.loadStage > loadStageIndices:
							indicesMeta = a.t("loading.done")
						case a.loadStage == loadStageIndices:
							indicesMeta = a.tf("loading.step_progress", "step", fmt.Sprintf("%d", min(a.loadIndexStep+1, max(1, a.loadIndexTotal))), "total", fmt.Sprintf("%d", max(1, a.loadIndexTotal)))
						}

						kitCard(ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneCard).Children(func() {
							drawLoadingStageRow(a.t("loading.stage_sheets"), sheetsMeta, a.loadStage == loadStageSheets, a.loadStage > loadStageSheets)
							kitSeparator(false).Style(style.Margin(0, 16))
							drawLoadingStageRow(a.t("loading.stage_indices"), indicesMeta, a.loadStage == loadStageIndices, a.loadStage > loadStageIndices)
						})

						ui.Text(a.t("loading.footnote")).
							Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
					})
				})
			})
		})
	})
}

func drawLoadingStageRow(title, status string, active, done bool) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(40), style.Padding(9, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Shrink(1)).Children(func() {
			// 使用等宽 14×14 容器包裹状态标记，保证三行阶段文案左边缘像素对齐
			ui.Box().Style(style.Width(iconSm), style.Height(iconSm), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				switch {
				case done:
					ui.Icon(icoCheck).Style(style.Width(iconSm), style.Height(iconSm), style.TextColor(t.successText))
				case active:
					ui.Spinner().Style(style.FontSize(spinnerSizeSm), style.TextColor(t.primary))
				default:
					ui.Box().Style(style.Width(6), style.Height(6), style.Radius(t.radius.full), style.BorderWidth(strokeWidth), style.BorderColor(t.border))
				}
			})

			fg := t.muted
			fw := 400
			if done {
				fg = t.subdued
			} else if active {
				fg = t.foreground
				fw = 500
			}
			ui.Text(title).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.SingleLine(true), style.Grow(1), style.Shrink(1))
		})

		metaCol := t.muted
		if done {
			metaCol = t.successText
		} else if active {
			metaCol = t.infoText
		}
		numText(status).Style(style.FontSize(t.text.xs), style.TextColor(metaCol), style.NoShrink(true), style.SingleLine(true))
	})
}

// renderSettingsView 渲染居中设置页：语言与外观、客户端路径、CSV 导出与运行状态。
func (a *App) renderSettingsView() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.ScrollView().Key("settings-scroll").Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(28, 32, 36, 32)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.MaxWidth(720), style.Gap(22)).Children(func() {
					// 页面主标题
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Baseline), style.Gap(12)).Children(func() {
						ui.Text(a.t("settings.title")).Style(style.FontSize(t.text.x3l), style.FontWeight(600), style.LetterSpacing(-0.3), style.TextColor(t.foreground))
					})

					// 1. 语言与外观设置
					appearanceRows := []func(){
						func() {
							ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
								ui.Text(a.t("lang.label")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.Grow(1), style.Shrink(1))
								a.renderLanguageSegmentedBar("settings-lang", false)
							})
						},
						func() {
							ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
								ui.Text(a.t("settings.theme_title")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground), style.Grow(1), style.Shrink(1))
								ui.Row().Style(style.Gap(10), style.NoShrink(true)).Children(func() {
									a.renderThemeTile("system", a.t("settings.theme_system"))
									a.renderThemeTile("light", a.t("settings.theme_light"))
									a.renderThemeTile("dark", a.t("settings.theme_dark"))
								})
							})
						},
					}
					if a.showWindowMaterialSetting() {
						appearanceRows = append(appearanceRows, func() {
							a.renderWindowMaterialRow()
						})
					}
					drawSettingsSection(a.t("settings.section_appearance"), "", appearanceRows...)

					// 2. 数据来源路径配置
					pathDirty := normalizeUserPathInput(a.draftCNPath) != strings.TrimSpace(a.cfg.CNPath) ||
						normalizeUserPathInput(a.draftGlobalPath) != strings.TrimSpace(a.cfg.GlobalPath)
					drawSettingsSection(a.t("settings.section_clients"), "",
						func() {
							ui.Column().Style(style.Width(style.Fill), style.Padding(14, 16)).Children(func() {
								a.renderSinglePathInput("settings-cn", a.t("settings.cn_label"), "", a.t("settings.cn_placeholder"), &a.draftCNPath, a.t("settings.cn_dialog"))
							})
						},
						func() {
							ui.Column().Style(style.Width(style.Fill), style.Padding(14, 16)).Children(func() {
								a.renderSinglePathInput("settings-global", a.t("settings.global_label"), "", a.t("settings.global_placeholder"), &a.draftGlobalPath, a.t("settings.global_dialog"))
							})
						},
						func() {
							ui.Column().Style(style.Width(style.Fill), style.Padding(12, 16), style.Gap(10)).Children(func() {
								if a.draftError != "" {
									kitInlineNotice(toneDanger, a.draftError)
								}
								if a.draftNotice != "" {
									kitInlineNotice(toneSuccess, a.draftNotice)
								}
								ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
									kitButton("settings-revert-btn", a.t("settings.revert"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: !pathDirty}).OnClick(func() {
										a.draftCNPath = a.cfg.CNPath
										a.draftGlobalPath = a.cfg.GlobalPath
										a.draftError = ""
										a.draftNotice = a.t("settings.reverted")
										a.invalidatePathDiag()
										a.markDirty()
									})
									canSave := pathDirty && (normalizeUserPathInput(a.draftCNPath) != "" || normalizeUserPathInput(a.draftGlobalPath) != "")
									kitButton("settings-save-btn", a.t("settings.save_reload"), btnOpts{variant: btnDefault, size: btnSizeSm, disabled: !canSave}).OnClick(func() {
										a.SaveAndReloadPaths(a.draftCNPath, a.draftGlobalPath)
										a.markDirty()
									})
								})
							})
						},
					)

					// 3. 数据工具
					drawSettingsSection(a.t("settings.section_tools"), "",
						func() {
							ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
								ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1)).Children(func() {
									ui.Text(a.t("settings.export_title")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
									ui.Text(a.t("settings.export_desc")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
								})
								kitButton("settings-open-export", a.t("settings.export_btn"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoDownload}).OnClick(func() {
									a.openExportModal()
									a.markDirty()
								})
							})
						},
						func() {
							ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
								ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1)).Children(func() {
									ui.Text(a.t("settings.reveal_after_export_title")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
									ui.Text(a.t("settings.reveal_after_export_desc")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
								})
								kitSwitch("settings-reveal-after-export", &a.revealAfterExport, a.t("settings.reveal_after_export_title"), func() {
									a.SetRevealAfterExport(a.revealAfterExport)
								})
							})
						},
					)

					// 4. AI 服务配置
					a.renderAISettingsSection()

					// 5. 应用更新
					drawSettingsSection(a.t("settings.section_updates"), "",
						func() {
							ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
								ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1)).Children(func() {
									ui.Text(a.t("settings.auto_update_title")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
									ui.Text(a.t("settings.auto_update_desc")).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
								})
								kitSwitch("settings-auto-update", &a.autoUpdate, a.t("settings.auto_update_title"), func() {
									a.SetAutoUpdate(a.autoUpdate)
								})
							})
						},
					)

					// 6. 运行状态与本地目录
					cnState := a.t("settings.state_unconfigured")
					if a.status != nil && a.status.HasCN {
						cnState = a.tf("settings.state_loaded", "version", a.status.CNVersion)
					}
					glState := a.t("settings.state_unconfigured")
					if a.status != nil && a.status.HasGlobal {
						glState = a.tf("settings.state_loaded", "version", a.status.GlobalVersion)
					}
					statsText := emptyPlaceholder
					if a.status != nil {
						statsText = fmt.Sprintf("%d ms", a.status.Stats.LoadTimeMs)
					}
					cfgPath := config.ConfigFilePath(a.dataDir)
					backupDirDisp := a.snapshotDir()
					if a.versionStatus != nil && a.versionStatus.SnapshotDir != "" {
						backupDirDisp = a.versionStatus.SnapshotDir
					}
					drawSettingsSection(a.t("settings.section_status"), "",
						func() { drawSettingKVRow(a.t("settings.kv_cn"), cnState) },
						func() { drawSettingKVRow(a.t("settings.kv_global"), glState) },
						func() { drawSettingKVRow(a.t("settings.kv_overview"), statsText) },
						func() {
							a.drawSettingKVRowWithOpen("settings-open-cfg", a.t("settings.kv_config_path"), cfgPath, true)
						},
						func() {
							a.drawSettingKVRowWithOpen("settings-open-snap", a.t("settings.kv_backup_dir"), backupDirDisp, false)
						},
					)
				})
			})
		})
	})
}

// renderThemeTile 绘制外观缩略图选择卡片（76×48 迷你桌面预览窗）。
func (a *App) renderThemeTile(mode, label string) {
	t := themeOf()
	cur := a.cfg.Theme
	if cur == "" {
		cur = "system"
	}
	selected := cur == mode

	btn := ui.ButtonBase().Key("theme-tile-"+mode).Label(label).Group().Style(
		style.Align(style.Center), style.Gap(5), style.Cursor(style.CursorPointer),
	)
	btn.Children(func() {
		ui.Column().Style(style.Align(style.Center), style.Gap(5)).Children(func() {
			frame := ui.Row().Style(
				style.Width(76), style.Height(48), style.Radius(t.radius.lg),
				style.Overflow(style.Clip), colorTransition(motionFast),
			)
			if selected {
				frame.Style(style.BorderWidth(2), style.BorderColor(t.primary))
			} else {
				frame.Style(
					style.BorderWidth(strokeWidth), style.BorderColor(t.border),
					style.GroupHover(style.BorderColor(t.input)),
				)
			}

			drawHalf := func(dark bool) {
				winBg, panelBg, lineCol, _ := themePreviewColors(dark)
				ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.Background(winBg), style.Padding(5), style.Gap(4)).Children(func() {
					ui.Column().Style(style.Width(14), style.Height(style.Fill), style.Gap(3), style.Padding(2, 0)).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(2), style.Background(lineCol))
						ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(2), style.Background(lineCol.Alpha(0.6)))
						ui.Box().Style(style.Width(style.Fill), style.Height(3), style.Radius(2), style.Background(lineCol.Alpha(0.6)))
					})
					ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Radius(4), style.Background(panelBg), style.Padding(5), style.Gap(4)).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(lineCol))
						ui.Box().Style(style.Width(20), style.Height(3), style.Radius(2), style.Background(lineCol.Alpha(0.55)))
					})
				})
			}

			frame.Children(func() {
				switch mode {
				case "light":
					drawHalf(false)
				case "dark":
					drawHalf(true)
				default:
					lWin, lPanel, lLine, lSub := themePreviewColors(false)
					dWin, dPanel, dLine, dSub := themePreviewColors(true)
					ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.Background(lWin), style.Padding(5, 0, 5, 5)).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(lPanel), style.Padding(5), style.Gap(4), style.Radius(4, 0, 0, 4)).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(lLine))
								ui.Box().Style(style.Width(16), style.Height(3), style.Radius(2), style.Background(lSub))
							})
						})
						ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.Background(dWin), style.Padding(5, 5, 5, 0)).Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(dPanel), style.Padding(5), style.Gap(4), style.Radius(0, 4, 4, 0)).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(dLine))
								ui.Box().Style(style.Width(16), style.Height(3), style.Radius(2), style.Background(dSub))
							})
						})
					})
				}
			})

			fg := t.muted
			fw := 400
			if selected {
				fg = t.foreground
				fw = 500
			}
			ui.Text(label).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.SingleLine(true))
		})
	})
	btn.OnClick(func() {
		a.SetThemeMode(mode)
	})
}

// renderWindowMaterialRow 绘制仅限 Windows 平台的「窗口材质」设置行。
func (a *App) renderWindowMaterialRow() {
	t := themeOf()
	supported := a.winBackdropSupported
	desc := a.t("settings.window_material_desc")
	if !supported {
		desc = a.t("settings.window_material_unsupported")
	}
	ui.Row().Style(style.Width(style.Fill), style.Padding(14, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1)).Children(func() {
			ui.Text(a.t("settings.window_material_title")).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
			ui.Text(desc).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
		})
		a.renderWindowMaterialSegmentedBar(supported)
	})
}

// renderWindowMaterialSegmentedBar 绘制 Windows 窗口材质四段切换器（纯色 / Mica / Mica Alt / 亚克力）。
func (a *App) renderWindowMaterialSegmentedBar(supported bool) {
	t := themeOf()
	cur := config.WindowMaterialNone
	if supported {
		cur = a.WindowMaterial()
	}
	options := []struct {
		value string
		label string
		tip   string
	}{
		{config.WindowMaterialNone, a.t("settings.window_material_none"), a.t("settings.window_material_none_tip")},
		{config.WindowMaterialMica, a.t("settings.window_material_mica"), a.t("settings.window_material_mica_tip")},
		{config.WindowMaterialTabbed, a.t("settings.window_material_tabbed"), a.t("settings.window_material_tabbed_tip")},
		{config.WindowMaterialAcrylic, a.t("settings.window_material_acrylic"), a.t("settings.window_material_acrylic_tip")},
	}
	ui.Row().Key("settings-window-material-track").Style(
		style.Padding(3), style.Gap(3), style.Radius(t.radius.md),
		style.Background(t.segTrack), style.Align(style.Center), style.NoShrink(true),
	).Children(func() {
		for _, opt := range options {
			active := cur == opt.value
			btn := ui.ButtonBase().Key("settings-window-material-"+opt.value).Label(opt.label).Tooltip(opt.tip).Disabled(!supported).Style(
				style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(t.radius.sm),
				style.Justify(style.Center), style.Align(style.Center),
				colorTransition(motionFast),
			)
			if supported {
				btn.Style(style.Cursor(style.CursorPointer))
			}
			if active {
				btn.Style(style.Background(t.segActive), style.BorderWidth(hairline), style.BorderColor(t.border))
			} else if supported {
				btn.Group().Style(style.Hover(style.Background(t.tint(0.75))))
			}
			btn.Children(func() {
				fg := t.muted
				fw := 500
				switch {
				case !supported:
					fg = t.idle
					if active {
						fg = t.muted
					}
				case active:
					fg = t.foreground
					fw = 600
				}
				tx := ui.Text(opt.label).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.SingleLine(true))
				if supported && !active {
					tx.Style(style.GroupHover(style.TextColor(t.subdued)))
				}
			})
			val := opt.value
			btn.OnClick(func() {
				if supported && !active {
					a.SetWindowMaterial(val)
				}
			})
		}
	})
}

func drawSettingKVRow(label, value string) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(42), style.Padding(10, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(16)).Children(func() {
		ui.Text(label).Style(style.FontSize(t.text.sm), style.TextColor(t.subdued), style.NoShrink(true), style.SingleLine(true))
		ui.Text(value).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.FontFeatures("tnum"), style.TextAlign(style.End), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Selectable()
	})
}

func (a *App) drawSettingKVRowWithOpen(btnKey, label, value string, isFile bool) {
	t := themeOf()
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(42), style.Padding(8, 16), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Text(label).Style(style.FontSize(t.text.sm), style.TextColor(t.subdued), style.NoShrink(true), style.SingleLine(true))
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Justify(style.End)).Children(func() {
			ui.Text(value).Style(style.FontSize(t.text.xs), style.TextColor(t.muted), style.FontFeatures("tnum"), style.TextAlign(style.End), style.SingleLine(true), style.Grow(1), style.Shrink(1)).Selectable()
			kitButton(btnKey, a.t("settings.open_dir"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoFolder}).OnClick(func() {
				a.openLocalDirectoryInExplorer(value, isFile)
				a.markDirty()
			})
		})
	})
}

func (a *App) renderSinglePathInput(

	keyPrefix string,
	title string,
	hint string,
	placeholder string,
	val *string,
	dialogTitle string,
) {
	t := themeOf()
	diag := a.diagnosePathCached(*val)
	dragOver := ui.NewSignal(false)
	wrap := ui.Column().Key(keyPrefix+"-wrap").Style(
		style.Width(style.Fill), style.Gap(8), style.Radius(t.radius.md),
		style.Background(func() style.Color {
			if dragOver.Get() {
				return t.accentSoft
			}
			return style.Color{}
		}),
	)
	wrap.OnFileDragOver(func(over bool) {
		dragOver.Set(over)
	})
	wrap.OnFileDrop(func(dropped []string) {
		if len(dropped) > 0 {
			if picked := normalizeDroppedPath(dropped[0]); picked != "" {
				*val = picked
				a.strSig(val).Set(picked)
				a.draftError = ""
				a.draftNotice = ""
				a.invalidatePathDiag()
				a.markDirty()
			}
		}
	})

	wrap.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Column().Style(style.Gap(1), style.Grow(1), style.Shrink(1)).Children(func() {
				ui.Text(title).Style(style.FontSize(t.text.sm), style.FontWeight(500), style.TextColor(t.foreground))
				if hint != "" {
					ui.Text(hint).Style(style.FontSize(t.text.xs), style.TextColor(t.muted))
				}
			})
			switch diag.status {
			case pathValid:
				drawPill(a.tf("setup.pill_valid", "version", diag.version), pillPositive)
			case pathInvalid:
				drawPill(a.t("setup.pill_invalid"), pillNegative)
			default:
				drawPill(a.t("setup.pill_empty"), pillOutline)
			}
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Grow(1), style.Shrink(1)).Children(func() {
				kitInput(keyPrefix+"-input", val, kitInputOpts{
					placeholder: placeholder, label: title, size: btnSizeMd, clearable: true, sig: a.strSig(val),
				}).OnChange(func() {
					a.draftError = ""
					a.draftNotice = ""
					a.invalidatePathDiag()
					a.markDirty()
				})
			})
			kitButton(keyPrefix+"-browse", a.t("common.browse"), btnOpts{variant: btnOutline, size: btnSizeMd, icon: icoFolder}).OnClick(func() {
				cur := normalizeUserPathInput(*val)
				a.pickDirectoryAsync(dialogTitle, cur, func(picked string) {
					*val = picked
					a.draftError = ""
					a.draftNotice = ""
					a.invalidatePathDiag()
				})
				a.markDirty()
			})
		})

		if diag.status == pathInvalid {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text(diag.detail).Style(style.FontSize(t.text.xs), style.TextColor(t.dangerText), style.Grow(1), style.Shrink(1))
				if diag.suggestedPath != "" {
					kitButton(keyPrefix+"-fix", a.tf("setup.fix_btn", "name", diag.suggestedLabel), btnOpts{variant: btnSecondary, size: btnSizeXs}).OnClick(func() {
						*val = diag.suggestedPath
						a.draftError = ""
						a.draftNotice = ""
						a.invalidatePathDiag()
						a.markDirty()
					})
				}
			})
		}
	})
}
