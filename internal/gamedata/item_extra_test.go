package gamedata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
)

func packModelID(p0, p1, p2, p3 uint16) uint64 {
	return uint64(p0) | (uint64(p1) << 16) | (uint64(p2) << 32) | (uint64(p3) << 48)
}

func makeItemRowWithModel(catID, ilvl, equipLv, dye int, modelMain, modelSub uint64) sqpack.Row {
	r := make(sqpack.Row, 92)
	r[11] = ilvl
	r[15] = catID
	r[28] = dye
	r[40] = equipLv
	r[47] = modelMain
	r[48] = modelSub
	return r
}

func TestSameModelIndexAndLookup(t *testing.T) {
	modelCols := ItemModelCols{
		ModelMain: 47,
		ModelSub:  48,
		DyeCount:  28,
	}
	categories := map[int]categoryDict{
		35: {name: "身体防具", iconID: 60126, orderMajor: 3},
		84: {name: "双剑", iconID: 60109, orderMajor: 1},
		11: {name: "盾", iconID: 60110, orderMajor: 3},
		62: {name: "灵魂水晶", iconID: 60157, orderMajor: 4},
		46: {name: "食品", iconID: 60146, orderMajor: 5},
	}

	itemsPrimary := map[int]sqpack.Row{
		// 防具组：e0131
		101: makeItemRowWithModel(35, 100, 50, 2, packModelID(131, 1, 0, 0), 0),
		102: makeItemRowWithModel(35, 1, 1, 2, packModelID(131, 1, 0, 0), 0),    // 完全同模
		103: makeItemRowWithModel(35, 110, 50, 1, packModelID(131, 2, 0, 0), 0), // 主模型相同（不同变体）
		104: makeItemRowWithModel(35, 120, 50, 0, packModelID(132, 1, 0, 0), 0), // 不同主模型
		// 武器双剑组：w1801 b0080
		201: makeItemRowWithModel(84, 400, 70, 2, packModelID(1801, 80, 1, 0), packModelID(1851, 80, 1, 0)),
		202: makeItemRowWithModel(84, 1, 1, 2, packModelID(1801, 80, 1, 0), packModelID(1851, 80, 1, 0)),    // 完全同模
		203: makeItemRowWithModel(84, 405, 70, 2, packModelID(1801, 80, 1, 0), packModelID(1851, 80, 2, 0)), // 副模型变体不同 -> SubSame
		204: makeItemRowWithModel(84, 405, 70, 1, packModelID(1801, 80, 2, 0), packModelID(1851, 80, 2, 0)), // 主模型变体不同 -> BaseSame
		205: makeItemRowWithModel(84, 410, 70, 0, packModelID(1801, 81, 1, 0), packModelID(1851, 81, 1, 0)), // 不同 bXXXX，不应匹配
		// 灵魂水晶与食品不应参与
		301: makeItemRowWithModel(62, 30, 30, 0, packModelID(1, 1, 0, 0), 0),
		302: makeItemRowWithModel(62, 30, 30, 0, packModelID(1, 1, 0, 0), 0),
		401: makeItemRowWithModel(46, 100, 0, 0, packModelID(1, 1, 0, 0), 0),
	}

	summaries := map[int]ItemSummary{
		101: {ID: 101, NameCn: "鹿角长袍", CategoryID: 35, ItemLevel: 100, EquipLevel: 50, IsCraftable: true},
		102: {ID: 102, NameCn: "鹿角长袍（复制品）", CategoryID: 35, ItemLevel: 1, EquipLevel: 1, IsSpecialShop: true},
		103: {ID: 103, NameCn: "鹿式长袍", CategoryID: 35, ItemLevel: 110, EquipLevel: 50, IsGilShop: true},
		104: {ID: 104, NameCn: "其他长袍", CategoryID: 35, ItemLevel: 120, EquipLevel: 50},
		201: {ID: 201, NameCn: "鹊", CategoryID: 84, ItemLevel: 400, EquipLevel: 70},
		202: {ID: 202, NameCn: "鹊（复制品）", CategoryID: 84, ItemLevel: 1, EquipLevel: 1, IsSpecialShop: true},
		203: {ID: 203, NameCn: "鹊·异色副手", CategoryID: 84, ItemLevel: 405, EquipLevel: 70},
		204: {ID: 204, NameCn: "鹊·优雷卡", CategoryID: 84, ItemLevel: 405, EquipLevel: 70},
		205: {ID: 205, NameCn: "不同形态双剑", CategoryID: 84, ItemLevel: 410, EquipLevel: 70},
		301: {ID: 301, NameCn: "骑士之证", CategoryID: 62, ItemLevel: 30, EquipLevel: 30},
		302: {ID: 302, NameCn: "战士之证", CategoryID: 62, ItemLevel: 30, EquipLevel: 30},
		401: {ID: 401, NameCn: "水煮蛋", CategoryID: 46, ItemLevel: 100},
	}

	store := &Store{
		AppLang:         i18n.LangZH,
		ItemsPrimary:    itemsPrimary,
		ItemSummaryByID: summaries,
		Categories:      categories,
		ItemExtra: itemExtraIndices{
			sameModels: buildSameModelIndex(itemsPrimary, summaries, categories, modelCols),
		},
	}
	svc := NewService(store)

	// 1. 验证防具同模归类
	armorSM := svc.lookupSameModels(101)
	if armorSM == nil {
		t.Fatalf("期望防具 #101 存在同模型物品")
	}
	if len(armorSM.ExactSame) != 1 || armorSM.ExactSame[0].ItemID != 102 {
		t.Fatalf("期望防具模型完全相同物品为 [#102]，实际: %+v", armorSM.ExactSame)
	}
	if len(armorSM.SubSame) != 0 {
		t.Fatalf("防具不应出现副模型相同分组: %+v", armorSM.SubSame)
	}
	if len(armorSM.BaseSame) != 1 || armorSM.BaseSame[0].ItemID != 103 {
		t.Fatalf("期望防具主模型相同物品为 [#103]，实际: %+v", armorSM.BaseSame)
	}
	if armorSM.ExactSame[0].SourceSummary == "" {
		t.Fatalf("期望同模物品生成非空来源摘要")
	}

	// 2. 验证武器同模归类（含完全同模、副模型同型、主模型同型与不同 bXXXX 隔离）
	wpnSM := svc.lookupSameModels(201)
	if wpnSM == nil {
		t.Fatalf("期望武器 #201 存在同模型物品")
	}
	if len(wpnSM.ExactSame) != 1 || wpnSM.ExactSame[0].ItemID != 202 {
		t.Fatalf("期望武器完全同模为 [#202]，实际: %+v", wpnSM.ExactSame)
	}
	if len(wpnSM.SubSame) != 1 || wpnSM.SubSame[0].ItemID != 203 {
		t.Fatalf("期望武器副模型相同为 [#203]，实际: %+v", wpnSM.SubSame)
	}
	if len(wpnSM.BaseSame) != 1 || wpnSM.BaseSame[0].ItemID != 204 {
		t.Fatalf("期望武器主模型相同为 [#204]，实际: %+v", wpnSM.BaseSame)
	}

	// 3. 验证灵魂水晶与食品被排除
	if svc.lookupSameModels(301) != nil {
		t.Fatalf("灵魂水晶不应产生同模型结果")
	}
	if svc.lookupSameModels(401) != nil {
		t.Fatalf("非装备食品不应产生同模型结果")
	}
}

