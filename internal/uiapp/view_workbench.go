package uiapp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type itemScopeDef struct {
	mode  string
	label string
}

// itemScopeFilters 返回物品界面内的快捷数据视图筛选选项。
func (a *App) itemScopeFilters() []itemScopeDef {
	return []itemScopeDef{
		{mode: "all", label: a.t("items.scope_all")},
		{mode: "craftable", label: a.t("items.scope_craftable")},
		{mode: "gatherable", label: a.t("items.scope_gatherable")},
		{mode: "gil_shop", label: a.t("items.scope_gil_shop")},
		{mode: "special_shop", label: a.t("items.scope_special_shop")},
		{mode: "collectable_turnin", label: a.t("items.scope_collectable_turnin")},
		{mode: "equipment", label: a.t("items.scope_equipment")},
		{mode: "consumable", label: a.t("items.scope_consumable")},
	}
}

func (a *App) itemSortOptions() []selectOption[string] {
	return []selectOption[string]{
		{value: "id_asc", label: a.t("items.sort_id_asc")},
		{value: "id_desc", label: a.t("items.sort_id_desc")},
		{value: "ilvl_desc", label: a.t("items.sort_ilvl_desc")},
		{value: "ilvl_asc", label: a.t("items.sort_ilvl_asc")},
		{value: "level_desc", label: a.t("items.sort_level_desc")},
	}
}

const appBrandTitle = "FFXIV Explorer"

// formatAppVersionTag 将应用版本号规范化为带小写 v 前缀的展示标签。
func formatAppVersionTag(ver string) string {
	v := strings.TrimSpace(ver)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return "v" + v[1:]
	}
	return "v" + v
}

// renderBrandCaption 绘制左上角品牌图标、名称与右侧不加粗小字版本号。
func (a *App) renderBrandCaption() {
	t := themeOf()
	if bmp := appLogoBitmap(); bmp != nil {
		ui.Image(bmp).Fit(ui.Contain).Style(s.Width(iconLg), s.Height(iconLg), s.NoShrink(true))
	} else {
		ui.Icon(icoAppLogo).Style(s.Width(iconMd), s.Height(iconMd), s.TextColor(t.primary))
	}
	ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
		ui.Text(appBrandTitle).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
		if ver := formatAppVersionTag(a.appVersion); ver != "" {
			numText(ver).Style(s.FontSize(t.text.micro), s.FontWeight(400), s.TextColor(t.muted), s.SingleLine(true))
		}
	})
}

// renderBareTitleBar 用于引导页与加载页的简洁双层顶栏：第一行为系统标题栏，第二行为靠右全局控制栏。
func (a *App) renderBareTitleBar(showCaption bool) {
	c := ui.Current()
	tb := c.TitleBar()
	ui.Row().Style(
		s.Height(func() float32 { return max(titleBarHeight, tb.Get().Height) }),
		s.Width(s.Fill),
		s.Padding(0, max(float32(12), tb.Peek().Right+10), 0, tb.Peek().Left+14),
		s.Align(s.Center),
	).DragWindow().Children(func() {
		if showCaption {
			ui.Row().Style(s.Gap(7), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				a.renderBrandCaption()
			})
		}
		ui.Spacer().Style(s.MinWidth(12))
	})
	a.renderGlobalControlBar()
}

// renderMainShell 渲染桌面端主外壳：融合标题栏 + 全局控制栏 + 可折叠左侧导航 + 悬浮内容面板。
func (a *App) renderMainShell() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.renderTitleBar()
		a.renderGlobalControlBar()
		a.renderShellBody()
	})
}

// renderTitleBar 绘制 40px 融合标题栏（保留左侧导航与居中全局搜索，右侧留白给系统最小化/最大化/关闭按钮）。
func (a *App) renderTitleBar() {
	c := ui.Current()
	tb := c.TitleBar()

	ui.Row().Style(
		s.Height(func() float32 { return max(titleBarHeight, tb.Get().Height) }),
		s.Width(s.Fill),
		s.Padding(0, max(float32(12), tb.Peek().Right+10), 0, tb.Peek().Left+12),
		s.Align(s.Center),
	).DragWindow().Children(func() {
		// 左侧：品牌下拉菜单 + 侧栏折叠 + 前进后退（随 headerRev 刷新，不影响右侧全局搜索输入框焦点）
		ui.DynamicOn(a.rx.headerRev.Get, func(_ uint64) {
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				a.renderBrandMenu()
				kitSeparator(true).Style(s.Margin(0, 4))

				sbTip := a.tf("shell.collapse_sidebar", "shortcut", shortcutLabel("B"))
				if a.sidebarHidden {
					sbTip = a.tf("shell.expand_sidebar", "shortcut", shortcutLabel("B"))
				}
				kitIconButton("tb-toggle-sb", icoPanelLeft, sbTip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.sidebarHidden = !a.sidebarHidden
					a.markDirty()
				})
				kitIconButton("tb-back", icoArrowLeft, a.t("shell.back"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: len(a.tabHistory) == 0}).OnClick(func() {
					a.goBack()
					a.markDirty()
				})
				kitIconButton("tb-fwd", icoArrowRight, a.t("shell.forward"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: len(a.tabAhead) == 0}).OnClick(func() {
					a.goForward()
					a.markDirty()
				})
			})
		})

		ui.Spacer().Style(s.MinWidth(12))

		// 居中上下文全局检索栏（常驻挂载，输入时不重挂载、不丢焦点/IME）
		a.renderTitleSearch()

		ui.Spacer().Style(s.MinWidth(12))
	})
}

// renderGlobalControlBar 在系统窗口控制按钮正下方渲染第二行全局控制栏。
// 从右往左依次排布：【项目 GitHub 按钮】 | 【语言切换按钮、浅色/深色切换按钮】 | 【播放组件（仅在播放音乐时展示）】。
func (a *App) renderGlobalControlBar() {
	const edgeGap float32 = 8
	ui.Row().Key("global-control-bar").Style(s.Height(globalControlBarHeight), s.Width(s.Fill), s.Padding(0, edgeGap, 4, 12), s.Align(s.Center)).DragWindow().Children(func() {
		ui.Spacer().Style(s.MinWidth(8))

		ui.Row().Key("global-control-groups").Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(a.rx.headerRev.Get, func(_ uint64) {
				playerActive := false
				if a.mode == modeReady && a.musicPlayer != nil {
					snap := a.musicPlayer.Snapshot()
					activeKey := snap.TrackKey
					if !snap.Active() && a.playlistLoadingKey != "" {
						activeKey = a.playlistLoadingKey
					}
					if snap.Active() || a.playlistLoadingKey != "" {
						if kind, id, title, ok := a.resolvePlayingMusicTrack(activeKey); ok {
							playerActive = true
							a.renderGlobalMiniPlayer(snap, kind, id, title)
							kitSeparator(true).Style(s.Margin(0, 2))
						}
					}
				}
				if !playerActive && a.playerPopoverOpen {
					a.playerPopoverOpen = false
				}

				// 中间分组（浅色/深色切换按钮位于语言切换按钮左侧）
				ui.Row().Key("global-pref-group").Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
					a.renderGlobalThemeButton()
					a.renderTitleLanguageButton()
				})

				kitSeparator(true).Style(s.Margin(0, 2))

				// 最右分组：项目 GitHub 仓库按钮
				a.renderGlobalGitHubButton()
			})
		})
	})
}

func (a *App) resolvePlayingMusicTrack(trackKey string) (kind string, id int, title string, ok bool) {
	rawKind, rawID, found := strings.Cut(strings.TrimSpace(trackKey), ":")
	if !found || rawKind == "" {
		return "", 0, "", false
	}
	parsedID, err := strconv.Atoi(rawID)
	if err != nil || parsedID <= 0 {
		return "", 0, "", false
	}
	if a.service != nil {
		if detail := a.service.GetMusicDetail(rawKind, parsedID); detail != nil {
			lbl := nonEmptyMusicText(detail.Title, detail.FileStem, fmt.Sprintf("#%d", detail.ID))
			return detail.Kind, detail.ID, lbl, true
		}
	}
	return rawKind, parsedID, fmt.Sprintf("#%d", parsedID), true
}

