package uiapp

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	playlistListMinWidth float32 = 264
	playlistListMaxWidth float32 = 420
)

// ---------------------------------------------------------------------------
// 播放列表管理与队列播放控制逻辑
// ---------------------------------------------------------------------------

func (a *App) selectedPlaylist() *config.MusicPlaylist {
	return a.records.FindPlaylist(a.selectedPlaylistID)
}

func (a *App) activePlayingPlaylist() *config.MusicPlaylist {
	return a.records.FindPlaylist(a.playlistPlayID)
}

func (a *App) isPlaylistSessionActive(snap musicPlayerSnapshot) bool {
	if a.playlistPlayID == "" || a.activePlayingPlaylist() == nil {
		return false
	}
	return snap.Active() || a.playlistLoadingKey != ""
}

func (a *App) ensurePlaylistSelection() {
	if len(a.records.Playlists) == 0 {
		a.selectedPlaylistID = ""
		return
	}
	if a.selectedPlaylistID != "" && a.records.FindPlaylist(a.selectedPlaylistID) != nil {
		return
	}
	if a.records.LastVisited.PlaylistID != "" && a.records.FindPlaylist(a.records.LastVisited.PlaylistID) != nil {
		a.selectedPlaylistID = a.records.LastVisited.PlaylistID
		return
	}
	a.selectedPlaylistID = a.records.Playlists[0].ID
}

func (a *App) selectPlaylist(id string) {
	if id == "" || a.records.FindPlaylist(id) == nil {
		return
	}
	if a.selectedPlaylistID != id {
		a.selectedPlaylistID = id
		resetScroll(a.playlistTrackScroll)
		a.playlistConfirmAction = ""
		a.playlistConfirmID = ""
		a.playlistNotice = ""
		a.playlistNoticeIsErr = false
	}
	if a.records.LastVisited.PlaylistID != id {
		a.records.LastVisited.PlaylistID = id
		a.saveRecordsAsync()
	}
}

func (a *App) inspectPlaylistFromMiniPlayer(playlistID string) {
	if playlistID != "" && a.records.FindPlaylist(playlistID) != nil {
		a.selectPlaylist(playlistID)
	} else {
		a.ensurePlaylistSelection()
	}
	a.navigateTab(tabPlaylists)
}

func (a *App) defaultNewPlaylistName() string {
	used := make(map[string]bool, len(a.records.Playlists))
	for _, pl := range a.records.Playlists {
		used[pl.Name] = true
	}
	for i := 1; i <= config.MaxMusicPlaylists+10; i++ {
		cand := a.tf("playlists.default_name", "n", strconv.Itoa(i))
		if !used[cand] {
			return cand
		}
	}
	return a.tf("playlists.default_name", "n", strconv.Itoa(len(a.records.Playlists)+1))
}

func (a *App) createPlaylist(rawName string) *config.MusicPlaylist {
	if len(a.records.Playlists) >= config.MaxMusicPlaylists {
		return nil
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = a.defaultNewPlaylistName()
	}
	pl, ok := a.records.CreatePlaylist(name, time.Now())
	if !ok || pl == nil {
		return nil
	}
	id := pl.ID
	a.selectedPlaylistID = id
	a.records.LastVisited.PlaylistID = id
	resetScroll(a.playlistTrackScroll)
	a.playlistConfirmAction = ""
	a.playlistConfirmID = ""
	a.playlistRenameID = ""
	a.playlistRenameDraft = ""
	a.saveRecordsAsync()
	return a.records.FindPlaylist(id)
}

func (a *App) renamePlaylist(id, rawName string) bool {
	if !a.records.RenamePlaylist(id, rawName) {
		return false
	}
	a.playlistRenameID = ""
	a.playlistRenameDraft = ""
	a.saveRecordsAsync()
	return true
}

func (a *App) movePlaylist(id string, delta int) bool {
	if !a.records.MovePlaylist(id, delta) {
		return false
	}
	a.saveRecordsAsync()
	return true
}

func (a *App) clearPlaylist(id string) bool {
	if !a.records.ClearPlaylist(id) {
		return false
	}
	a.playlistConfirmAction = ""
	a.playlistConfirmID = ""
	a.playlistNotice = ""
	a.playlistNoticeIsErr = false
	if a.playlistPlayID == id {
		a.stopMusicPlayback()
	}
	a.saveRecordsAsync()
	return true
}

func (a *App) deletePlaylist(id string) bool {
	idx := -1
	for i := range a.records.Playlists {
		if a.records.Playlists[i].ID == id {
			idx = i
			break
		}
	}
	if !a.records.DeletePlaylist(id) {
		return false
	}
	a.playlistConfirmAction = ""
	a.playlistConfirmID = ""
	if a.playlistRenameID == id {
		a.playlistRenameID = ""
		a.playlistRenameDraft = ""
	}
	if a.playlistPlayID == id {
		a.stopMusicPlayback()
	}
	if a.selectedPlaylistID == id {
		if len(a.records.Playlists) == 0 {
			a.selectedPlaylistID = ""
		} else if idx >= len(a.records.Playlists) {
			a.selectedPlaylistID = a.records.Playlists[len(a.records.Playlists)-1].ID
		} else {
			a.selectedPlaylistID = a.records.Playlists[idx].ID
		}
		a.records.LastVisited.PlaylistID = a.selectedPlaylistID
	}
	a.saveRecordsAsync()
	return true
}

func (a *App) toggleTrackInPlaylist(playlistID string, kind config.RecordKind, trackID int) (added bool, changed bool) {
	added, changed = a.records.ToggleTrackInPlaylist(playlistID, kind, trackID)
	if !changed {
		return added, false
	}
	a.syncActivePlaylistAfterTrackEdit(playlistID)
	a.saveRecordsAsync()
	return added, true
}

func (a *App) removeTrackFromPlaylist(playlistID string, kind config.RecordKind, trackID int) bool {
	if !a.records.RemoveTrackFromPlaylist(playlistID, kind, trackID) {
		return false
	}
	a.syncActivePlaylistAfterTrackEdit(playlistID)
	a.saveRecordsAsync()
	return true
}

func (a *App) movePlaylistTrack(playlistID string, index, delta int) bool {
	if !a.records.MovePlaylistTrack(playlistID, index, delta) {
		return false
	}
	if a.playlistPlayID == playlistID {
		target := index + delta
		switch a.playlistPlayIdx {
		case index:
			a.playlistPlayIdx = target
		case target:
			a.playlistPlayIdx = index
		}
		for i, v := range a.playlistShuffleOrder {
			if v == index {
				a.playlistShuffleOrder[i] = target
			} else if v == target {
				a.playlistShuffleOrder[i] = index
			}
		}
	}
	a.saveRecordsAsync()
	return true
}

// syncActivePlaylistAfterTrackEdit 在正在播放的列表增删曲目后同步当前播放索引与随机队列。
func (a *App) syncActivePlaylistAfterTrackEdit(playlistID string) {
	if a.playlistPlayID != playlistID {
		return
	}
	pl := a.records.FindPlaylist(playlistID)
	if pl == nil || len(pl.Tracks) == 0 {
		a.stopMusicPlayback()
		return
	}
	curKey := a.playlistLoadingKey
	if curKey == "" && a.musicPlayer != nil {
		curKey = a.musicPlayer.Snapshot().TrackKey
	}
	foundIdx := -1
	for i, tr := range pl.Tracks {
		if musicRefKey(tr) == curKey {
			foundIdx = i
			break
		}
	}
	if foundIdx >= 0 {
		a.playlistPlayIdx = foundIdx
	} else if a.playlistPlayIdx >= len(pl.Tracks) {
		a.playlistPlayIdx = len(pl.Tracks) - 1
	}
	if a.playlistMode == config.PlaylistModeShuffle {
		a.rebuildPlaylistShuffleOrder(len(pl.Tracks), a.playlistPlayIdx)
	}
}

