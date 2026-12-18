package gamedata

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
)

// sameModelBucketKey 作为同模物品哈希桶键：
// 武器/工具/盾牌按 (类型ID, m0, m1) 分桶，防具/饰品按 (类型ID, m0, 0) 分桶。
type sameModelBucketKey struct {
	categoryID int
	m0         uint16
	m1         uint16
}

// sameModelItemMeta 保存单件可参与同模比对的装备/武器/工具/饰品核心模型与展示元数据。
type sameModelItemMeta struct {
	itemID             int
	categoryID         int
	orderMajor         int
	m0, m1, m2         uint16
	s0, s1, s2         uint16
	dyeCount           int
	itemLevel          int
	equipLevel         int
	rarity             int
	classJobCategoryID int
}

// sameModelIndex 预建同模型装备快速检索索引。
type sameModelIndex struct {
	byItemID map[int]sameModelItemMeta
	buckets  map[sameModelBucketKey][]sameModelItemMeta
}

// cabinetItemInfo 保存收藏柜条目的分类与子分类名称。
type cabinetItemInfo struct {
	categoryName    string
	subCategoryName string
}

// specialBonusMeta 保存 ItemSpecialBonus 表的名称与条件文本。
type specialBonusMeta struct {
	name            string
	requirementText string
}

// baseParamMeldMeta 保存 BaseParam 表中用于计算魔晶石镶嵌上限的部位百分比与修正系数。
type baseParamMeldMeta struct {
	slotPercents [23]int // 对应 EquipSlotCategory 1..23
	meldParams   [13]int // 对应 Item.BaseParamModifier 0..12
}

// itemExtraIndices 汇总全部物品扩展解析索引，挂载至 Store。
type itemExtraIndices struct {
	sameModels               sameModelIndex
	cabinetInfoByItem        map[int]cabinetItemInfo
	itemSeriesNames          map[int]string
	itemSpecialBonuses       map[int]specialBonusMeta
	baseParamMeld            map[int]baseParamMeldMeta
	itemLevelSheet           *sqpack.SchemaSheet
	equipRestrictions        map[int]string
	gcExpertSealsByIlvl      map[int]int
	outfitPiecesBySet        map[int][]int
	outfitSetsByPiece        map[int][]int
	materiaByItem            map[int]MateriaEffectInfo
	airshipPartByRow         map[int]CompanyCraftPartStats
	submarinePartByRow       map[int]CompanyCraftPartStats
	companyCraftByResult     map[int][]CompanyCraftRecipeDetail
	usedInCompanyCraftByItem map[int][]UsedInCompanyCraftItem
	usedInCompanyDraftByItem map[int][]CompanyCraftDraftUnlock
	pictureImageByRow        map[int]int
	ornamentByID             map[int]OrnamentDetailInfo
	facewearByGlassesID      map[int]FacewearDetailInfo
	facewearByStyleID        map[int]FacewearDetailInfo
}

// unpackModelParts 将 FF14 Item.ModelMain / ModelSub 的 64 位整数拆分为 4 段 16 位分量。
func unpackModelParts(raw uint64) (p0, p1, p2, p3 uint16) {
	p0 = uint16(raw & 0xFFFF)
	p1 = uint16((raw >> 16) & 0xFFFF)
	p2 = uint16((raw >> 32) & 0xFFFF)
	p3 = uint16((raw >> 48) & 0xFFFF)
	return
}

// isWeaponStyleModel 判断给定主类型与 UI 分类是否采用 3 段武器模型编码 (skel, body, variant)。
func isWeaponStyleModel(orderMajor, categoryID int) bool {
	return orderMajor <= 2 || categoryID == 11
}

// buildSameModelIndex 遍历全量物品，为全部具有有效模型的武器/工具/防具/饰品构建同模哈希索引。
func buildSameModelIndex(
	itemsPrimary map[int]sqpack.Row,
	itemSummaryByID map[int]ItemSummary,
	categories map[int]categoryDict,
	modelCols ItemModelCols,
) sameModelIndex {
	idx := sameModelIndex{
		byItemID: make(map[int]sameModelItemMeta),
		buckets:  make(map[sameModelBucketKey][]sameModelItemMeta),
	}
	if len(itemsPrimary) == 0 || modelCols.ModelMain < 0 {
		return idx
	}

	for itemID, row := range itemsPrimary {
		if itemID <= 0 {
			continue
		}
		summary, ok := itemSummaryByID[itemID]
		if !ok || strings.TrimSpace(summary.NameCn) == "" {
			continue
		}
		catID := summary.CategoryID
		// 排除灵魂水晶（ItemUICategory=62）与非装备/武器/工具/饰品大类
		if catID == 62 {
			continue
		}
		cat, ok := categories[catID]
		if !ok || cat.orderMajor < 1 || cat.orderMajor > 4 {
			continue
		}

		rawMain := row.Uint64At(modelCols.ModelMain)
		m0, m1, m2, _ := unpackModelParts(rawMain)
		if m0 == 0 {
			continue
		}
		var s0, s1, s2 uint16
		if modelCols.ModelSub >= 0 {
			s0, s1, s2, _ = unpackModelParts(row.Uint64At(modelCols.ModelSub))
		}

		dyeCount := row.IntAt(28)
		if modelCols.DyeCount >= 0 {
			dyeCount = row.IntAt(modelCols.DyeCount)
		}

		meta := sameModelItemMeta{
			itemID:             itemID,
			categoryID:         catID,
			orderMajor:         cat.orderMajor,
			m0:                 m0,
			m1:                 m1,
			m2:                 m2,
			s0:                 s0,
			s1:                 s1,
			s2:                 s2,
			dyeCount:           dyeCount,
			itemLevel:          summary.ItemLevel,
			equipLevel:         summary.EquipLevel,
			rarity:             summary.Rarity,
			classJobCategoryID: row.IntAt(43),
		}
		idx.byItemID[itemID] = meta

		bucketKey := sameModelBucketKey{categoryID: catID, m0: m0}
		if isWeaponStyleModel(cat.orderMajor, catID) {
			bucketKey.m1 = m1
		}
		idx.buckets[bucketKey] = append(idx.buckets[bucketKey], meta)
	}

	// 预先按品级升序、物品 ID 升序排列桶内条目，查询时无需重复排序
	for k := range idx.buckets {
		list := idx.buckets[k]
		sort.Slice(list, func(i, j int) bool {
			if list[i].itemLevel != list[j].itemLevel {
				return list[i].itemLevel < list[j].itemLevel
			}
			return list[i].itemID < list[j].itemID
		})
		idx.buckets[k] = list
	}

	return idx
}

