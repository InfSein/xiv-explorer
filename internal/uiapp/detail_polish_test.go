package uiapp

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/ai"
	"github.com/InfSein/xiv-explorer/internal/config"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
	"github.com/egoist/mygo/ui"
)

func buildSyntheticBGRA8Tex(w, h int, r, g, b, a byte) []byte {
	const texHdrSz = 80
	raw := make([]byte, texHdrSz+w*h*4)
	binary.LittleEndian.PutUint32(raw[0:4], 0x800000)
	binary.LittleEndian.PutUint32(raw[4:8], sqpack.TexFormatB8G8R8A8)
	binary.LittleEndian.PutUint16(raw[8:10], uint16(w))
	binary.LittleEndian.PutUint16(raw[10:12], uint16(h))
	binary.LittleEndian.PutUint16(raw[12:14], 1)
	raw[14] = 1
	raw[15] = 1
	binary.LittleEndian.PutUint32(raw[28:32], texHdrSz)
	for i := texHdrSz; i < len(raw); i += 4 {
		raw[i] = b
		raw[i+1] = g
		raw[i+2] = r
		raw[i+3] = a
	}
	return raw
}

func buildSyntheticReaderWithIconTex(t *testing.T, iconID int, texRaw []byte) *sqpack.GameReader {
	t.Helper()
	tmp := t.TempDir()
	sqDir := filepath.Join(tmp, "sqpack", "ffxiv")
	if err := os.MkdirAll(sqDir, 0o755); err != nil {
		t.Fatal(err)
	}
	prefix := filepath.Join(sqDir, "060000.win32")

	// Type 4 fileInfo: header(24) + chunk(20) + blockSize(2) = 46 -> pad fi.size to 128 bytes
	const (
		fiSize   = 128
		texHdrSz = 80
		blkHdrSz = 16
	)
	payload := texRaw[texHdrSz:]
	blkTotal := blkHdrSz + len(payload)
	datBuf := make([]byte, fiSize+texHdrSz+blkTotal)
	binary.LittleEndian.PutUint32(datBuf[0:4], fiSize)
	binary.LittleEndian.PutUint32(datBuf[4:8], 4) // fileTypeTexture
	binary.LittleEndian.PutUint32(datBuf[8:12], uint32(len(texRaw)))
	binary.LittleEndian.PutUint32(datBuf[20:24], 1) // chunkCount
	// textureChunkInfo: offset=texHdrSz, compressed=blkTotal, uncompressed=len(payload), blockOffset=0, blockCount=1
	binary.LittleEndian.PutUint32(datBuf[24:28], texHdrSz)
	binary.LittleEndian.PutUint32(datBuf[28:32], uint32(blkTotal))
	binary.LittleEndian.PutUint32(datBuf[32:36], uint32(len(payload)))
	binary.LittleEndian.PutUint32(datBuf[36:40], 0)
	binary.LittleEndian.PutUint32(datBuf[40:44], 1)
	binary.LittleEndian.PutUint16(datBuf[44:46], uint16(blkTotal))

	// texture header + uncompressed data chunk
	copy(datBuf[fiSize:fiSize+texHdrSz], texRaw[:texHdrSz])
	chkPos := fiSize + texHdrSz
	binary.LittleEndian.PutUint32(datBuf[chkPos:chkPos+4], blkHdrSz)
	binary.LittleEndian.PutUint32(datBuf[chkPos+8:chkPos+12], 32000) // uncompressed marker
	binary.LittleEndian.PutUint32(datBuf[chkPos+12:chkPos+16], uint32(len(payload)))
	copy(datBuf[chkPos+blkHdrSz:], payload)

	if err := os.WriteFile(prefix+".dat0", datBuf, 0o644); err != nil {
		t.Fatal(err)
	}

	idxPath := sqpack.IconResourcePath(iconID, "", false)
	h, err := sqpack.CalculateIndexHash(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	idxData := make([]byte, 2048+16)
	copy(idxData[0:8], "SqPack\x00\x00")
	binary.LittleEndian.PutUint32(idxData[12:16], 1024)
	binary.LittleEndian.PutUint32(idxData[1024+8:1024+12], 2048)
	binary.LittleEndian.PutUint32(idxData[1024+12:1024+16], 16)
	binary.LittleEndian.PutUint32(idxData[2048:2052], uint32(h))
	binary.LittleEndian.PutUint32(idxData[2052:2056], uint32(h>>32))
	binary.LittleEndian.PutUint32(idxData[2056:2060], 0)
	if err := os.WriteFile(prefix+".index", idxData, 0o644); err != nil {
		t.Fatal(err)
	}
	return sqpack.NewGameReader(tmp)
}

func TestItemRecipeCrystalsCollapseGilAndNoSourcePolish(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	var manyUsed []gamedata.UsedInRecipeItem
	for i := 1; i <= 12; i++ {
		manyUsed = append(manyUsed, gamedata.UsedInRecipeItem{
			RecipeID:       900 + i,
			ResultItemID:   9000 + i,
			ResultNameCn:   fmt.Sprintf("折叠测试成品%02d", i),
			CraftJobName:   "裁衣匠",
			RecipeLevel:    100,
			AmountRequired: 1,
		})
	}
	item := gamedata.ItemSummary{
		ID:           41001,
		NameCn:       "星辰丝绸礼服",
		NameJa:       "アストラルドレス",
		NameEn:       "Astral Dress",
		CategoryID:   35,
		CategoryName: "身体防具",
		ItemLevel:    710,
		EquipLevel:   100,
		CanBeHQ:      true,
		IsCraftable:  true,
	}
	noSrc := gamedata.ItemSummary{
		ID:           41099,
		NameCn:       "绝境纪念武器",
		CategoryName: "单手剑",
		ItemLevel:    715,
	}
	detailMain := &gamedata.ItemDetail{
		ItemSummary: item,
		PriceLow:    1234,
		IsSellable:  true,
		EquipmentStats: &gamedata.EquipmentStats{
			DefensePhys:   500,
			DefensePhysHQ: 555,
			Bonuses: []gamedata.EquipmentStatBonus{
				{Name: "信念", ValueNQ: 80, ValueHQ: 95},
			},
		},
		ConsumableEffect: &gamedata.ConsumableEffect{
			TypeName:    "食物",
			DurationSec: 1800,
			Params: []gamedata.ConsumableParamBonus{
				{Name: "暴击", ValueNQ: 10, MaxNQ: 100, ValueHQ: 12, MaxHQ: 125, IsRelative: true},
			},
		},
		Recipes: []gamedata.RecipeDetail{{
			ID:           778899,
			CraftJobName: "裁衣匠",
			ResultItemID: 41001,
			ResultAmount: 1,
			RecipeLevel:  100,
			Stars:        3,
			Difficulty:   6600,
			Quality:      12000,
			Durability:   70,
		}},
		RecipeTrees: []gamedata.RecipeTreeNode{{
			ItemID:        41001,
			NameCn:        "星辰丝绸礼服",
			YieldPerCraft: 1,
			Children: []gamedata.RecipeTreeNode{{
				ItemID:         41002,
				NameCn:         "普通丝线",
				AmountPerCraft: 2,
				YieldPerCraft:  1,
			}},
			Crystals: []gamedata.RecipeCrystalNode{{
				ItemID: 12,
				NameCn: "雷之水晶",
				Amount: 8,
			}},
		}},
		UsedInRecipes: manyUsed,
	}
	detailNoSrc := &gamedata.ItemDetail{ItemSummary: noSrc}

	store := &gamedata.Store{
		PrimaryLang:     sqpack.LangChineseSimplified,
		ItemSummaries:   []gamedata.ItemSummary{item, noSrc},
		ItemSummaryByID: map[int]gamedata.ItemSummary{41001: item, 41099: noSrc},
	}

	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.tab = tabWorkbench
	app.refreshItemList()
	app.selectedItemID = 41001
	app.selectedDetail = detailMain

	tt := ui.NewTester(app.View, 1366, 768)

	// 1. 出售价格与金币使用特殊字符 \uE049，不再显示「金币」二字
	if !tt.HasText("1,234 "+xivGlyphGil) || tt.HasText("1,234 金币") {
		t.Fatalf("出售价格应使用 Gil 图标字形且不显示「金币」: %v", tt.Texts())
	}

	// 2. 配方标题行同行右侧显示「裁衣匠100级★★★配方」与「Recipe #778899」
	if !tt.HasText("裁衣匠100级★★★配方") || !tt.HasText("Recipe #778899") {
		t.Fatalf("配方标题行缺少预期职业星级或 Recipe 编号: %v", tt.Texts())
	}
	jobRect, okJob := tt.Find("裁衣匠100级★★★配方")
	recTitleRect, okTitle := tt.Find("制作配方")
	if !okJob || !okTitle || math.Abs(float64(jobRect.Y-recTitleRect.Y)) > 12 {
		t.Fatalf("制作职业与制作配方标题应在同行: title=%+v job=%+v", recTitleRect, jobRect)
	}

	// 3. 「显示水晶素材」默认关闭，开启后显示「雷之水晶」
	if app.showRecipeCrystals || tt.HasText("雷之水晶") {
		t.Fatalf("默认不应显示水晶素材「雷之水晶」: show=%v texts=%v", app.showRecipeCrystals, tt.Texts())
	}
	if !tt.HasText("普通丝线") {
		t.Fatalf("非水晶素材应默认显示: %v", tt.Texts())
	}
	if err := tt.Click(app.t("detail.show_crystals")); err != nil {
		t.Fatalf("点击显示水晶素材开关失败: %v", err)
	}
	if !app.showRecipeCrystals || !tt.HasText("雷之水晶") {
		t.Fatalf("开启显示水晶素材后应渲染「雷之水晶」: show=%v texts=%v", app.showRecipeCrystals, tt.Texts())
	}

	// 4. 超过 10 项的「用于制作」默认自动折叠，向下滚动到视野内后点击标题展开
	if tt.HasText("折叠测试成品01") {
		t.Fatalf("超过 10 项的「用于制作」默认应折叠")
	}
	tt.Scroll(ui.Point{X: 650, Y: 400}, 0, 260)
	if err := tt.Click(app.t("detail.used_in")); err != nil {
		t.Fatalf("点击展开「用于制作」失败: %v", err)
	}
	if !tt.HasText("折叠测试成品01") {
		t.Fatalf("点击折叠标题后应展开显示子项")
	}

	// 5. HQ/NQ 切换只显示当前品质数值（先滚回顶部以确保 HQ 切换按钮在视口内）
	tt.Scroll(ui.Point{X: 650, Y: 400}, 0, -260)
	if !tt.HasText("555") || tt.HasText("500") || !tt.HasText("+95") || tt.HasText("+80") {
		t.Fatalf("HQ 模式下应隐藏 NQ 数值: %v", tt.Texts())
	}
	if err := tt.Click(app.t("detail.hq_toggle_to_nq")); err != nil {
		t.Fatalf("点击 HQ 图标切换为 NQ 失败: %v", err)
	}
	if !tt.HasText("500") || tt.HasText("555") || !tt.HasText("+80") || tt.HasText("+95") {
		t.Fatalf("NQ 模式下应隐藏 HQ 数值: %v", tt.Texts())
	}

	// 6. 无来源提示新文案
	app.selectedItemID = 41099
	app.selectedDetail = detailNoSrc
	app.SyncUI()
	tt.Frame()
	wantNoSrc := "未解析到该物品的获取途径，可能出自副本，活动或商城，或是尚未正式实装。"
	if !tt.HasText(wantNoSrc) {
		t.Fatalf("无来源文案未更新为预期内容: %v", tt.Texts())
	}
}

func TestDetailPagesCopyLevesDutiesCompanionsAndActionsPolish(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()

	q1 := gamedata.QuestEntry{
		ID: 68001, NameCn: "主线试炼", NameJa: "メインクエスト", NameEn: "Main Trial",
	}
	lv1 := gamedata.LeveEntry{
		ID: 501, NameCn: "制作委派", NameJa: "製作稼業", NameEn: "Crafting Leve",
		LeveKind: "craft", LeveKindLabel: "制作理符", AllowanceCost: 10, TimeLimit: 20,
		ExpReward: 1000, GilReward: 500,
	}
	d1 := gamedata.DutyEntry{
		ID: 801, NameCn: "绝境考验", NameJa: "絶コンテンツ", NameEn: "Ultimate Duty",
		PartyCount: 1, MembersPerParty: 8, TotalPlayers: 8,
		TanksPerParty: 2, HealersPerParty: 2, MeleesPerParty: 2, RangedPerParty: 2,
		ItemLevelRequired: 700,
		AllowUndersized:   false,
		AllowLimitedJobs:  true,
		AllowPhoenixDown:  true,
		AllowReplacement:  true,
	}
	m1 := gamedata.MountEntry{
		ID: 101, NameCn: "陆行鸟", NameJa: "チョコボ", NameEn: "Chocobo",
	}
	c1 := gamedata.CompanionEntry{
		ID: 201, NameCn: "小莫古力", NameJa: "マメット・モーグリ", NameEn: "Wind-up Moogle",
		HP: 450, Cost: 20, Attack: 60, Defense: 40, Speed: 4,
		StrengthEye: true,
	}
	ttCard := gamedata.TripleTriadCardEntry{
		ID: 301, NameCn: "光之战士", NameJa: "光の戦士", NameEn: "Warrior of Light",
		Rarity: 5, Top: 9, Right: 8, Bottom: 7, Left: 6,
	}
	pldJob := gamedata.JobSkillGroup{
		ID: 19, NameCn: "骑士", NameJa: "ナイト", NameEn: "Paladin", Abbreviation: "PLD",
		RoleGroup: gamedata.JobRoleTank, PvEJobCount: 3, PvETraitCount: 1,
	}
	act1 := gamedata.JobActionEntry{ID: 10, Source: "action", NameCn: "先锋剑", NameJa: "ファストブレード", NameEn: "Fast Blade", ClassJobID: 19, ClassJobName: "骑士", Level: 1, RecastTime100ms: 25, PrimaryJobID: 19}
	act2 := gamedata.JobActionEntry{ID: 20, Source: "action", NameCn: "战逃反应", NameJa: "ファイト・オア・フライト", NameEn: "Fight or Flight", ClassJobID: 19, ClassJobName: "骑士", Level: 2, RecastTime100ms: 600, PrimaryJobID: 19}
	act3 := gamedata.JobActionEntry{ID: 30, Source: "action", NameCn: "无描述技能", NameJa: "アクション", NameEn: "Action", ClassJobID: 19, ClassJobName: "骑士", Level: 0, RecastTime100ms: 300, PrimaryJobID: 19}
	tr1 := gamedata.JobTraitEntry{ID: 55, NameCn: "忠义之盾", NameJa: "忠義の盾", NameEn: "Oath Mastery", Level: 20, ClassJobID: 19, Description: "提升防御力"}
	rosterPLD := &gamedata.JobSkillRoster{
		Job:           pldJob,
		PvEJobActions: []int{10, 20, 30},
		PvETraits:     []gamedata.JobTraitEntry{tr1},
	}

	store := &gamedata.Store{
		PrimaryLang:         sqpack.LangChineseSimplified,
		Quests:              []gamedata.QuestEntry{q1},
		QuestByID:           map[int]gamedata.QuestEntry{68001: q1},
		Leves:               []gamedata.LeveEntry{lv1},
		LeveByID:            map[int]gamedata.LeveEntry{501: lv1},
		Duties:              []gamedata.DutyEntry{d1},
		DutyByID:            map[int]gamedata.DutyEntry{801: d1},
		Mounts:              []gamedata.MountEntry{m1},
		MountByID:           map[int]gamedata.MountEntry{101: m1},
		Companions:          []gamedata.CompanionEntry{c1},
		CompanionByID:       map[int]gamedata.CompanionEntry{201: c1},
		TripleTriadCards:    []gamedata.TripleTriadCardEntry{ttCard},
		TripleTriadCardByID: map[int]gamedata.TripleTriadCardEntry{301: ttCard},
		JobSkillGroups:      []gamedata.JobSkillGroup{pldJob},
		JobRosterByID:       map[int]*gamedata.JobSkillRoster{19: rosterPLD},
		Actions:             []gamedata.JobActionEntry{act1, act2, act3},
		ActionByID:          map[int]gamedata.JobActionEntry{10: act1, 20: act2, 30: act3},
	}

	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady

	tt := ui.NewTester(app.View, 1366, 768)

	copyChecks := []struct {
		tab    activeTab
		setup  func()
		wantZH string
		wantJA string
		wantEN string
	}{
		{tabQuests, func() { app.selectQuest(68001) }, "主线试炼", "メインクエスト", "Main Trial"},
		{tabLeves, func() { app.selectLeve(501) }, "制作委派", "製作稼業", "Crafting Leve"},
		{tabDuties, func() { app.selectDuty(801) }, "绝境考验", "絶コンテンツ", "Ultimate Duty"},
		{tabMounts, func() { app.selectMount(101) }, "陆行鸟", "チョコボ", "Chocobo"},
		{tabCompanions, func() { app.selectCompanion(201) }, "小莫古力", "マメット・モーグリ", "Wind-up Moogle"},
		{tabTripleTriad, func() { app.selectTripleTriadCard(301) }, "光之战士", "光の戦士", "Warrior of Light"},
	}
	for _, cc := range copyChecks {
		app.tab = cc.tab
		cc.setup()
		app.SyncUI()
		tt.Frame()
		if err := tt.Click(app.t("detail.copy_name")); err != nil {
			t.Fatalf("tab=%v 点击主名称复制按钮失败: %v", cc.tab, err)
		}
		if tt.Clipboard() != cc.wantZH {
			t.Fatalf("tab=%v 主名称复制剪贴板不符: got=%q want=%q", cc.tab, tt.Clipboard(), cc.wantZH)
		}
		if err := tt.Click(app.t("detail.copy_name") + " (JA)"); err != nil {
			t.Fatalf("tab=%v 点击日文名称复制按钮失败: %v", cc.tab, err)
		}
		if tt.Clipboard() != cc.wantJA {
			t.Fatalf("tab=%v 日文名称复制剪贴板不符: got=%q want=%q", cc.tab, tt.Clipboard(), cc.wantJA)
		}
		if err := tt.Click(app.t("detail.copy_name") + " (EN)"); err != nil {
			t.Fatalf("tab=%v 点击英文名称复制按钮失败: %v", cc.tab, err)
		}
		if tt.Clipboard() != cc.wantEN {
			t.Fatalf("tab=%v 英文名称复制剪贴板不符: got=%q want=%q", cc.tab, tt.Clipboard(), cc.wantEN)
		}
	}

	// 理符详情：顶栏无类型胶囊、三栏条显示理符类型、下方独立模块显示消耗与时限
	app.tab = tabLeves
	app.selectLeve(501)
	app.SyncUI()
	tt.Frame()
	if !tt.HasText("理符类型") || !tt.HasText("消耗与时限") {
		t.Fatalf("理符详情缺少理符类型或独立消耗与时限模块: %v", tt.Texts())
	}
	if !tt.HasText("时间限制：20分钟\n该理符会消耗10个理符限额") {
		t.Fatalf("理符消耗与时限格式异常: %v", tt.Texts())
	}
	favRect, okFav := tt.Find(app.t("favorites.add_btn"))
	kindRect, okKind := tt.Find("制作理符")
	if !okFav || !okKind || kindRect.Y <= favRect.Y+favRect.H {
		t.Fatalf("理符类型应位于详情内容区而非加入收藏按钮右侧顶栏: fav=%+v kind=%+v", favRect, kindRect)
	}

	// 副本详情：装备品级要求、无职能规模、常驻显示不允许解除限制、无限定职业、不死鸟之尾/中途参战
	app.tab = tabDuties
	app.selectDuty(801)
	app.SyncUI()
	tt.Frame()
	for _, want := range []string{"装备品级要求", "8 人", "不允许解除限制", "允许使用不死鸟之尾", "允许中途参战"} {
		if !tt.HasText(want) {
			t.Fatalf("副本详情缺少预期文案 %q: %v", want, tt.Texts())
		}
	}
	for _, forbid := range []string{"平均品级", "允许限定职业", "2防护"} {
		if tt.HasText(forbid) {
			t.Fatalf("副本详情不应再展示 %q: %v", forbid, tt.Texts())
		}
	}

	// 宠物详情：速度与特效新文案
	app.tab = tabCompanions
	app.selectCompanion(201)
	app.SyncUI()
	tt.Frame()
	if !tt.HasText("★★★★") || !tt.HasText(`对"搜索眼"能够造成更高的伤害`) {
		t.Fatalf("宠物速度或特效格式未更新: %v", tt.Texts())
	}
	if tt.HasText("4 级") || tt.HasText("对搜索眼特效") {
		t.Fatalf("宠物页面不应保留旧版速度或特效文案: %v", tt.Texts())
	}

	// 技能列表移除 CD、无描述显示 "-"、技能/特性详情支持复制名称
	app.tab = tabActions
	app.selectedActionJobID = 19
	app.actionMode = "pve"
	app.actionPvESubTab = "job"
	app.selectAction(20, false)
	app.SyncUI()
	tt.Frame()
	if !tt.HasText("2级") || !tt.HasText("-") || tt.HasText("30秒") {
		t.Fatalf("技能列表卡片未移除 CD 或未显示 '-': %v", tt.Texts())
	}
	if err := tt.Click(app.t("detail.copy_name")); err != nil {
		t.Fatalf("技能详情复制主名称失败: %v", err)
	}
	if tt.Clipboard() != "战逃反应" {
		t.Fatalf("技能详情复制剪贴板不符: %q", tt.Clipboard())
	}
	app.actionPvESubTab = "trait"
	app.selectActionTrait(tr1)
	app.SyncUI()
	tt.Frame()
	if err := tt.Click(app.t("detail.copy_name")); err != nil {
		t.Fatalf("特性详情复制主名称失败: %v", err)
	}
	if tt.Clipboard() != "忠义之盾" {
		t.Fatalf("特性详情复制剪贴板不符: %q", tt.Clipboard())
	}
}

func TestMusicVolumePersistPlaylistIconsSettingsAndPopovers(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)

	var questList []gamedata.QuestEntry
	bgmVars := make(map[int]map[string]int)
	for i := 1; i <= 3; i++ {
		qid := 68000 + i
		questList = append(questList, gamedata.QuestEntry{
			ID:     qid,
			NameCn: fmt.Sprintf("音乐任务%d", i),
			Level:  90,
		})
		bgmVars[qid] = map[string]int{"BGM": 10}
	}
	questByID := make(map[int]gamedata.QuestEntry, len(questList))
	for _, q := range questList {
		questByID[q.ID] = q
	}
	musicEntry := gamedata.MusicEntry{
		Key: "bgm:10", Kind: gamedata.MusicKindBGM, ID: 10,
		Title: "重生之境序曲", NameJa: "Prelude", NameEn: "Prelude",
		File: "music/ffxiv/BGM_Prelude.scd", FileStem: "BGM_Prelude", FileExists: true,
	}
	iconTexRaw := buildSyntheticBGRA8Tex(8, 8, 80, 140, 220, 255)
	iconReader := buildSyntheticReaderWithIconTex(t, 500, iconTexRaw)
	defer iconReader.Close()

	icon500 := gamedata.IconEntry{
		ID:             500,
		GroupID:        0,
		Code:           "000500",
		DefaultVariant: "",
		Variants:       []gamedata.IconVariantInfo{{Variant: "", HasStd: true, StdSource: gamedata.IconSourceCN}},
	}
	store := &gamedata.Store{
		CNReader:      iconReader,
		PrimaryReader: iconReader,
		HasCN:         true,
		CNVersion:     "2026.10.01",
		LoadTimeMs:    42,
		PrimaryLang:   sqpack.LangChineseSimplified,
		Quests:        questList,
		QuestByID:     questByID,
		QuestBGMVars:  bgmVars,
		Music:         []gamedata.MusicEntry{musicEntry},
		BGMs:          []gamedata.MusicEntry{musicEntry},
		MusicByKey:    map[string]gamedata.MusicEntry{"bgm:10": musicEntry},
		BGMByID:       map[int]gamedata.MusicEntry{10: musicEntry},
		Icons:         []gamedata.IconEntry{icon500},
		IconByID:      map[int]gamedata.IconEntry{500: icon500},
		IconGroups:    []gamedata.IconGroupInfo{{GroupID: 0, Code: "000000", RangeLabel: "000000 – 000999", Count: 1}},
		IconsByGroup:  map[int][]gamedata.IconEntry{0: {icon500}},
		JobSkillGroups: []gamedata.JobSkillGroup{{
			ID: 1, NameCn: "剑术师", Abbreviation: "GLA", PvEJobCount: 1,
		}},
		Actions: []gamedata.JobActionEntry{{ID: 99, NameCn: "剑术技能", IconID: 500, ClassJobID: 1, Level: 1}},
	}
	store.ActionByID = map[int]gamedata.JobActionEntry{99: store.Actions[0]}

	svc := gamedata.NewService(store)
	st := svc.GetSystemStatus()
	app.service = svc
	app.status = &st
	app.mode = modeReady
	app.refreshMusicList()
	app.selectMusic(gamedata.MusicKindBGM, 10)

	tt := ui.NewTester(app.View, 1366, 768)

	// 1. 音乐详情顶栏不再显示右侧「BGM」类型标签，且关联任务尾行对齐
	app.tab = tabMusic
	app.SyncUI()
	tt.Frame()
	bgmPillCount := 0
	for _, txt := range tt.Texts() {
		if txt == app.t("music.kind_bgm") {
			bgmPillCount++
		}
	}
	if bgmPillCount > 1 {
		t.Fatalf("音乐详情加入收藏按钮右侧不应再展示 BGM 类型标签（仅左侧列表行允许出现 1 次），实际 %d 次: %v", bgmPillCount, tt.Texts())
	}
	q1, ok1 := tt.Find("音乐任务1 #68001")
	q3, ok3 := tt.Find("音乐任务3 #68003")
	if !ok1 || !ok3 || math.Abs(float64(q1.W-q3.W)) > 1.0 {
		t.Fatalf("音乐关联任务末行宽度应与首行一致: q1=%+v q3=%+v", q1, q3)
	}

	// 2. 调节音量后持久化，并验证重新实例化 App 恢复音量
	app.setMusicVolume(33)
	app.Close()
	app2 := NewApp("2.0.0", dataDir, os.DirFS(filepath.Join("..", "..", "schemas")))
	defer app2.Close()
	if app2.musicVolume != 33 {
		t.Fatalf("重启后未恢复持久化音量 33，实际: %.1f", app2.musicVolume)
	}
	app2.service = svc
	app2.status = &st
	app2.mode = modeReady

	// 3. 列表播放空闲时无提示文案且播放模式仅显示图标（只保留无障碍 Label 1 处，无可见文本节点）
	app2.createPlaylist("常听列表")
	app2.tab = tabPlaylists
	app2.ensurePlaylistSelection()
	tt2 := ui.NewTester(app2.View, 1366, 768)
	modeLoopCount := 0
	for _, txt := range tt2.Texts() {
		if txt == app2.t("playlists.mode_loop") {
			modeLoopCount++
		}
	}
	if tt2.HasText(app2.t("playlists.dock_idle")) || modeLoopCount > 1 {
		t.Fatalf("列表播放空闲提示文案与模式文本不应直接展示: %v", tt2.Texts())
	}
	if err := tt2.Click(app2.t("playlists.mode_single")); err != nil {
		t.Fatalf("通过无障碍名称点击单曲循环图标失败: %v", err)
	}
	if app2.playlistMode != config.PlaylistModeSingle {
		t.Fatalf("单曲循环图标切换未生效: %v", app2.playlistMode)
	}

	// 4. 图标页面不再展示「仅高清」「含 HQ」筛选按钮
	app2.tab = tabIcons
	app2.refreshIcons(false)
	tt2.Frame()
	if tt2.HasText(app2.t("icons.filter_hr1")) || tt2.HasText(app2.t("icons.filter_hq")) {
		t.Fatalf("图标页面筛选栏不应再展示「仅高清」「含 HQ」: %v", tt2.Texts())
	}

	// 5. 技能/图标复制图片到剪贴板及音乐右键导出文件
	var copiedPNG []byte
	app2.clipboardImageWriter = func(b []byte) error {
		copiedPNG = append([]byte(nil), b...)
		return nil
	}
	app2.copyIconImageToClipboard(500, "", true)
	if len(copiedPNG) < 16 || !bytes.HasPrefix(copiedPNG, []byte("\x89PNG")) {
		t.Fatalf("复制技能/图标图片到剪贴板未生成有效 PNG: len=%d", len(copiedPNG))
	}

	app2.musicAudioSlot.key = "bgm:10"
	app2.musicAudioSlot.detail = &gamedata.MusicAudioDetail{
		File:     "music/ffxiv/BGM_Prelude.scd",
		Playable: true,
		OggData:  []byte("OggS-test-payload"),
		RawSCD:   []byte("SEDBSSCF-test"),
	}
	var exportedOGG []byte
	app2.musicExportHook = func(entry gamedata.MusicEntry, asOGG bool, data []byte) {
		if asOGG {
			exportedOGG = data
		}
	}
	app2.exportMusicEntryAudio(musicEntry, true)
	if string(exportedOGG) != "OggS-test-payload" {
		t.Fatalf("音乐右键导出 OGG 数据异常: %q", string(exportedOGG))
	}

	actSpec := app2.buildActionContextSpec(store.Actions[0])
	if !actSpec.canCopyImage || actSpec.copyImageIconID != 500 {
		t.Fatalf("技能右键菜单规格未启用图片复制: %+v", actSpec)
	}
	musicSpec := app2.buildMusicContextSpec(musicEntry)
	if musicSpec.musicEntry == nil || musicSpec.musicEntry.ID != 10 {
		t.Fatalf("音乐右键菜单规格缺少加入列表与导出字段: %+v", musicSpec)
	}

	// 6. 设置页精简与打开目录按钮、ET 弹窗移除客户端状态、品牌菜单移除外观切换
	app2.tab = tabSettings
	app2.SyncUI()
	tt2.Frame()
	for _, want := range []string{"数据来源", "数据加载耗时", "42 ms", "打开"} {
		if !tt2.HasText(want) {
			t.Fatalf("设置页缺少预期内容 %q: %v", want, tt2.Texts())
		}
	}
	for _, forbid := range []string{"FF14 游戏客户端", "提供国服简体中文客户端数据", "提供国际服英日文客户端数据", "保存后将重新读取本地数据", "数据概览"} {
		if tt2.HasText(forbid) {
			t.Fatalf("设置页不应再显示 %q: %v", forbid, tt2.Texts())
		}
	}
	verCount := 0
	for _, txt := range tt2.Texts() {
		if txt == "v"+app2.appVersion {
			verCount++
		}
	}
	if verCount > 1 {
		t.Fatalf("设置页顶部右侧不应再重复显示版本徽章 %q（仅允许左上角品牌栏 1 处），实际 %d 次: %v", "v"+app2.appVersion, verCount, tt2.Texts())
	}
	var openedPaths []string
	app2.openPathHook = func(path string, isFile bool) {
		openedPaths = append(openedPaths, fmt.Sprintf("%t:%s", isFile, path))
	}
	tt2.Scroll(ui.Point{X: 680, Y: 400}, 0, 1200)
	if err := tt2.Click("打开"); err != nil {
		t.Fatalf("点击设置页「打开」按钮失败: %v", err)
	}
	if len(openedPaths) != 1 || !strings.Contains(openedPaths[0], "config.json") {
		t.Fatalf("点击首个打开按钮应打开配置文件所在位置: %+v", openedPaths)
	}

	if err := tt2.Click(app2.t("shell.status_btn_label")); err != nil {
		t.Fatalf("点击 ET 按钮失败: %v", err)
	}
	hasExactClientStatus := false
	for _, txt := range tt2.Texts() {
		if txt == app2.t("shell.client_status") {
			hasExactClientStatus = true
			break
		}
	}
	if hasExactClientStatus || tt2.HasText(app2.t("common.readonly_mode")) || !tt2.HasText("2026.10.01") {
		t.Fatalf("ET 弹出面板应移除客户端状态并保留版本信息: %v", tt2.Texts())
	}
	app2.statusPopoverOpen = false

	if err := tt2.Click(appBrandTitle); err != nil {
		t.Fatalf("打开品牌菜单失败: %v", err)
	}
	textsAfterBrand := tt2.Texts()
	for _, themeOpt := range []string{"浅色外观", "深色外观", "跟随系统外观"} {
		if slices.Contains(textsAfterBrand, themeOpt) {
			t.Fatalf("品牌菜单不应再显示 %q: %v", themeOpt, textsAfterBrand)
		}
	}
}