func musicRefKey(ref config.RecordRef) string {
	return config.MusicKindOfRecord(ref.Kind) + ":" + strconv.Itoa(ref.ID)
}

func (a *App) clearActivePlaylistSession(restoreLoop bool) {
	a.playlistLoadSeq++
	a.playlistPlayID = ""
	a.playlistPlayIdx = -1
	a.playlistShuffleOrder = nil
	a.playlistShufflePos = 0
	a.playlistLoadingKey = ""
	a.playlistLoadingTitle = ""
	if restoreLoop && a.musicPlayer != nil {
		a.musicPlayer.SetLoop(a.standaloneMusicLoop)
	}
}

func (a *App) setPlaylistMode(mode config.PlaylistPlayMode) {
	norm := config.NormalizePlaylistPlayMode(mode)
	changed := a.playlistMode != norm || a.records.PlaylistMode != norm
	a.playlistMode = norm
	a.records.PlaylistMode = norm
	if changed {
		a.saveRecordsAsync()
	}
	if a.playlistPlayID != "" {
		if a.musicPlayer != nil {
			a.musicPlayer.SetLoop(norm == config.PlaylistModeSingle)
		}
		if norm == config.PlaylistModeShuffle {
			if pl := a.activePlayingPlaylist(); pl != nil && len(pl.Tracks) > 0 {
				a.rebuildPlaylistShuffleOrder(len(pl.Tracks), a.playlistPlayIdx)
			}
		}
	}
}

func (a *App) cyclePlaylistMode() {
	switch a.playlistMode {
	case config.PlaylistModeLoop:
		a.setPlaylistMode(config.PlaylistModeShuffle)
	case config.PlaylistModeShuffle:
		a.setPlaylistMode(config.PlaylistModeSingle)
	default:
		a.setPlaylistMode(config.PlaylistModeLoop)
	}
}

func (a *App) playlistModeLabel(mode config.PlaylistPlayMode) string {
	switch config.NormalizePlaylistPlayMode(mode) {
	case config.PlaylistModeShuffle:
		return a.t("playlists.mode_shuffle")
	case config.PlaylistModeSingle:
		return a.t("playlists.mode_single")
	default:
		return a.t("playlists.mode_loop")
	}
}

func playlistModeIcon(mode config.PlaylistPlayMode) *ui.SVG {
	switch config.NormalizePlaylistPlayMode(mode) {
	case config.PlaylistModeShuffle:
		return icoShuffle
	case config.PlaylistModeSingle:
		return icoRepeatOne
	default:
		return icoRepeat
	}
}