// lookupSameModels 依据灰机维基同模规则查询指定装备的模型完全相同、副模型相同与主模型相同物品。
func (s *Service) lookupSameModels(itemID int) *SameModelGroup {
	if s == nil || s.store == nil {
		return nil
	}
	self, ok := s.store.ItemExtra.sameModels.byItemID[itemID]
	if !ok {
		return nil
	}

	weaponModel := isWeaponStyleModel(self.orderMajor, self.categoryID)
	bucketKey := sameModelBucketKey{categoryID: self.categoryID, m0: self.m0}
	if weaponModel {
		bucketKey.m1 = self.m1
	}
	candidates := s.store.ItemExtra.sameModels.buckets[bucketKey]
	if len(candidates) <= 1 {
		return nil
	}

	group := &SameModelGroup{}
	for _, other := range candidates {
		if other.itemID == self.itemID {
			continue
		}
		summary, ok := s.store.ItemSummaryByID[other.itemID]
		if !ok {
			continue
		}
		entry := SameModelItemEntry{
			ItemID:        other.itemID,
			NameCn:        summary.NameCn,
			NameEn:        summary.NameEn,
			NameJa:        summary.NameJa,
			IconID:        summary.IconID,
			ItemLevel:     other.itemLevel,
			EquipLevel:    other.equipLevel,
			Rarity:        other.rarity,
			DyeCount:      other.dyeCount,
			ClassJobLabel: s.store.ClassJobCategories[other.classJobCategoryID],
			SourceSummary: s.buildItemSourceOneLine(other.itemID, summary),
		}

		if weaponModel {
			if other.m2 == self.m2 {
				if other.s0 == self.s0 && other.s1 == self.s1 && other.s2 == self.s2 {
					group.ExactSame = append(group.ExactSame, entry)
				} else if other.s0 == self.s0 && other.s1 == self.s1 {
					group.SubSame = append(group.SubSame, entry)
				} else {
					group.BaseSame = append(group.BaseSame, entry)
				}
			} else {
				group.BaseSame = append(group.BaseSame, entry)
			}
		} else {
			if other.m1 == self.m1 {
				group.ExactSame = append(group.ExactSame, entry)
			} else {
				group.BaseSame = append(group.BaseSame, entry)
			}
		}
	}

	if len(group.ExactSame) == 0 && len(group.SubSame) == 0 && len(group.BaseSame) == 0 {
		return nil
	}
	return group
}

// buildItemSourceOneLine 为同模列表生成紧凑的一句话获取来源摘要。
func (s *Service) buildItemSourceOneLine(itemID int, summary ItemSummary) string {
	lang := s.appLang()
	var parts []string
	add := func(label string) {
		if label != "" && !slices.Contains(parts, label) {
			parts = append(parts, label)
		}
	}
	if summary.IsGilShop {
		add(i18n.T(lang, "detail.src_gil"))
	}
	if summary.IsSpecialShop {
		add(i18n.T(lang, "detail.src_special"))
	}
	if summary.IsCraftable {
		add(i18n.T(lang, "detail.src_craft"))
	}
	if len(s.store.AchievementsByRewardItem[itemID]) > 0 {
		add(i18n.T(lang, "detail.src_achievement"))
	}
	if len(s.store.QuestsByRewardItem[itemID]) > 0 {
		add(i18n.T(lang, "detail.src_quest"))
	}
	for _, lv := range s.store.LevesByItem[itemID] {
		if !lv.IsTurnIn {
			add(i18n.T(lang, "detail.src_leve"))
			break
		}
	}
	if summary.IsGatherable {
		add(i18n.T(lang, "detail.src_gather"))
	}
	if summary.IsRetainerVenture {
		add(i18n.T(lang, "detail.src_retainer"))
	}
	if summary.IsCollectableReward {
		add(i18n.T(lang, "detail.src_collectable_reward"))
	}
	if len(s.store.ItemExtra.companyCraftByResult[itemID]) > 0 {
		add(i18n.T(lang, "detail.src_fc_craft"))
	}
	return strings.Join(parts, " · ")
}

// equipSlotPercentFields 按 EquipSlotCategory (1..23) 精确对应 BaseParam 表中的百分比字段名。
var equipSlotPercentFields = [23]string{
	"OneHandWeaponPercent",
	"OffHandPercent",
	"HeadPercent",
	"ChestPercent",
	"HandsPercent",
	"WaistPercent",
	"LegsPercent",
	"FeetPercent",
	"EarringPercent",
	"NecklacePercent",
	"BraceletPercent",
	"RingPercent",
	"TwoHandWeaponPercent",
	"UnderArmorPercent",
	"ChestHeadPercent",
	"ChestHeadLegsFeetPercent",
	"Unknown0",
	"LegsFeetPercent",
	"HeadChestHandsLegsFeetPercent",
	"ChestLegsGlovesPercent",
	"ChestLegsFeetPercent",
	"Unknown1",
	"Unknown3",
}

// itemLevelFieldByParamID 将 BaseParam ID 映射到 ItemLevel 表的对应字段名，避免依赖固定列序号。
var itemLevelFieldByParamID = map[int]string{
	1:  "Strength",
	2:  "Dexterity",
	3:  "Vitality",
	4:  "Intelligence",
	5:  "Mind",
	6:  "Piety",
	10: "GP",
	11: "CP",
	19: "Tenacity",
	22: "DirectHitRate",
	27: "CriticalHit",
	44: "Determination",
	45: "SkillSpeed",
	46: "SpellSpeed",
	70: "Craftsmanship",
	71: "Control",
	72: "Gathering",
	73: "Perception",
}