// renderGlobalMiniPlayer 渲染外部极简播放组件（左曲名 + 右动静声波图标，点击不跳转，光标悬停向下展开详情控制面板）。
func (a *App) renderGlobalMiniPlayer(snap musicPlayerSnapshot, kind string, id int, title string) {
	c := ui.Current()
	t := themeOf()
	inPlaylist := a.isPlaylistSessionActive(snap)
	activePl := a.activePlayingPlaylist()
	if !inPlaylist {
		activePl = nil
	}
	isLoading := a.playlistLoadingKey != "" && !snap.Playing

	statusLabel := a.tf("shell.player_status_paused", "title", title)
	if isLoading {
		statusLabel = a.tf("shell.player_loading", "title", title)
	} else if snap.Playing {
		statusLabel = a.tf("shell.player_status_playing", "title", title)
	}

	trigHover := ui.NewSignal(false)
	zoneHover := ui.NewSignal(false)
	checkHoverClose := func() {
		if !trigHover.Peek() && !zoneHover.Peek() && a.playerPopoverOpen {
			a.playerPopoverOpen = false
			a.syncBoundSignals()
			a.markDirty()
		}
	}
	scheduleHoverClose := func() {
		c.Post(checkHoverClose)
	}

	trigger := ui.Row().Key("global-player-trigger").Label(statusLabel).Role(ui.RoleGroup).Group().Style(
		s.Height(28), s.Padding(0, 9), s.Radius(t.radius.md), s.Gap(7), s.Align(s.Center), s.Shrink(1),
		colorTransition(motionFast),
		s.Hover(s.Background(t.tint(1))),
	)
	if a.playerPopoverOpen {
		trigger.Style(s.Background(t.tint(1)))
	}
	trigger.OnHover(func(in bool) {
		trigHover.Set(in)
		if in {
			if !a.playerPopoverOpen {
				a.playerPopoverOpen = true
				a.langPopoverOpen = false
				a.globalSearchOpen = false
				a.syncBoundSignals()
			}
		} else {
			scheduleHoverClose()
		}
	})
	trigger.Children(func() {
		fg := t.subdued
		if snap.Playing || isLoading || a.playerPopoverOpen {
			fg = t.foreground
		}
		tx := ui.Text(title).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(fg), s.MaxWidth(200), s.SingleLine(true))
		if fg != t.foreground {
			tx.Style(s.GroupHover(s.TextColor(t.foreground)))
		}
		if isLoading {
			ui.Spinner().Style(s.FontSize(spinnerSizeSm), s.TextColor(t.primary))
		} else {
			renderAudioPlaybackIndicator(snap.Playing)
		}
	})

	cardW := float32(296)
	if inPlaylist {
		cardW = 316
	}

	a.kitPopoverBase(trigger, &a.playerPopoverOpen, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 0}, a.markDirty, func(panel ui.Element) {
		hoverZone := ui.Column().Key("global-player-hover-zone").Style(s.Padding(4, 0, 0, 0))
		hoverZone.OnHover(func(in bool) {
			zoneHover.Set(in)
			if !in {
				scheduleHoverClose()
			}
		})

		hoverZone.Children(func() {
			card := applyOverlaySurface(ui.Column().Key("global-player-card").
				Style(s.Width(cardW), s.Padding(12, 14), s.Gap(10), s.Radius(t.radius.xl)), shadowOverlay)
			card.Children(func() {
				// 0. 列表播放上下文条（展示所属播放列表、曲目序号与直跳曲目详情按钮）
				if inPlaylist && activePl != nil {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 6, 0), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
							ui.Icon(icoPlaylist).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.primary))
							ui.Text(activePl.Name).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued), s.SingleLine(true), s.Grow(1), s.Shrink(1))
							if a.playlistPlayIdx >= 0 && len(activePl.Tracks) > 0 {
								numText(a.tf("shell.player_playlist_progress",
									"cur", strconv.Itoa(a.playlistPlayIdx+1),
									"total", strconv.Itoa(len(activePl.Tracks)),
								)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
							}
						})
						kitIconButton("global-player-track-detail-btn", icoMusic, a.tf("shell.player_open_track", "title", title), btnOpts{
							variant: btnGhost,
							size:    btnSizeXs,
						}).OnClick(func() {
							a.playerPopoverOpen = false
							a.inspectMusicFromOtherTab(kind, id)
							a.markDirty()
						})
					})
				}

				// 1. 顶部：曲目名称 + 当前播放时间 / 总时间（进度滑块保持持久挂载，避免 150ms 定时刷新打断拖拽）
				hasDur := snap.HasTrack && snap.Duration > 0
				maxSec := 1.0
				if hasDur {
					maxSec = snap.Duration.Seconds()
				}
				initPos := snap.Position.Seconds()
				if initPos < 0 {
					initPos = 0
				}
				if hasDur && initPos > maxSec {
					initPos = maxSec
				}
				a.playerSeekPos = initPos
				durLabel := "--:--"
				if hasDur {
					durLabel = formatAudioSec(maxSec)
				}

				seekSig := ui.NewSignal(initPos)
				seekHover := ui.NewSignal(false)
				dragging := false

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Baseline), s.Gap(10)).Children(func() {
					ui.Text(title).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					ui.Text(func() string {
						return fmt.Sprintf("%s / %s", formatAudioSec(seekSig.Get()), durLabel)
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
				})

				// 2. 中部：可点击/拖拽的播放进度条
				seekSlider := ui.SliderBase(seekSig, 0, maxSec).Key("global-player-seek").
					Label(a.t("shell.player_seek_label")).Style(s.Width(s.Fill), s.Height(18), s.Padding(0, 5)).Disabled(!hasDur)
				if hasDur {
					seekSlider.Style(s.Cursor(s.CursorPointer))
				}
				seekSlider.OnPress(func(down bool) {
					dragging = down
				})
				seekSlider.OnHover(func(in bool) {
					seekHover.Set(in)
					seekSlider.Repaint()
				})
				seekSlider.Draw(func(p *ui.Painter, r ui.Rect) {
					trackW := r.W - 10
					if trackW < 1 {
						return
					}
					ratio := float32(0)
					if hasDur && maxSec > 0 {
						ratio = min(max(float32(seekSig.Peek()/maxSec), 0), 1)
					}
					trackY := r.Y + (r.H-4)/2
					p.Fill(ui.Rect{X: r.X + 5, Y: trackY, W: trackW, H: 4}, t.border, 2)
					if ratio > 0 {
						p.Fill(ui.Rect{X: r.X + 5, Y: trackY, W: trackW * ratio, H: 4}, t.primary, 2)
					}
					if hasDur && (seekHover.Peek() || snap.Playing) {
						thumbX := r.X + 5 + trackW*ratio - 5
						p.Fill(ui.Rect{X: thumbX, Y: r.Y + (r.H-10)/2, W: 10, H: 10}, t.primary, 5)
					}
				})
				ui.Effect(func() {
					seekSig.Get()
					seekSlider.Repaint()
				})
				ui.Watch(a.rx.tickRev.Get, func(_, _ uint64) {
					if dragging || !hasDur || a.musicPlayer == nil {
						return
					}
					liveSnap := a.musicPlayer.Snapshot()
					if !liveSnap.HasTrack || liveSnap.Duration <= 0 {
						return
					}
					pos := min(max(liveSnap.Position.Seconds(), 0), maxSec)
					a.playerSeekPos = pos
					if seekSig.Peek() != pos {
						seekSig.Set(pos)
					}
				})
				seekSlider.OnChange(func() {
					a.playerSeekPos = seekSig.Peek()
					if hasDur && a.musicPlayer != nil {
						a.musicPlayer.Seek(time.Duration(a.playerSeekPos * float64(time.Second)))
					}
				})

				// 3. 底部：左侧播放控制组 + 右侧跳转按钮（单曲模式跳曲目详情，列表模式跳播放列表）
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
					btnGap := float32(4)
					if inPlaylist {
						btnGap = 2
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(btnGap)).Children(func() {
						if inPlaylist {
							renderMiniTransportButton("global-player-prev-btn", icoSkipBack, a.t("shell.player_prev"), false).OnClick(func() {
								a.playPlaylistPrev()
								a.markDirty()
							})
						}

						toggleIco := icoPlay
						toggleTip := a.t("shell.player_resume")
						if snap.Playing {
							toggleIco = icoPause
							toggleTip = a.t("shell.player_pause")
						}
						renderMiniTransportButton("global-player-toggle-btn", toggleIco, toggleTip, snap.Playing).OnClick(func() {
							a.musicPlayer.TogglePlayPause(a.win)
							a.markDirty()
						})

						if inPlaylist {
							renderMiniTransportButton("global-player-next-btn", icoSkipForward, a.t("shell.player_next"), false).OnClick(func() {
								a.playPlaylistNext()
								a.markDirty()
							})
						}

						renderMiniTransportButton("global-player-stop-btn", icoStop, a.t("shell.player_stop"), false).OnClick(func() {
							a.stopMusicPlayback()
							a.markDirty()
						})

						if inPlaylist {
							modeTip := a.tf("playlists.mode_switch_tip", "mode", a.playlistModeLabel(a.playlistMode))
							renderMiniTransportButton("global-player-mode-btn", playlistModeIcon(a.playlistMode), modeTip, true).OnClick(func() {
								a.cyclePlaylistMode()
								a.markDirty()
							})
						} else {
							loopTip := a.t("music.loop_off")
							if snap.Loop {
								loopTip = a.t("music.loop_on")
							}
							renderMiniTransportButton("global-player-loop-btn", icoRepeat, loopTip, snap.Loop).OnClick(func() {
								a.musicPlayer.ToggleLoop()
								a.standaloneMusicLoop = a.musicPlayer.Snapshot().Loop
								a.markDirty()
							})
						}

						volIco := icoVolume
						volTip := a.t("music.mute")
						if snap.Muted {
							volIco = icoVolumeMute
							volTip = a.t("music.unmute")
						}
						renderMiniTransportButton("global-player-mute-btn", volIco, volTip, false).OnClick(func() {
							a.musicPlayer.ToggleMute()
							a.markDirty()
						})
					})

					jumpLabel := a.t("shell.player_jump_btn")
					jumpTip := a.tf("shell.player_open_track", "title", title)
					if inPlaylist && activePl != nil {
						jumpLabel = a.t("shell.player_jump_playlist_btn")
						jumpTip = a.tf("shell.player_open_playlist", "name", activePl.Name)
					}
					jumpBtn := ui.ButtonBase().Key("global-player-jump-btn").Label(jumpTip).Style(
						s.Height(26), s.Padding(0, 9), s.Radius(t.radius.md), s.Gap(5), s.Align(s.Center),
						s.NoShrink(true), s.Background(t.background), s.BorderWidth(strokeWidth), s.BorderColor(t.input),
						s.Cursor(s.CursorPointer), colorTransition(motionFast),
						s.Hover(s.Background(t.hover)),
						s.Pressed(s.Background(t.hover.Mix(t.foreground, 0.05))),
					)
					kitTooltip(jumpBtn, jumpTip)
					jumpBtn.Children(func() {
						ui.Text(jumpLabel).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true))
						ui.Icon(icoExternalLink).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
					})
					jumpBtn.OnClick(func() {
						a.playerPopoverOpen = false
						if inPlaylist && activePl != nil {
							a.inspectPlaylistFromMiniPlayer(activePl.ID)
						} else {
							a.inspectMusicFromOtherTab(kind, id)
						}
						a.markDirty()
					})
				})
			})
		})
	})

}