// rebuildPlaylistShuffleOrder 构建覆盖全部曲目的随机排列；若指定 anchorIdx，则将其置首以避免紧接着重复。
func (a *App) rebuildPlaylistShuffleOrder(count, anchorIdx int) {
	if count <= 0 {
		a.playlistShuffleOrder = nil
		a.playlistShufflePos = 0
		return
	}
	order := make([]int, 0, count)
	if anchorIdx >= 0 && anchorIdx < count {
		order = append(order, anchorIdx)
		rest := make([]int, 0, count-1)
		for i := range count {
			if i != anchorIdx {
				rest = append(rest, i)
			}
		}
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		order = append(order, rest...)
	} else {
		for i := range count {
			order = append(order, i)
		}
		rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	a.playlistShuffleOrder = order
	a.playlistShufflePos = 0
}

// playPlaylistAll 从指定播放列表开始播放全部歌曲（随机模式下随机选首曲）。
func (a *App) playPlaylistAll(playlistID string) {
	pl := a.records.FindPlaylist(playlistID)
	if pl == nil || len(pl.Tracks) == 0 {
		return
	}
	a.playlistNotice = ""
	a.playlistNoticeIsErr = false
	a.playlistPlayID = pl.ID
	if a.musicPlayer != nil {
		a.musicPlayer.SetLoop(a.playlistMode == config.PlaylistModeSingle)
	}
	startIdx := 0
	if a.playlistMode == config.PlaylistModeShuffle {
		a.rebuildPlaylistShuffleOrder(len(pl.Tracks), -1)
		startIdx = a.playlistShuffleOrder[0]
	}
	a.loadAndPlayPlaylistTrack(pl.ID, startIdx, 1, 0)
}

// playPlaylistTrackAt 播放指定播放列表中第 idx 首曲目。
func (a *App) playPlaylistTrackAt(playlistID string, idx int) {
	pl := a.records.FindPlaylist(playlistID)
	if pl == nil || idx < 0 || idx >= len(pl.Tracks) {
		return
	}
	a.playlistNotice = ""
	a.playlistNoticeIsErr = false

	// 若点中正在播放或已暂停的同一首，直接切换播放/暂停
	if a.musicPlayer != nil && a.playlistPlayID == pl.ID && a.playlistPlayIdx == idx && a.playlistLoadingKey == "" {
		snap := a.musicPlayer.Snapshot()
		if snap.TrackKey == musicRefKey(pl.Tracks[idx]) && snap.HasTrack {
			a.musicPlayer.TogglePlayPause(a.win)
			return
		}
	}

	a.playlistPlayID = pl.ID
	if a.musicPlayer != nil {
		a.musicPlayer.SetLoop(a.playlistMode == config.PlaylistModeSingle)
	}
	if a.playlistMode == config.PlaylistModeShuffle {
		a.rebuildPlaylistShuffleOrder(len(pl.Tracks), idx)
	}
	a.loadAndPlayPlaylistTrack(pl.ID, idx, 1, 0)
}

// playPlaylistStep 按当前播放模式前进 (+1) 或后退 (-1) 切歌。
func (a *App) playPlaylistStep(delta int) {
	if delta == 0 {
		return
	}
	pl := a.activePlayingPlaylist()
	if pl == nil {
		pl = a.selectedPlaylist()
	}
	if pl == nil || len(pl.Tracks) == 0 {
		return
	}
	a.playlistNotice = ""
	a.playlistNoticeIsErr = false
	a.playlistPlayID = pl.ID
	if a.musicPlayer != nil {
		a.musicPlayer.SetLoop(a.playlistMode == config.PlaylistModeSingle)
	}

	n := len(pl.Tracks)
	var nextIdx int
	if a.playlistMode == config.PlaylistModeShuffle {
		if len(a.playlistShuffleOrder) != n {
			a.rebuildPlaylistShuffleOrder(n, a.playlistPlayIdx)
		}
		if delta > 0 {
			if a.playlistShufflePos+1 < len(a.playlistShuffleOrder) {
				a.playlistShufflePos++
				nextIdx = a.playlistShuffleOrder[a.playlistShufflePos]
			} else {
				// 一轮随机播放结束后重新洗牌，并在多首曲目时避免新轮首曲与刚播完的曲目重复
				prevIdx := a.playlistPlayIdx
				a.rebuildPlaylistShuffleOrder(n, -1)
				if n > 1 && a.playlistShuffleOrder[0] == prevIdx {
					a.playlistShuffleOrder[0], a.playlistShuffleOrder[1] = a.playlistShuffleOrder[1], a.playlistShuffleOrder[0]
				}
				nextIdx = a.playlistShuffleOrder[0]
			}
		} else {
			a.playlistShufflePos = (a.playlistShufflePos - 1 + len(a.playlistShuffleOrder)) % len(a.playlistShuffleOrder)
			nextIdx = a.playlistShuffleOrder[a.playlistShufflePos]
		}
	} else {
		cur := a.playlistPlayIdx
		if cur < 0 || cur >= n {
			if delta > 0 {
				nextIdx = 0
			} else {
				nextIdx = n - 1
			}
		} else {
			nextIdx = (cur + delta + n) % n
		}
	}
	stepDir := 1
	if delta < 0 {
		stepDir = -1
	}
	a.loadAndPlayPlaylistTrack(pl.ID, nextIdx, stepDir, 0)
}

func (a *App) playPlaylistNext() {
	a.playPlaylistStep(1)
}

func (a *App) playPlaylistPrev() {
	a.playPlaylistStep(-1)
}

// handlePlaylistTrackEnded 响应非循环曲目自然播放结束，自动按列表循环/随机模式切下一首。
func (a *App) handlePlaylistTrackEnded(endedTrackKey string) {
	if a.playlistPlayID == "" || a.playlistMode == config.PlaylistModeSingle {
		return
	}
	pl := a.activePlayingPlaylist()
	if pl == nil || len(pl.Tracks) == 0 {
		a.clearActivePlaylistSession(true)
		return
	}
	// 仅在结束曲目仍与当前队列位置一致时自动推进
	if a.playlistPlayIdx >= 0 && a.playlistPlayIdx < len(pl.Tracks) {
		if musicRefKey(pl.Tracks[a.playlistPlayIdx]) != endedTrackKey {
			return
		}
	}
	a.playPlaylistNext()
}

func (a *App) resolvePlaylistTrackEntry(ref config.RecordRef) *gamedata.MusicEntry {
	if a.service == nil || ref.ID <= 0 || !config.IsMusicRecordKind(ref.Kind) {
		return nil
	}
	return a.service.GetMusicDetail(config.MusicKindOfRecord(ref.Kind), ref.ID)
}

func (a *App) loadAndPlayPlaylistTrack(playlistID string, idx, stepDir, skipped int) {
	pl := a.records.FindPlaylist(playlistID)
	if pl == nil || len(pl.Tracks) == 0 {
		a.clearActivePlaylistSession(true)
		return
	}
	n := len(pl.Tracks)
	idx = ((idx % n) + n) % n

	ref := pl.Tracks[idx]
	entry := a.resolvePlaylistTrackEntry(ref)
	trackKey := musicRefKey(ref)
	trackTitle := a.tf("playlists.track_missing", "id", strconv.Itoa(ref.ID))
	if entry != nil {
		trackTitle = nonEmptyMusicText(entry.Title, entry.FileStem, fmt.Sprintf("#%d", entry.ID))
	}

	skipOrStop := func(errTitle string) {
		if skipped+1 < n {
			a.playlistNotice = a.tf("playlists.err_track_unplayable", "title", errTitle)
			a.playlistNoticeIsErr = false
			a.playlistPlayIdx = idx
			if a.playlistMode == config.PlaylistModeShuffle && len(a.playlistShuffleOrder) == n {
				a.playlistShufflePos = (a.playlistShufflePos + stepDir + n) % n
				a.loadAndPlayPlaylistTrack(playlistID, a.playlistShuffleOrder[a.playlistShufflePos], stepDir, skipped+1)
				return
			}
			a.loadAndPlayPlaylistTrack(playlistID, idx+stepDir, stepDir, skipped+1)
			return
		}
		a.clearActivePlaylistSession(true)
		if a.musicPlayer != nil {
			a.musicPlayer.Stop(a.win)
		}
		a.playlistNotice = a.t("playlists.err_no_playable")
		a.playlistNoticeIsErr = true
	}

	if entry == nil || entry.IsPlaceholder || !entry.FileExists || a.service == nil || a.musicPlayer == nil {
		skipOrStop(trackTitle)
		return
	}

	a.playlistLoadSeq++
	seq := a.playlistLoadSeq
	a.playlistPlayID = playlistID
	a.playlistPlayIdx = idx
	a.playlistLoadingKey = trackKey
	a.playlistLoadingTitle = trackTitle
	a.playlistSeekPos = 0

	// 同步随机队列游标，确保手动点击任意行后上/下一首连续准确
	if a.playlistMode == config.PlaylistModeShuffle {
		for p, v := range a.playlistShuffleOrder {
			if v == idx {
				a.playlistShufflePos = p
				break
			}
		}
	}

	if a.playlistPlayTestHook != nil {
		a.playlistLoadingKey = ""
		a.playlistLoadingTitle = ""
		a.musicPlayer.SetLoop(a.playlistMode == config.PlaylistModeSingle)
		if a.playlistPlayTestHook(trackKey) {
			a.playlistSeekPos = 0
			return
		}
		skipOrStop(trackTitle)
		return
	}

	// 若主音乐页或收藏/最近详情页已解码同一曲目，直接复用避免重复读盘
	if cached := a.findCachedMusicAudioDetail(trackKey); cached != nil && cached.Playable {
		a.finishPlaylistTrackLoad(seq, playlistID, idx, stepDir, skipped, trackKey, trackTitle, cached, nil)
		return
	}

	svc := a.service
	kind := entry.Kind
	id := entry.ID

	if a.win == nil {
		detail, err := svc.LoadMusicAudio(kind, id)
		a.finishPlaylistTrackLoad(seq, playlistID, idx, stepDir, skipped, trackKey, trackTitle, detail, err)
		return
	}

	go func() {
		detail, err := svc.LoadMusicAudio(kind, id)
		a.dispatchUI(func() {
			a.finishPlaylistTrackLoad(seq, playlistID, idx, stepDir, skipped, trackKey, trackTitle, detail, err)
		})
	}()
}

func (a *App) findCachedMusicAudioDetail(trackKey string) *gamedata.MusicAudioDetail {
	for _, slot := range []*musicAudioSlot{&a.musicAudioSlot, &a.recentMusicAudioSlot, &a.favMusicAudioSlot} {
		if slot != nil && slot.key == trackKey && slot.detail != nil {
			return slot.detail
		}
	}
	return nil
}

func (a *App) finishPlaylistTrackLoad(
	seq uint64,
	playlistID string,
	idx, stepDir, skipped int,
	trackKey, trackTitle string,
	detail *gamedata.MusicAudioDetail,
	loadErr error,
) {
	if a.playlistLoadSeq != seq || a.playlistPlayID != playlistID {
		return
	}
	a.playlistLoadingKey = ""
	a.playlistLoadingTitle = ""

	pl := a.records.FindPlaylist(playlistID)
	if pl == nil || len(pl.Tracks) == 0 {
		a.clearActivePlaylistSession(true)
		return
	}
	n := len(pl.Tracks)

	if loadErr != nil || detail == nil || !detail.Playable {
		if skipped+1 < n {
			a.playlistNotice = a.tf("playlists.err_track_unplayable", "title", trackTitle)
			a.playlistNoticeIsErr = false
			if a.playlistMode == config.PlaylistModeShuffle && len(a.playlistShuffleOrder) == n {
				a.playlistShufflePos = (a.playlistShufflePos + stepDir + n) % n
				a.loadAndPlayPlaylistTrack(playlistID, a.playlistShuffleOrder[a.playlistShufflePos], stepDir, skipped+1)
				return
			}
			a.loadAndPlayPlaylistTrack(playlistID, idx+stepDir, stepDir, skipped+1)
			return
		}
		a.clearActivePlaylistSession(true)
		if a.musicPlayer != nil {
			a.musicPlayer.Stop(a.win)
		}
		a.playlistNotice = a.t("playlists.err_no_playable")
		a.playlistNoticeIsErr = true
		return
	}

	a.musicPlayer.SetLoop(a.playlistMode == config.PlaylistModeSingle)
	if err := a.musicPlayer.PlayDetail(trackKey, detail, a.win); err != nil {
		a.playlistNotice = a.formatAudioPlayError(err)
		a.playlistNoticeIsErr = true
		return
	}
	a.playlistSeekPos = 0
}

// ---------------------------------------------------------------------------
// 音乐详情页顶栏「加入播放列表」按钮与浮层（复用于音乐/最近/收藏页）
// ---------------------------------------------------------------------------

func (a *App) renderMusicAddToPlaylistButton(keyPrefix string, m *gamedata.MusicEntry) {
	if m == nil {
		return
	}
	t := themeOf()
	recKind := config.MusicRecordKind(m.Kind)
	inCount := a.records.PlaylistsContainingTrack(recKind, m.ID)
	disabled := m.IsPlaceholder || !m.FileExists

	popKey := keyPrefix + ":" + m.Key
	popOpen := a.musicAddPlaylistPopOpen && a.musicAddPlaylistPopKey == popKey

	lbl := a.t("music.add_to_playlist")
	if inCount > 0 {
		lbl = a.tf("music.in_playlists", "count", strconv.Itoa(inCount))
	}

	btn := ui.ButtonBase().Key(keyPrefix+"-add-playlist-btn").Label(lbl).Group().Style(
		s.Height(28), s.Padding(0, 10, 0, 10), s.Radius(t.radius.md), s.Gap(5),
		s.Justify(s.Center), s.Align(s.Center), s.FontSize(t.text.xs), s.FontWeight(500),
		s.Cursor(s.CursorPointer), colorTransition(motionFast),
	).Disabled(disabled).DimDisabled(false)

	fg := t.foreground
	icoCol := t.muted

	if inCount > 0 && !disabled {
		bg := t.accentSoft
		fg = t.infoText
		icoCol = t.primary
		btn.Style(
			s.Background(bg),
			s.BorderWidth(hairline), s.BorderColor(t.accentBorder),
			s.Hover(s.Background(bg.Mix(t.primary, 0.08))),
			s.Pressed(s.Background(bg.Mix(t.primary, 0.14))),
		)
	} else {
		bg := t.background
		if disabled {
			fg = t.idle
			icoCol = t.idle
		} else if popOpen {
			bg = t.hover
			icoCol = t.primary
		}
		btn.Style(s.Background(bg), s.BorderWidth(strokeWidth), s.BorderColor(t.input))
		if !disabled {
			btn.Style(
				s.Hover(s.Background(t.hover)),
				s.Pressed(s.Background(t.hover.Mix(t.foreground, 0.05))),
			)
		}
	}

	if disabled {
		kitTooltip(btn, a.t("music.add_playlist_disabled"))
	}
	btn.Children(func() {
		ic := ui.Icon(icoPlaylistAdd).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(icoCol))
		if !(inCount > 0) && !disabled && !popOpen {
			ic.Style(s.GroupHover(s.TextColor(t.primary)))
		}
		ui.Text(lbl).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(fg), s.SingleLine(true))
	})

	btn.OnClick(func() {
		if !disabled {
			if popOpen {
				a.musicAddPlaylistPopOpen = false
				a.musicAddPlaylistPopKey = ""
			} else {
				a.musicAddPlaylistPopOpen = true
				a.musicAddPlaylistPopKey = popKey
				a.musicAddPlaylistDraft = ""
			}
			a.markDirty()
		}
	})

	if disabled {
		return
	}

	popSig := ui.NewSignal(popOpen)
	ui.Watch(popSig.Get, func(v, _ bool) {
		if !v && a.musicAddPlaylistPopOpen && a.musicAddPlaylistPopKey == popKey {
			a.musicAddPlaylistPopOpen = false
			a.musicAddPlaylistPopKey = ""
		}
	})
	ui.PopoverBase(btn, popSig, func(panel ui.Element) {
		applyOverlaySurface(panel.Style(s.Width(268), s.Padding(10), s.Radius(t.radius.xl)), shadowOverlay)

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Padding(0, 2)).Children(func() {
				ui.Text(a.t("music.playlist_popover_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				numText(a.tf("music.playlist_popover_limit",
					"count", strconv.Itoa(len(a.records.Playlists)),
					"max", strconv.Itoa(config.MaxMusicPlaylists),
				)).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			})

			if len(a.records.Playlists) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(8, 6), s.Radius(t.radius.md), s.Background(t.card)).Children(func() {
					ui.Text(a.t("music.playlist_popover_empty")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.LineHeight(lineProse))
				})
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for _, pl := range a.records.Playlists {
						inPl := a.records.HasTrackInPlaylist(pl.ID, recKind, m.ID)
						row := ui.ButtonBase().Key(keyPrefix+"-pl-opt-"+pl.ID).Label(pl.Name).Style(
							s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Radius(t.radius.md),
							s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8),
							s.Cursor(s.CursorPointer), colorTransition(motionFast),
						)
						if inPl {
							row.Style(s.Background(t.accentSoft))
						} else {
							row.Style(s.Hover(s.Background(t.tint(1.25))))
						}
						row.Children(func() {
							ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
								box := ui.Box().Style(s.Width(15), s.Height(15), s.Radius(t.radius.sm), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
								if inPl {
									box.Style(s.Background(t.primary))
									box.Children(func() {
										ui.Icon(icoCheck).Style(s.Width(10), s.Height(10), s.TextColor(t.primaryText))
									})
								} else {
									box.Style(s.BorderWidth(strokeWidth), s.BorderColor(t.input), s.Background(t.background))
								}
								fw := 400
								if inPl {
									fw = 500
								}
								ui.Text(pl.Name).Style(s.FontSize(t.text.xs), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
							})
							cntLbl := a.t("playlists.track_count_empty")
							if len(pl.Tracks) > 0 {
								cntLbl = a.tf("playlists.track_count", "count", formatInt(len(pl.Tracks)))
							}
							numText(cntLbl).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
						})
						plID := pl.ID
						row.OnClick(func() {
							a.toggleTrackInPlaylist(plID, recKind, m.ID)
							a.markDirty()
						})
					}
				})
			}

			kitSeparator(false)

			if len(a.records.Playlists) < config.MaxMusicPlaylists {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Grow(1), s.Shrink(1)).Children(func() {
						inp := kitInput(keyPrefix+"-pl-quick-name", &a.musicAddPlaylistDraft, kitInputOpts{
							placeholder: a.t("music.playlist_quick_placeholder"),
							label:       a.t("music.playlist_quick_placeholder"),
							size:        btnSizeXs,
							clearable:   true,
							sig:         a.strSig(&a.musicAddPlaylistDraft),
						})
						inp.OnSubmit(func() {
							if pl := a.createPlaylist(a.musicAddPlaylistDraft); pl != nil {
								a.toggleTrackInPlaylist(pl.ID, recKind, m.ID)
								a.musicAddPlaylistDraft = ""
								a.markDirty()
							}
						})
					})
					kitButton(keyPrefix+"-pl-quick-add", a.t("music.playlist_quick_create"), btnOpts{
						variant: btnDefault,
						size:    btnSizeXs,
					}).OnClick(func() {
						if pl := a.createPlaylist(a.musicAddPlaylistDraft); pl != nil {
							a.toggleTrackInPlaylist(pl.ID, recKind, m.ID)
							a.musicAddPlaylistDraft = ""
						}
						a.markDirty()
					})
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(a.tf("music.playlist_limit_reached", "max", strconv.Itoa(config.MaxMusicPlaylists))).
						Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					kitButton(keyPrefix+"-pl-manage", a.t("music.playlist_manage_link"), btnOpts{
						variant: btnGhost,
						size:    btnSizeXs,
					}).OnClick(func() {
						a.musicAddPlaylistPopOpen = false
						a.musicAddPlaylistPopKey = ""
						a.navigateTab(tabPlaylists)
						a.markDirty()
					})
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
}