// meldParamListByModifier 按 Item.BaseParamModifier (1..12) 列出装备对应的可镶嵌属性列表。
var meldParamListByModifier = map[int][]int{
	1:  {1, 3, 22, 27, 19, 45, 44},   // 坦克
	2:  {1, 3, 22, 27, 45, 44},       // 龙骑/刈镰
	3:  {1, 3, 22, 27, 45, 44},       // 武僧/武士
	4:  {2, 3, 22, 27, 45, 44},       // 远敏
	5:  {4, 3, 22, 27, 46, 44},       // 法系
	6:  {5, 3, 6, 22, 27, 46, 44},    // 治疗
	7:  {1, 2, 3, 22, 27, 45, 44},    // 战斗精英
	8:  {4, 5, 3, 6, 22, 27, 46, 44}, // 魔法导师
	10: {1, 3, 22, 27, 45, 44},       // 力量饰品
	11: {2, 3, 22, 27, 45, 44},       // 忍者/蝰蛇
	12: {2, 3, 22, 27, 45, 44},       // 灵巧饰品
}

func buildBaseParamMeldMap(sheet *sqpack.SchemaSheet) map[int]baseParamMeldMeta {
	out := make(map[int]baseParamMeldMeta)
	if sheet == nil {
		return out
	}
	for id, row := range sheet.Rows {
		if id <= 0 {
			continue
		}
		var meta baseParamMeldMeta
		for i, field := range equipSlotPercentFields {
			meta.slotPercents[i] = sheet.Int(row, field)
		}
		for i := 0; i < 13; i++ {
			meta.meldParams[i] = sheet.Int(row, fmt.Sprintf("MeldParam[%d]", i))
		}
		out[id] = meta
	}
	return out
}

// computeEquipmentMeldCaps 计算可镶嵌装备（MateriaSlotCount > 0）各项属性的镶嵌上限与剩余可镶嵌值。
func (s *Service) computeEquipmentMeldCaps(
	ilvl, equipSlotCat, modifier int,
	canBeHQ bool,
	bonuses []EquipmentStatBonus,
) []EquipmentMeldCap {
	if s == nil || s.store == nil || ilvl <= 0 || equipSlotCat < 1 || equipSlotCat > len(equipSlotPercentFields) {
		return nil
	}
	if modifier < 0 || modifier >= 13 {
		return nil
	}
	ilvlSheet := s.store.ItemExtra.itemLevelSheet
	if ilvlSheet == nil {
		return nil
	}
	ilvlRow, ok := ilvlSheet.Rows[ilvl]
	if !ok {
		return nil
	}

	bonusMap := make(map[int]EquipmentStatBonus, len(bonuses))
	for _, b := range bonuses {
		bonusMap[b.ParamID] = b
	}

	var paramIDs []int
	if modifier == 9 {
		isCraft, isGather := false, false
		for _, b := range bonuses {
			if b.ParamID == 70 || b.ParamID == 71 || b.ParamID == 11 {
				isCraft = true
			}
			if b.ParamID == 72 || b.ParamID == 73 || b.ParamID == 10 {
				isGather = true
			}
		}
		if isCraft {
			paramIDs = append(paramIDs, 70, 71, 11)
		}
		if isGather {
			paramIDs = append(paramIDs, 72, 73, 10)
		}
	} else if list, ok := meldParamListByModifier[modifier]; ok {
		paramIDs = append(paramIDs, list...)
	}
	// 追加装备自带但未在预设列表中的属性
	for _, b := range bonuses {
		if !slices.Contains(paramIDs, b.ParamID) {
			paramIDs = append(paramIDs, b.ParamID)
		}
	}
	if len(paramIDs) == 0 {
		return nil
	}

	out := make([]EquipmentMeldCap, 0, len(paramIDs))
	for _, pid := range paramIDs {
		fieldName, ok := itemLevelFieldByParamID[pid]
		if !ok {
			continue
		}
		ilvlVal := ilvlSheet.Int(ilvlRow, fieldName)
		bpMeta, ok := s.store.ItemExtra.baseParamMeld[pid]
		if !ok || ilvlVal <= 0 {
			continue
		}
		slotPct := bpMeta.slotPercents[equipSlotCat-1]
		meldPct := bpMeta.meldParams[modifier]
		if slotPct <= 0 || meldPct <= 0 {
			continue
		}

		// 游戏内两步四舍五入：先按装备槽位百分比缩放，再按 BaseParamModifier 的 MeldParam 缩放
		slotCap := int(math.Round(float64(ilvlVal*slotPct) / 1000.0))
		capVal := int(math.Round(float64(slotCap*meldPct) / 100.0))
		if capVal <= 0 {
			continue
		}

		b := bonusMap[pid]
		baseCompare := b.ValueNQ
		if canBeHQ && b.ValueHQ > baseCompare {
			baseCompare = b.ValueHQ
		}
		meldable := capVal - baseCompare
		if meldable < 0 {
			meldable = 0
		}

		name := b.Name
		if name == "" {
			name = s.store.BaseParams[pid].name
		}
		if name == "" {
			name = i18n.Tf(s.appLang(), "gamedata.param_fallback", "id", strconv.Itoa(pid))
		}
		out = append(out, EquipmentMeldCap{
			ParamID:  pid,
			Name:     name,
			BaseNQ:   b.ValueNQ,
			BaseHQ:   b.ValueHQ,
			Cap:      capVal,
			Meldable: meldable,
		})
	}
	return out
}