// renderAudioPlaybackIndicator 绘制播放组件右侧的声波指示图标：播放时平滑律动，暂停时静止低矮。
func renderAudioPlaybackIndicator(playing bool) {
	renderAudioPlaybackIndicatorKeyed("global-player-indicator", playing)
}

// renderAudioPlaybackIndicatorKeyed 使用指定键绘制声波指示图标，避免多处同帧渲染产生键冲突。
func renderAudioPlaybackIndicatorKeyed(key any, playing bool) {
	c := ui.Current()
	t := themeOf()
	reduceMotion := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	ui.Box().Key(key).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		const (
			barCount = 3
			barW     = float32(2)
			barGap   = float32(2)
			totalW   = barCount*barW + (barCount-1)*barGap
		)
		startX := r.X + (r.W-totalW)/2
		midY := r.Y + r.H/2

		if playing && !reduceMotion {
			p.RepaintAfter(45 * time.Millisecond)
			phase := float64(p.Now().UnixMilli()%1080) / 1080.0 * 2 * math.Pi
			offsets := [barCount]float64{0, 2.1, 4.2}
			for i := range barCount {
				wave := 0.5 + 0.5*math.Sin(phase+offsets[i])
				bh := float32(3.5 + wave*8.5)
				bx := startX + float32(i)*(barW+barGap)
				p.Fill(ui.Rect{X: bx, Y: midY - bh/2, W: barW, H: bh}, t.primary, 1)
			}
			return
		}

		col := t.muted
		heights := [barCount]float32{4, 7, 4}
		if playing {
			col = t.primary
			heights = [barCount]float32{5, 11, 7}
		}
		for i, bh := range heights {
			bx := startX + float32(i)*(barW+barGap)
			p.Fill(ui.Rect{X: bx, Y: midY - bh/2, W: barW, H: bh}, col, 1)
		}
	})
}

func renderMiniTransportButton(key any, ico *ui.SVG, tip string, active bool) ui.Element {
	t := themeOf()
	b := ui.ButtonBase().Key(key).Label(tip).Group().Style(
		s.Width(28), s.Height(28), s.Radius(t.radius.md),
		s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), colorTransition(motionFast),
	)
	fg := t.muted
	if active {
		b.Style(
			s.Background(t.accentSoft),
			s.Hover(s.Background(t.accentSoft.Mix(t.primary, 0.12))),
			s.Pressed(s.Background(t.tint(2))),
		)
		fg = t.primary
	} else {
		b.Style(
			s.Hover(s.Background(t.tint(1))),
			s.Pressed(s.Background(t.tint(2))),
		)
	}
	if tip != "" {
		kitTooltip(b, tip)
	}
	b.Children(func() {
		ic := ui.Icon(ico).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(fg))
		if !active {
			ic.Style(s.GroupHover(s.TextColor(t.foreground)))
		}
	})
	return b
}

func (a *App) renderGlobalThemeButton() {
	t := themeOf()
	ico := icoSun
	tip := a.t("shell.switch_to_dark")
	nextTheme := "dark"
	if t.dark {
		ico = icoMoon
		tip = a.t("shell.switch_to_light")
		nextTheme = "light"
	}
	kitIconButton("global-theme-btn", ico, tip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
		a.langPopoverOpen = false
		a.playerPopoverOpen = false
		a.globalSearchOpen = false
		a.SetThemeMode(nextTheme)
		a.markDirty()
	})
}

func (a *App) renderGlobalGitHubButton() {
	tip := a.t("shell.open_github")
	kitIconButton("global-github-btn", icoGitHub, tip, btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
		a.langPopoverOpen = false
		a.playerPopoverOpen = false
		a.globalSearchOpen = false
		a.openExternalURL(projectGitHubRepoURL)
		a.markDirty()
	})
}

func shortLanguageLabel(lang i18n.Lang) string {
	switch i18n.NormalizeLang(string(lang)) {
	case i18n.LangJA:
		return "日"
	case i18n.LangEN:
		return "EN"
	default:
		return "中"
	}
}

// renderTitleLanguageButton 在全局控制栏渲染「文A」图标与精简语言简称（中/日/EN）及下拉菜单。
func (a *App) renderTitleLanguageButton() {
	t := themeOf()
	curLang := a.Language()
	shortLbl := shortLanguageLabel(curLang)

	btn := ui.ButtonBase().Key("title-lang-btn").Label(a.t("lang.switch_tip")).Group().Style(
		s.Height(28), s.Padding(0, 7), s.Radius(t.radius.md), s.Gap(4), s.Align(s.Center),
		s.NoShrink(true), s.Cursor(s.CursorPointer), colorTransition(motionFast),
		s.Hover(s.Background(t.tint(1))),
	)
	if a.langPopoverOpen {
		btn.Style(s.Background(t.tint(1)))
	}
	kitTooltip(btn, a.t("lang.switch_tip"))
	btn.Children(func() {
		fg := t.subdued
		if a.langPopoverOpen {
			fg = t.foreground
		}
		if a.langSwitching {
			ui.Spinner().Style(s.FontSize(iconSm), s.TextColor(t.primary))
		} else {
			ic := ui.Icon(icoLangWenA).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(fg))
			if !a.langPopoverOpen {
				ic.Style(s.GroupHover(s.TextColor(t.foreground)))
			}
		}
		tx := ui.Text(shortLbl).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true))
		if !a.langPopoverOpen {
			tx.Style(s.GroupHover(s.TextColor(t.foreground)))
		}
		ui.Icon(icoChevronDown).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
	})
	btn.OnClick(func() {
		a.playerPopoverOpen = false
		a.langPopoverOpen = !a.langPopoverOpen
		a.markDirty()
	})

	a.kitPopoverBase(btn, &a.langPopoverOpen, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4}, a.markDirty, func(panel ui.Element) {
		applyOverlaySurface(panel.Style(s.Width(156), s.Padding(4), s.Radius(t.radius.lg)), shadowOverlay)
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for _, opt := range i18n.SupportedLangs {
				active := curLang == opt.Code
				row := ui.ButtonBase().Key("title-lang-opt-"+string(opt.Code)).Label(opt.Autonym).Style(
					s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Radius(t.radius.md),
					s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6),
					s.Cursor(s.CursorPointer), colorTransition(motionFast),
					s.Hover(s.Background(t.tint(1.25))),
				)
				row.Children(func() {
					fw := 400
					if active {
						fw = 600
					}
					ui.Text(opt.Autonym).Style(s.FontSize(t.text.xs), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					if active {
						ui.Icon(icoCheck).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.primary))
					}
				})
				optCode := opt.Code
				row.OnClick(func() {
					a.langPopoverOpen = false
					if !active {
						a.SetLanguage(optCode)
					}
					a.markDirty()
				})
			}
		})
	})

}

