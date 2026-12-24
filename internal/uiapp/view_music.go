package uiapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const musicAutoCollapseLimit = 50

type musicAudioSlot struct {
	detail        *gamedata.MusicAudioDetail
	key           string
	seq           uint64
	loading       bool
	err           string
	autoPlayKey   string
	seekPos       float64
	exportMsg     string
	exportIsErr   bool
	quests        []gamedata.MusicQuestRef
	questsKey     string
	questsSvc     *gamedata.Service
	questsSeq     uint64
	questsLoading bool
	usagesOpen    bool
	usagesInitKey string
	questsOpen    bool
	questsInitKey string
}

type musicDetailPaneOpts struct {
	keyPrefix      string
	showOpenInMain bool
	entry          *gamedata.MusicEntry
	slot           *musicAudioSlot
	scroll         *ui.ScrollState
	isStillCurrent func() bool
	onJumpQuest    func(int)
}

func (a *App) refreshMusicList() {
	if a.service == nil {
		return
	}
	a.musicRes = a.service.SearchMusic(a.musicQuery)
	a.musicQuery.Page = a.musicRes.Page
	a.musicPageStr = strconv.Itoa(a.musicRes.Page)
	resetScroll(a.musicListScroll)
	a.markSearchDirty()
}

func (a *App) hasMusicFilter() bool {
	return strings.TrimSpace(a.musicQuery.Q) != "" ||
		(a.musicQuery.Kind != "" && a.musicQuery.Kind != "all") ||
		a.musicQuery.ExpansionID >= 0 ||
		a.musicQuery.CategoryID > 0 ||
		a.musicQuery.WithUsageOnly ||
		a.musicQuery.NewOnly
}

func (a *App) resetMusicFilters() {
	pageSize := a.musicQuery.PageSize
	if pageSize <= 0 {
		pageSize = 30
	}
	a.musicQuery = gamedata.MusicSearchQuery{
		Kind:        "all",
		ExpansionID: -1,
		CategoryID:  0,
		Page:        1,
		PageSize:    pageSize,
	}
	a.refreshMusicList()
}

func (a *App) selectMusic(kind string, id int) {
	a.selectMusicInternal(kind, id, true)
}

func (a *App) selectMusicInternal(kind string, id int, record bool) {
	if a.service == nil || id <= 0 {
		return
	}
	detail := a.service.GetMusicDetail(kind, id)
	if detail == nil {
		return
	}
	a.selectedMusicKey = detail.Key
	a.selectedMusicKind = detail.Kind
	a.selectedMusicID = detail.ID
	a.musicDetail = detail
	resetScroll(a.musicDetailScroll)
	if record {
		recKind := config.MusicRecordKind(detail.Kind)
		cur := a.records.LastVisited.Music
		changed := cur == nil || cur.Kind != recKind || cur.ID != detail.ID
		a.records.LastVisited.Music = &config.RecordRef{Kind: recKind, ID: detail.ID}
		if !a.recordRecent(recKind, detail.ID) && changed {
			a.saveRecordsAsync()
		}
	}
	targetKey := detail.Key
	a.prepareMusicDetailSlot(&a.musicAudioSlot, detail, func() bool {
		return a.selectedMusicKey == targetKey
	})
}

func (a *App) prepareMusicDetailSlot(slot *musicAudioSlot, entry *gamedata.MusicEntry, isStillSelected func() bool) {
	if slot == nil || entry == nil {
		return
	}
	a.prepareMusicAudioSlot(slot, entry, isStillSelected)
	a.prepareMusicQuestsSlot(slot, entry, isStillSelected)
}

func (a *App) prepareMusicQuestsSlot(slot *musicAudioSlot, entry *gamedata.MusicEntry, isStillSelected func() bool) {
	if slot == nil || entry == nil {
		return
	}
	if slot.questsKey == entry.Key && slot.questsSvc == a.service {
		return
	}
	slot.questsSeq++
	seq := slot.questsSeq
	reqKey := entry.Key
	svc := a.service
	slot.questsKey = reqKey
	slot.questsSvc = svc
	slot.quests = nil
	slot.questsInitKey = ""

	if svc == nil || entry.IsPlaceholder {
		slot.questsLoading = false
		return
	}
	if a.win == nil {
		slot.questsLoading = false
		slot.quests = svc.GetMusicQuests(entry.Kind, entry.ID)
		return
	}

	slot.questsLoading = true
	kind := entry.Kind
	id := entry.ID
	go func() {
		refs := svc.GetMusicQuests(kind, id)
		a.dispatchUI(func() {
			still := isStillSelected == nil || isStillSelected()
			if slot.questsSeq != seq || !still || a.service != svc {
				return
			}
			slot.questsLoading = false
			slot.quests = refs
		})
	}()
}

func (a *App) ensureSyncMusicQuestsIfHeadless(slot *musicAudioSlot, m *gamedata.MusicEntry) {
	if slot == nil || m == nil || m.IsPlaceholder || a.service == nil || a.win != nil {
		return
	}
	if !slot.questsLoading && (slot.questsKey != m.Key || slot.questsSvc != a.service) {
		slot.quests = a.service.GetMusicQuests(m.Kind, m.ID)
		slot.questsKey = m.Key
		slot.questsSvc = a.service
		slot.questsInitKey = ""
	}
}

func (a *App) prepareMusicAudioSlot(slot *musicAudioSlot, entry *gamedata.MusicEntry, isStillSelected func() bool) {
	if slot == nil || entry == nil {
		return
	}
	slot.exportMsg = ""
	slot.exportIsErr = false

	// 如果播放器当前正在播放另一首曲目以外的新选择仅按需解包容器，不打断当前播放，直到点击播放
	if a.musicPlayer != nil {
		snap := a.musicPlayer.Snapshot()
		if snap.TrackKey == entry.Key && snap.HasTrack {
			slot.seekPos = snap.Position.Seconds()
		} else {
			slot.seekPos = 0
		}
	}

	if slot.key == entry.Key && slot.detail != nil {
		return
	}
	a.loadMusicAudioSlotAsync(slot, entry, isStillSelected, false)
}

func (a *App) loadMusicAudioSlotAsync(slot *musicAudioSlot, entry *gamedata.MusicEntry, isStillSelected func() bool, autoPlay bool) {
	if slot == nil || entry == nil {
		return
	}
	slot.seq++
	seq := slot.seq
	reqKey := entry.Key
	if autoPlay {
		slot.autoPlayKey = reqKey
	} else {
		slot.autoPlayKey = ""
	}
	slot.key = reqKey
	slot.detail = nil
	slot.err = ""

	svc := a.service
	if svc == nil || entry.File == "" || !entry.FileExists || entry.IsPlaceholder {
		slot.loading = false
		return
	}

	if a.win == nil {
		slot.loading = false
		detail, err := svc.LoadMusicAudio(entry.Kind, entry.ID)
		if err != nil {
			slot.err = err.Error()
			return
		}
		slot.detail = detail
		return
	}

	slot.loading = true
	kind := entry.Kind
	id := entry.ID
	go func() {
		detail, err := svc.LoadMusicAudio(kind, id)
		a.dispatchUI(func() {
			still := isStillSelected == nil || isStillSelected()
			if slot.seq != seq || !still {
				return
			}
			slot.loading = false
			if err != nil {
				slot.err = err.Error()
				slot.autoPlayKey = ""
				return
			}
			slot.detail = detail
			if slot.autoPlayKey == reqKey {
				slot.autoPlayKey = ""
				a.startMusicSlotPlayback(slot, entry, isStillSelected)
			}
		})
	}()
}