// extractEquipmentSpecialBonus 解析装备的套装效果（ItemSpecialBonus 2/6/10）及区域/神应特殊效果（4/7/8/9/11）。
func (s *Service) extractEquipmentSpecialBonus(row sqpack.Row) (*EquipmentSpecialBonus, string) {
	if s == nil || s.store == nil {
		return nil, ""
	}
	seriesID := row.IntAt(45)
	seriesName := strings.TrimSpace(s.store.ItemExtra.itemSeriesNames[seriesID])

	bonusType := row.IntAt(71)
	switch bonusType {
	case 2, 4, 6, 7, 8, 9, 10, 11:
	default:
		return nil, seriesName
	}

	bonusParam := row.IntAt(72)
	meta := s.store.ItemExtra.itemSpecialBonuses[bonusType]
	title := strings.TrimRight(strings.TrimSpace(meta.name), "：:")
	if title == "" {
		title = i18n.T(s.appLang(), "detail.special_bonus_default")
	}

	reqText := ""
	if bonusType == 6 && bonusParam > 0 {
		reqText = i18n.Tf(s.appLang(), "detail.special_bonus_max_lv", "lv", strconv.Itoa(bonusParam))
	} else if bonusType == 10 && bonusParam > 0 {
		reqText = i18n.Tf(s.appLang(), "detail.special_bonus_set_count", "count", strconv.Itoa(bonusParam))
	} else if strings.TrimSpace(meta.requirementText) != "" && !strings.Contains(meta.requirementText, "<") {
		reqText = strings.TrimSpace(meta.requirementText)
	}

	isSetTier := bonusType == 2 || bonusType == 6
	var entries []EquipmentSpecialBonusEntry
	for i := 0; i < 6; i++ {
		pid := row.IntAt(73 + i*2)
		val := row.IntAt(74 + i*2)
		if pid <= 0 || val == 0 {
			continue
		}
		pName := s.store.BaseParams[pid].name
		if pName == "" {
			pName = i18n.Tf(s.appLang(), "gamedata.param_fallback", "id", strconv.Itoa(pid))
		}
		pieceCount := 0
		if isSetTier {
			pieceCount = i + 2
		}
		entries = append(entries, EquipmentSpecialBonusEntry{
			ParamID:    pid,
			Name:       pName,
			Value:      val,
			IsPercent:  pid == 52, // EXP Bonus 为百分比
			PieceCount: pieceCount,
		})
	}
	if len(entries) == 0 {
		return nil, seriesName
	}

	return &EquipmentSpecialBonus{
		BonusType:       bonusType,
		Title:           title,
		SeriesName:      seriesName,
		RequirementText: reqText,
		Entries:         entries,
	}, seriesName
}

func buildCabinetDetailMap(
	cabinetSheet, cabinetCatSheet, cabinetSubSheet, addonSheet *sqpack.SchemaSheet,
) map[int]cabinetItemInfo {
	out := make(map[int]cabinetItemInfo)
	if cabinetSheet == nil {
		return out
	}
	catNameByID := make(map[int]string)
	if cabinetCatSheet != nil && addonSheet != nil {
		for cid, row := range cabinetCatSheet.Rows {
			addonID := cabinetCatSheet.Int(row, "Category")
			if addonID > 0 {
				if aRow, ok := addonSheet.Rows[addonID]; ok {
					catNameByID[cid] = strings.TrimSpace(addonSheet.Str(aRow, "Text"))
				}
			}
		}
	}
	subNameByID := make(map[int]string)
	if cabinetSubSheet != nil {
		for sid, row := range cabinetSubSheet.Rows {
			subNameByID[sid] = strings.TrimSpace(cabinetSubSheet.Str(row, "Name"))
		}
	}
	for _, row := range cabinetSheet.Rows {
		itemID := cabinetSheet.Int(row, "Item")
		if itemID <= 0 {
			continue
		}
		cid := cabinetSheet.Int(row, "Category")
		sid := cabinetSheet.Int(row, "SubCategory")
		out[itemID] = cabinetItemInfo{
			categoryName:    catNameByID[cid],
			subCategoryName: subNameByID[sid],
		}
	}
	return out
}

func buildEquipRestrictionMap(ercSheet, raceSheet *sqpack.SchemaSheet, appLang i18n.Lang) map[int]string {
	out := make(map[int]string)
	if ercSheet == nil {
		return out
	}
	raceFields := []struct {
		field  string
		raceID int
	}{
		{"Hyur", 1}, {"Elezen", 2}, {"Lalafell", 3}, {"Miqote", 4},
		{"Roegadyn", 5}, {"AuRa", 6}, {"Hrothgar", 7}, {"Viera", 8},
	}
	raceName := func(raceID int) string {
		if raceSheet != nil {
			if r, ok := raceSheet.Rows[raceID]; ok {
				if n := strings.TrimSpace(raceSheet.Str(r, "Masculine")); n != "" {
					return n
				}
				if n := strings.TrimSpace(raceSheet.Str(r, "Feminine")); n != "" {
					return n
				}
			}
		}
		return ""
	}
	for id, row := range ercSheet.Rows {
		if id <= 0 {
			continue
		}
		male := ercSheet.Bool(row, "Male")
		female := ercSheet.Bool(row, "Female")
		var allowedRaces []string
		for _, rf := range raceFields {
			if ercSheet.Bool(row, rf.field) {
				if n := raceName(rf.raceID); n != "" {
					allowedRaces = append(allowedRaces, n)
				}
			}
		}
		allRaces := len(allowedRaces) == len(raceFields)
		if allRaces && male && female {
			continue // 无性别/种族限制
		}
		if len(allowedRaces) == 0 && !male && !female {
			continue
		}
		genderTxt := ""
		if male && !female {
			genderTxt = i18n.T(appLang, "detail.restrict_male")
		} else if female && !male {
			genderTxt = i18n.T(appLang, "detail.restrict_female")
		}
		switch {
		case allRaces && genderTxt != "":
			out[id] = i18n.Tf(appLang, "detail.restrict_only", "cond", genderTxt)
		case !allRaces && len(allowedRaces) > 0 && genderTxt != "":
			out[id] = i18n.Tf(appLang, "detail.restrict_only", "cond", strings.Join(allowedRaces, " / ")+" · "+genderTxt)
		case !allRaces && len(allowedRaces) > 0:
			out[id] = i18n.Tf(appLang, "detail.restrict_only", "cond", strings.Join(allowedRaces, " / "))
		}
	}
	return out
}