// ---------------------------------------------------------------------------
// 「工具 / 列表播放」双栏工作台视图
// ---------------------------------------------------------------------------

func (a *App) renderPlaylistsView() {
	a.ensurePlaylistSelection()
	kitResizer("playlists-split", &a.playlistListW, playlistListMinWidth, playlistListMaxWidth, 8, a.t("shell.resize_playlist_list"),
		func() { a.renderPlaylistListPane() },
		func() { a.renderPlaylistDetailPane() },
	)
}

func (a *App) renderPlaylistListPane() {
	t := themeOf()
	count := len(a.records.Playlists)
	atLimit := count >= config.MaxMusicPlaylists

	var snap musicPlayerSnapshot
	if a.musicPlayer != nil {
		snap = a.musicPlayer.Snapshot()
	}

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 顶部标题与新建按钮
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
					ui.Text(a.t("playlists.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					numText(a.tf("playlists.count_limit",
						"count", strconv.Itoa(count),
						"max", strconv.Itoa(config.MaxMusicPlaylists),
					)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				})

				kitButton("pl-new-btn", a.t("playlists.new_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					icon:     icoPlus,
					disabled: atLimit,
				}).OnClick(func() {
					a.playlistCreateOpen = !a.playlistCreateOpen
					if a.playlistCreateOpen {
						a.playlistCreateDraft = ""
					}
					a.markDirty()
				})
			})

			if a.playlistCreateOpen && !atLimit {
				kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(8)), toneCard).Children(func() {
					inp := kitInput("pl-create-input", &a.playlistCreateDraft, kitInputOpts{
						placeholder: a.t("playlists.new_placeholder"),
						label:       a.t("playlists.new_title"),
						size:        btnSizeSm,
						clearable:   true,
						sig:         a.strSig(&a.playlistCreateDraft),
					})
					inp.OnSubmit(func() {
						if a.createPlaylist(a.playlistCreateDraft) != nil {
							a.playlistCreateOpen = false
							a.playlistCreateDraft = ""
							a.markDirty()
						}
					})
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(6)).Children(func() {
						kitButton("pl-create-cancel", a.t("common.cancel"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
							a.playlistCreateOpen = false
							a.playlistCreateDraft = ""
							a.markDirty()
						})
						kitButton("pl-create-submit", a.t("playlists.create_confirm"), btnOpts{variant: btnDefault, size: btnSizeXs}).OnClick(func() {
							if a.createPlaylist(a.playlistCreateDraft) != nil {
								a.playlistCreateOpen = false
								a.playlistCreateDraft = ""
							}
							a.markDirty()
						})
					})
				})
			}
		})

		if count == 0 {
			kitEmpty(icoPlaylist, a.t("playlists.empty_list_title"), a.t("playlists.empty_list_desc"), func() {
				kitButton("pl-empty-create", a.t("playlists.new_title"), btnOpts{variant: btnDefault, size: btnSizeSm, icon: icoPlus}).OnClick(func() {
					a.playlistCreateOpen = true
					a.playlistCreateDraft = ""
					a.markDirty()
				})
			})
			return
		}

		// 播放列表条目（支持点击选中、上下排序、重命名、删除）
		ui.ScrollView().Key("pl-list-scroll").TrackScroll(a.playlistListScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(4)).Children(func() {
				playlists := append([]config.MusicPlaylist(nil), a.records.Playlists...)
				for i, pl := range playlists {
					a.renderPlaylistSidebarRow(pl, i, len(playlists), snap)
				}
			})
		})

		if atLimit {
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				ui.Text(a.tf("playlists.limit_tip", "max", strconv.Itoa(config.MaxMusicPlaylists))).
					Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			})
		}
	})
}