func (a *App) startMusicSlotPlayback(slot *musicAudioSlot, m *gamedata.MusicEntry, isStillSelected func() bool) {
	if slot == nil || m == nil || a.musicPlayer == nil {
		return
	}
	if !m.FileExists || m.IsPlaceholder {
		return
	}
	if slot.detail == nil || slot.key != m.Key {
		a.loadMusicAudioSlotAsync(slot, m, isStillSelected, true)
		return
	}
	if !slot.detail.Playable {
		return
	}
	snap := a.musicPlayer.Snapshot()
	if snap.TrackKey == m.Key && snap.HasTrack {
		a.musicPlayer.TogglePlayPause(a.win)
		return
	}
	// 从音乐详情页主动播放单曲时退出列表队列，并恢复单曲试听循环偏好
	a.clearActivePlaylistSession(true)
	if err := a.musicPlayer.PlayDetail(m.Key, slot.detail, a.win); err != nil {
		slot.err = a.formatAudioPlayError(err)
		return
	}
	slot.seekPos = 0
}

func (a *App) formatAudioPlayError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errAudioTrackUnplayable) {
		return a.t("music.err_track_unplayable")
	}
	if errors.Is(err, errAudioStreamDecode) {
		return a.t("music.err_stream_decode")
	}
	return err.Error()
}

func (a *App) locateMusicInList(kind string, id int) {
	if a.service == nil || id <= 0 {
		return
	}
	res, ok := a.service.LocateMusicPage(a.musicQuery, kind, id)
	if !ok {
		pageSize := a.musicQuery.PageSize
		if pageSize <= 0 {
			pageSize = 30
		}
		a.musicQuery = gamedata.MusicSearchQuery{
			Kind:        "all",
			ExpansionID: -1,
			CategoryID:  0,
			Page:        1,
			PageSize:    pageSize,
		}
		res, ok = a.service.LocateMusicPage(a.musicQuery, kind, id)
	}
	if ok {
		if a.musicQuery.Page != res.Page {
			resetScroll(a.musicListScroll)
		}
		a.musicQuery.Page = res.Page
		a.musicPageStr = strconv.Itoa(res.Page)
		a.musicRes = res
		a.scrollMusicListKey = kind + ":" + strconv.Itoa(id)
	}
}

func (a *App) jumpToMusic(kind string, id int) {
	a.jumpToMusicInternal(kind, id, true)
}

func (a *App) jumpToMusicInternal(kind string, id int, record bool) {
	if a.service == nil || id <= 0 {
		return
	}
	if detail := a.service.GetMusicDetail(kind, id); detail != nil {
		a.selectMusicInternal(detail.Kind, detail.ID, record)
		a.locateMusicInList(detail.Kind, detail.ID)
	}
}

func (a *App) inspectMusicFromOtherTab(kind string, id int) {
	a.jumpToMusic(kind, id)
	a.navigateTab(tabMusic)
}

func (a *App) inspectBGMFromOtherTab(bgmID int) {
	a.inspectMusicFromOtherTab(gamedata.MusicKindBGM, bgmID)
}

type musicExportMode uint8

const (
	musicExportPlayable musicExportMode = iota // Ogg Vorbis 导出 .ogg；CRI HCA 解码导出 .wav
	musicExportHCA                             // CRI HCA 解密音频流 (.hca)
	musicExportSCD                             // 原始 FF14 容器 (.scd)
)

func (a *App) musicExportMeta(detail *gamedata.MusicAudioDetail, mode musicExportMode) (ext, filterName, title string, ok bool) {
	if detail == nil {
		return "", "", "", false
	}
	switch mode {
	case musicExportPlayable:
		if !detail.Playable {
			return "", "", "", false
		}
		if detail.Format == sqpack.ScdFormatHCA && len(detail.HCAData) > 0 {
			return "wav", a.t("music.filter_wav"), a.t("music.save_wav_title"), true
		}
		if len(detail.OggData) > 0 {
			return "ogg", a.t("music.filter_ogg"), a.t("music.save_ogg_title"), true
		}
		return "", "", "", false
	case musicExportHCA:
		if detail.Format == sqpack.ScdFormatHCA && len(detail.HCAData) > 0 {
			return "hca", a.t("music.filter_hca"), a.t("music.save_hca_title"), true
		}
		return "", "", "", false
	default:
		if len(detail.RawSCD) == 0 {
			return "", "", "", false
		}
		return "scd", a.t("music.filter_scd"), a.t("music.save_scd_title"), true
	}
}

func buildMusicExportPayload(detail *gamedata.MusicAudioDetail, mode musicExportMode, errDecode, errUnplayable string) ([]byte, error) {
	if detail == nil {
		return nil, fmt.Errorf("%s", errDecode)
	}
	switch mode {
	case musicExportPlayable:
		if !detail.Playable {
			return nil, fmt.Errorf("%s", errUnplayable)
		}
		if detail.Format == sqpack.ScdFormatHCA && len(detail.HCAData) > 0 {
			return sqpack.DecodeHCAToWAV(detail.HCAData)
		}
		if len(detail.OggData) > 0 {
			return append([]byte(nil), detail.OggData...), nil
		}
		return nil, fmt.Errorf("%s", errUnplayable)
	case musicExportHCA:
		if detail.Format != sqpack.ScdFormatHCA || len(detail.HCAData) == 0 {
			return nil, fmt.Errorf("%s", errUnplayable)
		}
		return append([]byte(nil), detail.HCAData...), nil
	default:
		if len(detail.RawSCD) == 0 {
			return nil, fmt.Errorf("%s", errDecode)
		}
		return append([]byte(nil), detail.RawSCD...), nil
	}
}

func (a *App) exportMusicSlotAudio(slot *musicAudioSlot, entry *gamedata.MusicEntry, asOGG bool, isStillSelected func() bool) {
	mode := musicExportSCD
	if asOGG {
		mode = musicExportPlayable
	}
	a.exportMusicSlotAudioMode(slot, entry, mode, isStillSelected)
}