func buildOutfitIndices(sheet *sqpack.SchemaSheet) (piecesBySet map[int][]int, setsByPiece map[int][]int) {
	piecesBySet = make(map[int][]int)
	setsByPiece = make(map[int][]int)
	if sheet == nil {
		return
	}
	slotFields := []string{
		"MainHand", "OffHand", "Head", "Body", "Hands", "Legs", "Feet",
		"Earrings", "Necklace", "Bracelets", "Ring",
	}
	for setItemID, row := range sheet.Rows {
		if setItemID <= 0 {
			continue
		}
		var pieces []int
		for _, f := range slotFields {
			pid := sheet.Int(row, f)
			if pid > 0 && !slices.Contains(pieces, pid) {
				pieces = append(pieces, pid)
			}
		}
		if len(pieces) == 0 {
			continue
		}
		piecesBySet[setItemID] = pieces
		for _, pid := range pieces {
			if !slices.Contains(setsByPiece[pid], setItemID) {
				setsByPiece[pid] = append(setsByPiece[pid], setItemID)
			}
		}
	}
	for pid := range setsByPiece {
		sort.Ints(setsByPiece[pid])
	}
	return
}

func buildMateriaEffectMap(sheet *sqpack.SchemaSheet, baseParams map[int]baseParamDict, itemsPrimary map[int]sqpack.Row, appLang i18n.Lang) map[int]MateriaEffectInfo {
	out := make(map[int]MateriaEffectInfo)
	if sheet == nil {
		return out
	}
	for _, row := range sheet.Rows {
		paramID := sheet.Int(row, "BaseParam")
		if paramID <= 0 {
			continue
		}
		paramName := baseParams[paramID].name
		if paramName == "" {
			paramName = i18n.Tf(appLang, "gamedata.param_fallback", "id", strconv.Itoa(paramID))
		}
		for i := 0; i < 16; i++ {
			itemID := sheet.Int(row, fmt.Sprintf("Item[%d]", i))
			val := sheet.Int(row, fmt.Sprintf("Value[%d]", i))
			if itemID <= 0 || val == 0 {
				continue
			}
			reqIlvl := 0
			if ir, ok := itemsPrimary[itemID]; ok {
				reqIlvl = ir.IntAt(11)
			}
			out[itemID] = MateriaEffectInfo{
				ParamID:           paramID,
				ParamName:         paramName,
				Value:             val,
				RequiredItemLevel: reqIlvl,
			}
		}
	}
	return out
}

func buildWorkshopPartStatsMap(sheet *sqpack.SchemaSheet, kind string) map[int]CompanyCraftPartStats {
	out := make(map[int]CompanyCraftPartStats)
	if sheet == nil {
		return out
	}
	for id, row := range sheet.Rows {
		if id <= 0 {
			continue
		}
		rank := sheet.Int(row, "Rank")
		comp := sheet.Int(row, "Components")
		if rank == 0 && comp == 0 {
			continue
		}
		out[id] = CompanyCraftPartStats{
			Kind:            kind,
			Rank:            rank,
			Components:      comp,
			Surveillance:    sheet.Int(row, "Surveillance"),
			Retrieval:       sheet.Int(row, "Retrieval"),
			Speed:           sheet.Int(row, "Speed"),
			Range:           sheet.Int(row, "Range"),
			Favor:           sheet.Int(row, "Favor"),
			RepairMaterials: sheet.Int(row, "RepairMaterials"),
		}
	}
	return out
}