func (a *App) renderPlaylistSidebarRow(pl config.MusicPlaylist, idx, total int, snap musicPlayerSnapshot) {
	t := themeOf()
	isSel := pl.ID == a.selectedPlaylistID
	isPlayingPl := a.playlistPlayID == pl.ID && (snap.Playing || a.playlistLoadingKey != "")

	rowWrap := ui.Row().Key("pl-row-wrap-"+pl.ID).Style(
		s.Width(s.Fill), s.Padding(6, 8), s.Gap(6), s.Radius(t.radius.lg), s.Align(s.Center),
		colorTransition(motionFast), kitListRowStyle(isSel),
	)

	rowWrap.Children(func() {
		// 左侧主点击区（图标 + 列表名 + 曲目数）
		selBtn := ui.ButtonBase().Key("pl-row-"+pl.ID).Label(pl.Name).
			Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(9), s.Align(s.Center), s.Cursor(s.CursorPointer))
		selBtn.Children(func() {
			icoCol := t.muted
			bg := t.card
			if isSel || isPlayingPl {
				icoCol = t.primary
				bg = t.accentSoft
			}
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(t.radius.md), s.Background(bg), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				if isPlayingPl {
					renderAudioPlaybackIndicatorKeyed("pl-row-ind-"+pl.ID, true)
				} else {
					ui.Icon(icoPlaylist).Style(s.Width(15), s.Height(15), s.TextColor(icoCol))
				}
			})

			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
					fw := 500
					if isSel {
						fw = 600
					}
					ui.Text(pl.Name).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					if isPlayingPl {
						drawPill(a.t("playlists.now_playing_tag"), pillAccent)
					}
				})
				cntText := a.t("playlists.track_count_empty")
				if len(pl.Tracks) > 0 {
					cntText = a.tf("playlists.track_count", "count", formatInt(len(pl.Tracks)))
				}
				numText(cntText).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			})
		})
		selBtn.OnClick(func() {
			a.selectPlaylist(pl.ID)
			a.markContentDirty()
		})

		// 右侧排序与快捷操作按钮（上移 / 下移）
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			kitIconButton("pl-up-"+pl.ID, icoArrowUp, a.tf("playlists.move_up_a11y", "name", pl.Name), btnOpts{
				variant:  btnGhost,
				size:     btnSizeXs,
				disabled: idx <= 0,
			}).OnClick(func() {
				a.movePlaylist(pl.ID, -1)
				a.markDirty()
			})
			kitIconButton("pl-down-"+pl.ID, icoArrowDown, a.tf("playlists.move_down_a11y", "name", pl.Name), btnOpts{
				variant:  btnGhost,
				size:     btnSizeXs,
				disabled: idx >= total-1,
			}).OnClick(func() {
				a.movePlaylist(pl.ID, 1)
				a.markDirty()
			})
		})
	})
}