func (a *App) exportMusicSlotAudioMode(slot *musicAudioSlot, entry *gamedata.MusicEntry, mode musicExportMode, isStillSelected func() bool) {
	if slot == nil || entry == nil || slot.detail == nil || a.win == nil {
		return
	}
	ext, filterName, title, ok := a.musicExportMeta(slot.detail, mode)
	if !ok {
		return
	}

	stem := strings.TrimSpace(entry.FileStem)
	if stem == "" {
		stem = fmt.Sprintf("music_%d", entry.ID)
	}
	defaultName := stem + "." + ext
	detail := slot.detail
	errDecode := a.t("music.err_stream_decode")
	errUnplayable := a.t("music.err_track_unplayable")

	go func() {
		outPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultName,
			CreateDirectories: true,
			Filters: []mygo.FileFilter{{
				Name:       filterName,
				Extensions: []string{ext},
			}},
		})
		if err != nil {
			a.dispatchUI(func() {
				if isStillSelected == nil || isStillSelected() {
					slot.exportMsg = a.tf("music.export_fail", "err", err.Error())
					slot.exportIsErr = true
				}
			})
			return
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return
		}
		if filepath.Ext(outPath) == "" {
			outPath += "." + ext
		}
		payload, buildErr := buildMusicExportPayload(detail, mode, errDecode, errUnplayable)
		if buildErr != nil {
			a.dispatchUI(func() {
				if isStillSelected == nil || isStillSelected() {
					slot.exportMsg = a.tf("music.export_fail", "err", buildErr.Error())
					slot.exportIsErr = true
				}
			})
			return
		}
		writeErr := os.WriteFile(outPath, payload, 0o644)
		a.dispatchUI(func() {
			if writeErr == nil {
				a.revealExportedPath(outPath, true)
			}
			if isStillSelected != nil && !isStillSelected() {
				return
			}
			if writeErr != nil {
				slot.exportMsg = a.tf("music.export_fail", "err", writeErr.Error())
				slot.exportIsErr = true
				return
			}
			slot.exportMsg = a.tf("music.export_success", "path", outPath)
			slot.exportIsErr = false
		})
	}()
}

func (a *App) exportMusicEntryAudio(entry gamedata.MusicEntry, asOGG bool) {
	mode := musicExportSCD
	if asOGG {
		mode = musicExportPlayable
	}
	a.exportMusicEntryAudioMode(entry, mode)
}

func (a *App) exportMusicEntryAudioMode(entry gamedata.MusicEntry, mode musicExportMode) {
	if a.service == nil || entry.ID <= 0 {
		return
	}
	stem := strings.TrimSpace(entry.FileStem)
	if stem == "" {
		stem = fmt.Sprintf("music_%d", entry.ID)
	}

	svc := a.service
	win := a.win
	cachedDetail := a.findCachedMusicAudioDetail(entry.Key)
	errDecode := a.t("music.err_stream_decode")
	errUnplayable := a.t("music.err_track_unplayable")

	loadDetail := func() (*gamedata.MusicAudioDetail, error) {
		if cachedDetail != nil {
			return cachedDetail, nil
		}
		detail, err := svc.LoadMusicAudio(entry.Kind, entry.ID)
		if err != nil {
			return nil, err
		}
		if detail == nil {
			return nil, fmt.Errorf("%s", errDecode)
		}
		return detail, nil
	}

	if a.musicExportHook != nil {
		detail, err := loadDetail()
		if err != nil {
			return
		}
		payload, err := buildMusicExportPayload(detail, mode, errDecode, errUnplayable)
		if err == nil {
			a.musicExportHook(entry, mode != musicExportSCD, payload)
		}
		return
	}
	if win == nil {
		return
	}

	go func() {
		detail, err := loadDetail()
		if err != nil {
			a.dispatchUI(func() {
				if a.musicAudioSlot.key == entry.Key {
					a.musicAudioSlot.exportMsg = a.tf("music.export_fail", "err", err.Error())
					a.musicAudioSlot.exportIsErr = true
				}
			})
			return
		}
		ext, filterName, title, ok := a.musicExportMeta(detail, mode)
		if !ok {
			a.dispatchUI(func() {
				if a.musicAudioSlot.key == entry.Key {
					a.musicAudioSlot.exportMsg = a.tf("music.export_fail", "err", errUnplayable)
					a.musicAudioSlot.exportIsErr = true
				}
			})
			return
		}
		outPath, dlgErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            win,
			Title:             title,
			DefaultPath:       stem + "." + ext,
			CreateDirectories: true,
			Filters: []mygo.FileFilter{{
				Name:       filterName,
				Extensions: []string{ext},
			}},
		})
		if dlgErr != nil {
			a.dispatchUI(func() {
				if a.musicAudioSlot.key == entry.Key {
					a.musicAudioSlot.exportMsg = a.tf("music.export_fail", "err", dlgErr.Error())
					a.musicAudioSlot.exportIsErr = true
				}
			})
			return
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return
		}
		if filepath.Ext(outPath) == "" {
			outPath += "." + ext
		}
		payload, buildErr := buildMusicExportPayload(detail, mode, errDecode, errUnplayable)
		if buildErr != nil {
			a.dispatchUI(func() {
				if a.musicAudioSlot.key == entry.Key {
					a.musicAudioSlot.exportMsg = a.tf("music.export_fail", "err", buildErr.Error())
					a.musicAudioSlot.exportIsErr = true
				}
			})
			return
		}
		writeErr := os.WriteFile(outPath, payload, 0o644)
		a.dispatchUI(func() {
			if writeErr == nil {
				a.revealExportedPath(outPath, true)
			}
			if a.musicAudioSlot.key != entry.Key {
				return
			}
			if writeErr != nil {
				a.musicAudioSlot.exportMsg = a.tf("music.export_fail", "err", writeErr.Error())
				a.musicAudioSlot.exportIsErr = true
				return
			}
			a.musicAudioSlot.exportMsg = a.tf("music.export_success", "path", outPath)
			a.musicAudioSlot.exportIsErr = false
		})
	}()
}

func (a *App) renderMusicView() {
	kitResizer("music-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_music_list"),
		func() { a.renderMusicListPane() },
		func() { a.renderMusicDetailPane() },
	)
}