func TestMeldCapsAndOutfitAndCompanyCraft(t *testing.T) {
	ilvlSheet := makeSchemaSheet(map[int]map[string]any{
		705: {
			"Mind":          3819,
			"Vitality":      3932,
			"CriticalHit":   2610,
			"Determination": 2610,
			"DirectHitRate": 2610,
			"Piety":         2610,
			"SpellSpeed":    2610,
		},
	})
	bpSheet := makeSchemaSheet(map[int]map[string]any{
		3:  {"ChestPercent": 135, "MeldParam[6]": 90},
		5:  {"ChestPercent": 135, "MeldParam[6]": 100},
		6:  {"ChestPercent": 135, "MeldParam[6]": 100},
		22: {"ChestPercent": 135, "MeldParam[6]": 100},
		27: {"ChestPercent": 135, "MeldParam[6]": 100},
		44: {"ChestPercent": 135, "MeldParam[6]": 100},
		46: {"ChestPercent": 135, "MeldParam[6]": 100},
	})
	mirageSheet := makeSchemaSheet(map[int]map[string]any{
		45094: {"Head": 2642, "Body": 2965, "Feet": 3747},
	})

	piecesBySet, setsByPiece := buildOutfitIndices(mirageSheet)
	if len(piecesBySet[45094]) != 3 || len(setsByPiece[2965]) != 1 || setsByPiece[2965][0] != 45094 {
		t.Fatalf("套装幻影化双向索引异常: pieces=%v sets=%v", piecesBySet, setsByPiece)
	}

	store := &Store{
		AppLang: i18n.LangZH,
		BaseParams: map[int]baseParamDict{
			3:  {name: "耐力"},
			5:  {name: "精神"},
			6:  {name: "信仰"},
			22: {name: "直击"},
			27: {name: "暴击"},
			44: {name: "信念"},
			46: {name: "咏唱速度"},
		},
		ItemExtra: itemExtraIndices{
			baseParamMeld:  buildBaseParamMeldMap(bpSheet),
			itemLevelSheet: ilvlSheet,
		},
	}
	svc := NewService(store)

	caps := svc.computeEquipmentMeldCaps(705, 4, 6, false, []EquipmentStatBonus{
		{ParamID: 5, Name: "精神", ValueNQ: 516, ValueHQ: 516},
		{ParamID: 3, Name: "耐力", ValueNQ: 478, ValueHQ: 478},
		{ParamID: 27, Name: "暴击", ValueNQ: 352, ValueHQ: 352},
		{ParamID: 44, Name: "信念", ValueNQ: 246, ValueHQ: 246},
	})
	byPID := make(map[int]EquipmentMeldCap)
	for _, c := range caps {
		byPID[c.ParamID] = c
	}
	if byPID[3].Cap != 478 || byPID[3].Meldable != 0 {
		t.Fatalf("耐力镶嵌上限计算错误: %+v", byPID[3])
	}
	if byPID[27].Cap != 352 || byPID[27].Meldable != 0 {
		t.Fatalf("暴击镶嵌上限计算错误: %+v", byPID[27])
	}
	if byPID[44].Cap != 352 || byPID[44].Meldable != 106 {
		t.Fatalf("信念可镶嵌值计算错误，期望 106: %+v", byPID[44])
	}
	if byPID[22].Cap != 352 || byPID[22].Meldable != 352 {
		t.Fatalf("未自带副属性直击可镶嵌值计算错误，期望 352: %+v", byPID[22])
	}
}