// renderBrandMenu 左上角可点击品牌菜单，收拢全局辅助工具。
func (a *App) renderBrandMenu() {
	t := themeOf()
	b := ui.ButtonBase().Key("brand-menu-btn").Label(appBrandTitle).Style(
		s.Height(28), s.Padding(0, 8, 0, 6), s.Radius(t.radius.md), s.Gap(7), s.Align(s.Center),
		s.Cursor(s.CursorPointer), colorTransition(motionFast),
		s.Hover(s.Background(t.tint(1))),
	)
	b.Menu(func(m *ui.Menu) {
		applyContextMenuStyle(m)
		m.Item(a.t("menu.export_csv")).OnClick(func() {
			a.openExportModal()
			a.markDirty()
		})
		m.Item(a.t("menu.snapshot_manager")).Disabled(a.backupSvc == nil).OnClick(func() {
			a.navigateTab(tabDiff)
			a.openSnapshotManager()
			a.markDirty()
		})
		m.Separator()
		m.Item(a.t("menu.settings")).OnClick(func() {
			a.navigateTab(tabSettings)
			a.markDirty()
		})
		m.Separator()
		m.Item(a.t("menu.check_update")).OnClick(func() {
			a.openManualUpdateCheck()
			a.markDirty()
		})
	})
	b.Children(func() {
		a.renderBrandCaption()
	})
}

type globalJumpTarget struct {
	tab   activeTab
	label string
	icon  *ui.SVG
}

func (a *App) globalJumpTargets() []globalJumpTarget {
	return []globalJumpTarget{
		{tab: tabWorkbench, label: a.t("search.global_module_item"), icon: icoPackage},
		{tab: tabQuests, label: a.t("search.global_module_quest"), icon: icoScroll},
		{tab: tabLeves, label: a.t("search.global_module_leve"), icon: icoClipboard},
		{tab: tabAchievements, label: a.t("search.global_module_achievement"), icon: icoTrophy},
		{tab: tabDuties, label: a.t("search.global_module_duty"), icon: icoDungeon},
		{tab: tabMounts, label: a.t("search.global_module_mount"), icon: icoMount},
		{tab: tabCompanions, label: a.t("search.global_module_companion"), icon: icoCompanion},
		{tab: tabTripleTriad, label: a.t("search.global_module_tripletriad"), icon: icoTripleTriad},
		{tab: tabActions, label: a.t("search.global_module_action"), icon: icoAction},
		{tab: tabMusic, label: a.t("search.global_module_music"), icon: icoMusic},
		{tab: tabIcons, label: a.t("search.global_module_icon"), icon: icoImage},
		{tab: tabDiff, label: a.t("search.global_module_diff"), icon: icoCompare},
		{tab: tabTextSearch, label: a.t("search.global_module_text_search"), icon: icoTextSearch},
	}
}

func (a *App) defaultGlobalSearchIdx() int {
	if len(a.globalSearchRes.Hits) > 0 {
		return 0
	}
	targets := a.globalJumpTargets()
	for i, jt := range targets {
		if jt.tab == a.tab {
			return i
		}
	}
	return 0
}

func (a *App) executeGlobalSearchAction(idx int) {
	hits := a.globalSearchRes.Hits
	targets := a.globalJumpTargets()
	total := len(hits) + len(targets)
	if total == 0 {
		return
	}
	if idx < 0 || idx >= total {
		idx = a.defaultGlobalSearchIdx()
	}
	if idx < len(hits) {
		a.openGlobalSearchHit(hits[idx])
		return
	}
	a.jumpToModuleSearch(targets[idx-len(hits)].tab)
}

func (a *App) globalHitBadgeAndIcon(kind gamedata.GlobalSearchHitKind) (string, pillKind, *ui.SVG) {
	switch kind {
	case gamedata.GlobalHitQuest:
		return a.t("search.global_module_quest"), pillWarning, icoScroll
	case gamedata.GlobalHitLeve:
		return a.t("search.global_module_leve"), pillPositive, icoClipboard
	case gamedata.GlobalHitAchievement:
		return a.t("search.global_module_achievement"), pillAccent, icoTrophy
	case gamedata.GlobalHitDuty:
		return a.t("search.global_module_duty"), pillWarning, icoDungeon
	case gamedata.GlobalHitMount:
		return a.t("search.global_module_mount"), pillPositive, icoMount
	case gamedata.GlobalHitCompanion:
		return a.t("search.global_module_companion"), pillAccent, icoCompanion
	case gamedata.GlobalHitTripleTriadCard:
		return a.t("search.global_module_tripletriad"), pillWarning, icoTripleTriad
	case gamedata.GlobalHitAction:
		return a.t("search.global_module_action"), pillPositive, icoAction
	case gamedata.GlobalHitMusic:
		return a.t("search.global_module_music"), pillAccent, icoMusic
	default:
		return a.t("search.global_module_item"), pillNeutral, icoPackage
	}
}

func (a *App) formatGlobalHitMeta(hit gamedata.GlobalSearchHit) string {
	parts := []string{fmt.Sprintf("#%d", hit.ID)}
	if hit.Category != "" {
		parts = append(parts, hit.Category)
	}
	switch hit.Kind {
	case gamedata.GlobalHitItem:
		if hit.ItemLevel > 0 {
			parts = append(parts, fmt.Sprintf("iLv %d", hit.ItemLevel))
		}
	case gamedata.GlobalHitQuest, gamedata.GlobalHitLeve, gamedata.GlobalHitAction:
		if hit.Level > 0 {
			parts = append(parts, fmt.Sprintf("Lv.%d", hit.Level))
		}
	case gamedata.GlobalHitAchievement:
		if hit.Points > 0 {
			parts = append(parts, a.tf("search.global_ach_points", "pts", strconv.Itoa(hit.Points)))
		}
	case gamedata.GlobalHitDuty:
		if hit.Level > 0 {
			parts = append(parts, fmt.Sprintf("Lv.%d", hit.Level))
		}
		if hit.ItemLevel > 0 {
			parts = append(parts, fmt.Sprintf("iLv %d", hit.ItemLevel))
		}
	}
	return strings.Join(parts, " · ")
}

// renderPageSearchInput 绘制各模块页面内统一的内置搜索栏，保持一致的尺寸、图标、清零与 Ctrl+F 聚焦体验。
func (a *App) renderPageSearchInput(key string, val *string, placeholder, label string, onChanged func()) {
	inp := kitInput(key, val, kitInputOpts{
		placeholder: placeholder,
		label:       label,
		size:        btnSizeSm,
		tintBg:      true,
		leading:     icoSearch,
		shortcut:    shortcutLabel("F"),
		clearable:   true,
		sig:         a.strSig(val),
	})
	a.rx.pageSearchInputEl = inp
	if a.focusPageSearch {
		inp.Focus()
		a.focusPageSearch = false
	}
	inp.OnChange(func() {
		if onChanged != nil {
			onChanged()
		}
		a.markSearchDirty()
	})
}