func (a *App) renderMusicListPane() {
	t := themeOf()
	bgmCount := 0
	orchCount := 0
	if a.status != nil {
		bgmCount = a.status.Stats.TotalBGMs
		orchCount = a.status.Stats.TotalOrchestrions
	}
	totalAll := bgmCount + orchCount

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("music.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					ui.Text(func() string {
						_ = a.rx.searchRev.Get()
						return a.tf("common.items_count", "count", formatInt(a.musicRes.Total))
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasMusicFilter() {
							kitButton("music-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetMusicFilters()
								a.markDirty()
							})
						}
					})
					expOpts := []selectOption[int]{{value: -1, label: a.t("music.exp_all")}}
					if a.status != nil {
						for _, exp := range a.status.MusicExpansions {
							expOpts = append(expOpts, selectOption[int]{value: exp.ID, label: exp.Name})
						}
					}
					kitSelect("music-exp-sel", &a.musicQuery.ExpansionID, expOpts, 128, 180, func() {
						a.musicQuery.Page = 1
						a.refreshMusicList()
						a.markDirty()
					})
				})
			})

			a.renderPageSearchInput("music-search", &a.musicQuery.Q, a.t("search.music_placeholder"), a.t("search.music_label"), func() {
				a.musicQuery.Page = 1
				a.refreshMusicList()
			})

			kindIdx := 0
			switch a.musicQuery.Kind {
			case gamedata.MusicKindBGM:
				kindIdx = 1
			case gamedata.MusicKindOrchestrion:
				kindIdx = 2
			}
			kindLabels := []string{
				a.tf("music.filter_all", "count", formatInt(totalAll)),
				a.t("music.filter_bgm"),
				a.t("music.filter_orch"),
			}
			kitSegmentedTabs("music-kind-tabs", kindIdx, kindLabels, func(next int) {
				switch next {
				case 1:
					a.musicQuery.Kind = gamedata.MusicKindBGM
					a.musicQuery.CategoryID = 0
				case 2:
					a.musicQuery.Kind = gamedata.MusicKindOrchestrion
				default:
					a.musicQuery.Kind = "all"
				}
				a.musicQuery.Page = 1
				a.refreshMusicList()
				a.markDirty()
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
					kitToggleChip("music-usage-only", a.t("music.filter_usage_only"), "", a.musicQuery.WithUsageOnly, nil).OnClick(func() {
						a.musicQuery.WithUsageOnly = !a.musicQuery.WithUsageOnly
						a.musicQuery.Page = 1
						a.refreshMusicList()
						a.markDirty()
					})
					a.renderLatestFilterChip("music-latest-new", a.latestMusicCount(), a.musicQuery.NewOnly, func() {
						a.musicQuery.NewOnly = !a.musicQuery.NewOnly
						a.musicQuery.Page = 1
						a.refreshMusicList()
					})
				})
				if a.musicQuery.Kind != gamedata.MusicKindBGM && a.status != nil && len(a.status.MusicCategories) > 0 {
					catOpts := []selectOption[int]{{value: 0, label: a.t("music.cat_all")}}
					for _, cat := range a.status.MusicCategories {
						catOpts = append(catOpts, selectOption[int]{value: cat.ID, label: cat.Name})
					}
					kitSelect("music-cat-sel", &a.musicQuery.CategoryID, catOpts, 128, 190, func() {
						if a.musicQuery.CategoryID > 0 {
							a.musicQuery.Kind = gamedata.MusicKindOrchestrion
						}
						a.musicQuery.Page = 1
						a.refreshMusicList()
						a.markDirty()
					})
				}
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if len(a.musicRes.Items) == 0 {
					kitEmpty(icoMusic, a.t("music.empty_title"), a.t("music.empty_desc"), func() {
						if a.hasMusicFilter() {
							kitButton("music-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
								a.resetMusicFilters()
								a.markDirty()
							})
						}
					})
				} else {
					var snap musicPlayerSnapshot
					if a.musicPlayer != nil {
						snap = a.musicPlayer.Snapshot()
					}
					ui.ScrollView().Key("music-list-scroll").TrackScroll(a.musicListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
							for _, m := range a.musicRes.Items {
								isSel := m.Key == a.selectedMusicKey
								isPlaying := snap.TrackKey == m.Key && snap.Playing
								fav := a.isFavorite(config.MusicRecordKind(m.Kind), m.ID)
								mk, mid := m.Kind, m.ID
								a.renderMusicListRow("music-row-"+m.Key, m, isSel, isPlaying, fav, &a.scrollMusicListKey).OnClick(func() {
									a.selectMusic(mk, mid)
									a.markDirty()
								})
							}
						})
					})
				}

				a.renderPaginationBar(
					"music-pg",
					a.musicRes.Page,
					a.musicRes.TotalPages,
					&a.musicPageStr,
					func(p int) {
						a.musicQuery.Page = p
						a.refreshMusicList()
					},
				)
			})
		})
	})
}

func (a *App) renderMusicListRow(key string, m gamedata.MusicEntry, isSel, isPlaying, favorited bool, scrollToKey *string) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).
		Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center), s.Cursor(s.CursorPointer)).Style(colorTransition(motionFast))
	row.Style(kitListRowStyle(isSel))

	row.Children(func() {
		if m.ItemIconID > 0 {
			a.drawGameIcon(m.ItemIconID, false, 32, t.radius.md)
		} else {
			icoCol := t.muted
			bg := t.card
			if isSel || isPlaying {
				icoCol = t.primary
				bg = t.accentSoft
			}
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(t.radius.md), s.Background(bg), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoMusic).Style(s.Width(15), s.Height(15), s.TextColor(icoCol))
			})
		}

		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				fw := 500
				if isSel {
					fw = 600
				}
				title := nonEmptyMusicText(m.Title, m.FileStem, fmt.Sprintf("#%d", m.ID))
				ui.Text(title).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.isNewMusic(m.Kind, m.ID) {
						a.drawLatestBadge()
					}
					if favorited {
						ui.Icon(icoStarFill).Style(s.Width(11), s.Height(11), s.TextColor(t.attention))
					}
					if isPlaying {
						renderAudioPlaybackIndicatorKeyed(key+"-playing", true)
					}
					numText(fmt.Sprintf("#%d", m.ID)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				sub := a.formatMusicRowSubtitle(m)
				ui.Text(sub).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				kindLbl := a.t("music.kind_bgm")
				kindCol := t.muted
				if m.Kind == gamedata.MusicKindOrchestrion {
					kindLbl = a.t("music.kind_orch")
					kindCol = t.infoText
				}
				ui.Text(kindLbl).Style(s.FontSize(t.text.micro), s.TextColor(kindCol), s.SingleLine(true), s.NoShrink(true))
			})
		})
	})

	a.attachMusicContextMenu(row, m)
	if scrollToKey != nil && *scrollToKey != "" && m.Key == *scrollToKey {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		*scrollToKey = ""
	}
	return row
}

func (a *App) formatMusicRowSubtitle(m gamedata.MusicEntry) string {
	var parts []string
	if m.ExpansionName != "" {
		parts = append(parts, m.ExpansionName)
	}
	if m.CategoryName != "" {
		parts = append(parts, m.CategoryName)
	}
	if m.UsageSummary != "" {
		parts = append(parts, m.UsageSummary)
	} else if m.ItemName != "" {
		parts = append(parts, m.ItemName)
	} else if m.File != "" {
		parts = append(parts, m.File)
	}
	return strings.Join(parts, " · ")
}

func (a *App) renderMusicDetailPane() {
	targetKey := a.selectedMusicKey
	a.renderMusicDetailWithOpts(musicDetailPaneOpts{
		keyPrefix:      "wb-music",
		entry:          a.musicDetail,
		slot:           &a.musicAudioSlot,
		scroll:         a.musicDetailScroll,
		isStillCurrent: func() bool { return a.selectedMusicKey == targetKey },
		onJumpQuest:    a.inspectQuestFromOtherTab,
	})
}

