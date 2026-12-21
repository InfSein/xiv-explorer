package uiapp

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type favoriteTabCounts struct {
	total       int
	item        int
	quest       int
	leve        int
	achievement int
	duty        int
	mount       int
	companion   int
	tripletriad int
	action      int
	music       int
}

func (a *App) favoriteItemsAll() []gamedata.ItemSummary {
	if a.service == nil || a.service.Store() == nil {
		return nil
	}
	byID := a.service.Store().ItemSummaryByID
	var out []gamedata.ItemSummary
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindItem {
			continue
		}
		if it, ok := byID[rec.ID]; ok {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) favoriteQuestsAll() []gamedata.QuestEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.QuestEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindQuest {
			continue
		}
		if q := a.service.GetQuestDetail(rec.ID); q != nil {
			out = append(out, *q)
		}
	}
	return out
}

func (a *App) favoriteLevesAll() []gamedata.LeveEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.LeveEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindLeve {
			continue
		}
		if lv := a.service.GetLeveDetail(rec.ID); lv != nil {
			out = append(out, *lv)
		}
	}
	return out
}

func (a *App) favoriteAchievementsAll() []gamedata.AchievementEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.AchievementEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindAchievement {
			continue
		}
		if ach := a.service.GetAchievementDetail(rec.ID); ach != nil {
			out = append(out, *ach)
		}
	}
	return out
}

func (a *App) favoriteDutiesAll() []gamedata.DutyEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.DutyEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindDuty {
			continue
		}
		if d := a.service.GetDutyDetail(rec.ID); d != nil {
			out = append(out, *d)
		}
	}
	return out
}

func (a *App) favoriteMountsAll() []gamedata.MountEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.MountEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindMount {
			continue
		}
		if m := a.service.GetMountDetail(rec.ID); m != nil {
			out = append(out, *m)
		}
	}
	return out
}

func (a *App) favoriteCompanionsAll() []gamedata.CompanionEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.CompanionEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindCompanion {
			continue
		}
		if comp := a.service.GetCompanionDetail(rec.ID); comp != nil {
			out = append(out, *comp)
		}
	}
	return out
}

func (a *App) favoriteTripleTriadAll() []gamedata.TripleTriadCardEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.TripleTriadCardEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindTripleTriadCard {
			continue
		}
		if card := a.service.GetTripleTriadCardDetail(rec.ID); card != nil {
			out = append(out, *card)
		}
	}
	return out
}

func (a *App) favoriteActionsAll() []gamedata.JobActionEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.JobActionEntry
	for _, rec := range a.records.Favorites {
		if rec.Kind != config.RecordKindAction {
			continue
		}
		if act := a.service.GetActionDetail(rec.ID, 0); act != nil {
			out = append(out, *act)
		}
	}
	return out
}

func (a *App) favoriteMusicAll() []gamedata.MusicEntry {
	if a.service == nil {
		return nil
	}
	var out []gamedata.MusicEntry
	for _, rec := range a.records.Favorites {
		if !config.IsMusicRecordKind(rec.Kind) {
			continue
		}
		if m := a.service.GetMusicDetail(config.MusicKindOfRecord(rec.Kind), rec.ID); m != nil {
			out = append(out, *m)
		}
	}
	return out
}

// favoriteCounts 单趟统计各分类有效收藏数（不拷贝任何实体大结构体数组）。
func (a *App) favoriteCounts() favoriteTabCounts {
	var c favoriteTabCounts
	if a.service == nil {
		return c
	}
	st := a.service.Store()
	for _, rec := range a.records.Favorites {
		switch rec.Kind {
		case config.RecordKindItem:
			if st != nil {
				if _, ok := st.ItemSummaryByID[rec.ID]; ok {
					c.item++
					c.total++
				}
			}
		case config.RecordKindQuest:
			if a.service.GetQuestDetail(rec.ID) != nil {
				c.quest++
				c.total++
			}
		case config.RecordKindLeve:
			if a.service.GetLeveDetail(rec.ID) != nil {
				c.leve++
				c.total++
			}
		case config.RecordKindAchievement:
			if a.service.GetAchievementDetail(rec.ID) != nil {
				c.achievement++
				c.total++
			}
		case config.RecordKindDuty:
			if a.service.GetDutyDetail(rec.ID) != nil {
				c.duty++
				c.total++
			}
		case config.RecordKindMount:
			if a.service.GetMountDetail(rec.ID) != nil {
				c.mount++
				c.total++
			}
		case config.RecordKindCompanion:
			if a.service.GetCompanionDetail(rec.ID) != nil {
				c.companion++
				c.total++
			}
		case config.RecordKindTripleTriadCard:
			if a.service.GetTripleTriadCardDetail(rec.ID) != nil {
				c.tripletriad++
				c.total++
			}
		case config.RecordKindAction:
			if a.service.GetActionDetail(rec.ID, 0) != nil {
				c.action++
				c.total++
			}
		default:
			if config.IsMusicRecordKind(rec.Kind) && a.service.GetMusicDetail(config.MusicKindOfRecord(rec.Kind), rec.ID) != nil {
				c.music++
				c.total++
			}
		}
	}
	return c
}

func (a *App) filteredFavoriteItems() ([]gamedata.ItemSummary, int) {
	all := a.favoriteItemsAll()
	qRaw := strings.TrimSpace(a.favItemQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)

	filtered := make([]gamedata.ItemSummary, 0, len(all))
	for _, it := range all {
		if !matchRecordSearch(qLower, numID, it.ID, it.NameCn, it.NameZh, it.NameJa, it.NameEn, it.CategoryName) {
			continue
		}
		filtered = append(filtered, it)
	}

	switch a.favItemSort {
	case "id_asc":
		sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].ID < filtered[j].ID })
	case "id_desc":
		sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].ID > filtered[j].ID })
	case "ilvl_desc":
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].ItemLevel != filtered[j].ItemLevel {
				return filtered[i].ItemLevel > filtered[j].ItemLevel
			}
			return filtered[i].ID < filtered[j].ID
		})
	}
	return filtered, len(all)
}

func (a *App) filteredFavoriteQuests() ([]gamedata.QuestEntry, int) {
	all := a.favoriteQuestsAll()
	qRaw := strings.TrimSpace(a.favQuestQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favQuestFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.QuestEntry, 0, len(all))
	for _, q := range all {
		switch filter {
		case "msq":
			if !q.IsMSQ {
				continue
			}
		case "feature":
			if !q.IsFeature {
				continue
			}
		case "repeatable":
			if !q.IsRepeatable {
				continue
			}
		case "with_item":
			if len(q.RewardItems) == 0 {
				continue
			}
		case "with_cutscene":
			if len(q.Cutscenes) == 0 {
				continue
			}
		}
		cleanTitle := gamedata.CleanQuestTitle(q.NameCn)
		if !matchRecordSearch(qLower, numID, q.ID, cleanTitle, q.NameCn, q.NameZh, q.NameJa, q.NameEn, q.GenreName, q.SectionName, q.InternalID) {
			continue
		}
		filtered = append(filtered, q)
	}
	return filtered, len(all)
}