func (a *App) renderTitleSearch() {
	t := themeOf()
	sc := shortcutLabel("K")
	ui.Box().Style(s.Width(420), s.MinWidth(200), s.Shrink(1)).Children(func() {
		inp, anchor := kitInputWithContainer("title-search-global", &a.globalSearchQ, kitInputOpts{
			placeholder: a.t("search.global_placeholder"),
			label:       a.t("search.global_label"),
			size:        btnSizeSm,
			tintBg:      true,
			leading:     icoSearch,
			shortcut:    sc,
			clearable:   true,
			sig:         a.strSig(&a.globalSearchQ),
		})
		a.rx.globalSearchInputEl = inp

		if a.focusSearch {
			inp.Focus()
			a.focusSearch = false
			if strings.TrimSpace(a.globalSearchQ) != "" {
				a.refreshGlobalSearch()
				a.globalSearchOpen = true
				a.globalSearchIdx = a.defaultGlobalSearchIdx()
				a.syncBoundSignals()
			}
		}

		inp.OnChange(func() {
			resetScroll(a.globalSearchScroll)
			if strings.TrimSpace(a.globalSearchQ) == "" {
				a.globalSearchOpen = false
				a.globalSearchRes = gamedata.GlobalSearchResult{}
				a.globalSearchIdx = 0
			} else {
				a.refreshGlobalSearch()
				a.globalSearchOpen = true
				a.globalSearchIdx = a.defaultGlobalSearchIdx()
			}
			a.markGlobalSearchDirty()
		})
		inp.OnClick(func() {
			if !a.globalSearchOpen && strings.TrimSpace(a.globalSearchQ) != "" {
				resetScroll(a.globalSearchScroll)
				a.refreshGlobalSearch()
				a.globalSearchOpen = true
				a.globalSearchIdx = a.defaultGlobalSearchIdx()
				a.markGlobalSearchDirty()
			}
		})
		inp.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods != 0 {
				return false
			}
			hits := a.globalSearchRes.Hits
			targets := a.globalJumpTargets()
			totalActions := len(hits) + len(targets)
			switch k.Key {
			case ui.KeyDown:
				if totalActions == 0 {
					return false
				}
				if a.globalSearchOpen {
					a.globalSearchIdx = (a.globalSearchIdx + 1) % totalActions
					a.globalSearchScrollTo = true
					a.markGlobalSearchDirty()
					return true
				}
				if strings.TrimSpace(a.globalSearchQ) != "" {
					a.refreshGlobalSearch()
					a.globalSearchOpen = true
					a.globalSearchIdx = a.defaultGlobalSearchIdx()
					a.globalSearchScrollTo = true
					a.markGlobalSearchDirty()
					return true
				}
			case ui.KeyUp:
				if a.globalSearchOpen && totalActions > 0 {
					a.globalSearchIdx = (a.globalSearchIdx - 1 + totalActions) % totalActions
					a.globalSearchScrollTo = true
					a.markGlobalSearchDirty()
					return true
				}
			}
			return false
		})
		inp.OnSubmit(func() {
			if strings.TrimSpace(a.globalSearchQ) != "" {
				if !a.globalSearchOpen {
					a.refreshGlobalSearch()
					a.globalSearchIdx = a.defaultGlobalSearchIdx()
				}
				a.executeGlobalSearchAction(a.globalSearchIdx)
				a.markDirty()
			}
		})

		a.kitPopoverBase(anchor, &a.globalSearchOpen, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6}, a.markGlobalSearchDirty, func(panel ui.Element) {
			panel.KeepFocus()
			// 固定高度并内置结果区滚动、底部跳转区常驻，避免搜索结果数变化导致面板高度抖动
			applyOverlaySurface(panel.Style(s.Width(480), s.Height(448), s.Overflow(s.Clip), s.Radius(t.radius.xl)), shadowOverlay)

			ui.DynamicOn(a.rx.globalSearchRev.Get, func(_ uint64) {
				hits := a.globalSearchRes.Hits
				targets := a.globalJumpTargets()
				totalActions := len(hits) + len(targets)
				if totalActions > 0 && (a.globalSearchIdx < 0 || a.globalSearchIdx >= totalActions) {
					a.globalSearchIdx = a.defaultGlobalSearchIdx()
				}

				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6), s.Gap(0)).Children(func() {
					// 1. 顶部结果摘要栏（固定高度）
					ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(4, 8, 4, 8), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("search.global_matches_header")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.SingleLine(true))
						if a.globalSearchRes.TotalMatched > len(hits) {
							numText(a.tf("search.global_matches_capped",
								"shown", formatInt(len(hits)),
								"count", formatInt(a.globalSearchRes.TotalMatched),
							)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						} else if a.globalSearchRes.TotalMatched > 0 {
							numText(a.tf("search.global_matches_count", "count", formatInt(a.globalSearchRes.TotalMatched))).
								Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						}
					})

					// 2. 中部匹配结果区（占满剩余弹性高度并内部滚动）
					ui.ScrollView().Key("global-search-scroll").TrackScroll(a.globalSearchScroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
						if len(hits) == 0 {
							ui.Column().Style(s.Width(s.Fill), s.Padding(28, 12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text(a.t("search.global_no_matches")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.TextAlign(s.Center))
							})
						} else {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								for i, hit := range hits {
									active := a.globalSearchIdx == i
									modLabel, pillKind, fallbackIco := a.globalHitBadgeAndIcon(hit.Kind)
									btn := ui.ButtonBase().Key(fmt.Sprintf("gs-hit-%s-%d", hit.Kind, hit.ID)).
										Label(hit.Title).Style(
										s.Width(s.Fill), s.Padding(6, 8), s.Gap(8), s.Radius(t.radius.md),
										s.Justify(s.SpaceBetween), s.Align(s.Center),
										s.Cursor(s.CursorPointer), colorTransition(motionFast),
										s.Hover(s.Background(t.tint(1.25))),
									)
									if active {
										btn.Style(s.Background(t.tint(1.25)))
									}
									if active && a.globalSearchScrollTo {
										btn.ScrollIntoView(ui.ScrollIntoViewOptions{})
										a.globalSearchScrollTo = false
									}
									btn.Children(func() {
										ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
											if hit.IconID > 0 {
												a.drawGameIcon(hit.IconID, false, 28, t.radius.md)
											} else {
												ui.Box().Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(t.radius.md), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
													ui.Icon(fallbackIco).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(t.muted))
												})
											}
											ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
												ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Baseline)).Children(func() {
													fw := 500
													if active {
														fw = 600
													}
													ui.Text(hit.Title).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
													if hit.MatchedAlias != "" {
														ui.Text(hit.MatchedAlias).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
													}
												})
												numText(a.formatGlobalHitMeta(hit)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
											})
										})
										ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
											if a.isNewGlobalHit(hit) {
												a.drawLatestBadge()
											}
											drawPill(modLabel, pillKind)
										})
									})
									h := hit
									btn.OnClick(func() {
										a.openGlobalSearchHit(h)
										a.markDirty()
									})
									if recKind := globalHitToRecordKind(hit); recKind != "" {
										a.attachRecordContextMenu(btn, recKind, hit.ID)
									}
								}
							})
						}
					})

					kitSeparator(false).Style(s.Margin(4, 6))

					// 3. 底部固定跳转搜索区（2 列紧凑排布，始终显示且不挤压上方结果滚动区）
					ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Padding(2, 8, 2, 8)).Children(func() {
							ui.Text(a.t("search.global_jump_header")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.SingleLine(true))
						})

						trimmedQ := strings.TrimSpace(a.globalSearchQ)
						for rowStart := 0; rowStart < len(targets); rowStart += 2 {
							ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								for col := 0; col < 2; col++ {
									j := rowStart + col
									if j >= len(targets) {
										ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0))
										continue
									}
									jt := targets[j]
									actionIdx := len(hits) + j
									active := a.globalSearchIdx == actionIdx
									isCurrent := jt.tab == a.tab
									actionLabel := a.tf("search.global_jump_action", "module", jt.label)
									row := ui.ButtonBase().Key(fmt.Sprintf("gs-jump-%d", jt.tab)).
										Label(actionLabel).Group().Style(
										s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(26), s.Padding(0, 8), s.Gap(6),
										s.Radius(t.radius.md), s.Justify(s.SpaceBetween), s.Align(s.Center),
										s.Cursor(s.CursorPointer), colorTransition(motionFast),
										s.Hover(s.Background(t.tint(1.25))),
									)
									if active {
										row.Style(s.Background(t.tint(1.25)))
									}
									if active && a.globalSearchScrollTo {
										a.globalSearchScrollTo = false
									}
									row.Children(func() {
										ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
											icoCol := t.muted
											if active {
												icoCol = t.primary
											}
											ic := ui.Icon(jt.icon).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(icoCol))
											if !active {
												ic.Style(s.GroupHover(s.TextColor(t.primary)))
											}
											ui.Text(actionLabel).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.NoShrink(true))
											if trimmedQ != "" && !isCurrent {
												ui.Text(formatQuotedQuery(a.Language(), trimmedQ)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
											}
										})
										ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
											if isCurrent {
												drawPill(a.t("search.global_current_page"), pillOutline)
											}
											ui.Icon(icoArrowRight).Style(s.Width(iconXs), s.Height(iconXs), s.TextColor(t.muted))
										})
									})
									targetTab := jt.tab
									row.OnClick(func() {
										a.jumpToModuleSearch(targetTab)
										a.markDirty()
									})
								}
							})
						}
					})
				})
			})
		})

	})
}