func (a *App) renderPlaylistDetailPane() {
	t := themeOf()
	kitPanel(a.panelRadius()).Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
		pl := a.selectedPlaylist()
		if pl == nil {
			kitEmpty(icoPlaylist, a.t("playlists.empty_select_title"), a.t("playlists.empty_select_desc"), func() {
				if len(a.records.Playlists) < config.MaxMusicPlaylists {
					kitButton("pl-detail-empty-new", a.t("playlists.new_title"), btnOpts{variant: btnDefault, size: btnSizeSm, icon: icoPlus}).OnClick(func() {
						a.playlistCreateOpen = true
						a.playlistCreateDraft = ""
						a.markDirty()
					})
				}
			})
			return
		}

		plSnapshot := pl.Clone()
		var snap musicPlayerSnapshot
		if a.musicPlayer != nil {
			snap = a.musicPlayer.Snapshot()
		}

		// 1. 顶部管理操作栏（名称 + 曲目数 + 播放全部 / 重命名 / 清空 / 删除）
		ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				ui.Text(plSnapshot.Name).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Shrink(1))
				cntLbl := a.t("playlists.track_count_empty")
				if len(plSnapshot.Tracks) > 0 {
					cntLbl = a.tf("playlists.track_count", "count", formatInt(len(plSnapshot.Tracks)))
				}
				numText(cntLbl).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				kitButton("pl-play-all-btn", a.t("playlists.play_all"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					icon:     icoPlay,
					disabled: len(plSnapshot.Tracks) == 0,
				}).OnClick(func() {
					a.playPlaylistAll(plSnapshot.ID)
					a.markDirty()
				})
				kitButton("pl-rename-btn", a.t("playlists.rename_btn"), btnOpts{
					variant: btnOutline,
					size:    btnSizeSm,
					icon:    icoEdit,
				}).OnClick(func() {
					if a.playlistRenameID == plSnapshot.ID {
						a.playlistRenameID = ""
						a.playlistRenameDraft = ""
					} else {
						a.playlistRenameID = plSnapshot.ID
						a.playlistRenameDraft = plSnapshot.Name
						a.playlistConfirmAction = ""
						a.playlistConfirmID = ""
					}
					a.markDirty()
				})
				kitButton("pl-clear-btn", a.t("playlists.clear_btn"), btnOpts{
					variant:  btnOutline,
					size:     btnSizeSm,
					disabled: len(plSnapshot.Tracks) == 0,
				}).OnClick(func() {
					a.playlistRenameID = ""
					a.playlistConfirmAction = "clear"
					a.playlistConfirmID = plSnapshot.ID
					a.markDirty()
				})
				kitButton("pl-delete-btn", a.t("playlists.delete_btn"), btnOpts{
					variant: btnDanger,
					size:    btnSizeSm,
					icon:    icoTrash,
				}).OnClick(func() {
					a.playlistRenameID = ""
					a.playlistConfirmAction = "delete"
					a.playlistConfirmID = plSnapshot.ID
					a.markDirty()
				})
			})
		})

		// 2. 内联重命名条 / 清空确认条 / 删除确认条
		if a.playlistRenameID == plSnapshot.ID {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Background(t.card), s.BorderColor(t.border), s.Align(s.Center), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.MaxWidth(360)).Children(func() {
					inp := kitInput("pl-rename-input", &a.playlistRenameDraft, kitInputOpts{
						placeholder: a.t("playlists.new_placeholder"),
						label:       a.t("playlists.rename_btn"),
						size:        btnSizeSm,
						clearable:   true,
						sig:         a.strSig(&a.playlistRenameDraft),
					})
					inp.OnSubmit(func() {
						a.renamePlaylist(plSnapshot.ID, a.playlistRenameDraft)
						a.markDirty()
					})
				})
				kitButton("pl-rename-save", a.t("playlists.save_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					disabled: strings.TrimSpace(a.playlistRenameDraft) == "",
				}).OnClick(func() {
					a.renamePlaylist(plSnapshot.ID, a.playlistRenameDraft)
					a.markDirty()
				})
				kitButton("pl-rename-cancel", a.t("common.cancel"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.playlistRenameID = ""
					a.playlistRenameDraft = ""
					a.markDirty()
				})
			})
		} else if a.playlistConfirmID == plSnapshot.ID && a.playlistConfirmAction != "" {
			tone := toneWarning
			msg := a.tf("playlists.confirm_clear", "name", plSnapshot.Name, "count", formatInt(len(plSnapshot.Tracks)))
			confirmBtn := a.t("playlists.confirm_clear_btn")
			if a.playlistConfirmAction == "delete" {
				tone = toneDanger
				msg = a.tf("playlists.confirm_delete", "name", plSnapshot.Name)
				confirmBtn = a.t("playlists.confirm_delete_btn")
			}
			ui.Box().Style(s.Width(s.Fill), s.Padding(10, 16), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Justify(s.SpaceBetween), s.Align(s.Center)), tone).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1)).Children(func() {
						ui.Icon(icoAlertCircle).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true))
						ui.Text(msg).Style(s.FontSize(t.text.xs), s.Grow(1), s.Shrink(1))
					})
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						kitButton("pl-confirm-cancel", a.t("common.cancel"), btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
							a.playlistConfirmAction = ""
							a.playlistConfirmID = ""
							a.markDirty()
						})
						kitButton("pl-confirm-ok", confirmBtn, btnOpts{variant: btnDanger, size: btnSizeXs}).OnClick(func() {
							if a.playlistConfirmAction == "delete" {
								a.deletePlaylist(plSnapshot.ID)
							} else {
								a.clearPlaylist(plSnapshot.ID)
							}
							a.markDirty()
						})
					})
				})
			})
		}

		// 3. 列表播放控制坞（当前曲目、模式切换、上/下一首、播放/暂停/停止、进度与音量）
		a.renderPlaylistControlDock(plSnapshot, snap)

		// 4. 曲目列表区域
		if len(plSnapshot.Tracks) == 0 {
			kitEmpty(icoMusic, a.t("playlists.empty_tracks_title"), a.t("playlists.empty_tracks_desc"), func() {
				kitButton("pl-go-music", a.t("playlists.browse_music"), btnOpts{variant: btnOutline, size: btnSizeSm, icon: icoMusic}).OnClick(func() {
					a.navigateTab(tabMusic)
					a.markDirty()
				})
			})
			return
		}

		ui.ScrollView().Key("pl-tracks-scroll").TrackScroll(a.playlistTrackScroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12, 16, 12), s.Gap(3)).Children(func() {
				for idx, ref := range plSnapshot.Tracks {
					a.renderPlaylistTrackRow(plSnapshot, idx, ref, snap)
				}
			})
		})
	})
}