func (a *App) filteredFavoriteLeves() ([]gamedata.LeveEntry, int) {
	all := a.favoriteLevesAll()
	qRaw := strings.TrimSpace(a.favLeveQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	kind := a.favLeveKind
	if kind == "" {
		kind = "all"
	}

	filtered := make([]gamedata.LeveEntry, 0, len(all))
	for _, lv := range all {
		if kind != "all" && lv.LeveKind != kind {
			continue
		}
		if !matchRecordSearch(qLower, numID, lv.ID, lv.NameCn, lv.NameZh, lv.NameJa, lv.NameEn, lv.AssignmentTypeName, lv.TownName, lv.ClientName) {
			continue
		}
		filtered = append(filtered, lv)
	}
	return filtered, len(all)
}

func (a *App) filteredFavoriteAchievements() ([]gamedata.AchievementEntry, int) {
	all := a.favoriteAchievementsAll()
	qRaw := strings.TrimSpace(a.favAchQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favAchFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.AchievementEntry, 0, len(all))
	for _, ach := range all {
		if filter == "with_title" && ach.TitleID <= 0 {
			continue
		}
		if filter == "with_item" && ach.RewardItemID <= 0 {
			continue
		}
		if !matchRecordSearch(
			qLower, numID, ach.ID,
			ach.NameCn, ach.NameZh, ach.NameJa, ach.NameEn,
			ach.DescriptionCn,
			ach.TitleMasculineCn, ach.TitleFeminineCn, ach.TitleNameJa, ach.TitleNameEn,
			ach.RewardItemNameCn,
		) {
			continue
		}
		filtered = append(filtered, ach)
	}
	return filtered, len(all)
}

func (a *App) filteredFavoriteMusic() ([]gamedata.MusicEntry, int) {
	all := a.favoriteMusicAll()
	qRaw := strings.TrimSpace(a.favMusicQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	kindFilter := a.favMusicKind
	if kindFilter == "" {
		kindFilter = "all"
	}

	filtered := make([]gamedata.MusicEntry, 0, len(all))
	for _, m := range all {
		if kindFilter != "all" && m.Kind != kindFilter {
			continue
		}
		if qLower != "" {
			fields := []string{m.Title, m.NameCn, m.NameZh, m.NameJa, m.NameEn, m.FileStem, m.File, m.ExpansionName, m.CategoryName, m.ItemName, m.UsageSummary}
			for _, u := range m.Usages {
				fields = append(fields, u.Label, u.Role)
			}
			if !matchRecordSearch(qLower, numID, m.ID, fields...) {
				continue
			}
		}
		filtered = append(filtered, m)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteMusic(kind string, id int, record bool) {
	if a.service == nil || id <= 0 {
		return
	}
	detail := a.service.GetMusicDetail(kind, id)
	if detail == nil {
		return
	}
	a.favSelectedMusicKey = detail.Key
	a.favMusicDetail = detail
	resetScroll(a.favMusicDetailScroll)
	if record {
		recKind := config.MusicRecordKind(detail.Kind)
		cur := a.records.LastVisited.FavMusic
		changed := cur == nil || cur.Kind != recKind || cur.ID != detail.ID
		a.records.LastVisited.FavMusic = &config.RecordRef{Kind: recKind, ID: detail.ID}
		if !a.recordRecent(recKind, detail.ID) && changed {
			a.saveRecordsAsync()
		}
	}
	targetKey := detail.Key
	a.prepareMusicDetailSlot(&a.favMusicAudioSlot, detail, func() bool {
		return a.favSelectedMusicKey == targetKey
	})
}

func (a *App) selectFavoriteItem(itemID int, record bool) {
	if a.service == nil || itemID <= 0 {
		return
	}
	detail := a.service.GetItemDetail(itemID)
	if detail == nil {
		return
	}
	a.favSelectedItemID = itemID
	a.favItemDetail = detail
	a.favItemRecipeIdx = 0
	resetScroll(a.favItemDetailScroll)
	if record {
		changed := a.records.LastVisited.FavItemID != itemID
		a.records.LastVisited.FavItemID = itemID
		if !a.recordRecent(config.RecordKindItem, itemID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) selectFavoriteQuest(questID int, record bool) {
	if a.service == nil || questID <= 0 {
		return
	}
	detail := a.service.GetQuestDetail(questID)
	if detail == nil {
		return
	}
	a.favSelectedQuestID = questID
	a.favQuest = detail
	a.favQuestSummaryOpen = false
	a.favQuestDialogueOpen = false
	a.favQuestText = nil
	a.favQuestCutscenes = nil
	a.favQuestCutscenesLoading = false
	resetScroll(a.favQuestDetailScroll)
	if record {
		changed := a.records.LastVisited.FavQuestID != questID
		a.records.LastVisited.FavQuestID = questID
		if !a.recordRecent(config.RecordKindQuest, questID) && changed {
			a.saveRecordsAsync()
		}
	}
	isCur := func() bool { return a.favSelectedQuestID == questID }
	a.loadQuestTextAsync(
		questID,
		&a.favQuestTextSeq,
		&a.favQuestTextLoading,
		isCur,
		func(txt *gamedata.QuestTextData) { a.favQuestText = txt },
	)
	if len(detail.Cutscenes) > 0 {
		a.loadQuestCutscenesAsync(
			questID,
			&a.favQuestCutscenesSeq,
			&a.favQuestCutscenesLoading,
			isCur,
			func(cuts []gamedata.QuestCutsceneEntry) { a.favQuestCutscenes = cuts },
		)
	}
}

func (a *App) selectFavoriteLeve(leveID int, record bool) {
	if a.service == nil || leveID <= 0 {
		return
	}
	detail := a.service.GetLeveDetail(leveID)
	if detail == nil {
		return
	}
	a.favSelectedLeveID = leveID
	a.favLeve = detail
	resetScroll(a.favLeveDetailScroll)
	if record {
		changed := a.records.LastVisited.FavLeveID != leveID
		a.records.LastVisited.FavLeveID = leveID
		if !a.recordRecent(config.RecordKindLeve, leveID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) filteredFavoriteDuties() ([]gamedata.DutyEntry, int) {
	all := a.favoriteDutiesAll()
	qRaw := strings.TrimSpace(a.favDutyQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favDutyFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.DutyEntry, 0, len(all))
	for _, d := range all {
		switch filter {
		case "dungeon":
			if d.ContentTypeID != 2 {
				continue
			}
		case "trial":
			if d.ContentTypeID != 4 {
				continue
			}
		case "raid":
			if d.ContentTypeID != 5 && d.ContentTypeID != 28 && d.ContentTypeID != 37 {
				continue
			}
		case "highend":
			if !d.HighEndDuty && d.ContentTypeID != 28 && d.ContentTypeID != 37 {
				continue
			}
		case "duty_support":
			if !d.HasDutySupport {
				continue
			}
		case "pvp":
			if !d.IsPvP && d.ContentTypeID != 6 {
				continue
			}
		}
		if !matchRecordSearch(qLower, numID, d.ID, d.NameCn, d.NameZh, d.NameJa, d.NameEn, d.NameShort, d.ShortCode, d.ContentTypeName, d.UICategoryName, d.PlaceName, d.ExpansionName) {
			continue
		}
		filtered = append(filtered, d)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteDuty(dutyID int, record bool) {
	if a.service == nil || dutyID <= 0 {
		return
	}
	detail := a.service.GetDutyDetail(dutyID)
	if detail == nil {
		return
	}
	a.favSelectedDutyID = dutyID
	a.favDuty = detail
	resetScroll(a.favDutyDetailScroll)
	if record {
		changed := a.records.LastVisited.FavDutyID != dutyID
		a.records.LastVisited.FavDutyID = dutyID
		if !a.recordRecent(config.RecordKindDuty, dutyID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) filteredFavoriteMounts() ([]gamedata.MountEntry, int) {
	all := a.favoriteMountsAll()
	qRaw := strings.TrimSpace(a.favMountQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favMountFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.MountEntry, 0, len(all))
	for _, m := range all {
		switch filter {
		case "multi_seat":
			if m.ExtraSeats <= 0 {
				continue
			}
		case "airborne":
			if !m.IsAirborne {
				continue
			}
		case "with_action":
			if len(m.Actions) == 0 {
				continue
			}
		case "with_bgm":
			if m.RideBGMID <= 0 {
				continue
			}
		case "with_item":
			if m.ItemID <= 0 {
				continue
			}
		}
		bgmTitle := ""
		if m.RideBGM != nil {
			bgmTitle = m.RideBGM.Title
		}
		if !matchRecordSearch(qLower, numID, m.ID, m.NameCn, m.NameZh, m.NameJa, m.NameEn, m.ItemName, bgmTitle, m.Description, m.Tooltip) {
			continue
		}
		filtered = append(filtered, m)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteMount(mountID int, record bool) {
	if a.service == nil || mountID <= 0 {
		return
	}
	detail := a.service.GetMountDetail(mountID)
	if detail == nil {
		return
	}
	a.favSelectedMountID = mountID
	a.favMount = detail
	resetScroll(a.favMountDetailScroll)
	if record {
		changed := a.records.LastVisited.FavMountID != mountID
		a.records.LastVisited.FavMountID = mountID
		if !a.recordRecent(config.RecordKindMount, mountID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) filteredFavoriteCompanions() ([]gamedata.CompanionEntry, int) {
	all := a.favoriteCompanionsAll()
	qRaw := strings.TrimSpace(a.favCompanionQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favCompanionFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.CompanionEntry, 0, len(all))
	for _, comp := range all {
		switch filter {
		case "aoe":
			if !comp.HasAreaAttack {
				continue
			}
		case "gate":
			if !comp.StrengthGate {
				continue
			}
		case "eye":
			if !comp.StrengthEye {
				continue
			}
		case "shield":
			if !comp.StrengthShield {
				continue
			}
		case "arcana":
			if !comp.StrengthArcana {
				continue
			}
		}
		if !matchRecordSearch(qLower, numID, comp.ID, comp.NameCn, comp.NameZh, comp.NameJa, comp.NameEn, comp.RaceName, comp.BehaviorName, comp.ItemName, comp.SpecialActionName, comp.Description, comp.Tooltip) {
			continue
		}
		filtered = append(filtered, comp)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteCompanion(compID int, record bool) {
	if a.service == nil || compID <= 0 {
		return
	}
	detail := a.service.GetCompanionDetail(compID)
	if detail == nil {
		return
	}
	a.favSelectedCompanionID = compID
	a.favCompanion = detail
	resetScroll(a.favCompanionDetailScroll)
	if record {
		changed := a.records.LastVisited.FavCompanionID != compID
		a.records.LastVisited.FavCompanionID = compID
		if !a.recordRecent(config.RecordKindCompanion, compID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) filteredFavoriteTripleTriad() ([]gamedata.TripleTriadCardEntry, int) {
	all := a.favoriteTripleTriadAll()
	qRaw := strings.TrimSpace(a.favTTQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	filter := a.favTTFilter
	if filter == "" {
		filter = "all"
	}

	filtered := make([]gamedata.TripleTriadCardEntry, 0, len(all))
	for _, card := range all {
		switch filter {
		case "ex":
			if card.UIPriority <= 0 {
				continue
			}
		case "with_opponent":
			if len(card.Opponents) == 0 {
				continue
			}
		case "with_duty":
			if card.AcquisitionTargetKind != "duty" {
				continue
			}
		case "sellable":
			if card.SaleValue <= 0 {
				continue
			}
		}
		if !matchRecordSearch(qLower, numID, card.ID, card.NameCn, card.NameZh, card.NameJa, card.NameEn, card.CardNumberLabel, card.CardTypeName, card.ItemName, card.Description, card.AcquisitionLabel, card.AcquisitionTargetName) {
			continue
		}
		filtered = append(filtered, card)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteTripleTriad(cardID int, record bool) {
	if a.service == nil || cardID <= 0 {
		return
	}
	detail := a.service.GetTripleTriadCardDetail(cardID)
	if detail == nil {
		return
	}
	a.favSelectedTTCardID = cardID
	a.favTTCard = detail
	resetScroll(a.favTTDetailScroll)
	if record {
		changed := a.records.LastVisited.FavTripleTriadCardID != cardID
		a.records.LastVisited.FavTripleTriadCardID = cardID
		if !a.recordRecent(config.RecordKindTripleTriadCard, cardID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) syncFavoritesSelectionAfterRemoval(kind config.RecordKind, id int) {
	switch kind {
	case config.RecordKindItem:
		if a.favSelectedItemID == id {
			a.favSelectedItemID = 0
			a.favItemDetail = nil
		}
	case config.RecordKindQuest:
		if a.favSelectedQuestID == id {
			a.favSelectedQuestID = 0
			a.favQuest = nil
			a.favQuestText = nil
			a.favQuestTextLoading = false
			a.favQuestCutscenes = nil
			a.favQuestCutscenesLoading = false
		}
	case config.RecordKindLeve:
		if a.favSelectedLeveID == id {
			a.favSelectedLeveID = 0
			a.favLeve = nil
		}
	case config.RecordKindDuty:
		if a.favSelectedDutyID == id {
			a.favSelectedDutyID = 0
			a.favDuty = nil
		}
	case config.RecordKindMount:
		if a.favSelectedMountID == id {
			a.favSelectedMountID = 0
			a.favMount = nil
		}
	case config.RecordKindCompanion:
		if a.favSelectedCompanionID == id {
			a.favSelectedCompanionID = 0
			a.favCompanion = nil
		}
	case config.RecordKindTripleTriadCard:
		if a.favSelectedTTCardID == id {
			a.favSelectedTTCardID = 0
			a.favTTCard = nil
		}
	case config.RecordKindAction:
		if a.favSelectedActionID == id {
			a.favSelectedActionID = 0
			a.favAction = nil
		}
	case config.RecordKindBGM, config.RecordKindOrchestrion:
		key := config.MusicKindOfRecord(kind) + ":" + strconv.Itoa(id)
		if a.favSelectedMusicKey == key {
			a.favSelectedMusicKey = ""
			a.favMusicDetail = nil
			a.favMusicAudioSlot = musicAudioSlot{}
		}
	}
	a.ensureFavoriteSelection()
}

func (a *App) restoreFavoriteSelections() {
	if a.service == nil {
		return
	}
	lv := a.records.LastVisited
	if lv.FavTab != "" {
		a.favTab = lv.FavTab
	}
	if lv.FavAchPage > 1 {
		a.favAchPage = lv.FavAchPage
		a.favAchPageStr = strconv.Itoa(lv.FavAchPage)
	}
	if lv.FavItemID > 0 && a.isFavorite(config.RecordKindItem, lv.FavItemID) {
		filtered, _ := a.filteredFavoriteItems()
		for idx, it := range filtered {
			if it.ID == lv.FavItemID {
				page := idx/30 + 1
				a.favItemPage = page
				a.favItemPageStr = strconv.Itoa(page)
				a.favSelectedItemID = lv.FavItemID
				a.scrollFavItemListToID = lv.FavItemID
				break
			}
		}
	}
	if lv.FavQuestID > 0 && a.isFavorite(config.RecordKindQuest, lv.FavQuestID) {
		filtered, _ := a.filteredFavoriteQuests()
		for idx, q := range filtered {
			if q.ID == lv.FavQuestID {
				page := idx/30 + 1
				a.favQuestPage = page
				a.favQuestPageStr = strconv.Itoa(page)
				a.favSelectedQuestID = lv.FavQuestID
				a.scrollFavQuestListToID = lv.FavQuestID
				break
			}
		}
	}
	if lv.FavLeveID > 0 && a.isFavorite(config.RecordKindLeve, lv.FavLeveID) {
		filtered, _ := a.filteredFavoriteLeves()
		for idx, l := range filtered {
			if l.ID == lv.FavLeveID {
				page := idx/30 + 1
				a.favLevePage = page
				a.favLevePageStr = strconv.Itoa(page)
				a.favSelectedLeveID = lv.FavLeveID
				a.scrollFavLeveListToID = lv.FavLeveID
				break
			}
		}
	}
	if lv.FavDutyID > 0 && a.isFavorite(config.RecordKindDuty, lv.FavDutyID) {
		filtered, _ := a.filteredFavoriteDuties()
		for idx, d := range filtered {
			if d.ID == lv.FavDutyID {
				page := idx/30 + 1
				a.favDutyPage = page
				a.favDutyPageStr = strconv.Itoa(page)
				a.favSelectedDutyID = lv.FavDutyID
				a.scrollFavDutyListToID = lv.FavDutyID
				break
			}
		}
	}
	if lv.FavMountID > 0 && a.isFavorite(config.RecordKindMount, lv.FavMountID) {
		filtered, _ := a.filteredFavoriteMounts()
		for idx, m := range filtered {
			if m.ID == lv.FavMountID {
				page := idx/30 + 1
				a.favMountPage = page
				a.favMountPageStr = strconv.Itoa(page)
				a.favSelectedMountID = lv.FavMountID
				a.scrollFavMountListToID = lv.FavMountID
				break
			}
		}
	}
	if lv.FavCompanionID > 0 && a.isFavorite(config.RecordKindCompanion, lv.FavCompanionID) {
		filtered, _ := a.filteredFavoriteCompanions()
		for idx, comp := range filtered {
			if comp.ID == lv.FavCompanionID {
				page := idx/30 + 1
				a.favCompanionPage = page
				a.favCompanionPageStr = strconv.Itoa(page)
				a.favSelectedCompanionID = lv.FavCompanionID
				a.scrollFavCompanionToID = lv.FavCompanionID
				break
			}
		}
	}
	if lv.FavTripleTriadCardID > 0 && a.isFavorite(config.RecordKindTripleTriadCard, lv.FavTripleTriadCardID) {
		filtered, _ := a.filteredFavoriteTripleTriad()
		for idx, card := range filtered {
			if card.ID == lv.FavTripleTriadCardID {
				page := idx/30 + 1
				a.favTTPage = page
				a.favTTPageStr = strconv.Itoa(page)
				a.favSelectedTTCardID = lv.FavTripleTriadCardID
				a.scrollFavTTListToID = lv.FavTripleTriadCardID
				break
			}
		}
	}
	if lv.FavActionID > 0 && a.isFavorite(config.RecordKindAction, lv.FavActionID) {
		filtered, _ := a.filteredFavoriteActions()
		for idx, act := range filtered {
			if act.ID == lv.FavActionID {
				page := idx/30 + 1
				a.favActionPage = page
				a.favActionPageStr = strconv.Itoa(page)
				a.favSelectedActionID = lv.FavActionID
				break
			}
		}
	}
	if lv.FavMusic != nil && lv.FavMusic.ID > 0 && a.isFavorite(lv.FavMusic.Kind, lv.FavMusic.ID) {
		targetKind := config.MusicKindOfRecord(lv.FavMusic.Kind)
		targetKey := targetKind + ":" + strconv.Itoa(lv.FavMusic.ID)
		filtered, _ := a.filteredFavoriteMusic()
		for idx, m := range filtered {
			if m.Key == targetKey {
				page := idx/30 + 1
				a.favMusicPage = page
				a.favMusicPageStr = strconv.Itoa(page)
				a.scrollFavMusicListKey = targetKey
				a.selectFavoriteMusic(targetKind, lv.FavMusic.ID, false)
				break
			}
		}
	}
}

func (a *App) ensureFavoriteSelection() {
	if a.service == nil {
		return
	}
	switch a.favTab {
	case "quest":
		filtered, total := a.filteredFavoriteQuests()
		if total == 0 {
			a.favSelectedQuestID = 0
			a.favQuest = nil
			a.favQuestText = nil
			a.favQuestTextLoading = false
			a.favQuestCutscenes = nil
			a.favQuestCutscenesLoading = false
			return
		}
		if a.favSelectedQuestID > 0 && a.isFavorite(config.RecordKindQuest, a.favSelectedQuestID) {
			if a.favQuest == nil {
				a.selectFavoriteQuest(a.favSelectedQuestID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteQuest(filtered[0].ID, false)
			return
		}
		all := a.favoriteQuestsAll()
		if len(all) > 0 {
			a.selectFavoriteQuest(all[0].ID, false)
		}

	case "leve":
		filtered, total := a.filteredFavoriteLeves()
		if total == 0 {
			a.favSelectedLeveID = 0
			a.favLeve = nil
			return
		}
		if a.favSelectedLeveID > 0 && a.isFavorite(config.RecordKindLeve, a.favSelectedLeveID) {
			if a.favLeve == nil {
				a.selectFavoriteLeve(a.favSelectedLeveID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteLeve(filtered[0].ID, false)
			return
		}
		all := a.favoriteLevesAll()
		if len(all) > 0 {
			a.selectFavoriteLeve(all[0].ID, false)
		}

	case "achievement":
		return

	case "duty":
		filtered, total := a.filteredFavoriteDuties()
		if total == 0 {
			a.favSelectedDutyID = 0
			a.favDuty = nil
			return
		}
		if a.favSelectedDutyID > 0 && a.isFavorite(config.RecordKindDuty, a.favSelectedDutyID) {
			if a.favDuty == nil {
				a.selectFavoriteDuty(a.favSelectedDutyID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteDuty(filtered[0].ID, false)
			return
		}
		all := a.favoriteDutiesAll()
		if len(all) > 0 {
			a.selectFavoriteDuty(all[0].ID, false)
		}

	case "mount":
		filtered, total := a.filteredFavoriteMounts()
		if total == 0 {
			a.favSelectedMountID = 0
			a.favMount = nil
			return
		}
		if a.favSelectedMountID > 0 && a.isFavorite(config.RecordKindMount, a.favSelectedMountID) {
			if a.favMount == nil {
				a.selectFavoriteMount(a.favSelectedMountID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteMount(filtered[0].ID, false)
			return
		}
		all := a.favoriteMountsAll()
		if len(all) > 0 {
			a.selectFavoriteMount(all[0].ID, false)
		}

	case "companion":
		filtered, total := a.filteredFavoriteCompanions()
		if total == 0 {
			a.favSelectedCompanionID = 0
			a.favCompanion = nil
			return
		}
		if a.favSelectedCompanionID > 0 && a.isFavorite(config.RecordKindCompanion, a.favSelectedCompanionID) {
			if a.favCompanion == nil {
				a.selectFavoriteCompanion(a.favSelectedCompanionID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteCompanion(filtered[0].ID, false)
			return
		}
		all := a.favoriteCompanionsAll()
		if len(all) > 0 {
			a.selectFavoriteCompanion(all[0].ID, false)
		}

	case "tripletriad":
		filtered, total := a.filteredFavoriteTripleTriad()
		if total == 0 {
			a.favSelectedTTCardID = 0
			a.favTTCard = nil
			return
		}
		if a.favSelectedTTCardID > 0 && a.isFavorite(config.RecordKindTripleTriadCard, a.favSelectedTTCardID) {
			if a.favTTCard == nil {
				a.selectFavoriteTripleTriad(a.favSelectedTTCardID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteTripleTriad(filtered[0].ID, false)
			return
		}
		all := a.favoriteTripleTriadAll()
		if len(all) > 0 {
			a.selectFavoriteTripleTriad(all[0].ID, false)
		}

	case "action":
		filtered, total := a.filteredFavoriteActions()
		if total == 0 {
			a.favSelectedActionID = 0
			a.favAction = nil
			return
		}
		if a.favSelectedActionID > 0 && a.isFavorite(config.RecordKindAction, a.favSelectedActionID) {
			if a.favAction == nil {
				a.selectFavoriteAction(a.favSelectedActionID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteAction(filtered[0].ID, false)
			return
		}
		all := a.favoriteActionsAll()
		if len(all) > 0 {
			a.selectFavoriteAction(all[0].ID, false)
		}

	case "music":
		filtered, total := a.filteredFavoriteMusic()
		if total == 0 {
			a.favSelectedMusicKey = ""
			a.favMusicDetail = nil
			a.favMusicAudioSlot = musicAudioSlot{}
			return
		}
		if a.favMusicDetail != nil && a.isFavorite(config.MusicRecordKind(a.favMusicDetail.Kind), a.favMusicDetail.ID) {
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteMusic(filtered[0].Kind, filtered[0].ID, false)
			return
		}
		all := a.favoriteMusicAll()
		if len(all) > 0 {
			a.selectFavoriteMusic(all[0].Kind, all[0].ID, false)
		}

	default:
		filtered, total := a.filteredFavoriteItems()
		if total == 0 {
			a.favSelectedItemID = 0
			a.favItemDetail = nil
			return
		}
		if a.favSelectedItemID > 0 && a.isFavorite(config.RecordKindItem, a.favSelectedItemID) {
			if a.favItemDetail == nil {
				a.selectFavoriteItem(a.favSelectedItemID, false)
			}
			return
		}
		if len(filtered) > 0 {
			a.selectFavoriteItem(filtered[0].ID, false)
			return
		}
		all := a.favoriteItemsAll()
		if len(all) > 0 {
			a.selectFavoriteItem(all[0].ID, false)
		}
	}
}

func (a *App) renderFavoritesView() {
	if a.favTab == "" {
		a.favTab = "item"
	}
	a.ensureFavoriteSelection()

	counts := a.favoriteCounts()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		a.renderFavoritesTabHeader(counts)

		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			switch a.favTab {
			case "quest":
				a.renderFavoritesQuestsTab()
			case "leve":
				a.renderFavoritesLevesTab()
			case "achievement":
				a.renderFavoritesAchievementsTab()
			case "duty":
				a.renderFavoritesDutiesTab()
			case "mount":
				a.renderFavoritesMountsTab()
			case "companion":
				a.renderFavoritesCompanionsTab()
			case "tripletriad":
				a.renderFavoritesTripleTriadTab()
			case "action":
				a.renderFavoritesActionsTab()
			case "music":
				a.renderFavoritesMusicTab()
			default:
				a.renderFavoritesItemsTab()
			}
		})
	})
}

func (a *App) renderFavoritesTabHeader(counts favoriteTabCounts) {
	t := themeOf()
	type favTabDef struct {
		id      string
		label   string
		a11y    string
		count   int
		icoLine *ui.SVG
		icoFill *ui.SVG
	}
	tabs := []favTabDef{
		{"item", a.t("favorites.tab_item"), a.t("favorites.tab_item_a11y"), counts.item, icoPackage, icoPackageFill},
		{"quest", a.t("favorites.tab_quest"), a.t("favorites.tab_quest_a11y"), counts.quest, icoScroll, icoScrollFill},
		{"leve", a.t("favorites.tab_leve"), a.t("favorites.tab_leve_a11y"), counts.leve, icoClipboard, icoClipboardFill},
		{"achievement", a.t("favorites.tab_achievement"), a.t("favorites.tab_ach_a11y"), counts.achievement, icoTrophy, icoTrophyFill},
		{"duty", a.t("favorites.tab_duty"), a.t("favorites.tab_duty_a11y"), counts.duty, icoDungeon, icoDungeonFill},
		{"mount", a.t("favorites.tab_mount"), a.t("favorites.tab_mount_a11y"), counts.mount, icoMount, icoMountFill},
		{"companion", a.t("favorites.tab_companion"), a.t("favorites.tab_companion_a11y"), counts.companion, icoCompanion, icoCompanionFill},
		{"tripletriad", a.t("favorites.tab_tripletriad"), a.t("favorites.tab_tripletriad_a11y"), counts.tripletriad, icoTripleTriad, icoTripleTriadFill},
		{"action", a.t("favorites.tab_action"), a.t("favorites.tab_action_a11y"), counts.action, icoAction, icoActionFill},
		{"music", a.t("favorites.tab_music"), a.t("favorites.tab_music_a11y"), counts.music, icoMusic, icoMusicFill},
	}

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
				ui.Text(a.t("favorites.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				numText(a.tf("favorites.summary", "count", formatInt(counts.total))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
			})

			ui.Row().Key("fav-tabs-track").Style(s.Padding(3), s.Gap(2), s.Radius(t.radius.lg), s.Background(t.segTrack), s.Align(s.Center), s.Wrap(true)).Children(func() {
				for _, tb := range tabs {
					tabItem := tb
					active := a.favTab == tabItem.id
					btn := ui.ButtonBase().Key("fav-tab-"+tabItem.id).Role(ui.RoleTab).Label(tabItem.a11y).AccessSelected(active).Group().
						Style(s.Height(28), s.Padding(0, 10, 0, 10), s.Radius(t.radius.md), s.Gap(6), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorPointer), colorTransition(motionFast))
					if active {
						btn.Style(s.Background(t.segActive), s.BorderWidth(hairline), s.BorderColor(t.border))
					} else {
						btn.Style(s.Hover(s.Background(t.tint(0.75))))
					}
					btn.Children(func() {
						ico := tabItem.icoLine
						icoCol := t.muted
						cntCol := t.muted
						var textAttr s.Attr
						if active {
							ico = tabItem.icoFill
							icoCol = t.primary
							cntCol = t.infoText
							textAttr = s.Of(s.FontWeight(600), s.TextColor(t.foreground))
						} else {
							textAttr = s.Of(s.FontWeight(500), s.TextColor(t.muted), s.GroupHover(s.TextColor(t.subdued)))
						}
						ui.Icon(ico).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(icoCol))
						ui.Text(tabItem.label).Style(s.FontSize(t.text.xs), textAttr, s.SingleLine(true))
						numText(formatInt(tabItem.count)).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(cntCol), s.SingleLine(true))
					})
					btn.OnClick(func() {
						if !active {
							a.favTab = tabItem.id
							a.focusPageSearch = false
							a.persistLastVisitedFavTab(tabItem.id)
							a.ensureFavoriteSelection()
							a.markDirty()
						}
					})
				}
			})
		})
	})
}

func (a *App) favItemSortOptions() []selectOption[string] {
	return []selectOption[string]{
		{value: "added", label: a.t("favorites.sort_added")},
		{value: "id_asc", label: a.t("items.sort_id_asc")},
		{value: "id_desc", label: a.t("items.sort_id_desc")},
		{value: "ilvl_desc", label: a.t("items.sort_ilvl_desc")},
	}
}

func (a *App) hasFavItemFilter() bool {
	return strings.TrimSpace(a.favItemQ) != "" || (a.favItemSort != "" && a.favItemSort != "added")
}

func (a *App) resetFavItemFilters() {
	a.favItemQ = ""
	a.favItemSort = "added"
	a.favItemPage = 1
	a.favItemPageStr = "1"
	resetScroll(a.favItemScroll)
}

func (a *App) renderFavoritesItemsTab() {
	t := themeOf()

	kitResizer("fav-item-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_item_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
							ui.Text(a.t("items.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
							ui.Text(func() string {
								_ = a.rx.searchRev.Get()
								f, _ := a.filteredFavoriteItems()
								return a.tf("common.items_count", "count", formatInt(len(f)))
							}).Style(s.FontFeatures("tnum"), s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
						})
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
								if a.hasFavItemFilter() {
									kitButton("fav-item-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
										a.resetFavItemFilters()
										a.markDirty()
									})
								}
							})
							kitSelect("fav-item-sort", &a.favItemSort, a.favItemSortOptions(), 126, 176, true, func() {
								a.favItemPage = 1
								a.favItemPageStr = "1"
								resetScroll(a.favItemScroll)
								a.markDirty()
							})
						})
					})

					a.renderPageSearchInput("fav-item-search", &a.favItemQ, a.t("search.item_placeholder"), a.t("search.item_label"), func() {
						a.favItemPage = 1
						a.favItemPageStr = "1"
						resetScroll(a.favItemScroll)
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteItems()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favItemPage, 30)
					if page != a.favItemPage {
						a.favItemPage = page
						a.favItemPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_item_title"), a.t("favorites.empty_item_desc"), func() {
								kitButton("fav-go-items", a.t("favorites.browse_items"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabWorkbench)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("items.empty_title"), a.t("items.empty_desc"), func() {
								kitButton("fav-item-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavItemFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-item-list-scroll").TrackScroll(a.favItemScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, item := range pageItems {
										isSel := item.ID == a.favSelectedItemID
										a.renderItemListRow(fmt.Sprintf("fav-item-row-%d", item.ID), item, isSel, true, &a.scrollFavItemListToID).OnClick(func() {
											a.selectFavoriteItem(item.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-item-pg",
							page,
							totalPages,
							&a.favItemPageStr,
							func(next int) {
								a.favItemPage = next
								a.favItemPageStr = strconv.Itoa(next)
								resetScroll(a.favItemScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderItemDetailWithOpts(itemDetailPaneOpts{
				keyPrefix:       "fav-item",
				showOpenInMain:  true,
				detail:          a.favItemDetail,
				activeRecipeIdx: &a.favItemRecipeIdx,
				scroll:          a.favItemDetailScroll,
				onJumpItem:      a.inspectItemFromOtherTab,
				onJumpQuest:     a.inspectQuestFromOtherTab,
				onJumpLeve:      a.inspectLeveFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavQuestFilter() bool {
	return strings.TrimSpace(a.favQuestQ) != "" || (a.favQuestFilter != "" && a.favQuestFilter != "all")
}

func (a *App) resetFavQuestFilters() {
	a.favQuestQ = ""
	a.favQuestFilter = "all"
	a.favQuestPage = 1
	a.favQuestPageStr = "1"
	resetScroll(a.favQuestScroll)
}

func (a *App) renderFavoritesQuestsTab() {
	t := themeOf()

	kitResizer("fav-quest-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_quest_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteQuests()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("quests.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavQuestFilter() {
								kitButton("fav-quest-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavQuestFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-quest-search", &a.favQuestQ, a.t("search.quest_placeholder"), a.t("search.quest_label"), func() {
						a.favQuestPage = 1
						a.favQuestPageStr = "1"
						resetScroll(a.favQuestScroll)
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, f := range a.questScopeFilters() {
							active := a.favQuestFilter == f.mode
							kitToggleChip("fav-q-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
								a.favQuestFilter = f.mode
								a.favQuestPage = 1
								a.favQuestPageStr = "1"
								resetScroll(a.favQuestScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteQuests()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favQuestPage, 30)
					if page != a.favQuestPage {
						a.favQuestPage = page
						a.favQuestPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_quest_title"), a.t("favorites.empty_quest_desc"), func() {
								kitButton("fav-go-quests", a.t("favorites.browse_quests"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabQuests)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("quests.empty_title"), a.t("quests.empty_desc"), func() {
								kitButton("fav-quest-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavQuestFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-quest-list-scroll").TrackScroll(a.favQuestScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, q := range pageItems {
										isSel := q.ID == a.favSelectedQuestID
										a.renderQuestListRow(fmt.Sprintf("fav-quest-row-%d", q.ID), q, isSel, true, &a.scrollFavQuestListToID).OnClick(func() {
											a.selectFavoriteQuest(q.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-quest-pg",
							page,
							totalPages,
							&a.favQuestPageStr,
							func(next int) {
								a.favQuestPage = next
								a.favQuestPageStr = strconv.Itoa(next)
								resetScroll(a.favQuestScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderQuestDetailWithOpts(questDetailPaneOpts{
				keyPrefix:        "fav-quest",
				showOpenInMain:   true,
				quest:            a.favQuest,
				questText:        a.favQuestText,
				textLoading:      a.favQuestTextLoading,
				cutscenes:        a.favQuestCutscenes,
				cutscenesLoading: a.favQuestCutscenesLoading,
				summaryOpen:      &a.favQuestSummaryOpen,
				dialogueOpen:     &a.favQuestDialogueOpen,
				scroll:           a.favQuestDetailScroll,
				onJumpItem:       a.inspectItemFromOtherTab,
				onJumpQuest:      a.inspectQuestFromOtherTab,
				onJumpBGM:        a.inspectBGMFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavLeveFilter() bool {
	return strings.TrimSpace(a.favLeveQ) != "" || (a.favLeveKind != "" && a.favLeveKind != "all")
}

func (a *App) resetFavLeveFilters() {
	a.favLeveQ = ""
	a.favLeveKind = "all"
	a.favLevePage = 1
	a.favLevePageStr = "1"
	resetScroll(a.favLeveScroll)
}

func (a *App) renderFavoritesLevesTab() {
	t := themeOf()

	kitResizer("fav-leve-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_leve_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteLeves()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("leves.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavLeveFilter() {
								kitButton("fav-leve-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavLeveFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-leve-search", &a.favLeveQ, a.t("search.leve_placeholder"), a.t("search.leve_label"), func() {
						a.favLevePage = 1
						a.favLevePageStr = "1"
						resetScroll(a.favLeveScroll)
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, f := range a.leveScopeFilters() {
							active := a.favLeveKind == f.mode
							kitToggleChip("fav-l-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
								a.favLeveKind = f.mode
								a.favLevePage = 1
								a.favLevePageStr = "1"
								resetScroll(a.favLeveScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteLeves()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favLevePage, 30)
					if page != a.favLevePage {
						a.favLevePage = page
						a.favLevePageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_leve_title"), a.t("favorites.empty_leve_desc"), func() {
								kitButton("fav-go-leves", a.t("favorites.browse_leves"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabLeves)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("leves.empty_title"), a.t("leves.empty_desc"), func() {
								kitButton("fav-leve-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavLeveFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-leve-list-scroll").TrackScroll(a.favLeveScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, lv := range pageItems {
										isSel := lv.ID == a.favSelectedLeveID
										a.renderLeveListRow(fmt.Sprintf("fav-leve-row-%d", lv.ID), lv, isSel, true, &a.scrollFavLeveListToID).OnClick(func() {
											a.selectFavoriteLeve(lv.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-leve-pg",
							page,
							totalPages,
							&a.favLevePageStr,
							func(next int) {
								a.favLevePage = next
								a.favLevePageStr = strconv.Itoa(next)
								resetScroll(a.favLeveScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderLeveDetailWithOpts(leveDetailPaneOpts{
				keyPrefix:      "fav-leve",
				showOpenInMain: true,
				leve:           a.favLeve,
				scroll:         a.favLeveDetailScroll,
				onJumpItem:     a.inspectItemFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavDutyFilter() bool {
	return strings.TrimSpace(a.favDutyQ) != "" || (a.favDutyFilter != "" && a.favDutyFilter != "all")
}

func (a *App) resetFavDutyFilters() {
	a.favDutyQ = ""
	a.favDutyFilter = "all"
	a.favDutyPage = 1
	a.favDutyPageStr = "1"
	resetScroll(a.favDutyScroll)
}

func (a *App) renderFavoritesDutiesTab() {
	t := themeOf()

	kitResizer("fav-duty-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_duty_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteDuties()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("duties.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavDutyFilter() {
								kitButton("fav-duty-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavDutyFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-duty-search", &a.favDutyQ, a.t("search.duty_placeholder"), a.t("search.duty_label"), func() {
						a.favDutyPage = 1
						a.favDutyPageStr = "1"
						resetScroll(a.favDutyScroll)
					})

					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, f := range a.dutyScopeFilters() {
							active := a.favDutyFilter == f.mode
							kitToggleChip("fav-d-scope-"+f.mode, f.label, "", active, nil).OnClick(func() {
								a.favDutyFilter = f.mode
								a.favDutyPage = 1
								a.favDutyPageStr = "1"
								resetScroll(a.favDutyScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteDuties()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favDutyPage, 30)
					if page != a.favDutyPage {
						a.favDutyPage = page
						a.favDutyPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_duty_title"), a.t("favorites.empty_duty_desc"), func() {
								kitButton("fav-go-duties", a.t("favorites.browse_duties"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabDuties)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("duties.empty_title"), a.t("duties.empty_desc"), func() {
								kitButton("fav-duty-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavDutyFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-duty-list-scroll").TrackScroll(a.favDutyScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, d := range pageItems {
										isSel := d.ID == a.favSelectedDutyID
										a.renderDutyListRow(fmt.Sprintf("fav-duty-row-%d", d.ID), d, isSel, true, &a.scrollFavDutyListToID).OnClick(func() {
											a.selectFavoriteDuty(d.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-duty-pg",
							page,
							totalPages,
							&a.favDutyPageStr,
							func(next int) {
								a.favDutyPage = next
								a.favDutyPageStr = strconv.Itoa(next)
								resetScroll(a.favDutyScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderDutyDetailWithOpts(dutyDetailPaneOpts{
				keyPrefix:      "fav-duty",
				showOpenInMain: true,
				duty:           a.favDuty,
				scroll:         a.favDutyDetailScroll,
				onJumpItem:     a.inspectItemFromOtherTab,
				onJumpQuest:    a.inspectQuestFromOtherTab,
				onJumpDuty:     a.inspectDutyFromOtherTab,
				onJumpBGM:      a.inspectBGMFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavAchFilter() bool {
	return strings.TrimSpace(a.favAchQ) != "" || (a.favAchFilter != "" && a.favAchFilter != "all")
}

func (a *App) resetFavAchFilters() {
	a.favAchQ = ""
	a.favAchFilter = "all"
	a.favAchPage = 1
	a.favAchPageStr = "1"
	resetScroll(a.favAchScroll)
	a.persistLastVisitedFavAchPage(1)
}

func (a *App) renderFavoritesAchievementsTab() {
	t := themeOf()

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
				f, _ := a.filteredFavoriteAchievements()
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Baseline)).Children(func() {
						ui.Text(a.t("achievements.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
						numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
					})

					if a.hasFavAchFilter() {
						kitButton("fav-ach-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
							a.resetFavAchFilters()
							a.markDirty()
						})
					}
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(220), s.MaxWidth(380)).Children(func() {
					a.renderPageSearchInput("fav-ach-search", &a.favAchQ, a.t("search.ach_placeholder"), a.t("search.ach_label"), func() {
						a.favAchPage = 1
						a.favAchPageStr = "1"
						resetScroll(a.favAchScroll)
					})
				})

				curIdx := 0
				for i, m := range achFilterModes {
					if m == a.favAchFilter {
						curIdx = i
						break
					}
				}
				kitSegmentedTabs("fav-ach-flt", curIdx, a.achFilterLabels(), func(nextIdx int) {
					a.favAchFilter = achFilterModes[nextIdx]
					a.favAchPage = 1
					a.favAchPageStr = "1"
					resetScroll(a.favAchScroll)
					a.markDirty()
				})
			})
		})

		a.renderAchievementTableHeader()

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			filtered, totalAll := a.filteredFavoriteAchievements()
			page, totalPages, start, end := paginateListRange(len(filtered), a.favAchPage, 30)
			if page != a.favAchPage {
				a.favAchPage = page
				a.favAchPageStr = strconv.Itoa(page)
			}
			pageItems := filtered[start:end]
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if totalAll == 0 {
					kitEmpty(icoStar, a.t("favorites.empty_ach_title"), a.t("favorites.empty_ach_desc"), func() {
						kitButton("fav-go-ach", a.t("favorites.browse_achievements"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.navigateTab(tabAchievements)
							a.markDirty()
						})
					})
				} else if len(pageItems) == 0 {
					kitEmpty(icoTrophy, a.t("achievements.empty_title"), a.t("achievements.empty_desc"), func() {
						kitButton("fav-ach-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
							a.resetFavAchFilters()
							a.markDirty()
						})
					})
				} else {
					a.renderAchievementTableRows("fav-ach", pageItems, a.favAchScroll, nil)
				}

				a.renderWidePaginationBar(
					"fav-ach-pg",
					page,
					totalPages,
					&a.favAchPageStr,
					func(next int) {
						a.favAchPage = next
						a.favAchPageStr = strconv.Itoa(next)
						resetScroll(a.favAchScroll)
						if !a.hasFavAchFilter() {
							a.persistLastVisitedFavAchPage(next)
						}
					},
				)
			})
		})
	})
}

func (a *App) hasFavMusicFilter() bool {
	return strings.TrimSpace(a.favMusicQ) != "" || (a.favMusicKind != "" && a.favMusicKind != "all")
}

func (a *App) resetFavMusicFilters() {
	a.favMusicQ = ""
	a.favMusicKind = "all"
	a.favMusicPage = 1
	a.favMusicPageStr = "1"
	resetScroll(a.favMusicScroll)
}

func (a *App) renderFavoritesMusicTab() {
	t := themeOf()
	_, totalAllInit := a.filteredFavoriteMusic()

	kitResizer("fav-music-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_music_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteMusic()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("music.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavMusicFilter() {
								kitButton("fav-music-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavMusicFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-music-search", &a.favMusicQ, a.t("search.music_placeholder"), a.t("search.music_label"), func() {
						a.favMusicPage = 1
						a.favMusicPageStr = "1"
						resetScroll(a.favMusicScroll)
					})

					kindIdx := 0
					switch a.favMusicKind {
					case gamedata.MusicKindBGM:
						kindIdx = 1
					case gamedata.MusicKindOrchestrion:
						kindIdx = 2
					}
					kindLabels := []string{
						a.tf("music.filter_all", "count", formatInt(totalAllInit)),
						a.t("music.filter_bgm"),
						a.t("music.filter_orch"),
					}
					kitSegmentedTabs("fav-music-kind-tabs", kindIdx, kindLabels, func(next int) {
						switch next {
						case 1:
							a.favMusicKind = gamedata.MusicKindBGM
						case 2:
							a.favMusicKind = gamedata.MusicKindOrchestrion
						default:
							a.favMusicKind = "all"
						}
						a.favMusicPage = 1
						a.favMusicPageStr = "1"
						resetScroll(a.favMusicScroll)
						a.markDirty()
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteMusic()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favMusicPage, 30)
					if page != a.favMusicPage {
						a.favMusicPage = page
						a.favMusicPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_music_title"), a.t("favorites.empty_music_desc"), func() {
								kitButton("fav-go-music", a.t("favorites.browse_music"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabMusic)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("music.empty_title"), a.t("music.empty_desc"), func() {
								kitButton("fav-music-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavMusicFilters()
									a.markDirty()
								})
							})
						} else {
							var snap musicPlayerSnapshot
							if a.musicPlayer != nil {
								snap = a.musicPlayer.Snapshot()
							}
							ui.ScrollView().Key("fav-music-list-scroll").TrackScroll(a.favMusicScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, m := range pageItems {
										isSel := m.Key == a.favSelectedMusicKey
										isPlaying := snap.TrackKey == m.Key && snap.Playing
										a.renderMusicListRow("fav-music-row-"+m.Key, m, isSel, isPlaying, true, &a.scrollFavMusicListKey).OnClick(func() {
											a.selectFavoriteMusic(m.Kind, m.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-music-pg",
							page,
							totalPages,
							&a.favMusicPageStr,
							func(next int) {
								a.favMusicPage = next
								a.favMusicPageStr = strconv.Itoa(next)
								resetScroll(a.favMusicScroll)
							},
						)
					})
				})
			})
		},
		func() {
			targetKey := a.favSelectedMusicKey
			a.renderMusicDetailWithOpts(musicDetailPaneOpts{
				keyPrefix:      "fav-music",
				showOpenInMain: true,
				entry:          a.favMusicDetail,
				slot:           &a.favMusicAudioSlot,
				scroll:         a.favMusicDetailScroll,
				isStillCurrent: func() bool { return a.favSelectedMusicKey == targetKey },
				onJumpQuest:    a.inspectQuestFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavMountFilter() bool {
	return strings.TrimSpace(a.favMountQ) != "" || (a.favMountFilter != "" && a.favMountFilter != "all")
}

func (a *App) resetFavMountFilters() {
	a.favMountQ = ""
	a.favMountFilter = "all"
	a.favMountPage = 1
	a.favMountPageStr = "1"
	resetScroll(a.favMountScroll)
}

func (a *App) renderFavoritesMountsTab() {
	t := themeOf()

	kitResizer("fav-mount-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_mount_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteMounts()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("mounts.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavMountFilter() {
								kitButton("fav-mount-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavMountFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-mount-search", &a.favMountQ, a.t("search.mount_placeholder"), a.t("search.mount_label"), func() {
						a.favMountPage = 1
						a.favMountPageStr = "1"
						resetScroll(a.favMountScroll)
					})

					scopes := []struct{ id, label string }{
						{"all", a.t("mounts.scope_all")},
						{"multi_seat", a.t("mounts.scope_multi_seat")},
						{"airborne", a.t("mounts.scope_airborne")},
						{"with_action", a.t("mounts.scope_with_action")},
						{"with_bgm", a.t("mounts.scope_with_bgm")},
						{"with_item", a.t("mounts.scope_with_item")},
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, sc := range scopes {
							active := a.favMountFilter == sc.id || (a.favMountFilter == "" && sc.id == "all")
							kitToggleChip("fav-mount-flt-"+sc.id, sc.label, "", active, nil).OnClick(func() {
								a.favMountFilter = sc.id
								a.favMountPage = 1
								a.favMountPageStr = "1"
								resetScroll(a.favMountScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteMounts()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favMountPage, 30)
					if page != a.favMountPage {
						a.favMountPage = page
						a.favMountPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_mount_title"), a.t("favorites.empty_mount_desc"), func() {
								kitButton("fav-go-mounts", a.t("favorites.browse_mounts"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabMounts)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("mounts.empty_title"), a.t("mounts.empty_desc"), func() {
								kitButton("fav-mount-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavMountFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-mount-list-scroll").TrackScroll(a.favMountScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, m := range pageItems {
										isSel := m.ID == a.favSelectedMountID
										a.renderMountListRow(fmt.Sprintf("fav-mount-row-%d", m.ID), m, isSel, true, &a.scrollFavMountListToID).OnClick(func() {
											a.selectFavoriteMount(m.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-mount-pg",
							page,
							totalPages,
							&a.favMountPageStr,
							func(next int) {
								a.favMountPage = next
								a.favMountPageStr = strconv.Itoa(next)
								resetScroll(a.favMountScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderMountDetailWithOpts(mountDetailPaneOpts{
				keyPrefix:      "fav-mount",
				showOpenInMain: true,
				mount:          a.favMount,
				scroll:         a.favMountDetailScroll,
				onJumpItem:     a.inspectItemFromOtherTab,
				onJumpBGM:      a.inspectBGMFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavCompanionFilter() bool {
	return strings.TrimSpace(a.favCompanionQ) != "" || (a.favCompanionFilter != "" && a.favCompanionFilter != "all")
}

func (a *App) resetFavCompanionFilters() {
	a.favCompanionQ = ""
	a.favCompanionFilter = "all"
	a.favCompanionPage = 1
	a.favCompanionPageStr = "1"
	resetScroll(a.favCompanionScroll)
}

func (a *App) renderFavoritesCompanionsTab() {
	t := themeOf()

	kitResizer("fav-comp-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_companion_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteCompanions()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("companions.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavCompanionFilter() {
								kitButton("fav-comp-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavCompanionFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-comp-search", &a.favCompanionQ, a.t("search.companion_placeholder"), a.t("search.companion_label"), func() {
						a.favCompanionPage = 1
						a.favCompanionPageStr = "1"
						resetScroll(a.favCompanionScroll)
					})

					scopes := []struct{ id, label string }{
						{"all", a.t("companions.scope_all")},
						{"aoe", a.t("companions.scope_aoe")},
						{"gate", a.t("companions.scope_gate")},
						{"eye", a.t("companions.scope_eye")},
						{"shield", a.t("companions.scope_shield")},
						{"arcana", a.t("companions.scope_arcana")},
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, sc := range scopes {
							active := a.favCompanionFilter == sc.id || (a.favCompanionFilter == "" && sc.id == "all")
							kitToggleChip("fav-comp-flt-"+sc.id, sc.label, "", active, nil).OnClick(func() {
								a.favCompanionFilter = sc.id
								a.favCompanionPage = 1
								a.favCompanionPageStr = "1"
								resetScroll(a.favCompanionScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteCompanions()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favCompanionPage, 30)
					if page != a.favCompanionPage {
						a.favCompanionPage = page
						a.favCompanionPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_companion_title"), a.t("favorites.empty_companion_desc"), func() {
								kitButton("fav-go-companions", a.t("favorites.browse_companions"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabCompanions)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("companions.empty_title"), a.t("companions.empty_desc"), func() {
								kitButton("fav-comp-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavCompanionFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-comp-list-scroll").TrackScroll(a.favCompanionScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, comp := range pageItems {
										isSel := comp.ID == a.favSelectedCompanionID
										a.renderCompanionListRow(fmt.Sprintf("fav-comp-row-%d", comp.ID), comp, isSel, true, &a.scrollFavCompanionToID).OnClick(func() {
											a.selectFavoriteCompanion(comp.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-comp-pg",
							page,
							totalPages,
							&a.favCompanionPageStr,
							func(next int) {
								a.favCompanionPage = next
								a.favCompanionPageStr = strconv.Itoa(next)
								resetScroll(a.favCompanionScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderCompanionDetailWithOpts(companionDetailPaneOpts{
				keyPrefix:      "fav-comp",
				showOpenInMain: true,
				companion:      a.favCompanion,
				scroll:         a.favCompanionDetailScroll,
				onJumpItem:     a.inspectItemFromOtherTab,
			})
		},
	)
}

func (a *App) hasFavTripleTriadFilter() bool {
	return strings.TrimSpace(a.favTTQ) != "" || (a.favTTFilter != "" && a.favTTFilter != "all")
}

func (a *App) resetFavTripleTriadFilters() {
	a.favTTQ = ""
	a.favTTFilter = "all"
	a.favTTPage = 1
	a.favTTPageStr = "1"
	resetScroll(a.favTTScroll)
}

func (a *App) renderFavoritesTripleTriadTab() {
	t := themeOf()

	kitResizer("fav-tt-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_tripletriad_list"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteTripleTriad()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("tripletriad.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavTripleTriadFilter() {
								kitButton("fav-tt-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavTripleTriadFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-tt-search", &a.favTTQ, a.t("search.tripletriad_placeholder"), a.t("search.tripletriad_label"), func() {
						a.favTTPage = 1
						a.favTTPageStr = "1"
						resetScroll(a.favTTScroll)
					})

					scopes := []struct{ id, label string }{
						{"all", a.t("tripletriad.scope_all")},
						{"ex", a.t("tripletriad.scope_ex")},
						{"with_opponent", a.t("tripletriad.scope_with_opponent")},
						{"with_duty", a.t("tripletriad.scope_with_duty")},
						{"sellable", a.t("tripletriad.scope_sellable")},
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, sc := range scopes {
							active := a.favTTFilter == sc.id || (a.favTTFilter == "" && sc.id == "all")
							kitToggleChip("fav-tt-flt-"+sc.id, sc.label, "", active, nil).OnClick(func() {
								a.favTTFilter = sc.id
								a.favTTPage = 1
								a.favTTPageStr = "1"
								resetScroll(a.favTTScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteTripleTriad()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favTTPage, 30)
					if page != a.favTTPage {
						a.favTTPage = page
						a.favTTPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_tripletriad_title"), a.t("favorites.empty_tripletriad_desc"), func() {
								kitButton("fav-go-tt", a.t("favorites.browse_tripletriad"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabTripleTriad)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("tripletriad.empty_title"), a.t("tripletriad.empty_desc"), func() {
								kitButton("fav-tt-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavTripleTriadFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-tt-list-scroll").TrackScroll(a.favTTScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, card := range pageItems {
										isSel := card.ID == a.favSelectedTTCardID
										a.renderTripleTriadListRow(fmt.Sprintf("fav-tt-row-%d", card.ID), card, isSel, true, &a.scrollFavTTListToID).OnClick(func() {
											a.selectFavoriteTripleTriad(card.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-tt-pg",
							page,
							totalPages,
							&a.favTTPageStr,
							func(next int) {
								a.favTTPage = next
								a.favTTPageStr = strconv.Itoa(next)
								resetScroll(a.favTTScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderTripleTriadDetailWithOpts(tripleTriadDetailPaneOpts{
				keyPrefix:      "fav-tt",
				showOpenInMain: true,
				card:           a.favTTCard,
				scroll:         a.favTTDetailScroll,
				onJumpItem:     a.inspectItemFromOtherTab,
				onJumpQuest:    a.inspectQuestFromOtherTab,
				onJumpDuty:     a.inspectDutyFromOtherTab,
				onJumpAch:      a.inspectAchievementFromOtherTab,
			})
		},
	)
}

func (a *App) filteredFavoriteActions() ([]gamedata.JobActionEntry, int) {
	all := a.favoriteActionsAll()
	qRaw := strings.TrimSpace(a.favActionQ)
	qLower := strings.ToLower(qRaw)
	numID := parseSearchNumericID(qRaw)
	flt := a.favActionFilter
	if flt == "" {
		flt = "all"
	}

	filtered := make([]gamedata.JobActionEntry, 0, len(all))
	for _, act := range all {
		switch flt {
		case "pve":
			if act.IsPvP {
				continue
			}
		case "pvp":
			if !act.IsPvP {
				continue
			}
		case "role":
			if !act.IsRoleAction {
				continue
			}
		}
		if qLower != "" && !matchRecordSearch(qLower, numID, act.ID, act.NameCn, act.NameZh, act.NameJa, act.NameEn, act.ClassJobName, act.CategoryName) {
			continue
		}
		filtered = append(filtered, act)
	}
	return filtered, len(all)
}

func (a *App) selectFavoriteAction(actionID int, record bool) {
	if a.service == nil || actionID <= 0 {
		return
	}
	detail := a.service.GetActionDetail(actionID, 0)
	if detail == nil {
		return
	}
	a.favSelectedActionID = actionID
	a.favAction = detail
	resetScroll(a.favActionDetailScroll)
	if record {
		changed := a.records.LastVisited.FavActionID != actionID
		a.records.LastVisited.FavActionID = actionID
		if !a.recordRecent(config.RecordKindAction, actionID) && changed {
			a.saveRecordsAsync()
		}
	}
}

func (a *App) hasFavActionFilter() bool {
	return strings.TrimSpace(a.favActionQ) != "" || (a.favActionFilter != "" && a.favActionFilter != "all")
}

func (a *App) resetFavActionFilters() {
	a.favActionQ = ""
	a.favActionFilter = "all"
	a.favActionPage = 1
	a.favActionPageStr = "1"
	resetScroll(a.favActionScroll)
}

func (a *App) renderFavoritesActionsTab() {
	t := themeOf()

	kitResizer("fav-action-split", &a.listW, itemListMinWidth, itemListMaxWidth, 8, a.t("shell.resize_action_jobs"),
		func() {
			kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						f, _ := a.filteredFavoriteActions()
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Text(a.t("actions.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
								numText(a.tf("common.items_count", "count", formatInt(len(f)))).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
							})
							if a.hasFavActionFilter() {
								kitButton("fav-act-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
									a.resetFavActionFilters()
									a.markDirty()
								})
							}
						})
					})

					a.renderPageSearchInput("fav-act-search", &a.favActionQ, a.t("search.action_all_placeholder"), a.t("search.action_label"), func() {
						a.favActionPage = 1
						a.favActionPageStr = "1"
						resetScroll(a.favActionScroll)
					})

					scopes := []struct{ id, label string }{
						{"all", a.t("common.all")},
						{"pve", a.t("actions.mode_pve")},
						{"pvp", a.t("actions.mode_pvp")},
						{"role", a.t("actions.group_role")},
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, sc := range scopes {
							active := a.favActionFilter == sc.id || (a.favActionFilter == "" && sc.id == "all")
							kitToggleChip("fav-act-flt-"+sc.id, sc.label, "", active, nil).OnClick(func() {
								a.favActionFilter = sc.id
								a.favActionPage = 1
								a.favActionPageStr = "1"
								resetScroll(a.favActionScroll)
								a.markDirty()
							})
						}
					})
				})

				ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
					filtered, totalAll := a.filteredFavoriteActions()
					page, totalPages, start, end := paginateListRange(len(filtered), a.favActionPage, 30)
					if page != a.favActionPage {
						a.favActionPage = page
						a.favActionPageStr = strconv.Itoa(page)
					}
					pageItems := filtered[start:end]
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						if totalAll == 0 {
							kitEmpty(icoStar, a.t("favorites.empty_action_title"), a.t("favorites.empty_action_desc"), func() {
								kitButton("fav-go-act", a.t("favorites.browse_actions"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.navigateTab(tabActions)
									a.markDirty()
								})
							})
						} else if len(pageItems) == 0 {
							kitEmpty(icoSearch, a.t("actions.empty_title"), a.t("actions.empty_desc"), func() {
								kitButton("fav-act-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
									a.resetFavActionFilters()
									a.markDirty()
								})
							})
						} else {
							ui.ScrollView().Key("fav-act-list-scroll").TrackScroll(a.favActionScroll).Style(s.Grow(1), s.Shrink(1)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
									for _, act := range pageItems {
										isSel := act.ID == a.favSelectedActionID
										a.renderActionListRow(fmt.Sprintf("fav-act-row-%d", act.ID), act, isSel, true).OnClick(func() {
											a.selectFavoriteAction(act.ID, true)
											a.markDirty()
										})
									}
								})
							})
						}

						a.renderPaginationBar(
							"fav-act-pg",
							page,
							totalPages,
							&a.favActionPageStr,
							func(next int) {
								a.favActionPage = next
								a.favActionPageStr = strconv.Itoa(next)
								resetScroll(a.favActionScroll)
							},
						)
					})
				})
			})
		},
		func() {
			a.renderActionDetailWithOpts(actionDetailPaneOpts{
				keyPrefix:      "fav-action",
				showOpenInMain: true,
				action:         a.favAction,
				scroll:         a.favActionDetailScroll,
				onJumpQuest:    a.inspectQuestFromOtherTab,
				onJumpAction:   a.inspectActionFromOtherTab,
			})
		},
	)
}