func TestTranslatorChoiceMemoryAndHistoryAndAssistantHistory(t *testing.T) {
	dataDir := t.TempDir()

	store := &gamedata.Store{
		HasCN:       true,
		HasGlobal:   true,
		PrimaryLang: sqpack.LangChineseSimplified,
		ItemSummaries: []gamedata.ItemSummary{
			{ID: 1, NameCn: "金币", NameJa: "ギル", NameEn: "Gil"},
			{ID: 2, NameCn: "铁矿", NameJa: "鉄鉱", NameEn: "Iron Ore"},
			{ID: 3, NameCn: "生铁矿", NameJa: "鉄鉱", NameEn: "Raw Iron"},
		},
	}
	svc := gamedata.NewService(store)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			var req ai.ChatRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "text/event-stream")
			if len(req.Tools) == 0 {
				fmt.Fprint(w, `data: {"model":"gpt-4o","choices":[{"delta":{"content":"已翻译结果"},"finish_reason":"stop"}]}`+"\n\n")
				fmt.Fprint(w, "data: [DONE]\n\n")
				return
			}
			fmt.Fprint(w, `data: {"model":"gpt-4o","choices":[{"delta":{"content":"助手回答正文"},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	app := newZHApp(t, dataDir)
	app.service = svc
	app.mode = modeReady
	app.aiClientFactory = func(c ai.Config) *ai.Client {
		return ai.NewClient(c).WithHTTPClient(srv.Client())
	}
	app.SaveAIConfig(srv.URL, "sk-test", "gpt-4o")

	// 1. 术语匹配：相同原文「鉄鉱」存在两个候选（铁矿 / 生铁矿），默认只选 1 个
	app.tab = tabTranslator
	app.transSourceText = "鉄鉱とギルを入手する"
	app.MatchTranslatorGlossary()

	var ironIdxs []int
	gilIdx := -1
	for i, it := range app.transTerms {
		if it.Term.Source == "鉄鉱" {
			ironIdxs = append(ironIdxs, i)
		}
		if it.Term.Source == "ギル" {
			gilIdx = i
		}
	}
	if len(ironIdxs) != 2 || gilIdx < 0 {
		t.Fatalf("期望匹配到 2 个「鉄鉱」和 1 个「ギル」，实际: %+v", app.transTerms)
	}
	if !app.transTerms[ironIdxs[0]].Selected || app.transTerms[ironIdxs[1]].Selected {
		t.Fatalf("同名术语应默认仅选中第 1 项: %+v", app.transTerms)
	}

	// 点击选中第 2 个「鉄鉱」，自动取消第 1 个；同时取消选中「ギル」
	chosenTarget := app.transTerms[ironIdxs[1]].Term.Target
	app.setGlossaryTermSelected(ironIdxs[1], true)
	app.setGlossaryTermSelected(gilIdx, false)
	if app.transTerms[ironIdxs[0]].Selected || !app.transTerms[ironIdxs[1]].Selected {
		t.Fatalf("勾选同原文另一项后应互斥取消前一项: %+v", app.transTerms)
	}

	app.StartTranslation()
	if len(app.aiHistory.Translations) != 1 {
		t.Fatalf("开始翻译完成后应写入 1 条历史记录: %+v", app.aiHistory.Translations)
	}

	// 2. 智能助手发两条会话并记录历史
	app.tab = tabAssistant
	app.SendAssistantPrompt("第一段会话问题")
	if len(app.aiHistory.AssistantSessions) != 1 {
		t.Fatalf("智能助手回答后应保存 1 段对话历史: %+v", app.aiHistory.AssistantSessions)
	}
	app.ClearAssistantChat()
	app.SendAssistantPrompt("第二段会话问题")
	if len(app.aiHistory.AssistantSessions) != 2 {
		t.Fatalf("开启新对话后再次提问应保留 2 段对话历史: %+v", app.aiHistory.AssistantSessions)
	}
	app.Close()

	// 3. 模拟重启创建新 App 实例：验证术语记忆自动生效、翻译历史与对话历史均可查看/切换/删除/清空
	app2 := newZHApp(t, dataDir)
	defer app2.Close()
	app2.service = svc
	app2.mode = modeReady

	app2.tab = tabTranslator
	app2.transSourceText = "鉄鉱とギルを入手する"
	app2.MatchTranslatorGlossary()
	var selectedTargets []string
	for _, it := range app2.transTerms {
		if it.Selected {
			selectedTargets = append(selectedTargets, it.Term.Target)
		}
	}
	if !slices.Equal(selectedTargets, []string{chosenTarget}) {
		t.Fatalf("重启后匹配术语未应用记忆选择（仅选 %s 且取消ギル），实际: %+v", chosenTarget, app2.transTerms)
	}

	tt := ui.NewTester(app2.View, 1366, 768)
	if err := tt.Click(app2.t("translator.history_btn") + " (1)"); err != nil {
		t.Fatalf("打开翻译历史抽屉失败: %v", err)
	}
	app2.transSourceText = ""
	app2.transResultText = ""
	app2.transTerms = nil
	if err := tt.Click("鉄鉱とギルを入手する"); err != nil {
		t.Fatalf("点击加载历史翻译记录失败: %v", err)
	}
	if app2.transResultText != "已翻译结果" || len(app2.transTerms) != 1 || app2.transTerms[0].Term.Target != chosenTarget {
		t.Fatalf("加载历史翻译记录内容不完整: result=%q terms=%+v", app2.transResultText, app2.transTerms)
	}
	if err := tt.Click(app2.t("translator.history_clear_all")); err != nil {
		t.Fatalf("清空翻译历史失败: %v", err)
	}
	if len(app2.aiHistory.Translations) != 0 {
		t.Fatalf("清空翻译历史后应为 0 条")
	}

	app2.tab = tabAssistant
	app2.SyncUI()
	tt.Frame()
	if err := tt.Click(app2.t("assistant.history_btn") + " (2)"); err != nil {
		t.Fatalf("打开智能助手历史抽屉失败: %v", err)
	}
	if err := tt.Click("第一段会话问题"); err != nil {
		t.Fatalf("切换智能助手历史会话失败: %v", err)
	}
	if len(app2.assistMessages) != 2 || app2.assistMessages[0].Content != "第一段会话问题" {
		t.Fatalf("切换后的智能助手对话消息异常: %+v", app2.assistMessages)
	}
	if err := tt.Click(app2.t("assistant.history_clear_all")); err != nil {
		t.Fatalf("清空智能助手对话历史失败: %v", err)
	}
	if len(app2.aiHistory.AssistantSessions) != 0 || os.IsNotExist(func() error {
		_, e := os.Stat(config.AIHistoryFilePath(dataDir))
		return e
	}()) {
		t.Fatalf("清空对话历史异常或 ai_history.json 未写入")
	}
}

func TestItemDetailSameModelAndEnhancementsUI(t *testing.T) {
	dataDir := t.TempDir()
	app := newZHApp(t, dataDir)
	defer app.Close()
	app.mode = modeReady
	app.tab = tabWorkbench
	app.selectedItemID = 1001
	app.selectedDetail = &gamedata.ItemDetail{
		ItemSummary: gamedata.ItemSummary{
			ID:           1001,
			NameCn:       "测试主装备",
			NameEn:       "Test Main Gear",
			NameJa:       "テスト主装備",
			CategoryName: "双剑",
			ItemLevel:    720,
			EquipLevel:   100,
			CanBeHQ:      true,
		},
		StackSize:           1,
		PriceLow:            1500,
		PriceLowHQ:          1650,
		IsSellable:          true,
		IsIndisposable:      true,
		IsEquipment:         true,
		DyeCount:            2,
		ExpertDeliverySeals: 2059,
		EquipmentStats: &gamedata.EquipmentStats{
			WeaponKind:                 "physical",
			DamagePhys:                 130,
			DamagePhysHQ:               144,
			MateriaSlotCount:           2,
			IsAdvancedMeldingPermitted: true,
			ItemSeriesName:             "测试套装",
			Bonuses: []gamedata.EquipmentStatBonus{
				{ParamID: 2, Name: "灵巧", ValueNQ: 400, ValueHQ: 444},
				{ParamID: 27, Name: "暴击", ValueNQ: 200, ValueHQ: 222},
			},
			MeldCaps: []gamedata.EquipmentMeldCap{
				{ParamID: 27, Name: "暴击", BaseNQ: 200, BaseHQ: 222, Cap: 350, Meldable: 128},
			},
			SpecialBonus: &gamedata.EquipmentSpecialBonus{
				BonusType:       2,
				Title:           "套装效果",
				SeriesName:      "测试套装",
				RequirementText: "",
				Entries: []gamedata.EquipmentSpecialBonusEntry{
					{ParamID: 2, Name: "灵巧", Value: 15, PieceCount: 2},
				},
			},
		},
		EquipmentAttributes: &gamedata.EquipmentAttributes{
			CanExtractMateria:        true,
			IsProjectable:            true,
			CanDesynth:               true,
			DesynthClassJobName:      "锻铁匠",
			DesynthSkillLevel:        720,
			DyeCount:                 2,
			CanStoreInGlamourDresser: true,
			CanStoreInArmoire:        true,
			CabinetCategoryName:      "职业专用装备",
			CabinetSubCategoryName:   "忍者装备",
			RepairLevel:              90,
			MeldLevel:                100,
			EquipRestrictionText:     "仅限男性",
		},
		SameModels: &gamedata.SameModelGroup{
			ExactSame: []gamedata.SameModelItemEntry{
				{ItemID: 2001, NameCn: "完全同模双剑", ItemLevel: 1, EquipLevel: 1, DyeCount: 2, SourceSummary: "特殊兑换"},
			},
			SubSame: []gamedata.SameModelItemEntry{
				{ItemID: 2002, NameCn: "副模异色双剑", ItemLevel: 700, EquipLevel: 100, DyeCount: 1, SourceSummary: "配方制作"},
			},
			BaseSame: []gamedata.SameModelItemEntry{
				{ItemID: 2003, NameCn: "主模异色双剑", ItemLevel: 710, EquipLevel: 100, DyeCount: 0, SourceSummary: "任务奖励"},
			},
		},
		BelongsToOutfits: []gamedata.OutfitSetRef{
			{
				SetItemID: 45094,
				SetName:   "梦幻套装",
				Pieces: []gamedata.ItemLinkRef{
					{ItemID: 1001, NameCn: "测试主装备"},
					{ItemID: 2965, NameCn: "梦幻衣"},
				},
			},
		},
	}

	for _, sz := range [][2]float32{{1366, 768}, {1024, 640}} {
		tt := ui.NewTester(app.View, sz[0], sz[1])
		tt.Frame()
		for _, want := range []string{
			app.t("detail.custom_order_btn"),
			app.t("detail.same_model_title"),
			app.t("detail.same_model_exact"),
			app.t("detail.same_model_sub"),
			app.t("detail.same_model_base"),
			"完全同模双剑",
			"主模异色双剑",
			app.t("detail.meld_caps_title"),
			app.t("detail.belongs_outfit_title"),
		} {
			if !tt.HasText(want) {
				t.Fatalf("视口 %.0fx%.0f 详情页未渲染预期文本 %q", sz[0], sz[1], want)
			}
		}

		// 1. 验证探索区/套装专属效果位于基本属性下方、副属性上方
		dmgRect, okDmg := tt.Find(app.t("detail.phys_dmg"))
		spRect, okSp := tt.Find("套装效果 · 测试套装")
		subRect, okSub := tt.Find("暴击")
		if !okDmg || !okSp || !okSub {
			t.Fatalf("未找到装备基本性能/特殊效果/副属性定位: dmg=%v sp=%v sub=%v", okDmg, okSp, okSub)
		}
		if !(dmgRect.Y < spRect.Y && spRect.Y < subRect.Y) {
			t.Fatalf("特殊效果应位于基本性能下方、副属性上方: dmgY=%.1f spY=%.1f subY=%.1f", dmgRect.Y, spRect.Y, subRect.Y)
		}

		// 2. 验证「属性对比与魔晶石镶嵌上限」默认折叠，点击展开后显示表头
		if tt.HasText(app.t("detail.meld_col_avail")) {
			t.Fatalf("魔晶石镶嵌上限模块应默认折叠，不应直接展示「可镶嵌值」列头")
		}
	}

	// 3. 验证展开魔晶石镶嵌上限以及自定义排序弹窗（置顶同模型装备 + 持久化 + 恢复默认）
	tt := ui.NewTester(app.View, 1366, 768)
	if err := tt.Click(app.t("detail.meld_caps_title")); err != nil {
		t.Fatalf("点击展开魔晶石镶嵌上限失败: %v", err)
	}
	if !tt.HasText(app.t("detail.meld_col_avail")) || !tt.HasText("+128") {
		t.Fatalf("展开魔晶石镶嵌上限后未显示可镶嵌值明细")
	}

	if err := tt.Click(app.t("detail.custom_order_btn")); err != nil {
		t.Fatalf("点击自定义排序按钮失败: %v", err)
	}
	if !app.itemOrderModalOpen || !tt.HasText(app.t("detail.order_modal_title")) {
		t.Fatalf("自定义排序弹窗未正常打开")
	}

	// 真实模拟鼠标拖拽：将第 2 项（「装备特性」）向上拖到第 1 项（「装备属性」）位置
	modalTitleRect, okM := tt.Find(app.t("detail.order_modal_title"))
	if !okM {
		t.Fatalf("未定位到排序弹窗标题")
	}
	// 查找弹窗内的「装备属性」与「装备特性」行坐标（弹窗居中在屏幕中部，筛选 X 落在弹窗区域内）
	dragFromRect, okFrom := tt.Find(app.t("detail.order_sec.equip_attrs"))
	dragToRect, okTo := tt.Find(app.t("detail.order_sec.equip_stats"))
	// 若页面背景也存在同名标题，则按弹窗坐标精确计算第 1/2 行中心点进行拖拽
	fromPt := ui.Point{X: modalTitleRect.X + 120, Y: modalTitleRect.Y + 62 + itemOrderRowStep + itemOrderRowH/2}
	toPt := ui.Point{X: modalTitleRect.X + 120, Y: modalTitleRect.Y + 62 + itemOrderRowH/2}
	if okFrom && okTo && dragFromRect.X >= modalTitleRect.X-20 && dragToRect.X >= modalTitleRect.X-20 && dragFromRect.Y > dragToRect.Y {
		fromPt = ui.Point{X: dragFromRect.X + 20, Y: dragFromRect.Y + dragFromRect.H/2}
		toPt = ui.Point{X: dragToRect.X + 20, Y: dragToRect.Y + dragToRect.H/2}
	}
	tt.Drag(fromPt, toPt)
	tt.Frame()

	orderAfterDrag := app.itemDetailSectionOrder()
	if orderAfterDrag[0] != itemSecEquipAttrs || orderAfterDrag[1] != itemSecEquipStats {
		t.Fatalf("拖拽排序后前两项应互换为 [equip_attrs, equip_stats]，实际: %v", orderAfterDrag[:4])
	}

	// 验证将同模型装备拖到顶部并持久化
	sameIdx := slices.Index(orderAfterDrag, itemSecSameModels)
	if !app.reorderItemDetailSection(sameIdx, 0) {
		t.Fatalf("重排同模型装备到顶部失败")
	}
	app.closeItemOrderModal()
	tt.Frame()

	sameRect, okSame := tt.Find(app.t("detail.same_model_title"))
	eqRect, okEq := tt.Find(app.t("detail.equip_stats"))
	if !okSame || !okEq || sameRect.Y >= eqRect.Y {
		t.Fatalf("将同模型装备移至顶部后，同模型装备应排在装备属性上方: sameY=%.1f eqY=%.1f", sameRect.Y, eqRect.Y)
	}
	savedCfg, err := config.LoadAppConfig(dataDir)
	if err != nil || len(savedCfg.ItemDetailSectionOrder) == 0 || savedCfg.ItemDetailSectionOrder[0] != itemSecSameModels {
		t.Fatalf("自定义排序未正确持久化到 config.json: err=%v order=%v", err, savedCfg.ItemDetailSectionOrder)
	}

	app.resetItemDetailSectionOrder()
	tt.Frame()
	if !app.isDefaultItemDetailSectionOrder() {
		t.Fatalf("恢复默认顺序失败")
	}
}