// renderShellBody 绘制主体容器：左通透可折叠侧栏 + 右主面板内容区。
func (a *App) renderShellBody() {
	const edgeGap float32 = 8
	sbWSig := ui.NewSignal(a.sidebarW)
	row := ui.Row().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.Align(s.Stretch), s.Padding(0, edgeGap, edgeGap, edgeGap))

	row.Children(func() {
		ui.DynamicOn(func() bool {
			_ = a.rx.sidebarRev.Get()
			return a.sidebarHidden
		}, func(hidden bool) {
			if !hidden {
				ui.Row().Style(
					s.Width(sbWSig.Get),
					s.Height(s.Fill),
					s.NoShrink(true),
					s.Overflow(s.ClipX),
				).Children(func() {
					ui.Column().Style(s.Width(sbWSig.Get), s.Height(s.Fill), s.NoShrink(true)).Children(func() {
						a.renderSidebar()
					})
				})
				renderSplitterGrip("sb-grip", &a.sidebarW, sbWSig, sidebarMinWidth, sidebarMaxWidth, edgeGap, a.t("shell.resize_sidebar"))
			}
		})

		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(func() [2]uint64 {
				return [2]uint64{uint64(a.rx.tabSig.Get()), a.rx.contentRev.Get()}
			}, func(_ [2]uint64) {
				switch a.tab {
				case tabQuests:
					a.renderQuestsView()
				case tabLeves:
					a.renderLevesView()
				case tabAchievements:
					a.renderAchievementsView()
				case tabDuties:
					a.renderDutiesView()
				case tabMounts:
					a.renderMountsView()
				case tabCompanions:
					a.renderCompanionsView()
				case tabTripleTriad:
					a.renderTripleTriadView()
				case tabActions:
					a.renderActionsView()
				case tabMusic:
					a.renderMusicView()
				case tabIcons:
					a.renderIconsView()
				case tabRecent:
					a.renderRecentView()
				case tabFavorites:
					a.renderFavoritesView()
				case tabDiff:
					a.renderDiffView()
				case tabTextSearch:
					a.renderTextSearchView()
				case tabPlaylists:
					a.renderPlaylistsView()
				case tabTranslator:
					a.renderTranslatorView()
				case tabAssistant:
					a.renderAssistantView()
				case tabChangelog:
					a.renderChangelogView()
				case tabSettings:
					a.renderSettingsView()
				default:
					a.renderWorkbenchView()
				}
			})
		})
	})
}

// renderSidebar 绘制精简左侧菜单：默认主入口「物品」置首，底部固定设置与 ET 状态。
func (a *App) renderSidebar() {
	t := themeOf()
	isTab := func(target activeTab) func() bool {
		return func() bool {
			_ = a.rx.sidebarRev.Get()
			return a.rx.tabSig.Get() == target
		}
	}
	statCnt := func(fn func(*gamedata.SystemStatus) int, hideZero bool) func() string {
		return func() string {
			_ = a.rx.sidebarRev.Get()
			if a.status == nil {
				return ""
			}
			v := fn(a.status)
			if hideZero && v <= 0 {
				return ""
			}
			return formatInt(v)
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, 4, 4, 4), s.Justify(s.SpaceBetween)).Children(func() {
		ui.ScrollView().Key("sidebar-scroll").Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ui.Text(a.t("nav.section.data")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.Padding(2, 10, 2, 10))

				kitSidebarItemReactive("nav-items", icoPackage, icoPackageFill, a.t("nav.items"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalItems }, false), isTab(tabWorkbench), nil).OnClick(func() {
					a.navigateTab(tabWorkbench)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-quests", icoScroll, icoScrollFill, a.t("nav.quests"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalQuests }, false), isTab(tabQuests), nil).OnClick(func() {
					a.navigateTab(tabQuests)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-leves", icoClipboard, icoClipboardFill, a.t("nav.leves"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalLeves }, false), isTab(tabLeves), nil).OnClick(func() {
					a.navigateTab(tabLeves)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-achievements", icoTrophy, icoTrophyFill, a.t("nav.achievements"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalAchievements }, false), isTab(tabAchievements), nil).OnClick(func() {
					a.navigateTab(tabAchievements)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-duties", icoDungeon, icoDungeonFill, a.t("nav.duties"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalDuties }, false), isTab(tabDuties), nil).OnClick(func() {
					a.navigateTab(tabDuties)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-mounts", icoMount, icoMountFill, a.t("nav.mounts"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalMounts }, true), isTab(tabMounts), nil).OnClick(func() {
					a.navigateTab(tabMounts)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-companions", icoCompanion, icoCompanionFill, a.t("nav.companions"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalCompanions }, true), isTab(tabCompanions), nil).OnClick(func() {
					a.navigateTab(tabCompanions)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-tripletriad", icoTripleTriad, icoTripleTriadFill, a.t("nav.tripletriad"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalTripleTriadCards }, true), isTab(tabTripleTriad), nil).OnClick(func() {
					a.navigateTab(tabTripleTriad)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-actions", icoAction, icoActionFill, a.t("nav.actions"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalActions }, true), isTab(tabActions), nil).OnClick(func() {
					a.navigateTab(tabActions)
					a.markDirty()
				})

				ui.Text(a.t("nav.section.resources")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.Padding(8, 10, 2, 10))
				kitSidebarItemReactive("nav-music", icoMusic, icoMusicFill, a.t("nav.music"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalMusic }, true), isTab(tabMusic), nil).OnClick(func() {
					a.navigateTab(tabMusic)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-icons", icoImage, icoImageFill, a.t("nav.icons"),
					statCnt(func(st *gamedata.SystemStatus) int { return st.Stats.TotalIcons }, true), isTab(tabIcons), nil).OnClick(func() {
					a.navigateTab(tabIcons)
					a.markDirty()
				})

				ui.Text(a.t("nav.section.history")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.Padding(8, 10, 2, 10))
				kitSidebarItemReactive("nav-recent", icoClock, icoClockFill, a.t("nav.recent"), func() string {
					_ = a.rx.sidebarRev.Get()
					if cnt := len(a.records.Recent); cnt > 0 {
						return formatInt(cnt)
					}
					return ""
				}, isTab(tabRecent), nil).OnClick(func() {
					a.navigateTab(tabRecent)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-favorites", icoStar, icoStarFill, a.t("nav.favorites"), func() string {
					_ = a.rx.sidebarRev.Get()
					if cnt := len(a.records.Favorites); cnt > 0 {
						return formatInt(cnt)
					}
					return ""
				}, isTab(tabFavorites), nil).OnClick(func() {
					a.navigateTab(tabFavorites)
					a.markDirty()
				})

				ui.Text(a.t("nav.section.tools")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.Padding(8, 10, 2, 10))

				kitSidebarItemReactive("nav-diff", icoCompare, icoCompare, a.t("nav.diff"), nil, isTab(tabDiff), nil).OnClick(func() {
					a.navigateTab(tabDiff)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-text-search", icoTextSearch, icoTextSearchFill, a.t("nav.text_search"), nil, isTab(tabTextSearch), nil).OnClick(func() {
					a.navigateTab(tabTextSearch)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-playlists", icoPlaylist, icoPlaylistFill, a.t("nav.playlists"), func() string {
					_ = a.rx.sidebarRev.Get()
					if cnt := len(a.records.Playlists); cnt > 0 {
						return formatInt(cnt)
					}
					return ""
				}, isTab(tabPlaylists), func() bool {
					_ = a.rx.sidebarRev.Get()
					_ = a.rx.tickRev.Get()
					return a.musicPlayer != nil && a.isPlaylistSessionActive(a.musicPlayer.Snapshot()) && a.musicPlayer.Snapshot().Playing
				}).OnClick(func() {
					a.navigateTab(tabPlaylists)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-translator", icoTranslate, icoTranslateFill, a.t("nav.translator"), nil, isTab(tabTranslator), func() bool {
					_ = a.rx.sidebarRev.Get()
					return a.transBusy
				}).OnClick(func() {
					a.navigateTab(tabTranslator)
					a.markDirty()
				})
				kitSidebarItemReactive("nav-assistant", icoAssistant, icoAssistantFill, a.t("nav.assistant"), nil, isTab(tabAssistant), func() bool {
					_ = a.rx.sidebarRev.Get()
					return a.assistBusy
				}).OnClick(func() {
					a.navigateTab(tabAssistant)
					a.markDirty()
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 0, 0, 0)).Children(func() {
			ui.Show(func() bool {
				_ = a.rx.sidebarRev.Get()
				return a.updateState == updateReady
			}, func() {
				a.renderSidebarAppRestartCard()
			})

			kitSeparator(false).Style(s.Margin(0, 6))

			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				kitSidebarItemReactive("nav-changelog", icoChangelog, icoChangelogFill, a.t("nav.changelog"), nil, isTab(tabChangelog), nil).OnClick(func() {
					a.navigateTab(tabChangelog)
					a.markDirty()
				})

				footRow := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4))
				footRow.Children(func() {
					ui.Box().Style(s.Grow(1), s.Shrink(1)).Children(func() {
						kitSidebarItemReactive("nav-settings", icoSettings, icoSettings, a.t("nav.settings"), nil, isTab(tabSettings), nil).OnClick(func() {
							a.navigateTab(tabSettings)
							a.markDirty()
						})
					})

					stBtn := ui.ButtonBase().Key("sb-status-btn").Label(a.t("shell.status_btn_label")).Style(
						s.Height(28), s.Padding(0, 8), s.Radius(t.radius.md), s.Gap(6), s.NoShrink(true),
						s.Align(s.Center), s.Cursor(s.CursorPointer), colorTransition(motionFast),
						s.Hover(s.Background(t.tint(1.25))),
						s.Dynamic(func() s.Attr {
							if a.boolSig(&a.statusPopoverOpen).Get() {
								return s.Background(t.tint(1.25))
							}
							return s.Of()
						}),
					)
					stBtn.Children(func() {
						ui.Icon(icoClock).Style(s.Width(iconXs), s.Height(iconXs), s.NoShrink(true), s.TextColor(t.muted))
						ui.Text(func() string {
							a.rx.tickRev.Get()
							return "ET " + gamedata.GetCurrentEorzeaTime(time.Now()).Formatted
						}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.SingleLine(true))
					})
					stBtn.OnClick(func() {
						a.statusPopoverOpen = !a.statusPopoverOpen
						a.markDirty()
					})
				})

				a.kitPopoverBase(footRow, &a.statusPopoverOpen, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6}, nil, func(panel ui.Element) {
					applyOverlaySurface(panel.Style(s.Width(236), s.Padding(12), s.Radius(t.radius.xl)), shadowOverlay)
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						if a.status != nil {
							if a.status.HasCN {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
									ui.Text(a.t("shell.server_cn")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
									numText("v"+a.status.CNVersion).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground))
								})
							}
							if a.status.HasGlobal {
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
									ui.Text(a.t("shell.server_global")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
									numText("v"+a.status.GlobalVersion).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground))
								})
							}
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text(a.t("shell.load_time")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
								numTextf("%d ms", a.status.Stats.LoadTimeMs).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
							})
						}
					})
				})

			})
		})
	})
}