func (a *App) renderPlaylistControlDock(pl config.MusicPlaylist, snap musicPlayerSnapshot) {
	t := themeOf()
	isActivePl := a.playlistPlayID == pl.ID && (snap.Active() || a.playlistLoadingKey != "")
	hasTracks := len(pl.Tracks) > 0

	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), s.Background(t.card), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		// 第一行：当前播放曲目状态 + 播放模式切换（列表循环 / 随机播放 / 单曲循环）
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Shrink(1), s.MinWidth(180)).Children(func() {
				switch {
				case isActivePl && a.playlistLoadingKey != "":
					ui.Spinner().Style(s.FontSize(spinnerSizeMd), s.TextColor(t.primary))
					ui.Text(a.tf("playlists.dock_loading", "title", a.playlistLoadingTitle)).
						Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				case isActivePl:
					_, _, title, ok := a.resolvePlayingMusicTrack(snap.TrackKey)
					if !ok {
						title = snap.TrackKey
					}
					renderAudioPlaybackIndicatorKeyed("pl-dock-ind-"+pl.ID, snap.Playing)
					ui.Text(title).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					if a.playlistPlayIdx >= 0 && len(pl.Tracks) > 0 {
						numText(a.tf("shell.player_playlist_progress",
							"cur", strconv.Itoa(a.playlistPlayIdx+1),
							"total", strconv.Itoa(len(pl.Tracks)),
						)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
					}
				case a.playlistPlayID != "" && a.playlistPlayID != pl.ID && snap.Active():
					otherName := ""
					if other := a.activePlayingPlaylist(); other != nil {
						otherName = other.Name
					}
					ui.Icon(icoMusic).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.muted))
					ui.Text(a.tf("playlists.dock_other_playing", "name", otherName)).
						Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				default:
					renderAudioPlaybackIndicatorKeyed("pl-dock-ind-idle-"+pl.ID, false)
					ui.Text("").Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
				}
			})

			// 三种播放模式切换（仅展示图标，文本在悬停 Tooltip 显示）
			modeOpts := []struct {
				mode  config.PlaylistPlayMode
				label string
				ico   *ui.SVG
			}{
				{config.PlaylistModeLoop, a.t("playlists.mode_loop"), icoRepeat},
				{config.PlaylistModeShuffle, a.t("playlists.mode_shuffle"), icoShuffle},
				{config.PlaylistModeSingle, a.t("playlists.mode_single"), icoRepeatOne},
			}
			ui.Row().Key("pl-play-mode").Style(s.Padding(2), s.Gap(2), s.Radius(t.radius.lg), s.Background(t.segTrack), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				for _, mo := range modeOpts {
					active := a.playlistMode == mo.mode
					btn := ui.ButtonBase().Key("pl-play-mode-"+string(mo.mode)).Label(mo.label).Group().Style(
						s.Width(26), s.Height(24), s.Radius(t.radius.md),
						s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), colorTransition(motionFast),
					)
					fg := t.muted
					if active {
						btn.Style(s.Background(t.segActive), s.BorderWidth(hairline), s.BorderColor(t.border))
						fg = t.foreground
					} else {
						btn.Style(s.Hover(s.Background(t.tint(0.75))))
					}
					kitTooltip(btn, mo.label)
					btn.Children(func() {
						ic := ui.Icon(mo.ico).Style(s.Width(iconSm), s.Height(iconSm), s.TextColor(fg))
						if !active {
							ic.Style(s.GroupHover(s.TextColor(t.subdued)))
						}
					})
					moMode := mo.mode
					btn.OnClick(func() {
						if !active {
							a.setPlaylistMode(moMode)
							a.markDirty()
						}
					})
				}
			})
		})

		// 第二行：传输按钮 + 进度滑块 + 音量滑块
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				renderMiniTransportButton("pl-prev-btn", icoSkipBack, a.t("shell.player_prev"), false).OnClick(func() {
					if hasTracks {
						if a.playlistPlayID != pl.ID {
							a.playlistPlayID = pl.ID
							a.playlistPlayIdx = 0
						}
						a.playPlaylistPrev()
						a.markDirty()
					}
				})

				toggleIco := icoPlay
				toggleTip := a.t("music.btn_play")
				if isActivePl && snap.Playing {
					toggleIco = icoPause
					toggleTip = a.t("shell.player_pause")
				} else if isActivePl && snap.Paused {
					toggleTip = a.t("shell.player_resume")
				}
				renderMiniTransportButton("pl-toggle-btn", toggleIco, toggleTip, isActivePl && snap.Playing).OnClick(func() {
					if hasTracks {
						if isActivePl && a.musicPlayer != nil && snap.HasTrack {
							a.musicPlayer.TogglePlayPause(a.win)
						} else {
							a.playPlaylistAll(pl.ID)
						}
						a.markDirty()
					}
				})

				renderMiniTransportButton("pl-next-btn", icoSkipForward, a.t("shell.player_next"), false).OnClick(func() {
					if hasTracks {
						if a.playlistPlayID != pl.ID {
							a.playlistPlayID = pl.ID
							a.playlistPlayIdx = -1
						}
						a.playPlaylistNext()
						a.markDirty()
					}
				})

				renderMiniTransportButton("pl-stop-btn", icoStop, a.t("shell.player_stop"), false).OnClick(func() {
					if isActivePl {
						a.stopMusicPlayback()
						a.markDirty()
					}
				})
			})

			// 进度条
			hasDur := isActivePl && snap.HasTrack && snap.Duration > 0
			maxSec := 1.0
			if hasDur {
				maxSec = snap.Duration.Seconds()
				a.playlistSeekPos = snap.Position.Seconds()
				if a.playlistSeekPos < 0 {
					a.playlistSeekPos = 0
				}
				if a.playlistSeekPos > maxSec {
					a.playlistSeekPos = maxSec
				}
			} else {
				a.playlistSeekPos = 0
			}
			durLabel := "--:--"
			if hasDur {
				durLabel = formatAudioSec(maxSec)
			}

			seekSig := ui.NewSignal(a.playlistSeekPos)
			dragging := false

			ui.Text(func() string {
				return formatAudioSec(seekSig.Get())
			}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.subdued), s.Width(38), s.NoShrink(true))

			seekSlider := ui.SliderBase(seekSig, 0, maxSec).Key("pl-seek-slider").
				Label(a.t("shell.player_seek_label")).Style(s.Grow(1), s.Shrink(1), s.Height(22), s.Padding(0, 6)).Disabled(!hasDur)
			if hasDur {
				seekSlider.Style(s.Cursor(s.CursorPointer))
			}
			seekSlider.OnPress(func(down bool) {
				dragging = down
			})
			seekSlider.Draw(func(p *ui.Painter, r ui.Rect) {
				trackW := r.W - 12
				if trackW < 1 {
					return
				}
				ratio := float32(0)
				if hasDur && maxSec > 0 {
					ratio = min(max(float32(seekSig.Peek()/maxSec), 0), 1)
				}
				trackY := r.Y + (r.H-4)/2
				p.Fill(ui.Rect{X: r.X + 6, Y: trackY, W: trackW, H: 4}, t.border, 2)
				if ratio > 0 {
					p.Fill(ui.Rect{X: r.X + 6, Y: trackY, W: trackW * ratio, H: 4}, t.primary, 2)
				}
				if hasDur {
					thumbX := r.X + 6 + trackW*ratio - 5
					p.Fill(ui.Rect{X: thumbX, Y: r.Y + (r.H-10)/2, W: 10, H: 10}, t.primary, 5)
				}
			})
			ui.Effect(func() {
				seekSig.Get()
				seekSlider.Repaint()
			})
			ui.Watch(a.rx.tickRev.Get, func(_, _ uint64) {
				if dragging || !isActivePl || !hasDur || a.musicPlayer == nil {
					return
				}
				live := a.musicPlayer.Snapshot()
				if !live.HasTrack || live.Duration <= 0 {
					return
				}
				pos := min(max(live.Position.Seconds(), 0), maxSec)
				a.playlistSeekPos = pos
				if seekSig.Peek() != pos {
					seekSig.Set(pos)
				}
			})
			seekSlider.OnChange(func() {
				a.playlistSeekPos = seekSig.Peek()
				if hasDur && a.musicPlayer != nil {
					a.musicPlayer.Seek(time.Duration(a.playlistSeekPos * float64(time.Second)))
				}
			})

			numText(durLabel).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.Width(38), s.TextAlign(s.End), s.NoShrink(true))

			// 静音 + 音量滑块
			volIco := icoVolume
			volTip := a.t("music.mute")
			if snap.Muted || a.musicVolume <= 0 {
				volIco = icoVolumeMute
				volTip = a.t("music.unmute")
			}
			kitIconButton("pl-mute-btn", volIco, volTip, btnOpts{variant: btnGhost, size: btnSizeXs}).OnClick(func() {
				if a.musicPlayer != nil {
					a.musicPlayer.ToggleMute()
				}
				a.markDirty()
			})
			volSig := ui.NewSignal(a.musicVolume)
			volSlider := ui.SliderBase(volSig, 0, 100).Key("pl-vol-slider").
				Style(s.Width(76), s.Height(22), s.Padding(0, 6), s.Cursor(s.CursorPointer))
			volSlider.Draw(func(p *ui.Painter, r ui.Rect) {
				trackW := r.W - 12
				if trackW < 1 {
					return
				}
				effPct := volSig.Peek()
				if snap.Muted {
					effPct = 0
				}
				ratio := min(max(float32(effPct/100.0), 0), 1)
				trackY := r.Y + (r.H-4)/2
				p.Fill(ui.Rect{X: r.X + 6, Y: trackY, W: trackW, H: 4}, t.border, 2)
				if ratio > 0 {
					p.Fill(ui.Rect{X: r.X + 6, Y: trackY, W: trackW * ratio, H: 4}, t.primary, 2)
				}
				thumbX := r.X + 6 + trackW*ratio - 5
				p.Fill(ui.Rect{X: thumbX, Y: r.Y + (r.H-10)/2, W: 10, H: 10}, t.primary, 5)
			})
			ui.Effect(func() {
				volSig.Get()
				volSlider.Repaint()
			})
			volSlider.OnChange(func() {
				a.musicVolume = volSig.Peek()
				a.setMusicVolume(a.musicVolume)
			})
		})

		if a.playlistNotice != "" {
			tone := toneInfo
			if a.playlistNoticeIsErr {
				tone = toneWarning
			}
			kitAlert(tone, a.playlistNotice)
		}
	})
}