func buildCompanyCraftIndices(
	seqSheet, partSheet, procSheet, supplySheet, draftSheet, typeSheet, draftCatSheet *sqpack.SchemaSheet,
	itemSummaryByID map[int]ItemSummary,
) (
	byResult map[int][]CompanyCraftRecipeDetail,
	usedInCraft map[int][]UsedInCompanyCraftItem,
	usedInDraft map[int][]CompanyCraftDraftUnlock,
) {
	byResult = make(map[int][]CompanyCraftRecipeDetail)
	usedInCraft = make(map[int][]UsedInCompanyCraftItem)
	usedInDraft = make(map[int][]CompanyCraftDraftUnlock)
	if seqSheet == nil || partSheet == nil || procSheet == nil || supplySheet == nil {
		return
	}

	supplyToItem := make(map[int]int, len(supplySheet.Rows))
	for sid, row := range supplySheet.Rows {
		if iid := supplySheet.Int(row, "Item"); iid > 0 {
			supplyToItem[sid] = iid
		}
	}

	typeName := func(tid int) string {
		if typeSheet == nil || tid <= 0 {
			return ""
		}
		if r, ok := typeSheet.Rows[tid]; ok {
			return strings.TrimSpace(typeSheet.Str(r, "Name"))
		}
		return ""
	}
	draftCatName := func(dcid int) string {
		if draftCatSheet == nil || dcid <= 0 {
			return ""
		}
		if r, ok := draftCatSheet.Rows[dcid]; ok {
			return strings.TrimSpace(draftCatSheet.Str(r, "Name"))
		}
		return ""
	}

	draftUnlockItems := make(map[int][]int)

	for seqID, seqRow := range seqSheet.Rows {
		resultItemID := seqSheet.Int(seqRow, "ResultItem")
		if resultItemID <= 0 {
			continue
		}
		resSum, hasRes := itemSummaryByID[resultItemID]
		if !hasRes || strings.TrimSpace(resSum.NameCn) == "" {
			continue
		}

		draftID := seqSheet.Int(seqRow, "CompanyCraftDraft")
		if draftID > 0 && !slices.Contains(draftUnlockItems[draftID], resultItemID) {
			draftUnlockItems[draftID] = append(draftUnlockItems[draftID], resultItemID)
		}

		catName := typeName(seqSheet.Int(seqRow, "CompanyCraftType"))
		if catName == "" {
			catName = draftCatName(seqSheet.Int(seqRow, "CompanyCraftDraftCategory"))
		}
		draftName := ""
		if draftID > 0 && draftSheet != nil {
			if dr, ok := draftSheet.Rows[draftID]; ok {
				draftName = strings.TrimSpace(draftSheet.Str(dr, "Name"))
			}
		}

		matTotals := make(map[int]int)
		var matOrder []int
		totalParts := 0

		for pIdx := 0; pIdx < 8; pIdx++ {
			partID := seqSheet.Int(seqRow, fmt.Sprintf("CompanyCraftPart[%d]", pIdx))
			if partID <= 0 {
				continue
			}
			partRow, ok := partSheet.Rows[partID]
			if !ok {
				continue
			}
			totalParts++
			for prIdx := 0; prIdx < 3; prIdx++ {
				procID := partSheet.Int(partRow, fmt.Sprintf("CompanyCraftProcess[%d]", prIdx))
				if procID <= 0 {
					continue
				}
				procRow, ok := procSheet.Rows[procID]
				if !ok {
					continue
				}
				for sIdx := 0; sIdx < 12; sIdx++ {
					supID := procSheet.Int(procRow, fmt.Sprintf("SupplyItem[%d]", sIdx))
					qty := procSheet.Int(procRow, fmt.Sprintf("SetQuantity[%d]", sIdx))
					sets := procSheet.Int(procRow, fmt.Sprintf("SetsRequired[%d]", sIdx))
					if supID <= 0 || qty <= 0 || sets <= 0 {
						continue
					}
					matItemID := supplyToItem[supID]
					if matItemID <= 0 {
						continue
					}
					if _, seen := matTotals[matItemID]; !seen {
						matOrder = append(matOrder, matItemID)
					}
					matTotals[matItemID] += qty * sets
				}
			}
		}

		if len(matOrder) == 0 {
			continue
		}
		mats := make([]CompanyCraftMaterial, 0, len(matOrder))
		for _, mid := range matOrder {
			ms := itemSummaryByID[mid]
			amt := matTotals[mid]
			mats = append(mats, CompanyCraftMaterial{
				ItemID: mid,
				NameCn: ms.NameCn,
				IconID: ms.IconID,
				Amount: amt,
			})
			usedInCraft[mid] = append(usedInCraft[mid], UsedInCompanyCraftItem{
				SequenceID:   seqID,
				ResultItemID: resultItemID,
				ResultNameCn: resSum.NameCn,
				ResultIconID: resSum.IconID,
				CategoryName: catName,
				Amount:       amt,
			})
		}

		byResult[resultItemID] = append(byResult[resultItemID], CompanyCraftRecipeDetail{
			SequenceID:   seqID,
			CategoryName: catName,
			DraftName:    draftName,
			TotalParts:   totalParts,
			Materials:    mats,
		})
	}

	for mid := range usedInCraft {
		sort.Slice(usedInCraft[mid], func(i, j int) bool {
			return usedInCraft[mid][i].SequenceID < usedInCraft[mid][j].SequenceID
		})
	}

	// 构建部队合建图纸绘制用途索引
	if draftSheet != nil {
		for draftID, dRow := range draftSheet.Rows {
			if draftID <= 0 {
				continue
			}
			dName := strings.TrimSpace(draftSheet.Str(dRow, "Name"))
			if dName == "" {
				continue
			}
			catName := draftCatName(draftSheet.Int(dRow, "CompanyCraftDraftCategory"))
			var mats []CompanyCraftMaterial
			for i := 0; i < 3; i++ {
				reqID := draftSheet.Int(dRow, fmt.Sprintf("RequiredItem[%d]", i))
				reqCnt := draftSheet.Int(dRow, fmt.Sprintf("RequiredItemCount[%d]", i))
				if reqID <= 0 || reqCnt <= 0 {
					continue
				}
				ms := itemSummaryByID[reqID]
				mats = append(mats, CompanyCraftMaterial{
					ItemID: reqID,
					NameCn: ms.NameCn,
					IconID: ms.IconID,
					Amount: reqCnt,
				})
			}
			if len(mats) == 0 {
				continue
			}
			unlockIDs := draftUnlockItems[draftID]
			sort.Ints(unlockIDs)
			unlockRefs := make([]ItemLinkRef, 0, len(unlockIDs))
			for _, uid := range unlockIDs {
				us := itemSummaryByID[uid]
				unlockRefs = append(unlockRefs, ItemLinkRef{
					ItemID:    uid,
					NameCn:    us.NameCn,
					IconID:    us.IconID,
					ItemLevel: us.ItemLevel,
				})
			}
			entry := CompanyCraftDraftUnlock{
				DraftID:      draftID,
				DraftName:    dName,
				CategoryName: catName,
				Materials:    mats,
				UnlockItems:  unlockRefs,
			}
			seenReq := make(map[int]bool, len(mats))
			for _, m := range mats {
				if seenReq[m.ItemID] {
					continue
				}
				seenReq[m.ItemID] = true
				usedInDraft[m.ItemID] = append(usedInDraft[m.ItemID], entry)
			}
		}
		for mid := range usedInDraft {
			sort.Slice(usedInDraft[mid], func(i, j int) bool {
				return usedInDraft[mid][i].DraftID < usedInDraft[mid][j].DraftID
			})
		}
	}

	return
}

func buildOrnamentMap(ornSheet, transSheet *sqpack.SchemaSheet) map[int]OrnamentDetailInfo {
	out := make(map[int]OrnamentDetailInfo)
	if ornSheet == nil {
		return out
	}
	for id, row := range ornSheet.Rows {
		if id <= 0 {
			continue
		}
		name := strings.TrimSpace(ornSheet.Str(row, "Singular"))
		if name == "" {
			continue
		}
		desc := ""
		if transSheet != nil {
			if tr, ok := transSheet.Rows[id]; ok {
				desc = strings.TrimSpace(transSheet.Str(tr, "Text"))
			}
		}
		out[id] = OrnamentDetailInfo{
			ID:          id,
			Name:        name,
			IconID:      ornSheet.Int(row, "Icon"),
			Description: desc,
		}
	}
	return out
}