// renderSidebarAppRestartCard 在左下角显示应用新版本已就绪提醒与一键重启按钮。
func (a *App) renderSidebarAppRestartCard() {
	t := themeOf()
	card := kitBlock(ui.Column().Key("sb-app-restart-card").Style(s.Width(s.Fill), s.Padding(10), s.Gap(8)), toneInfo)
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(a.t("update.sidebar_ready_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
			if ver := formatAppVersionTag(a.updateReadyVer); ver != "" {
				numText(ver).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.infoText), s.SingleLine(true), s.NoShrink(true))
			}
		})

		kitButton("sb-app-restart-btn", a.t("update.sidebar_restart_btn"), btnOpts{
			variant:   btnDefault,
			size:      btnSizeSm,
			icon:      icoRefresh,
			fillWidth: true,
		}).OnClick(func() {
			a.restartForUpdate()
			a.markDirty()
		})
	})
}

// ---------------------------------------------------------------------------
// 【物品】主工作台：左侧物品检索列表 + 右侧详情阅读区
// ---------------------------------------------------------------------------

func (a *App) renderWorkbenchView() {
	kitResizer("wb-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_item_list"),
		func() { a.renderItemListPane() },
		func() { a.renderItemDetailPane() },
	)
}

func (a *App) countActiveAdvFilters() int {
	n := 0
	if a.itemQuery.CategoryID > 0 {
		n++
	}
	if strings.TrimSpace(a.itemMinIlvlStr) != "" || strings.TrimSpace(a.itemMaxIlvlStr) != "" {
		n++
	}
	if a.itemQuery.TradableOnly {
		n++
	}
	return n
}

func (a *App) hasAnyItemFilter() bool {
	return strings.TrimSpace(a.itemQuery.Q) != "" ||
		a.itemQuery.Filter != "all" ||
		a.itemQuery.CraftTypeID != nil ||
		a.itemQuery.Sort != "id_asc" ||
		a.itemQuery.NewOnly ||
		a.countActiveAdvFilters() > 0
}

func (a *App) renderItemListPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 列表头部：标题 + 结果数 + 重置/排序/筛选 + 途径过滤 + 按需展开职业/高级条件
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("items.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.itemRes.Total))
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})

				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasAnyItemFilter() {
							kitButton("wb-quick-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetItemFilters()
								a.markDirty()
							})
						}
					})

					kitSelect("wb-sort-select", &a.itemQuery.Sort, a.itemSortOptions(), 126, 184, true, func() {
						a.itemQuery.Page = 1
						a.refreshItemList()
						a.markDirty()
					})

					advCnt := a.countActiveAdvFilters()
					fltLbl := a.t("items.filter")
					if advCnt > 0 {
						fltLbl = a.tf("items.filter_count", "count", strconv.Itoa(advCnt))
					}
					v := btnOutline
					if a.itemAdvFilter || advCnt > 0 {
						v = btnSecondary
					}
					kitButton("wb-adv-toggle", fltLbl, btnOpts{variant: v, size: btnSizeSm, icon: icoFilter}).OnClick(func() {
						a.itemAdvFilter = !a.itemAdvFilter
						a.markDirty()
					})
				})
			})

			// 页面内置搜索栏
			a.renderPageSearchInput("wb-page-search", &a.itemQuery.Q, a.t("search.item_placeholder"), a.t("search.item_label"), func() {
				a.itemQuery.Page = 1
				a.refreshItemList()
			})

			// 途径筛选条（去掉冗余千位数字，保持两行内清爽排列；有上一版本快照时附带最新版本新增筛选）
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
				for _, f := range a.itemScopeFilters() {
					active := a.itemQuery.Filter == f.mode
					kitToggleChip("scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
						a.itemQuery.Filter = f.mode
						if f.mode != "craftable" {
							a.itemQuery.CraftTypeID = nil
						}
						a.itemQuery.Page = 1
						a.refreshItemList()
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("scope-latest-new", a.latestItemCount(), a.itemQuery.NewOnly, func() {
					a.itemQuery.NewOnly = !a.itemQuery.NewOnly
					a.itemQuery.Page = 1
					a.refreshItemList()
				})
			})

			// 上下文展开：能工巧匠职业条（同平面 1px 顶部分割，避免卡片套卡片）
			if (a.itemQuery.Filter == "craftable" || a.itemQuery.CraftTypeID != nil) && a.status != nil && len(a.status.CraftTypes) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0, 0, 0), s.Gap(6), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("items.craft_jobs")).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted))
						if a.itemQuery.CraftTypeID != nil {
							kitButton("craft-clear", a.t("items.all_jobs"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
								a.itemQuery.CraftTypeID = nil
								a.itemQuery.Page = 1
								a.refreshItemList()
								a.markDirty()
							})
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
						for _, ct := range a.status.CraftTypes {
							isSel := a.itemQuery.CraftTypeID != nil && *a.itemQuery.CraftTypeID == ct.ID
							iconSig := a.bitmaps.GetIconSignal(a.service, a.win, ct.IconID, false)
							kitToggleChipWithIconSig(fmt.Sprintf("craft-%d", ct.ID), ct.JobName, "", isSel, iconSig).OnClick(func() {
								if isSel {
									a.itemQuery.CraftTypeID = nil
								} else {
									id := ct.ID
									a.itemQuery.Filter = "craftable"
									a.itemQuery.CraftTypeID = &id
								}
								a.itemQuery.Page = 1
								a.refreshItemList()
								a.markDirty()
							})
						}
					})
				})
			}

			// 按需展开：高级筛选区（同平面细线分隔）
			if a.itemAdvFilter {
				a.renderAdvancedFilterDrawer()
			}
		})

		// 2. 物品列表主体（清爽无胶囊堆砌：左下角仅显示类型，右下角仅显示品级）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.itemRes.Items) == 0 {
					kitEmpty(icoSearch, a.t("items.empty_title"), a.t("items.empty_desc"), func() {
						kitButton("wb-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetItemFilters()
							a.markDirty()
						})
					})
				} else {
					ui.ScrollView().Key("item-list-scroll").TrackScroll(a.itemListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
							for _, item := range a.itemRes.Items {
								isSel := item.ID == a.selectedItemID
								fav := a.isFavorite(config.RecordKindItem, item.ID)
								it := item
								a.renderItemListRow(fmt.Sprintf("item-row-%d", it.ID), it, isSel, fav, &a.scrollItemListToID).OnClick(func() {
									a.selectItem(it.ID)
									a.markDirty()
								})
							}
						})
					})
				}

				// 3. 底部分页条
				a.renderPaginationBar(
					"item-pg",
					a.itemRes.Page,
					a.itemRes.TotalPages,
					&a.itemPageStr,
					func(next int) {
						a.itemQuery.Page = next
						a.refreshItemList()
					},
				)
			})
		})
	})
}