func (a *App) renderPlaylistTrackRow(pl config.MusicPlaylist, idx int, ref config.RecordRef, snap musicPlayerSnapshot) {
	t := themeOf()
	entry := a.resolvePlaylistTrackEntry(ref)
	trackKey := musicRefKey(ref)
	isCurrent := a.playlistPlayID == pl.ID && a.playlistPlayIdx == idx && (snap.TrackKey == trackKey && snap.Active() || a.playlistLoadingKey == trackKey)
	isPlaying := isCurrent && snap.Playing
	isLoading := isCurrent && a.playlistLoadingKey == trackKey

	title := a.tf("playlists.track_missing", "id", strconv.Itoa(ref.ID))
	sub := ""
	kindLbl := a.t("music.kind_bgm")
	kindCol := t.muted
	if ref.Kind == config.RecordKindOrchestrion {
		kindLbl = a.t("music.kind_orch")
		kindCol = t.infoText
	}
	if entry != nil {
		title = nonEmptyMusicText(entry.Title, entry.FileStem, fmt.Sprintf("#%d", entry.ID))
		sub = a.formatMusicRowSubtitle(*entry)
	}

	rowKey := fmt.Sprintf("pl-tr-%s-%d-%s", pl.ID, idx, trackKey)
	row := ui.Row().Key(rowKey).Style(
		s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Radius(t.radius.lg), s.Align(s.Center),
		colorTransition(motionFast),
	)
	if isCurrent {
		row.Style(s.Background(t.accentSoft), s.Hover(s.Background(t.accentSoft.Mix(t.primary, 0.08))))
	} else {
		row.Style(s.Hover(s.Background(t.tint(1))))
	}

	row.Children(func() {
		// 左侧点击播放区域
		playArea := ui.ButtonBase().Key(rowKey+"-play").Label(a.tf("playlists.play_track_a11y", "name", title)).
			Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer))
		playArea.Children(func() {
			// 序号或动态声波指示
			ui.Box().Style(s.Width(24), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				switch {
				case isLoading:
					ui.Spinner().Style(s.FontSize(spinnerSizeSm), s.TextColor(t.primary))
				case isPlaying:
					renderAudioPlaybackIndicatorKeyed(rowKey+"-ind", true)
				case isCurrent:
					ui.Icon(icoPause).Style(s.Width(12), s.Height(12), s.TextColor(t.primary))
				default:
					numText(strconv.Itoa(idx+1)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			// 图标
			if entry != nil && entry.ItemIconID > 0 {
				a.drawGameIcon(entry.ItemIconID, false, 30, t.radius.md)
			} else {
				icoCol := t.muted
				bg := t.card
				if isCurrent {
					icoCol = t.primary
					bg = t.background
				}
				ui.Box().Style(s.Width(30), s.Height(30), s.Radius(t.radius.md), s.Background(bg), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					ui.Icon(icoMusic).Style(s.Width(14), s.Height(14), s.TextColor(icoCol))
				})
			}

			// 标题与副标题
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					fw := 500
					fg := t.foreground
					if isCurrent {
						fw = 600
						fg = t.primary
					}
					ui.Text(title).Style(s.FontSize(t.text.sm), s.FontWeight(s.Weight(fw)), s.TextColor(fg), s.SingleLine(true), s.Grow(1), s.Shrink(1))
					ui.Text(kindLbl).Style(s.FontSize(t.text.micro), s.TextColor(kindCol), s.SingleLine(true), s.NoShrink(true))
				})
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
			})
		})
		playArea.OnClick(func() {
			a.playPlaylistTrackAt(pl.ID, idx)
		})

		// 右侧曲目排序、跳转与移除按钮
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			kitIconButton(rowKey+"-up", icoArrowUp, a.tf("playlists.move_up_a11y", "name", title), btnOpts{
				variant:  btnGhost,
				size:     btnSizeXs,
				disabled: idx <= 0,
			}).OnClick(func() {
				a.movePlaylistTrack(pl.ID, idx, -1)
				a.markDirty()
			})
			kitIconButton(rowKey+"-down", icoArrowDown, a.tf("playlists.move_down_a11y", "name", title), btnOpts{
				variant:  btnGhost,
				size:     btnSizeXs,
				disabled: idx >= len(pl.Tracks)-1,
			}).OnClick(func() {
				a.movePlaylistTrack(pl.ID, idx, 1)
				a.markDirty()
			})
			if entry != nil {
				kitIconButton(rowKey+"-open", icoExternalLink, a.tf("playlists.open_track_a11y", "name", title), btnOpts{
					variant: btnGhost,
					size:    btnSizeXs,
				}).OnClick(func() {
					a.inspectMusicFromOtherTab(entry.Kind, entry.ID)
					a.markDirty()
				})
			}
			kitIconButton(rowKey+"-rm", icoClose, a.tf("playlists.remove_track_a11y", "name", title), btnOpts{
				variant: btnGhost,
				size:    btnSizeXs,
			}).OnClick(func() {
				a.removeTrackFromPlaylist(pl.ID, ref.Kind, ref.ID)
				a.markDirty()
			})
		})
	})
	if entry != nil {
		a.attachMusicContextMenu(row, *entry)
	}
}