func buildFacewearMaps(styleSheet, glassesSheet *sqpack.SchemaSheet) (byGlassesID map[int]FacewearDetailInfo, byStyleID map[int]FacewearDetailInfo) {
	byGlassesID = make(map[int]FacewearDetailInfo)
	byStyleID = make(map[int]FacewearDetailInfo)
	if styleSheet == nil || glassesSheet == nil {
		return
	}
	for styleID, row := range styleSheet.Rows {
		if styleID <= 0 {
			continue
		}
		styleName := strings.TrimSpace(styleSheet.Str(row, "Name"))
		var variants []FacewearVariantInfo
		var gIDs []int
		for i := 0; i < 12; i++ {
			gid := styleSheet.Int(row, fmt.Sprintf("Glasses[%d]", i))
			if gid <= 0 {
				continue
			}
			gr, ok := glassesSheet.Rows[gid]
			if !ok {
				continue
			}
			gName := strings.TrimSpace(glassesSheet.Str(gr, "Name"))
			if gName == "" {
				continue
			}
			gIDs = append(gIDs, gid)
			variants = append(variants, FacewearVariantInfo{
				ID:          gid,
				Name:        gName,
				IconID:      glassesSheet.Int(gr, "Icon"),
				Description: strings.TrimSpace(glassesSheet.Str(gr, "Description")),
			})
		}
		if len(variants) == 0 {
			continue
		}
		info := FacewearDetailInfo{
			StyleID:   styleID,
			StyleName: styleName,
			Variants:  variants,
		}
		byStyleID[styleID] = info
		for _, gid := range gIDs {
			byGlassesID[gid] = info
		}
	}
	// 同时补充通过 Glasses.Style 反向关联的条目
	for gid, row := range glassesSheet.Rows {
		if gid <= 0 {
			continue
		}
		if _, exists := byGlassesID[gid]; exists {
			continue
		}
		if sid := glassesSheet.Int(row, "Style"); sid > 0 {
			if info, ok := byStyleID[sid]; ok {
				byGlassesID[gid] = info
			}
		}
	}
	return
}

func buildPictureMap(sheet *sqpack.SchemaSheet) map[int]int {
	out := make(map[int]int)
	if sheet == nil {
		return out
	}
	for id, row := range sheet.Rows {
		if id <= 0 {
			continue
		}
		if img := sheet.Int(row, "Image"); img > 0 {
			out[id] = img
		}
	}
	return out
}

func buildGCSupplySealsMap(sheet *sqpack.SchemaSheet) map[int]int {
	out := make(map[int]int)
	if sheet == nil {
		return out
	}
	for ilvl, row := range sheet.Rows {
		if ilvl <= 0 {
			continue
		}
		if seals := sheet.Int(row, "SealsExpertDelivery"); seals > 0 {
			out[ilvl] = seals
		}
	}
	return out
}

func buildItemSeriesMap(sheet *sqpack.SchemaSheet) map[int]string {
	out := make(map[int]string)
	if sheet == nil {
		return out
	}
	for id, row := range sheet.Rows {
		if id <= 0 {
			continue
		}
		if name := strings.TrimSpace(sheet.Str(row, "Name")); name != "" {
			out[id] = name
		}
	}
	return out
}

func buildItemSpecialBonusMap(sheet *sqpack.SchemaSheet) map[int]specialBonusMeta {
	out := make(map[int]specialBonusMeta)
	if sheet == nil {
		return out
	}
	for id, row := range sheet.Rows {
		if id <= 0 {
			continue
		}
		name := strings.TrimSpace(sheet.Str(row, "Name"))
		req := strings.TrimSpace(sheet.Str(row, "RequirementText"))
		if name != "" || req != "" {
			out[id] = specialBonusMeta{name: name, requirementText: req}
		}
	}
	return out
}

// buildItemOutfitLinks 解析当前物品作为套装包包含的单件装备，或作为单件装备所属的套装幻影化组合。
func (s *Service) buildItemOutfitLinks(itemID int) (pieces []ItemLinkRef, belongsTo []OutfitSetRef) {
	if s == nil || s.store == nil || itemID <= 0 {
		return nil, nil
	}
	makeRef := func(id int) (ItemLinkRef, bool) {
		sum, ok := s.store.ItemSummaryByID[id]
		if !ok || strings.TrimSpace(sum.NameCn) == "" {
			return ItemLinkRef{}, false
		}
		dye := 0
		if r, ok := s.store.ItemsPrimary[id]; ok {
			dye = r.IntAt(28)
		}
		return ItemLinkRef{
			ItemID:    id,
			NameCn:    sum.NameCn,
			IconID:    sum.IconID,
			ItemLevel: sum.ItemLevel,
			DyeCount:  dye,
		}, true
	}

	if pieceIDs := s.store.ItemExtra.outfitPiecesBySet[itemID]; len(pieceIDs) > 0 {
		pieces = make([]ItemLinkRef, 0, len(pieceIDs))
		for _, pid := range pieceIDs {
			if ref, ok := makeRef(pid); ok {
				pieces = append(pieces, ref)
			}
		}
	}

	if setIDs := s.store.ItemExtra.outfitSetsByPiece[itemID]; len(setIDs) > 0 {
		belongsTo = make([]OutfitSetRef, 0, len(setIDs))
		for _, sid := range setIDs {
			setSum, ok := s.store.ItemSummaryByID[sid]
			if !ok || strings.TrimSpace(setSum.NameCn) == "" {
				continue
			}
			var setPieces []ItemLinkRef
			for _, pid := range s.store.ItemExtra.outfitPiecesBySet[sid] {
				if ref, ok := makeRef(pid); ok {
					setPieces = append(setPieces, ref)
				}
			}
			belongsTo = append(belongsTo, OutfitSetRef{
				SetItemID: sid,
				SetName:   setSum.NameCn,
				SetIconID: setSum.IconID,
				Pieces:    setPieces,
			})
		}
	}
	return pieces, belongsTo
}