func (a *App) renderMusicDetailWithOpts(opts musicDetailPaneOpts) {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
		m := opts.entry
		if m == nil {
			kitEmpty(icoMusic, a.t("music.detail_empty_title"), a.t("music.detail_empty_desc"), nil)
			return
		}

		scroll := opts.scroll
		if scroll == nil {
			scroll = a.musicDetailScroll
		}
		slot := opts.slot
		if slot == nil {
			slot = &a.musicAudioSlot
		}

		ui.Row().Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				numText(a.tf("music.id_header", "id", fmt.Sprintf("%d", m.ID))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				if opts.showOpenInMain {
					kitIconButton(opts.keyPrefix+"-open-main", icoExternalLink, a.t("recent.open_in_music"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						a.inspectMusicFromOtherTab(m.Kind, m.ID)
						a.markDirty()
					})
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				a.renderMusicAddToPlaylistButton(opts.keyPrefix, m)
				recKind := config.MusicRecordKind(m.Kind)
				fav := a.isFavorite(recKind, m.ID)
				kitFavoriteToggleButton(opts.keyPrefix+"-fav-btn", a.t("favorites.add_btn"), a.t("favorites.added_btn"), fav).OnClick(func() {
					a.toggleFavorite(recKind, m.ID)
					a.markDirty()
				})
			})
		})

		ui.ScrollView().Key(opts.keyPrefix+"-scroll").TrackScroll(scroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 32, 24)).Children(func() {
				contentCol := ui.Column().Key(opts.keyPrefix+"-content").Style(s.Width(s.Fill), s.MaxWidth(880), s.Gap(18))
				contentW := contentCol.Bounds().W
				contentCol.Children(func() {
					a.ensureSyncMusicQuestsIfHeadless(slot, m)
					a.renderMusicHero(slot, m)
					a.renderMusicPlayerSection(opts.keyPrefix, slot, m, opts.isStillCurrent)
					if m.Kind == gamedata.MusicKindOrchestrion && (m.ItemID > 0 || m.Description != "") {
						a.renderMusicOrchestrionSection(opts.keyPrefix, m)
					}
					a.renderMusicMetadataSection(slot, m)
					a.renderMusicUsagesSection(opts.keyPrefix, slot, m)
					if !m.IsPlaceholder {
						a.renderMusicQuestsSection(opts.keyPrefix, contentW, slot, m, opts.onJumpQuest)
					}
				})
			})
		})
	})
}

func (a *App) renderMusicHero(slot *musicAudioSlot, m *gamedata.MusicEntry) {
	t := themeOf()
	var snap musicPlayerSnapshot
	if a.musicPlayer != nil {
		snap = a.musicPlayer.Snapshot()
	}
	isPlaying := snap.TrackKey == m.Key && snap.Playing

	title := nonEmptyMusicText(m.Title, m.FileStem, fmt.Sprintf("#%d", m.ID))
	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start)).Children(func() {
		if m.ItemIconID > 0 {
			a.drawGameIcon(m.ItemIconID, false, 52, t.radius.xl)
		} else {
			bg := t.tint(1)
			icoCol := t.subdued
			if isPlaying {
				icoCol = t.primary
				bg = t.tint(2)
			}
			ui.Box().Style(s.Width(52), s.Height(52), s.Radius(t.radius.xl), s.Background(bg), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icoMusicFill).Style(s.Width(24), s.Height(24), s.TextColor(icoCol))
			})
		}

		ui.Column().Style(s.Gap(6), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline), s.Wrap(true)).Children(func() {
				ui.Text(title).Style(s.FontSize(t.text.xl), s.FontWeight(600), s.LetterSpacing(-0.3), s.TextColor(t.foreground)).Selectable()
				if a.isNewMusic(m.Kind, m.ID) {
					a.drawLatestBadge()
				}
				numText(fmt.Sprintf("#%d", m.ID)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
			})
			if m.FileStem != "" && m.FileStem != title {
				ui.Text(m.FileStem).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued)).Selectable()
			}
			if secLines := a.secondaryDataLines(title, m.NameJa, m.NameEn); len(secLines) > 0 {
				ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
					for _, sec := range secLines {
						ui.Textf("%s  %s", sec.badge, sec.text).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
					}
				})
			}

			// 内联排版元数据替代多枚彩色胶囊堆叠，胶囊仅保留给异常或特殊状态
			var metaParts []string
			if m.ExpansionName != "" {
				metaParts = append(metaParts, m.ExpansionName)
			}
			if m.CategoryName != "" {
				metaParts = append(metaParts, m.CategoryName)
			}
			if len(m.Usages) > 0 {
				metaParts = append(metaParts, a.tf("music.usage_count", "count", formatInt(len(m.Usages))))
			}
			if slot != nil && !slot.questsLoading && slot.questsKey == m.Key && len(slot.quests) > 0 {
				metaParts = append(metaParts, a.tf("music.quest_count", "count", formatInt(len(slot.quests))))
			}
			if len(metaParts) > 0 || m.IsPlaceholder || !m.FileExists {
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if len(metaParts) > 0 {
						numText(strings.Join(metaParts, " · ")).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
					}
					if m.IsPlaceholder {
						drawPill(a.t("music.audio_placeholder"), pillNeutral)
					} else if !m.FileExists {
						drawPill(a.t("music.audio_missing"), pillWarning)
					}
				})
			}
		})
	})
}