// renderItemListRow 绘制单条物品列表行（供「物品」工作台与「收藏」物品标签页复用）。
func (a *App) renderItemListRow(key string, item gamedata.ItemSummary, isSel, favorited bool, scrollToID *int) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center), s.Cursor(s.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))
	row.Children(func() {
		a.drawGameIcon(item.IconID, false, 34, t.radius.md)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				ui.Text(item.NameCn).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.isNewItem(item.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(s.Width(11), s.Height(11), s.TextColor(t.attention))
					}
					numTextf("#%d", item.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				sub := nonEmptyStr(item.CategoryName, a.t("common.other"))
				ui.Text(sub).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))

				metaParts := buildItemRowMeta(item)
				numText(metaParts).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
			})
		})
	})
	a.attachItemContextMenu(row, item)
	if scrollToID != nil && item.ID == *scrollToID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		*scrollToID = 0
	}
	return row
}

// buildItemRowMeta 生成物品列表行右下角的品级文本。
func buildItemRowMeta(item gamedata.ItemSummary) string {
	return fmt.Sprintf("iLv %d", item.ItemLevel)
}

func (a *App) renderAdvancedFilterDrawer() {
	t := themeOf()
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0, 2, 0), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
		catOpts := []selectOption[int]{{value: 0, label: a.t("items.all_categories")}}
		if a.status != nil {
			catOpts[0].label = a.tf("items.all_categories_count", "count", strconv.Itoa(len(a.status.Categories)))
			for _, cat := range a.status.Categories {
				catOpts = append(catOpts, selectOption[int]{
					value: cat.ID,
					label: fmt.Sprintf("%s (%d)", cat.Name, cat.Count),
				})
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.t("items.category_label")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.NoShrink(true))
			kitSelect("wb-cat-select", &a.itemQuery.CategoryID, catOpts, 200, 240, true, func() {
				a.itemQuery.Page = 1
				a.refreshItemList()
				a.markDirty()
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.t("items.ilvl_range")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.NoShrink(true))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(74)).Children(func() {
					kitInput("wb-min-ilvl", &a.itemMinIlvlStr, kitInputOpts{
						placeholder: a.t("items.ilvl_min"), label: a.t("items.ilvl_min_label"), size: btnSizeSm,
						sig: a.strSig(&a.itemMinIlvlStr),
					}).OnChange(func() {
						a.itemQuery.Page = 1
						a.refreshItemList()
					})
				})
				ui.Text("–").Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
				ui.Box().Style(s.Width(74)).Children(func() {
					kitInput("wb-max-ilvl", &a.itemMaxIlvlStr, kitInputOpts{
						placeholder: a.t("items.ilvl_max"), label: a.t("items.ilvl_max_label"), size: btnSizeSm,
						sig: a.strSig(&a.itemMaxIlvlStr),
					}).OnChange(func() {
						a.itemQuery.Page = 1
						a.refreshItemList()
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				kitSwitch("wb-tradable", &a.itemQuery.TradableOnly, a.t("items.tradable_label"), func() {
					a.itemQuery.Page = 1
					a.refreshItemList()
					a.markDirty()
				})
				ui.Text(a.t("items.tradable_only")).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
			})
			kitButton("wb-reset-btn", a.t("common.reset_filters"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: !a.hasAnyItemFilter()}).OnClick(func() {
				a.resetItemFilters()
				a.markDirty()
			})
		})
	})
}

func (a *App) resetItemFilters() {
	a.itemQuery = gamedata.ItemSearchQuery{
		Filter:   "all",
		Sort:     "id_asc",
		Page:     1,
		PageSize: 30,
	}
	a.itemMinIlvlStr = ""
	a.itemMaxIlvlStr = ""
	a.refreshItemList()
}

// renderPaginationBar 绘制紧凑列表底部分页条（仅图标 + 悬停提示，适配窄侧栏列表）。
func (a *App) renderPaginationBar(

	keyPrefix string,
	page, totalPages int,
	pageInput *string,
	onGo func(int),
) {
	a.renderPaginationBarInternal(keyPrefix, page, totalPages, pageInput, false, onGo)
}

// renderWidePaginationBar 绘制宽幅页面底部分页条（图标 + 文字，适配成就/对比/文本检索等全宽页面）。
func (a *App) renderWidePaginationBar(

	keyPrefix string,
	page, totalPages int,
	pageInput *string,
	onGo func(int),
) {
	a.renderPaginationBarInternal(keyPrefix, page, totalPages, pageInput, true, onGo)
}

func (a *App) renderPaginationBarInternal(

	keyPrefix string,
	page, totalPages int,
	pageInput *string,
	showLabels bool,
	onGo func(int),
) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			if showLabels {
				kitButton(keyPrefix+"-first", a.t("common.first_page"), btnOpts{variant: btnGhost, size: btnSizeXs, icon: icoChevronFirst, disabled: page <= 1}).OnClick(func() {
					onGo(1)
					a.markDirty()
				})
				kitButton(keyPrefix+"-prev", a.t("common.prev_page"), btnOpts{variant: btnOutline, size: btnSizeXs, icon: icoChevronLeft, disabled: page <= 1}).OnClick(func() {
					onGo(max(1, page-1))
					a.markDirty()
				})
			} else {
				kitIconButton(keyPrefix+"-first", icoChevronFirst, a.t("common.first_page"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: page <= 1}).OnClick(func() {
					onGo(1)
					a.markDirty()
				})
				kitIconButton(keyPrefix+"-prev", icoChevronLeft, a.t("common.prev_page"), btnOpts{variant: btnOutline, size: btnSizeXs, disabled: page <= 1}).OnClick(func() {
					onGo(max(1, page-1))
					a.markDirty()
				})
			}
		})

		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(46)).Children(func() {
				inp := kitInput(keyPrefix+"-input", pageInput, kitInputOpts{
					label: a.t("common.jump_page"), size: btnSizeXs,
				})
				inp.OnSubmit(func() {
					if p, err := strconv.Atoi(strings.TrimSpace(*pageInput)); err == nil {
						p = max(1, min(totalPages, p))
						*pageInput = strconv.Itoa(p)
						if p != page {
							onGo(p)
						}
					} else {
						*pageInput = strconv.Itoa(page)
					}
				})
			})
			numTextf("/ %d", totalPages).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
		})

		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			if showLabels {
				kitButton(keyPrefix+"-next", a.t("common.next_page"), btnOpts{variant: btnOutline, size: btnSizeXs, trailingIcon: icoChevronRight, disabled: page >= totalPages}).OnClick(func() {
					onGo(min(totalPages, page+1))
					a.markDirty()
				})
				kitButton(keyPrefix+"-last", a.t("common.last_page"), btnOpts{variant: btnGhost, size: btnSizeXs, trailingIcon: icoChevronLast, disabled: page >= totalPages}).OnClick(func() {
					onGo(totalPages)
					a.markDirty()
				})
			} else {
				kitIconButton(keyPrefix+"-next", icoChevronRight, a.t("common.next_page"), btnOpts{variant: btnOutline, size: btnSizeXs, disabled: page >= totalPages}).OnClick(func() {
					onGo(min(totalPages, page+1))
					a.markDirty()
				})
				kitIconButton(keyPrefix+"-last", icoChevronLast, a.t("common.last_page"), btnOpts{variant: btnGhost, size: btnSizeXs, disabled: page >= totalPages}).OnClick(func() {
					onGo(totalPages)
					a.markDirty()
				})
			}
		})
	})
}