// resolveItemExtraVisuals 解析飞空艇/潜水艇配件性能、挂画大图、时尚配饰与面部配饰详情。
func (s *Service) resolveItemExtraVisuals(row sqpack.Row) (*CompanyCraftPartStats, int, *OrnamentDetailInfo, *FacewearDetailInfo) {
	if s == nil || s.store == nil {
		return nil, 0, nil, nil
	}
	fgCol := s.store.ItemModelCols.FilterGroup
	if fgCol < 0 {
		fgCol = 13
	}
	adCol := s.store.ItemModelCols.AdditionalData
	fg := row.IntAt(fgCol)
	ad := 0
	if adCol >= 0 {
		ad = row.IntAt(adCol)
	}

	var partStats *CompanyCraftPartStats
	if fg == 28 && ad > 0 {
		if ps, ok := s.store.ItemExtra.airshipPartByRow[ad]; ok {
			cp := ps
			partStats = &cp
		}
	} else if fg == 36 && ad > 0 {
		if ps, ok := s.store.ItemExtra.submarinePartByRow[ad]; ok {
			cp := ps
			partStats = &cp
		}
	}

	paintingImg := 0
	if fg == 34 && ad > 0 {
		paintingImg = s.store.ItemExtra.pictureImageByRow[ad]
	}

	var ornInfo *OrnamentDetailInfo
	var fwInfo *FacewearDetailInfo
	if iaID := row.IntAt(30); iaID > 0 {
		if iaRow, ok := s.store.ItemActions[iaID]; ok {
			actType := iaRow.IntAt(4)
			data0 := iaRow.IntAt(5)
			switch actType {
			case 20086: // 时尚配饰
				if o, ok := s.store.ItemExtra.ornamentByID[data0]; ok {
					cp := o
					ornInfo = &cp
				}
			case 37312: // 面部配饰
				if ad > 0 {
					if fw, ok := s.store.ItemExtra.facewearByGlassesID[ad]; ok {
						cp := fw
						fwInfo = &cp
					} else if fw, ok := s.store.ItemExtra.facewearByStyleID[ad]; ok {
						cp := fw
						fwInfo = &cp
					}
				}
				if fwInfo == nil && data0 > 0 {
					if fw, ok := s.store.ItemExtra.facewearByStyleID[data0]; ok {
						cp := fw
						fwInfo = &cp
					} else if fw, ok := s.store.ItemExtra.facewearByGlassesID[data0]; ok {
						cp := fw
						fwInfo = &cp
					}
				}
			}
		}
	}

	return partStats, paintingImg, ornInfo, fwInfo
}

// buildUsedInShops 汇总本物品在特殊商店中作为兑换货币或素材可换取的全部目标物品列表。
func (s *Service) buildUsedInShops(itemID int) []ShopExchangeUse {
	if s == nil || s.store == nil {
		return nil
	}
	rawUses := s.store.UsedInShopsByItem[itemID]
	if len(rawUses) == 0 {
		return nil
	}

	type mergedUse struct {
		entry    ShopExchangeUse
		seenNPCs map[int]bool
		recvIlvl int
	}
	groups := make(map[string]*mergedUse)
	var keys []string

	for _, raw := range rawUses {
		recvSum, ok := s.store.ItemSummaryByID[raw.ReceiveItemID]
		if !ok || strings.TrimSpace(recvSum.NameCn) == "" {
			continue
		}

		costs := make([]ShopCostItem, 0, len(raw.Costs))
		costKeyParts := make([]string, 0, len(raw.Costs))
		for _, c := range raw.Costs {
			var ci ShopCostItem
			if c.NameCn != "" && c.IconID > 0 {
				ci = ShopCostItem(c)
			} else if sum, ok := s.store.ItemSummaryByID[c.ItemID]; ok {
				ci = ShopCostItem{
					ItemID:         c.ItemID,
					NameCn:         sum.NameCn,
					IconID:         sum.IconID,
					Amount:         c.Amount,
					Collectability: c.Collectability,
				}
			} else {
				costRow := s.store.ItemsPrimary[c.ItemID]
				name := costRow.StringAt(9)
				if name == "" {
					name = i18n.Tf(s.appLang(), "gamedata.currency_fallback", "id", strconv.Itoa(c.ItemID))
				}
				icon := costRow.IntAt(10)
				if icon == 0 {
					icon = 65002
				}
				ci = ShopCostItem{
					ItemID:         c.ItemID,
					NameCn:         name,
					IconID:         icon,
					Amount:         c.Amount,
					Collectability: c.Collectability,
				}
			}
			costs = append(costs, ci)
			costKeyParts = append(costKeyParts, fmt.Sprintf("%d:%d", ci.ItemID, ci.Amount))
		}

		hqFlag := 0
		if raw.ReceiveHQ {
			hqFlag = 1
		}
		mKey := fmt.Sprintf("%d:%d:%d:%s", raw.ReceiveItemID, raw.ReceiveAmount, hqFlag, strings.Join(costKeyParts, "|"))
		grp, exists := groups[mKey]
		if !exists {
			grp = &mergedUse{
				entry: ShopExchangeUse{
					ShopID:        raw.ShopID,
					ShopName:      raw.ShopName,
					ReceiveItemID: raw.ReceiveItemID,
					ReceiveNameCn: recvSum.NameCn,
					ReceiveIconID: recvSum.IconID,
					ReceiveAmount: raw.ReceiveAmount,
					ReceiveHQ:     raw.ReceiveHQ,
					Costs:         costs,
				},
				seenNPCs: make(map[int]bool),
				recvIlvl: recvSum.ItemLevel,
			}
			groups[mKey] = grp
			keys = append(keys, mKey)
		}

		for _, npcID := range raw.NpcIDs {
			if grp.seenNPCs[npcID] || len(grp.entry.NPCs) >= 8 {
				continue
			}
			vendor, ok := resolveVendorNpc(npcID, s.store.NpcNames, s.store.NpcLocations, s.store.TerritoryTypes, s.store.Maps, s.store.PlaceNames)
			if !ok {
				continue
			}
			grp.seenNPCs[npcID] = true
			grp.entry.NPCs = append(grp.entry.NPCs, vendor)
		}
	}

	sort.Slice(keys, func(i, j int) bool {
		gi, gj := groups[keys[i]], groups[keys[j]]
		if gi.recvIlvl != gj.recvIlvl {
			return gi.recvIlvl > gj.recvIlvl
		}
		return gi.entry.ReceiveItemID < gj.entry.ReceiveItemID
	})

	out := make([]ShopExchangeUse, 0, len(keys))
	for _, k := range keys {
		out = append(out, groups[k].entry)
	}
	return out
}