func (a *App) renderMusicPlayerSection(keyPrefix string, slot *musicAudioSlot, m *gamedata.MusicEntry, isStillSelected func() bool) {
	t := themeOf()
	var snap musicPlayerSnapshot
	if a.musicPlayer != nil {
		snap = a.musicPlayer.Snapshot()
	}
	isCurrentTrack := snap.TrackKey == m.Key && snap.HasTrack
	audioReady := slot.detail != nil && slot.key == m.Key
	if isCurrentTrack && snap.Playing {
		slot.seekPos = snap.Position.Seconds()
	}

	drawDetailSection(a.t("music.player_section"), m.File, nil, func() {
		if m.IsPlaceholder {
			kitAlert(toneInfo, a.t("music.audio_placeholder"))
			return
		}
		if !m.FileExists {
			kitAlert(toneWarning, a.t("music.audio_missing"))
			return
		}
		if slot.loading && slot.key == m.Key {
			kitAlert(toneInfo, a.t("music.audio_loading"))
			return
		}
		if slot.err != "" && slot.key == m.Key {
			kitAlert(toneDanger, a.tf("music.audio_error", "err", slot.err))
			return
		}

		kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(12)), toneCard).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					canPlay := !audioReady || slot.detail.Playable
					playLabel := a.t("music.btn_play")
					playIcon := icoPlay
					if isCurrentTrack && snap.Playing {
						playLabel = a.t("music.btn_pause")
						playIcon = icoPause
					} else if isCurrentTrack && snap.Paused {
						playLabel = a.t("music.btn_resume")
					}
					kitButton(keyPrefix+"-play-btn", playLabel, btnOpts{
						variant:  btnDefault,
						size:     btnSizeSm,
						icon:     playIcon,
						disabled: !canPlay,
					}).OnClick(func() {
						a.startMusicSlotPlayback(slot, m, isStillSelected)
						a.markDirty()
					})
					kitButton(keyPrefix+"-stop-btn", a.t("music.btn_stop"), btnOpts{
						variant:  btnOutline,
						size:     btnSizeSm,
						icon:     icoStop,
						disabled: !isCurrentTrack,
					}).OnClick(func() {
						a.stopMusicPlayback()
						slot.seekPos = 0
						a.markDirty()
					})

					loopVar := btnOutline
					loopLabel := a.t("music.loop_off")
					if snap.Loop {
						loopVar = btnSecondary
						loopLabel = a.t("music.loop_on")
					}
					kitButton(keyPrefix+"-loop-btn", loopLabel, btnOpts{
						variant: loopVar,
						size:    btnSizeSm,
						icon:    icoRepeat,
					}).OnClick(func() {
						if a.musicPlayer != nil {
							a.musicPlayer.ToggleLoop()
							nextLoop := a.musicPlayer.Snapshot().Loop
							if a.playlistPlayID != "" {
								if nextLoop {
									a.setPlaylistMode(config.PlaylistModeSingle)
								} else if a.playlistMode == config.PlaylistModeSingle {
									a.setPlaylistMode(config.PlaylistModeLoop)
								}
							} else {
								a.standaloneMusicLoop = nextLoop
							}
						}
						a.markDirty()
					})
					if audioReady && slot.detail.HasLoop {
						drawPill(a.t("music.loop_point_tag"), pillPositive)
					}
				})

				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					isHCA := audioReady && slot.detail.Format == sqpack.ScdFormatHCA && len(slot.detail.HCAData) > 0
					if isHCA {
						kitButton(keyPrefix+"-export-wav", a.t("music.export_wav"), btnOpts{
							variant: btnOutline,
							size:    btnSizeSm,
							icon:    icoDownload,
						}).OnClick(func() {
							a.exportMusicSlotAudioMode(slot, m, musicExportPlayable, isStillSelected)
							a.markDirty()
						})
						kitButton(keyPrefix+"-export-hca", a.t("music.export_hca"), btnOpts{
							variant: btnOutline,
							size:    btnSizeSm,
							icon:    icoDownload,
						}).OnClick(func() {
							a.exportMusicSlotAudioMode(slot, m, musicExportHCA, isStillSelected)
							a.markDirty()
						})
					} else {
						kitButton(keyPrefix+"-export-ogg", a.t("music.export_ogg"), btnOpts{
							variant:  btnOutline,
							size:     btnSizeSm,
							icon:     icoDownload,
							disabled: !audioReady || !slot.detail.Playable,
						}).OnClick(func() {
							a.exportMusicSlotAudioMode(slot, m, musicExportPlayable, isStillSelected)
							a.markDirty()
						})
					}
					kitButton(keyPrefix+"-export-scd", a.t("music.export_scd"), btnOpts{
						variant:  btnOutline,
						size:     btnSizeSm,
						icon:     icoDownload,
						disabled: !audioReady || len(slot.detail.RawSCD) == 0,
					}).OnClick(func() {
						a.exportMusicSlotAudioMode(slot, m, musicExportSCD, isStillSelected)
						a.markDirty()
					})
				})
			})

			if audioReady && !slot.detail.Playable {
				kitInlineNotice(toneInfo, a.tf("music.audio_unsupported", "format", slot.detail.FormatName))
			} else {
				maxSec := 1.0
				if isCurrentTrack && snap.Duration > 0 {
					maxSec = snap.Duration.Seconds()
				} else if audioReady && slot.detail.DurationSec > 0 {
					maxSec = slot.detail.DurationSec
				}
				if slot.seekPos < 0 {
					slot.seekPos = 0
				}
				if slot.seekPos > maxSec {
					slot.seekPos = maxSec
				}

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					durLabel := formatAudioSec(maxSec)
					if !audioReady {
						durLabel = "--:--"
					}
					seekSig := ui.NewSignal(slot.seekPos)
					dragging := false

					ui.Text(func() string {
						return formatAudioSec(seekSig.Get())
					}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.subdued), s.Width(42), s.NoShrink(true))

					seekSlider := ui.SliderBase(seekSig, 0, maxSec).Key(keyPrefix+"-seek-slider").
						Style(s.Grow(1), s.Shrink(1), s.Height(22), s.Padding(0, 8))
					if isCurrentTrack {
						seekSlider.Style(s.Cursor(s.CursorPointer))
					}
					seekSlider.OnPress(func(down bool) {
						dragging = down
					})
					seekSlider.Draw(func(p *ui.Painter, r ui.Rect) {
						trackW := r.W - 16
						if trackW < 1 {
							return
						}
						ratio := float32(seekSig.Peek() / maxSec)
						if ratio < 0 {
							ratio = 0
						}
						if ratio > 1 {
							ratio = 1
						}
						trackY := r.Y + (r.H-4)/2
						p.Fill(ui.Rect{X: r.X + 8, Y: trackY, W: trackW, H: 4}, t.border, 2)
						if ratio > 0 {
							p.Fill(ui.Rect{X: r.X + 8, Y: trackY, W: trackW * ratio, H: 4}, t.primary, 2)
						}
						if isCurrentTrack {
							thumbX := r.X + 8 + trackW*ratio - 6
							p.Fill(ui.Rect{X: thumbX, Y: r.Y + (r.H-12)/2, W: 12, H: 12}, t.primary, 6)
						}
					})
					ui.Effect(func() { seekSig.Get(); seekSlider.Repaint() })
					ui.Watch(a.rx.tickRev.Get, func(_, _ uint64) {
						if dragging || !isCurrentTrack || a.musicPlayer == nil {
							return
						}
						live := a.musicPlayer.Snapshot()
						if live.TrackKey != m.Key || !live.HasTrack {
							return
						}
						pos := min(max(live.Position.Seconds(), 0), maxSec)
						slot.seekPos = pos
						if seekSig.Peek() != pos {
							seekSig.Set(pos)
						}
					})
					seekSlider.OnChange(func() {
						slot.seekPos = seekSig.Peek()
						if isCurrentTrack && a.musicPlayer != nil {
							a.musicPlayer.Seek(time.Duration(slot.seekPos * float64(time.Second)))
						}
					})

					numText(durLabel).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.Width(42), s.TextAlign(s.End), s.NoShrink(true))

					volIco := icoVolume
					volTip := a.t("music.mute")
					if snap.Muted || a.musicVolume <= 0 {
						volIco = icoVolumeMute
						volTip = a.t("music.unmute")
					}
					kitIconButton(keyPrefix+"-mute-btn", volIco, volTip, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
						if a.musicPlayer != nil {
							a.musicPlayer.ToggleMute()
						}
						a.markDirty()
					})
					volSig := a.floatSig(&a.musicVolume)
					volSlider := ui.SliderBase(volSig, 0, 100).Key(keyPrefix+"-vol-slider").
						Style(s.Width(86), s.Height(22), s.Padding(0, 7), s.Cursor(s.CursorPointer))
					volSlider.Draw(func(p *ui.Painter, r ui.Rect) {
						trackW := r.W - 14
						if trackW < 1 {
							return
						}
						effPct := volSig.Peek()
						if snap.Muted {
							effPct = 0
						}
						ratio := float32(effPct / 100.0)
						if ratio < 0 {
							ratio = 0
						}
						if ratio > 1 {
							ratio = 1
						}
						trackY := r.Y + (r.H-4)/2
						p.Fill(ui.Rect{X: r.X + 7, Y: trackY, W: trackW, H: 4}, t.border, 2)
						if ratio > 0 {
							p.Fill(ui.Rect{X: r.X + 7, Y: trackY, W: trackW * ratio, H: 4}, t.primary, 2)
						}
						thumbX := r.X + 7 + trackW*ratio - 5
						p.Fill(ui.Rect{X: thumbX, Y: r.Y + (r.H-10)/2, W: 10, H: 10}, t.primary, 5)
					})
					ui.Effect(func() { volSig.Get(); volSlider.Repaint() })
					volSlider.OnChange(func() {
						a.setMusicVolume(volSig.Peek())
						a.markDirty()
					})
					dispPct := int(a.musicVolume + 0.5)
					if snap.Muted {
						dispPct = 0
					}
					numText(fmt.Sprintf("%d%%", dispPct)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.Width(34), s.TextAlign(s.End), s.NoShrink(true))
				})
			}

			if slot.exportMsg != "" {
				tone := toneSuccess
				if slot.exportIsErr {
					tone = toneDanger
				}
				kitInlineNotice(tone, slot.exportMsg)
			}
		})
	})
}