func TestItemExtraRealClientIntegration(t *testing.T) {
	cfg := config.LoadAppConfigFromEnv(filepath.Join("..", "..", ".env"))
	resolved, err := config.ValidateAndResolve(cfg)
	if err != nil {
		t.Skipf("本地未配置可用 FF14 客户端，跳过真实物品扩展解析集成测试: %v", err)
	}
	store, err := LoadGameDataStoreWithSchemas(resolved, os.DirFS(filepath.Join("..", "..", "schemas")))
	if err != nil {
		t.Fatalf("加载真实游戏数据失败: %v", err)
	}
	defer store.Close()

	svc := NewService(store)

	// 1. 武器同模：#24680 鹊 -> #28312 鹊（复制品）完全同模，#24696 鹊·优雷卡主模型相同
	if d := svc.GetItemDetail(24680); d != nil {
		if d.SameModels == nil {
			t.Fatalf("期望武器 #24680 存在同模型装备")
		}
		foundExact, foundBase := false, false
		for _, e := range d.SameModels.ExactSame {
			if e.ItemID == 28312 {
				foundExact = true
			}
		}
		for _, e := range d.SameModels.BaseSame {
			if e.ItemID == 24696 {
				foundBase = true
			}
		}
		if !foundExact || !foundBase {
			t.Fatalf("武器 #24680 同模归类异常: exact=%v base=%v (exactLen=%d baseLen=%d)", foundExact, foundBase, len(d.SameModels.ExactSame), len(d.SameModels.BaseSame))
		}
	}

	// 2. 防具同模：#7403 鹿角长袍
	if d := svc.GetItemDetail(7403); d != nil {
		if d.SameModels == nil || len(d.SameModels.BaseSame) == 0 {
			t.Fatalf("期望防具 #7403 存在主模型相同物品")
		}
	}

	// 3. 魔晶石镶嵌上限 & 稀有品筹备军票：#46918 改良型仪仗御敌护甲
	if d := svc.GetItemDetail(46918); d != nil {
		if d.EquipmentStats == nil || len(d.EquipmentStats.MeldCaps) == 0 {
			t.Fatalf("期望 #46918 存在魔晶石镶嵌上限对比表")
		}
		if d.ExpertDeliverySeals <= 0 {
			t.Fatalf("期望 #46918 存在稀有品筹备军票数值")
		}
	}

	// 4. 套装幻影化双向关联：#45094 梦幻套装 <-> #2642
	if d := svc.GetItemDetail(45094); d != nil && len(d.OutfitPieces) == 0 {
		t.Fatalf("期望套装 #45094 包含单件装备列表")
	}
	if d := svc.GetItemDetail(2642); d != nil && len(d.BelongsToOutfits) == 0 {
		t.Fatalf("期望装备 #2642 关联到所属幻影套装")
	}

	// 5. 挂画、时尚配饰、面部配饰、潜水艇配件与用于商店兑换
	if d := svc.GetItemDetail(37091); d != nil && d.PaintingImageID <= 0 {
		t.Fatalf("期望风景画 #37091 解析出 PaintingImageID")
	}
	if d := svc.GetItemDetail(44258); d != nil && d.OrnamentInfo == nil {
		t.Fatalf("期望时尚配饰 #44258 解析出 OrnamentInfo")
	}
	if d := svc.GetItemDetail(44266); d != nil && (d.FacewearInfo == nil || len(d.FacewearInfo.Variants) == 0) {
		t.Fatalf("期望面部配饰 #44266 解析出全套款式 Variants")
	}
	if d := svc.GetItemDetail(24360); d != nil && d.WorkshopPartStats == nil {
		t.Fatalf("期望潜水艇部件 #24360 解析出 WorkshopPartStats")
	}
	if d := svc.GetItemDetail(28); d != nil && len(d.UsedInShops) == 0 {
		t.Fatalf("期望亚拉戈诗学神典石 #28 解析出 UsedInShops")
	}
}