func (a *App) renderMusicOrchestrionSection(keyPrefix string, m *gamedata.MusicEntry) {
	t := themeOf()
	drawDetailSection(a.t("music.orch_section"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			if m.Description != "" {
				kitBlock(ui.Box().Style(s.Width(s.Fill), s.Padding(10, 14)), toneCard).Children(func() {
					ui.Text(m.Description).Style(s.FontSize(t.text.sm), s.TextColor(t.subdued), s.LineHeight(lineProse)).Selectable()
				})
			}
			if m.ItemID > 0 {
				row := kitLinkSurface(ui.ButtonBase().Key(keyPrefix+"-orch-item").
					Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(10), s.Radius(t.radius.lg), s.Align(s.Center)))
				row.Children(func() {
					a.drawGameIcon(m.ItemIconID, false, 28, t.radius.md)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(a.t("music.orch_roll_item")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
						ui.Text(m.ItemName).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
					})
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Text(a.t("music.orch_open_item")).Style(s.FontSize(t.text.xs), s.TextColor(t.primary))
						ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
					})
				})
				row.OnClick(func() {
					a.inspectItemFromOtherTab(m.ItemID)
				})
			}
		})
	})
}

func (a *App) renderMusicMetadataSection(slot *musicAudioSlot, m *gamedata.MusicEntry) {
	t := themeOf()
	type metaKV struct {
		label string
		val   string
	}
	var kvs []metaKV
	if m.File != "" {
		kvs = append(kvs, metaKV{a.t("music.meta_file"), m.File})
	}
	audio := slot.detail
	if audio != nil && slot.key == m.Key {
		fmtLabel := audio.FormatName
		if audio.OggVersion > 0 && audio.Format == sqpack.ScdFormatOggVorbis {
			fmtLabel = fmt.Sprintf("%s (v%d)", audio.FormatName, audio.OggVersion)
		}
		kvs = append(kvs, metaKV{a.t("music.meta_format"), fmtLabel})
		if audio.SampleRate > 0 && audio.Channels > 0 {
			kvs = append(kvs, metaKV{
				a.t("music.meta_sample_rate"),
				fmt.Sprintf("%s Hz · %s", formatInt(audio.SampleRate), a.formatMusicChannels(audio.Channels)),
			})
		}
		if audio.DurationSec > 0 {
			kvs = append(kvs, metaKV{a.t("music.meta_duration"), formatAudioSec(audio.DurationSec)})
		}
		if audio.FileSize > 0 {
			kvs = append(kvs, metaKV{a.t("music.meta_size"), formatMusicBytes(uint32(audio.FileSize))})
		}
		if audio.HasLoop {
			kvs = append(kvs, metaKV{
				a.t("music.meta_loop_range"),
				fmt.Sprintf("%s ~ %s", formatInt(int(audio.LoopStartSample)), formatInt(int(audio.LoopEndSample))),
			})
		}
	}
	if m.Kind == gamedata.MusicKindBGM && m.Priority > 0 {
		kvs = append(kvs, metaKV{a.t("music.meta_priority"), formatInt(m.Priority)})
	}
	var flags []string
	if m.DisableRestart {
		flags = append(flags, a.t("music.flag_disable_restart"))
	}
	if m.PassEnd {
		flags = append(flags, a.t("music.flag_pass_end"))
	}
	if len(flags) > 0 {
		kvs = append(kvs, metaKV{a.t("music.meta_flags"), strings.Join(flags, " · ")})
	}
	if len(kvs) == 0 {
		return
	}

	drawDetailSection(a.t("music.meta_section"), "", nil, func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, kv := range kvs {
				if i > 0 {
					kitSeparator(false)
				}
				ui.Row().Style(s.Width(s.Fill), s.Padding(8, 2), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text(kv.label).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.NoShrink(true))
					numText(kv.val).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground)).Selectable()
				})
			}
		})
	})
}

func syncMusicFoldState(initKey *string, open *bool, trackKey string, count int) {
	if *initKey != trackKey {
		*initKey = trackKey
		*open = count <= musicAutoCollapseLimit
	}
}

func (a *App) renderMusicMaybeCollapsibleSection(foldKey, title string, itemCount int, open *bool, body func()) {
	if itemCount > musicAutoCollapseLimit {
		drawCollapsibleDetailSection(

			foldKey,
			title,
			"",
			open,
			a.tf("music.collapse_hint_collapsed", "limit", formatInt(musicAutoCollapseLimit)),
			a.t("music.collapse_hint_expanded"),
			a.markContentDirty,
			body,
		)
		return
	}
	drawDetailSection(title, "", nil, body)
}

func (a *App) renderMusicUsagesSection(keyPrefix string, slot *musicAudioSlot, m *gamedata.MusicEntry) {
	t := themeOf()
	countStr := formatInt(len(m.Usages))
	title := a.tf("music.usages_section", "count", countStr)

	renderBody := func() {
		if len(m.Usages) == 0 {
			ui.Text(a.t("music.usages_empty")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.LineHeight(lineProse))
			return
		}

		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, u := range m.Usages {
				if i > 0 {
					kitSeparator(false)
				}
				rowKey := fmt.Sprintf("%s-usage-%s-%d-%d", keyPrefix, u.Kind, u.RefID, i)
				canJumpLeve := u.Kind == "leve" && u.RefID > 0
				canJumpDuty := u.Kind == "duty" && u.RefID > 0 && a.service != nil && a.service.GetDutyDetail(u.RefID) != nil
				canJumpMount := u.Kind == "mount" && u.RefID > 0 && a.service != nil && a.service.GetMountDetail(u.RefID) != nil
				if canJumpLeve || canJumpDuty || canJumpMount {
					btn := ui.ButtonBase().Key(rowKey).
						Style(s.Width(s.Fill), s.Padding(8, 4), s.Gap(8), s.Radius(t.radius.md), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(t.tint(1))), colorTransition(motionFast))
					btn.Children(func() {
						a.renderMusicUsageRowContent(u, true)
					})
					btn.OnClick(func() {
						if canJumpDuty {
							a.inspectDutyFromOtherTab(u.RefID)
						} else if canJumpMount {
							a.inspectMountFromOtherTab(u.RefID)
						} else {
							a.inspectLeveFromOtherTab(u.RefID)
						}
						a.markDirty()
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Padding(8, 4), s.Gap(8), s.Align(s.Center)).Children(func() {
						a.renderMusicUsageRowContent(u, false)
					})
				}
			}
		})
	}

	if slot != nil {
		syncMusicFoldState(&slot.usagesInitKey, &slot.usagesOpen, m.Key, len(m.Usages))
		a.renderMusicMaybeCollapsibleSection(fmt.Sprintf("%s-usages-fold-%s", keyPrefix, m.Key), title, len(m.Usages), &slot.usagesOpen, renderBody)
		return
	}
	drawDetailSection(title, "", nil, renderBody)
}

func (a *App) renderMusicQuestsSection(keyPrefix string, contentW float32, slot *musicAudioSlot, m *gamedata.MusicEntry, onJumpQuest func(int)) {
	t := themeOf()
	loading := slot != nil && slot.questsLoading && slot.questsKey == m.Key
	if loading {
		drawDetailSection(a.t("music.quests_title_loading"), "", nil, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.FontSize(spinnerSizeMd), s.TextColor(t.primary)).Label(a.t("music.quests_loading"))
				ui.Text(a.t("music.quests_loading")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
			})
		})
		return
	}

	var quests []gamedata.MusicQuestRef
	if slot != nil && slot.questsKey == m.Key {
		quests = slot.quests
	}
	title := a.tf("music.quests_section", "count", formatInt(len(quests)))
	renderBody := func() {
		if len(quests) == 0 {
			ui.Text(a.t("music.quests_empty")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.LineHeight(lineProse))
			return
		}

		renderAlignedCardGrid(fmt.Sprintf("%s-mq-grid-%s", keyPrefix, m.Key), contentW, len(quests), 260, 8, 2, func(idx int) {
			qr := quests[idx]
			qTitle := gamedata.CleanQuestTitle(qr.NameCn)
			if qTitle == "" {
				qTitle = fmt.Sprintf("#%d", qr.QuestID)
			}
			btn := kitLinkSurface(ui.ButtonBase().Key(fmt.Sprintf("%s-mq-%d-%d", keyPrefix, qr.QuestID, idx)).
				Label(fmt.Sprintf("%s #%d", qTitle, qr.QuestID)).
				Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.Padding(8, 12), s.Radius(t.radius.lg), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)))
			btn.Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
					if qr.TypeIconID > 0 {
						a.drawGameIcon(qr.TypeIconID, false, 24, t.radius.sm)
					}
					ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
							ui.Text(qTitle).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
							numTextf("#%d", qr.QuestID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
						})
						if sub := a.formatMusicQuestSource(qr); sub != "" {
							numText(sub).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
						}
					})
				})
				ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(t.primary))
			})
			btn.OnClick(func() {
				if onJumpQuest != nil && qr.QuestID > 0 {
					onJumpQuest(qr.QuestID)
					a.markDirty()
				}
			})
		})
	}

	if slot != nil {
		syncMusicFoldState(&slot.questsInitKey, &slot.questsOpen, m.Key, len(quests))
		a.renderMusicMaybeCollapsibleSection(fmt.Sprintf("%s-quests-fold-%s", keyPrefix, m.Key), title, len(quests), &slot.questsOpen, renderBody)
		return
	}
	drawDetailSection(title, "", nil, renderBody)
}

func (a *App) formatMusicQuestSource(q gamedata.MusicQuestRef) string {
	var parts []string
	if q.Level > 0 {
		parts = append(parts, fmt.Sprintf("Lv.%d", q.Level))
	}
	if q.IsMSQ {
		parts = append(parts, a.t("quests.type_msq"))
	} else if q.GenreName != "" {
		parts = append(parts, q.GenreName)
	} else if q.SectionName != "" {
		parts = append(parts, q.SectionName)
	} else if q.IsFeature {
		parts = append(parts, a.t("quests.type_feature"))
	} else if q.IsRepeatable {
		parts = append(parts, a.t("quests.type_repeatable"))
	}
	if len(q.CutsceneNames) == 1 {
		parts = append(parts, a.tf("music.quest_src_cutscene", "name", q.CutsceneNames[0]))
	} else if len(q.CutsceneNames) > 1 {
		parts = append(parts, a.tf("music.quest_src_cutscenes", "name", q.CutsceneNames[0], "count", formatInt(len(q.CutsceneNames))))
	} else if q.ViaScript {
		parts = append(parts, a.t("music.quest_src_script"))
	}
	return strings.Join(parts, " · ")
}

func (a *App) renderMusicUsageRowContent(u gamedata.MusicUsage, jumpable bool) {
	t := themeOf()
	kindLabel, pillK := a.musicUsageKindBadge(u.Kind)
	drawPill(kindLabel, pillK)
	if u.IconID > 0 {
		a.drawGameIcon(u.IconID, false, 20, t.radius.sm)
	}
	ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
		ui.Text(u.Label).Style(s.FontSize(t.text.sm), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1)).Selectable()
		var sub []string
		if u.Role != "" {
			sub = append(sub, u.Role)
		}
		if u.SubLabel != "" {
			sub = append(sub, u.SubLabel)
		}
		if len(sub) > 0 {
			ui.Text(strings.Join(sub, " · ")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Shrink(1))
		}
	})
	if jumpable {
		ui.Icon(icoArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
	} else if u.RefID > 0 {
		numText(fmt.Sprintf("#%d", u.RefID)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.NoShrink(true))
	}
}

func (a *App) musicUsageKindBadge(kind string) (string, pillKind) {
	switch kind {
	case "territory":
		return a.t("music.usage_territory"), pillPositive
	case "duty":
		return a.t("music.usage_duty"), pillWarning
	case "mount":
		return a.t("music.usage_mount"), pillAccent
	case "fate":
		return a.t("music.usage_fate"), pillWarning
	case "gfate":
		return a.t("music.usage_gfate"), pillAccent
	case "wedding":
		return a.t("music.usage_wedding"), pillAccent
	case "leve":
		return a.t("music.usage_leve"), pillNeutral
	case "switch":
		return a.t("music.usage_switch"), pillNeutral
	default:
		return kind, pillNeutral
	}
}

func (a *App) formatMusicChannels(ch int) string {
	switch ch {
	case 1:
		return a.t("music.ch_mono")
	case 2:
		return a.t("music.ch_stereo")
	default:
		return a.tf("music.ch_multi", "ch", strconv.Itoa(ch))
	}
}

func formatAudioSec(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec + 0.5)
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func formatMusicBytes(sz uint32) string {
	switch {
	case sz >= 1024*1024:
		return fmt.Sprintf("%.2f MB", float64(sz)/(1024*1024))
	case sz >= 1024:
		return fmt.Sprintf("%.1f KB", float64(sz)/1024)
	default:
		return fmt.Sprintf("%d B", sz)
	}
}

func nonEmptyMusicText(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
