package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/InfSein/xiv-explorer/internal/snapshot"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
)

func makeTestPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码测试 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func waitForDiffExportDone(t *testing.T, svc *DiffService) DiffExportProgress {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p := svc.GetProgress()
		if p != nil && !p.IsRunning {
			return *p
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待版本对比导出完成超时")
	return DiffExportProgress{}
}

func buildTestDiffFixture(t *testing.T) (*gamedata.Service, *backup.Service, []byte, []byte) {
	t.Helper()
	oldPNG := makeTestPNGBytes(t, 32, 32, color.RGBA{R: 200, G: 60, B: 60, A: 255})
	newPNG := makeTestPNGBytes(t, 64, 64, color.RGBA{R: 60, G: 180, B: 90, A: 255})

	oldStore := &gamedata.Store{
		HasCN:          true,
		CNVersion:      "2026.09.10.0000.0000",
		PrimaryVersion: "2026.09.10.0000.0000",
		PrimaryLang:    sqpack.LangChineseSimplified,
		AppLang:        i18n.LangZH,
		ItemSummaries: []gamedata.ItemSummary{
			{ID: 1001, NameCn: "旧矿石", NameJa: "旧鉱石", NameEn: "Old Ore", IconID: 20001, ItemLevel: 10, CategoryName: "矿石"},
		},
		BGMs: []gamedata.MusicEntry{
			{ID: 10, File: "music/ffxiv/bgm_old.scd", Title: "旧曲目", NameCn: "旧曲目", FileExists: true, FileSize: 100, ContentMD5: "aaa"},
		},
	}

	liveStore := &gamedata.Store{
		HasCN:          true,
		CNVersion:      "2026.11.03.0000.0000",
		PrimaryVersion: "2026.11.03.0000.0000",
		PrimaryLang:    sqpack.LangChineseSimplified,
		AppLang:        i18n.LangZH,
		ItemSummaries: []gamedata.ItemSummary{
			{ID: 1001, NameCn: "旧矿石", NameJa: "旧鉱石", NameEn: "Old Ore", IconID: 20001, ItemLevel: 20, CategoryName: "矿石"},
			{ID: 44099, NameCn: "辉光魔晶石", NameJa: "輝光マテリア", NameEn: "Radiant Materia", IconID: 26290, ItemLevel: 710, CategoryName: "魔晶石"},
			{ID: 44100, NameCn: "试作/魔晶石:I型*", NameJa: "試作マテリア", NameEn: "Proto Materia", IconID: 26290, ItemLevel: 710, CategoryName: "魔晶石"},
			{ID: 44101, NameCn: "无图标占位品", IconID: 0, ItemLevel: 1, CategoryName: "其他"},
		},
		BGMs: []gamedata.MusicEntry{
			{ID: 10, File: "music/ffxiv/bgm_old.scd", Title: "旧曲目", NameCn: "旧曲目", FileExists: true, FileSize: 100, ContentMD5: "aaa"},
			{ID: 205, File: "music/ex5/bgm_new.scd", Title: "星海回响/序章", NameCn: "星海回响/序章", FileExists: true, FileSize: 2048, ContentMD5: "bbb"},
		},
	}

	gameSvc := gamedata.NewService(liveStore)
	backupSvc := backup.NewService(liveStore, filepath.Join(t.TempDir(), "snapshots"))
	backupSvc.RegisterMemorySnapshot(backup.MemorySnapshot{
		Region:  snapshot.RegionCN,
		Patch:   "7.55",
		Version: "2026.09.10.0000.0000",
		Store:   oldStore,
		Icons: []snapshot.IconDigestRecord{
			{ID: 26291, Digest: "old_digest", Variants: "default:std|default:hr1", BlobKey: "blob_26291_old", HasHR1: true},
			{ID: 26292, Digest: "rem_digest", Variants: "default:std", BlobKey: "blob_26292_old"},
		},
		IconBlobs: map[string][]byte{
			"blob_26291_old": append([]byte{'P'}, oldPNG...),
			"blob_26292_old": append([]byte{'P'}, oldPNG...),
		},
		Texts: []backup.TextSnapshotRecord{
			{SheetName: "Addon", RowID: 10, SubRowID: -1, ColIdx: 0, Text: "旧提示文案"},
			{SheetName: "Addon", RowID: 11, SubRowID: -1, ColIdx: 0, Text: "将被移除的文案"},
		},
	})
	backupSvc.SetLiveMemoryIcons([]snapshot.IconDigestRecord{
		{ID: 26290, Digest: "add_digest", Variants: "default:std|default:hr1", HasHR1: true},
		{ID: 26291, Digest: "new_digest", Variants: "default:std|default:hr1", HasHR1: true},
	}, nil)
	backupSvc.SetLiveMemoryTexts([]backup.TextSnapshotRecord{
		{SheetName: "Addon", RowID: 10, SubRowID: -1, ColIdx: 0, Text: "新提示文案"},
	})
	return gameSvc, backupSvc, oldPNG, newPNG
}

func TestDiffExportIconsPartitionHDAndNaming(t *testing.T) {
	gameSvc, backupSvc, oldPNG, newPNG := buildTestDiffFixture(t)
	sdPNG := makeTestPNGBytes(t, 40, 40, color.RGBA{R: 50, G: 90, B: 220, A: 255})

	diffExp := NewDiffService(gameSvc, backupSvc)
	// 模拟 026290 有高清图、026291 仅标准图、026292 已移除走历史旧图
	var reqMu sync.Mutex
	var requestedHR1 []string
	diffExp.iconResolver = func(entry backup.DiffItemEntry, region string, preferHR1 bool, wantOld bool) ([]byte, error) {
		if wantOld || entry.ChangeType == "removed" {
			return backupSvc.ReadIconBlobPNG(entry.OldBlobKey, entry.OldThumbPNG)
		}
		reqMu.Lock()
		requestedHR1 = append(requestedHR1, fmt.Sprintf("%06d:%v", entry.IconID, preferHR1))
		reqMu.Unlock()
		if entry.IconID == 26290 && preferHR1 {
			return newPNG, nil
		}
		return sdPNG, nil
	}

	outDir := filepath.Join(t.TempDir(), "icons-out")
	err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "icon",
		},
		Kind:       DiffExportIcons,
		Lang:       i18n.LangZH,
		PreferHR1:  true,
		IconNaming: DiffIconNamingIconID,
		OutputPath: outDir,
	}, nil)
	if err != nil {
		t.Fatalf("启动图标导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.ErrorCount != 0 || prog.SuccessCount != 3 {
		t.Fatalf("图标导出结果异常: %+v", prog)
	}

	// 校验命名格式为 026290.png、026291.png、026292.png 且高清优先、移除图标还原旧图
	got26290, err := os.ReadFile(filepath.Join(outDir, "026290.png"))
	if err != nil || !bytes.Equal(got26290, newPNG) {
		t.Fatalf("026290.png 应导出高清 PNG: err=%v len=%d", err, len(got26290))
	}
	got26291, err := os.ReadFile(filepath.Join(outDir, "026291.png"))
	if err != nil || !bytes.Equal(got26291, sdPNG) {
		t.Fatalf("026291.png 应导出标准回退 PNG: err=%v len=%d", err, len(got26291))
	}
	got26292, err := os.ReadFile(filepath.Join(outDir, "026292.png"))
	if err != nil || !bytes.Equal(got26292, oldPNG) {
		t.Fatalf("026292.png 应从快照历史缩略图还原: err=%v len=%d", err, len(got26292))
	}

	// 测试启用「同时导出变更前旧图」并输出为 Zip 压缩包
	zipPath := filepath.Join(t.TempDir(), "diff-icons.zip")
	err = diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "modified",
			EntityType: "icon",
		},
		Kind:            DiffExportIcons,
		Lang:            i18n.LangZH,
		PreferHR1:       true,
		IconNaming:      DiffIconNamingIconID,
		IncludeOldIcons: true,
		ToZip:           true,
		OutputPath:      zipPath,
	}, nil)
	if err != nil {
		t.Fatalf("启动 Zip 导出失败: %v", err)
	}
	prog = waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 2 {
		t.Fatalf("变更图标含旧图 Zip 导出异常: %+v", prog)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("打开 Zip 失败: %v", err)
	}
	defer func() { _ = zr.Close() }()
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["026291.png"] || !names["026291_old.png"] {
		t.Fatalf("Zip 内应同时包含 026291.png 与 026291_old.png, got=%v", names)
	}
}

func TestDiffExportItemIconsNamingAndSanitization(t *testing.T) {
	gameSvc, backupSvc, _, newPNG := buildTestDiffFixture(t)
	diffExp := NewDiffService(gameSvc, backupSvc)
	var decodeCalls atomic.Int64
	diffExp.iconResolver = func(entry backup.DiffItemEntry, region string, preferHR1 bool, wantOld bool) ([]byte, error) {
		decodeCalls.Add(1)
		return newPNG, nil
	}

	// 1. 物品筛选「新增」，按「物品编号_物品名.png」导出到本地目录
	outDir := filepath.Join(t.TempDir(), "item-icons")
	err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "added",
			EntityType: "item",
		},
		Kind:       DiffExportIcons,
		Lang:       i18n.LangZH,
		PreferHR1:  true,
		IconNaming: DiffIconNamingEntityIDName,
		OutputPath: outDir,
	}, nil)
	if err != nil {
		t.Fatalf("启动物品图标导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	// 3 条新增物品中，44101 无图标应跳过，44099 与 44100 均应导出
	if !prog.IsCompleted || prog.SuccessCount != 2 || prog.SkippedCount != 1 || prog.ErrorCount != 0 {
		t.Fatalf("物品图标导出统计异常: %+v", prog)
	}
	if _, err := os.Stat(filepath.Join(outDir, "44099_辉光魔晶石.png")); err != nil {
		t.Fatalf("缺少预期的物品图标文件 44099_辉光魔晶石.png: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "44100_试作_魔晶石_I型_.png")); err != nil {
		t.Fatalf("非法路径字符未按预期清洗为 44100_试作_魔晶石_I型_.png: %v", err)
	}

	// 2. 物品图标切换为按「图标ID.png」导出到 Zip 时应自动按图标编号去重
	zipPath := filepath.Join(t.TempDir(), "item-icons-dedup.zip")
	err = diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "added",
			EntityType: "item",
		},
		Kind:       DiffExportIcons,
		Lang:       i18n.LangZH,
		PreferHR1:  true,
		IconNaming: DiffIconNamingIconID,
		ToZip:      true,
		OutputPath: zipPath,
	}, nil)
	if err != nil {
		t.Fatalf("启动物品图标按ID去重 Zip 导出失败: %v", err)
	}
	prog = waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 1 {
		t.Fatalf("按图标ID去重导出应仅产出 1 个文件: %+v", prog)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) != 1 || zr.File[0].Name != "026290.png" {
		t.Fatalf("Zip 内应仅包含去重后的 026290.png: %+v", zr.File)
	}
}

func TestDiffExportAudioAndReports(t *testing.T) {
	gameSvc, backupSvc, _, _ := buildTestDiffFixture(t)
	diffExp := NewDiffService(gameSvc, backupSvc)
	fakeSCD := []byte("SEDBSSCF_FAKE_RAW_SCD_BYTES")
	diffExp.audioResolver = func(filePath, region string) ([]byte, error) {
		return fakeSCD, nil
	}

	// 1. 音乐批量导出（非 OGG 自动回退 .scd）
	audDir := filepath.Join(t.TempDir(), "bgm-out")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "added",
			EntityType: "bgm",
		},
		Kind:        DiffExportAudio,
		Lang:        i18n.LangZH,
		AudioFormat: DiffAudioOGG,
		OutputPath:  audDir,
	}, nil); err != nil {
		t.Fatalf("启动音乐导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 1 {
		t.Fatalf("音乐导出异常: %+v", prog)
	}
	if got, err := os.ReadFile(filepath.Join(audDir, "205_星海回响_序章.scd")); err != nil || !bytes.Equal(got, fakeSCD) {
		t.Fatalf("非 OGG 音频应回退导出为 205_星海回响_序章.scd: err=%v", err)
	}

	// 2. CSV / JSON / Markdown 报告导出（覆盖物品与文本分区）
	csvPath := filepath.Join(t.TempDir(), "items.csv")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "item",
		},
		Kind:       DiffExportCSV,
		Lang:       i18n.LangZH,
		OutputPath: csvPath,
	}, nil); err != nil {
		t.Fatal(err)
	}
	prog = waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 4 {
		t.Fatalf("CSV 导出结果异常: %+v", prog)
	}
	csvRaw, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(csvRaw, []byte("\uFEFF")) {
		t.Fatalf("CSV 应包含 UTF-8 BOM")
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(csvRaw, []byte("\uFEFF")))).ReadAll()
	if err != nil || len(rows) != 5 {
		t.Fatalf("CSV 行数不符（1表头+4数据）: err=%v rows=%d", err, len(rows))
	}

	jsonPath := filepath.Join(t.TempDir(), "texts.json")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "text",
		},
		Kind:       DiffExportJSON,
		Lang:       i18n.LangZH,
		OutputPath: jsonPath,
	}, nil); err != nil {
		t.Fatal(err)
	}
	prog = waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 2 {
		t.Fatalf("文本 JSON 导出结果异常: %+v", prog)
	}
	jsonRaw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed diffJSONExportDoc
	if err := json.Unmarshal(jsonRaw, &parsed); err != nil || parsed.TotalFiltered != 2 || len(parsed.Items) != 2 {
		t.Fatalf("JSON 解析结果异常: err=%v doc=%+v", err, parsed)
	}

	mdPath := filepath.Join(t.TempDir(), "report.md")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "text",
		},
		Kind:       DiffExportMarkdown,
		Lang:       i18n.LangZH,
		OutputPath: mdPath,
	}, nil); err != nil {
		t.Fatal(err)
	}
	prog = waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted {
		t.Fatalf("Markdown 导出失败: %+v", prog)
	}
	mdRaw, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mdRaw), "旧提示文案") || !strings.Contains(string(mdRaw), "新提示文案") {
		t.Fatalf("Markdown 报告缺少预期的文本变更内容: %s", string(mdRaw))
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "辉光魔晶石", want: "辉光魔晶石"},
		{in: `A/B\C:D*E?F"G<H>I|J`, want: "A_B_C_D_E_F_G_H_I_J"},
		{in: "  trailing...  ", want: "trailing"},
		{in: "CON", want: "CON_"},
		{in: "line1\nline2", want: "line1 line2"},
	}
	for _, tc := range cases {
		if got := SanitizeFileName(tc.in); got != tc.want {
			t.Errorf("SanitizeFileName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

type parsedXLSXWorksheet struct {
	Cols []struct {
		Min   int     `xml:"min,attr"`
		Max   int     `xml:"max,attr"`
		Width float64 `xml:"width,attr"`
	} `xml:"cols>col"`
	Rows []struct {
		Index  int     `xml:"r,attr"`
		Height float64 `xml:"ht,attr"`
		Cells  []struct {
			Ref   string `xml:"r,attr"`
			Type  string `xml:"t,attr"`
			Value string `xml:"v"`
			Text  string `xml:"is>t"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func parseTestXLSXFirstSheet(t *testing.T, data []byte) (string, parsedXLSXWorksheet) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("打开 XLSX Zip 失败: %v", err)
	}
	readPart := func(name string) []byte {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					t.Fatalf("读取 %s 失败: %v", name, err)
				}
				defer func() { _ = rc.Close() }()
				b, err := io.ReadAll(rc)
				if err != nil {
					t.Fatalf("读取 %s 内容失败: %v", name, err)
				}
				return b
			}
		}
		t.Fatalf("XLSX 缺少必要部件: %s", name)
		return nil
	}

	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(readPart("xl/workbook.xml"), &wb); err != nil || len(wb.Sheets) == 0 {
		t.Fatalf("解析 workbook.xml 失败: err=%v sheets=%+v", err, wb.Sheets)
	}

	var ws parsedXLSXWorksheet
	if err := xml.Unmarshal(readPart("xl/worksheets/sheet1.xml"), &ws); err != nil {
		t.Fatalf("解析 sheet1.xml 失败: %v", err)
	}
	return wb.Sheets[0].Name, ws
}

func testXLSXRowValues(ws parsedXLSXWorksheet, rowIdx int) []string {
	if rowIdx >= len(ws.Rows) {
		return nil
	}
	cells := ws.Rows[rowIdx].Cells
	out := make([]string, len(cells))
	for i, c := range cells {
		if c.Type == "n" {
			out[i] = c.Value
		} else {
			out[i] = c.Text
		}
	}
	return out
}

func TestDiffExportXLSXReadableHeadersValuesAndAutoWidths(t *testing.T) {
	gameSvc, backupSvc, _, _ := buildTestDiffFixture(t)
	diffExp := NewDiffService(gameSvc, backupSvc)

	// 1. 「全部」分类导出 XLSX：验证中文表头、中文数据类型与变更类型、音频文件列及自适应列宽
	allXlsxPath := filepath.Join(t.TempDir(), "all.xlsx")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "all",
		},
		Kind:       DiffExportXLSX,
		Lang:       i18n.LangZH,
		OutputPath: allXlsxPath,
	}, nil); err != nil {
		t.Fatalf("启动全部 XLSX 导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 5 {
		t.Fatalf("全部 XLSX 导出异常: %+v", prog)
	}
	allRaw, err := os.ReadFile(allXlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	sheetName, ws := parseTestXLSXFirstSheet(t, allRaw)
	if sheetName != "版本变更对比" {
		t.Fatalf("全部导出工作表名不符: got=%q", sheetName)
	}
	headers := testXLSXRowValues(ws, 0)
	wantHeaderSet := []string{"数据类型", "变更类型", "ID", "名称", "日文名", "英文名", "分类", "图标编号", "物品等级", "音频文件", "变更内容"}
	if strings.Join(headers, "|") != strings.Join(wantHeaderSet, "|") {
		t.Fatalf("全部 XLSX 表头应为可读中文:\ngot = %v\nwant= %v", headers, wantHeaderSet)
	}
	foundItemAdded := false
	foundBGMAdded := false
	for r := 1; r < len(ws.Rows); r++ {
		vals := testXLSXRowValues(ws, r)
		if vals[0] == "item" || vals[0] == "bgm" || vals[1] == "added" || vals[1] == "modified" {
			t.Fatalf("XLSX 单元格不应输出原始英文枚举值: %v", vals)
		}
		if vals[0] == "物品" && vals[1] == "新增" && vals[2] == "44099" && vals[3] == "辉光魔晶石" && vals[7] == "026290" {
			foundItemAdded = true
		}
		if vals[0] == "音乐" && vals[1] == "新增" && vals[2] == "205" && vals[9] == "music/ex5/bgm_new.scd" {
			foundBGMAdded = true
		}
	}
	if !foundItemAdded || !foundBGMAdded {
		t.Fatalf("XLSX 缺少预期的物品或音乐可读数据行: item=%v bgm=%v", foundItemAdded, foundBGMAdded)
	}

	// 2. 「图标」分类导出 XLSX（英文界面）：验证英文可读表头与本地化变更标签
	iconBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		Items: []backup.DiffItemEntry{
			{
				ID:                 26290,
				EntityType:         "icon",
				ChangeType:         "added",
				IconID:             26290,
				CategoryName:       "026000",
				IconVariantSummary: "HD",
				Changes:            []backup.ItemFieldChange{{Label: "Added", Before: "None", After: "HD"}},
			},
		},
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "icon"},
		Kind:  DiffExportXLSX,
		Lang:  i18n.LangEN,
	})
	if err != nil {
		t.Fatalf("图标 XLSX 导出失败: %v", err)
	}
	iconSheet, iconWS := parseTestXLSXFirstSheet(t, iconBytes)
	if iconSheet != "Icons" {
		t.Fatalf("英文图标工作表名不符: got=%q", iconSheet)
	}
	iconHdr := testXLSXRowValues(iconWS, 0)
	if iconHdr[0] != "Change Type" || iconHdr[1] != "Icon ID" || iconHdr[2] != "Group" {
		t.Fatalf("英文图标表头不符: %v", iconHdr)
	}
	iconRow := testXLSXRowValues(iconWS, 1)
	if iconRow[0] != "Added" || iconRow[1] != "026290" {
		t.Fatalf("英文图标数据行不符: %v", iconRow)
	}

	// 3. 「成就」分类导出 XLSX：验证专属成就列（分类、点数、达成条件、奖励称号、奖励物品）
	achBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		Items: []backup.DiffItemEntry{
			{
				ID:               3201,
				EntityType:       "achievement",
				ChangeType:       "added",
				NameCn:           "星海开拓者",
				NameEn:           "Star Pioneer",
				AchKindName:      "战斗",
				AchCategoryName:  "副本",
				Points:           20,
				DescriptionCn:    "通关指定高难度副本。",
				TitleMasculineCn: "星海之王",
				TitleFeminineCn:  "星海女王",
				RewardItemNameCn: "星海王冠",
			},
		},
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "achievement"},
		Kind:  DiffExportXLSX,
		Lang:  i18n.LangZH,
	})
	if err != nil {
		t.Fatalf("成就 XLSX 导出失败: %v", err)
	}
	achSheet, achWS := parseTestXLSXFirstSheet(t, achBytes)
	if achSheet != "成就" {
		t.Fatalf("成就工作表名不符: got=%q", achSheet)
	}
	achHdr := testXLSXRowValues(achWS, 0)
	if strings.Join(achHdr, "|") != "ID|变更类型|成就名称|英文名|分类|点数|达成条件|奖励称号|奖励物品|变更内容" {
		t.Fatalf("成就表头不符: %v", achHdr)
	}
	achRow := testXLSXRowValues(achWS, 1)
	if achRow[1] != "新增" || achRow[4] != "战斗 · 副本" || achRow[5] != "20" || achRow[7] != "星海之王 / 星海女王" || achRow[8] != "星海王冠" {
		t.Fatalf("成就数据行不符: %v", achRow)
	}

	// 4. 「文本」分类导出 XLSX：验证自适应列宽对短内容适当、对超长内容封顶且行高不超过 409 pt
	shortBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		Items: []backup.DiffItemEntry{
			{
				ID:          10,
				EntityType:  "text",
				ChangeType:  "modified",
				TextSheet:   "Addon",
				TextSubRow:  -1,
				TextColName: "Text",
				TextBefore:  "旧文案",
				TextAfter:   "新文案",
			},
		},
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "text"},
		Kind:  DiffExportXLSX,
		Lang:  i18n.LangZH,
	})
	if err != nil {
		t.Fatalf("短文本 XLSX 导出失败: %v", err)
	}
	_, shortWS := parseTestXLSXFirstSheet(t, shortBytes)

	longText := strings.Repeat("这是一段非常长的剧情对话文本用于验证列宽自动封顶与行高安全上限。", 60)
	longBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		Items: []backup.DiffItemEntry{
			{
				ID:          10,
				EntityType:  "text",
				ChangeType:  "modified",
				TextSheet:   "Addon",
				TextSubRow:  -1,
				TextColName: "Text",
				TextBefore:  "一段中等长度的旧文本内容示例",
				TextAfter:   longText,
			},
		},
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "text"},
		Kind:  DiffExportXLSX,
		Lang:  i18n.LangZH,
	})
	if err != nil {
		t.Fatalf("长文本 XLSX 导出失败: %v", err)
	}
	_, longWS := parseTestXLSXFirstSheet(t, longBytes)

	shortBeforeW := shortWS.Cols[4].Width
	medBeforeW := longWS.Cols[4].Width
	longAfterW := longWS.Cols[5].Width
	if !(medBeforeW > shortBeforeW && medBeforeW < longAfterW) {
		t.Fatalf("列宽应随内容适度调宽: short=%.1f med=%.1f long=%.1f", shortBeforeW, medBeforeW, longAfterW)
	}
	if longAfterW > 54.0 {
		t.Fatalf("超长文本列宽应受上限保护（<=54），实际=%.1f", longAfterW)
	}
	if longWS.Rows[1].Height > 409.0 {
		t.Fatalf("超长文本行高应受 Excel 409pt 上限保护，实际=%.1f", longWS.Rows[1].Height)
	}
}

func assertValidNGABBCodeRules(t *testing.T, text string) {
	t.Helper()
	// 1. 禁止 NGA 规范明确指出的错误参数写法与 HTML 标签
	forbidden := []string{"[table=", "[td=", "[color=#", "[quote=", "[img=", "<br", "<table"}
	for _, bad := range forbidden {
		if strings.Contains(text, bad) {
			t.Fatalf("NGA BBSCODE 包含非法语法或 HTML 片段 %q:\n%s", bad, text)
		}
	}

	// 2. 禁止嵌套 [collapse]，且每个 [collapse=标题] 标题不得超过 50 字符
	collapseDepth := 0
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[collapse=") && strings.HasSuffix(trim, "]") {
			collapseDepth++
			if collapseDepth > 1 {
				t.Fatalf("NGA BBSCODE 禁止嵌套 [collapse]:\n%s", text)
			}
			title := strings.TrimSuffix(strings.TrimPrefix(trim, "[collapse="), "]")
			if len([]rune(title)) > ngaCollapseTitleMaxRunes {
				t.Fatalf("NGA 折叠标题超过 50 字符限制 (%d): %q", len([]rune(title)), title)
			}
		} else if trim == "[/collapse]" {
			collapseDepth--
			if collapseDepth < 0 {
				t.Fatalf("NGA [/collapse] 闭合失衡:\n%s", text)
			}
		}

		// 3. 行内样式标签必须在单行内闭合，不可跨行残留导致作者看到报错红点
		if strings.Count(line, "[b]") != strings.Count(line, "[/b]") {
			t.Fatalf("NGA [b] 标签未在单行内闭合: %q", line)
		}
		if strings.Count(line, "[del]") != strings.Count(line, "[/del]") {
			t.Fatalf("NGA [del] 标签未在单行内闭合: %q", line)
		}
		if strings.Count(line, "[color=") != strings.Count(line, "[/color]") {
			t.Fatalf("NGA [color] 标签未在单行内闭合: %q", line)
		}
	}
	if collapseDepth != 0 {
		t.Fatalf("NGA [collapse] 未正确闭合, depth=%d", collapseDepth)
	}
}

func TestDiffExportNGABBCodeLayoutAndCompliance(t *testing.T) {
	gameSvc, backupSvc, _, _ := buildTestDiffFixture(t)
	diffExp := NewDiffService(gameSvc, backupSvc)

	// 1. 「全部」分类导出为 .txt：多分类自动按实体分折叠块，且严格符合 NGA 规范
	allTxtPath := filepath.Join(t.TempDir(), "diff-nga.txt")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "all",
			EntityType: "all",
		},
		Kind:       DiffExportNGABBCode,
		Lang:       i18n.LangZH,
		OutputPath: allTxtPath,
	}, nil); err != nil {
		t.Fatalf("启动 NGA 排版导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 5 {
		t.Fatalf("NGA 排版导出异常: %+v", prog)
	}
	allRaw, err := os.ReadFile(allTxtPath)
	if err != nil {
		t.Fatal(err)
	}
	allText := string(allRaw)
	assertValidNGABBCodeRules(t, allText)
	for _, want := range []string{
		"[align=center][size=150%][b]",
		"[quote]",
		"[list]",
		"[*]",
		"[collapse=物品（共 4 条）]",
		"[collapse=音乐（共 1 条）]",
		"[table]",
		"[tr th]",
		"[color=green][b]新增[/b][/color]",
		"[color=orangered][b]变更[/b][/color]",
		"辉光魔晶石",
		"music/ex5/bgm_new.scd",
	} {
		if !strings.Contains(allText, want) {
			t.Fatalf("全部 NGA 排版文本缺少预期片段 %q:\n%s", want, allText)
		}
	}

	// 验证默认文件名后缀包含 -nga
	base := DefaultDiffExportBaseName(&backup.VersionDiffResponse{
		FromID:        "7.55",
		ToID:          backup.LiveVersionID,
		ToDisplayName: "7.58",
	}, "item", "added", DiffExportNGABBCode)
	if base != "xiv-diff-7.55-to-7.58-item-added-nga" {
		t.Fatalf("NGA 默认文件名不符: got=%q", base)
	}

	// 2. 文本与多行/含原始 BBCode 字符转义测试：含 [/td] 与多行换行时不破坏表格结构且单行闭合
	textBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		FromDisplayName: "7.55",
		ToDisplayName:   "7.58",
		Items: []backup.DiffItemEntry{
			{
				ID:          10,
				EntityType:  "text",
				ChangeType:  "modified",
				TextSheet:   "Addon",
				TextSubRow:  -1,
				TextColName: "Text",
				TextBefore:  "旧内容含[/td][color=red]危险标签[/color]\n第二行旧内容",
				TextAfter:   "新内容含[/table]标签\n第二行新内容",
			},
			{
				ID:          11,
				EntityType:  "text",
				ChangeType:  "removed",
				TextSheet:   "Addon",
				TextSubRow:  -1,
				TextColName: "Text",
				TextBefore:  "将被移除的文案",
			},
		},
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "text"},
		Kind:  DiffExportNGABBCode,
		Lang:  i18n.LangZH,
	})
	if err != nil {
		t.Fatalf("文本 NGA 排版导出失败: %v", err)
	}
	txtOut := string(textBytes)
	assertValidNGABBCodeRules(t, txtOut)
	if strings.Contains(txtOut, "含[/td]") || strings.Contains(txtOut, "含[/table]") {
		t.Fatalf("文本中原始方括号标签未被安全转义:\n%s", txtOut)
	}
	if !strings.Contains(txtOut, "===文本（共 2 条）===") {
		t.Fatalf("少于折叠阈值的单分类应使用 ===标题=== 直接展开:\n%s", txtOut)
	}

	// 3. 超过阈值（>30 条）单分类应自动收纳进 [collapse=...]，且包含多行字段变更时仍严格单行闭合
	manyItems := make([]backup.DiffItemEntry, 0, 35)
	for i := 1; i <= 35; i++ {
		manyItems = append(manyItems, backup.DiffItemEntry{
			ID:          i,
			EntityType:  "achievement",
			ChangeType:  "modified",
			NameCn:      fmt.Sprintf("成就 %d", i),
			AchKindName: "战斗",
			Points:      10,
			TitleNameCn: "开拓者",
			Changes: []backup.ItemFieldChange{
				{
					Label:  "说明",
					Before: "第一行旧说明\n第二行旧说明",
					After:  "第一行新说明\n第二行新说明",
				},
			},
		})
	}
	manyBytes, err := BuildDiffReportBytes(backup.VersionDiffResponse{
		FromDisplayName: "7.55",
		ToDisplayName:   "7.58",
		Items:           manyItems,
	}, DiffExportOptions{
		Query: backup.VersionDiffQuery{EntityType: "achievement"},
		Kind:  DiffExportNGABBCode,
		Lang:  i18n.LangZH,
	})
	if err != nil {
		t.Fatalf("大批量成就 NGA 排版导出失败: %v", err)
	}
	manyOut := string(manyBytes)
	assertValidNGABBCodeRules(t, manyOut)
	if !strings.Contains(manyOut, "[collapse=成就（共 35 条）]") {
		t.Fatalf("超过 30 条时应自动折叠表格:\n%s", manyOut)
	}
}

func buildTestHCASCDForDiffExport() []byte {
	var hdr bytes.Buffer
	hdr.Write([]byte{'H', 'C', 'A', 0x00})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0x0200))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))
	hdr.Write([]byte{'f', 'm', 't', 0x00})
	hdr.WriteByte(2)
	hdr.Write([]byte{0x00, 0xBB, 0x80}) // 48000 Hz
	_ = binary.Write(&hdr, binary.BigEndian, uint32(2))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(128))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(256))
	hdr.Write([]byte{'c', 'o', 'm', 'p'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0x100))
	hdr.Write([]byte{1, 15, 1, 0, 128, 64, 0, 0, 0, 0})
	hdr.Write([]byte{'c', 'i', 'p', 'h'})
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))
	_ = binary.Write(&hdr, binary.BigEndian, uint16(0))

	crc16 := func(data []byte) uint16 {
		var sum uint16
		for _, b := range data {
			sum ^= uint16(b) << 8
			for i := 0; i < 8; i++ {
				if sum&0x8000 != 0 {
					sum = (sum << 1) ^ 0x8005
				} else {
					sum <<= 1
				}
			}
		}
		return sum
	}
	hdrBytes := hdr.Bytes()
	binary.BigEndian.PutUint16(hdrBytes[6:8], uint16(len(hdrBytes)))
	binary.BigEndian.PutUint16(hdrBytes[len(hdrBytes)-2:], crc16(hdrBytes[:len(hdrBytes)-2]))

	streamData := make([]byte, 2*0x100)
	for f := 0; f < 2; f++ {
		frame := streamData[f*0x100 : (f+1)*0x100]
		frame[0], frame[1] = 0xFF, 0xFF
		binary.BigEndian.PutUint16(frame[0x100-2:], crc16(frame[:0x100-2]))
	}

	const (
		tablesOff   = 0x30
		audioTblOff = 0x60
		entryOff    = 0x80
		extraHdrLen = 0x18
	)
	xorTbl := [256]byte{
		0x3A, 0x32, 0x32, 0x32, 0x03, 0x7E, 0x12, 0xF7, 0xB2, 0xE2, 0xA2, 0x67, 0x32, 0x32, 0x22, 0x32,
		0x32, 0x52, 0x16, 0x1B, 0x3C, 0xA1, 0x54, 0x7B, 0x1B, 0x97, 0xA6, 0x93, 0x1A, 0x4B, 0xAA, 0xA6,
		0x7A, 0x7B, 0x1B, 0x97, 0xA6, 0xF7, 0x02, 0xBB, 0xAA, 0xA6, 0xBB, 0xF7, 0x2A, 0x51, 0xBE, 0x03,
		0xF4, 0x2A, 0x51, 0xBE, 0x03, 0xF4, 0x2A, 0x51, 0xBE, 0x12, 0x06, 0x56, 0x27, 0x32, 0x32, 0x36,
		0x32, 0xB2, 0x1A, 0x3B, 0xBC, 0x91, 0xD4, 0x7B, 0x58, 0xFC, 0x0B, 0x55, 0x2A, 0x15, 0xBC, 0x40,
		0x92, 0x0B, 0x5B, 0x7C, 0x0A, 0x95, 0x12, 0x35, 0xB8, 0x63, 0xD2, 0x0B, 0x3B, 0xF0, 0xC7, 0x14,
		0x51, 0x5C, 0x94, 0x86, 0x94, 0x59, 0x5C, 0xFC, 0x1B, 0x17, 0x3A, 0x3F, 0x6B, 0x37, 0x32, 0x32,
		0x30, 0x32, 0x72, 0x7A, 0x13, 0xB7, 0x26, 0x60, 0x7A, 0x13, 0xB7, 0x26, 0x50, 0xBA, 0x13, 0xB4,
		0x2A, 0x50, 0xBA, 0x13, 0xB5, 0x2E, 0x40, 0xFA, 0x13, 0x95, 0xAE, 0x40, 0x38, 0x18, 0x9A, 0x92,
		0xB0, 0x38, 0x00, 0xFA, 0x12, 0xB1, 0x7E, 0x00, 0xDB, 0x96, 0xA1, 0x7C, 0x08, 0xDB, 0x9A, 0x91,
		0xBC, 0x08, 0xD8, 0x1A, 0x86, 0xE2, 0x70, 0x39, 0x1F, 0x86, 0xE0, 0x78, 0x7E, 0x03, 0xE7, 0x64,
		0x51, 0x9C, 0x8F, 0x34, 0x6F, 0x4E, 0x41, 0xFC, 0x0B, 0xD5, 0xAE, 0x41, 0xFC, 0x0B, 0xD5, 0xAE,
		0x41, 0xFC, 0x3B, 0x70, 0x71, 0x64, 0x33, 0x32, 0x12, 0x32, 0x32, 0x36, 0x70, 0x34, 0x2B, 0x56,
		0x22, 0x70, 0x3A, 0x13, 0xB7, 0x26, 0x60, 0xBA, 0x1B, 0x94, 0xAA, 0x40, 0x38, 0x00, 0xFA, 0xB2,
		0xE2, 0xA2, 0x67, 0x32, 0x32, 0x12, 0x32, 0xB2, 0x32, 0x32, 0x32, 0x32, 0x75, 0xA3, 0x26, 0x7B,
		0x83, 0x26, 0xF9, 0x83, 0x2E, 0xFF, 0xE3, 0x16, 0x7D, 0xC0, 0x1E, 0x63, 0x21, 0x07, 0xE3, 0x01,
	}
	streamSize := uint32(len(streamData))
	subInfoSize := uint32(extraHdrLen + len(hdrBytes))
	totalSize := entryOff + 0x20 + int(subInfoSize) + len(streamData)
	buf := make([]byte, totalSize)
	copy(buf[0:8], "SEDBSSCF")
	binary.LittleEndian.PutUint32(buf[0x08:0x0c], 3)
	binary.LittleEndian.PutUint16(buf[0x0e:0x10], tablesOff)
	binary.LittleEndian.PutUint32(buf[0x10:0x14], uint32(totalSize))
	binary.LittleEndian.PutUint16(buf[tablesOff+0x04:tablesOff+0x06], 1)
	binary.LittleEndian.PutUint32(buf[tablesOff+0x0c:tablesOff+0x10], audioTblOff)
	binary.LittleEndian.PutUint32(buf[audioTblOff:audioTblOff+4], entryOff)
	binary.LittleEndian.PutUint32(buf[entryOff+0x00:entryOff+0x04], streamSize)
	binary.LittleEndian.PutUint32(buf[entryOff+0x04:entryOff+0x08], 2)
	binary.LittleEndian.PutUint32(buf[entryOff+0x08:entryOff+0x0c], 48000)
	binary.LittleEndian.PutUint32(buf[entryOff+0x0c:entryOff+0x10], 26) // ScdFormatHCA
	binary.LittleEndian.PutUint32(buf[entryOff+0x18:entryOff+0x1c], subInfoSize)

	subInfoPos := entryOff + 0x20
	buf[subInfoPos+0x00] = 2
	buf[subInfoPos+0x01] = extraHdrLen
	binary.LittleEndian.PutUint16(buf[subInfoPos+0x02:subInfoPos+0x04], uint16(len(hdrBytes)))
	copy(buf[subInfoPos+extraHdrLen:], hdrBytes)

	keyXor := byte(streamSize & 0x7F)
	keyStart := byte((streamSize & 0x3F) + uint32(len(hdrBytes)))
	enc := buf[subInfoPos+int(subInfoSize):]
	for i := range streamData {
		enc[i] = streamData[i] ^ xorTbl[(int(keyStart)+i)&0xFF] ^ keyXor
	}
	return buf
}

func TestDiffExportHCAAudioToWAV(t *testing.T) {
	gameSvc, backupSvc, _, _ := buildTestDiffFixture(t)
	diffExp := NewDiffService(gameSvc, backupSvc)
	hcaSCD := buildTestHCASCDForDiffExport()
	diffExp.audioResolver = func(filePath, region string) ([]byte, error) {
		return hcaSCD, nil
	}

	audDir := filepath.Join(t.TempDir(), "hca-bgm-out")
	if err := diffExp.StartExport(DiffExportOptions{
		Query: backup.VersionDiffQuery{
			Region:     snapshot.RegionCN,
			From:       "7.55",
			To:         backup.LiveVersionID,
			Filter:     "added",
			EntityType: "bgm",
		},
		Kind:        DiffExportAudio,
		Lang:        i18n.LangZH,
		AudioFormat: DiffAudioOGG,
		OutputPath:  audDir,
	}, nil); err != nil {
		t.Fatalf("启动 HCA 音乐导出失败: %v", err)
	}
	prog := waitForDiffExportDone(t, diffExp)
	if !prog.IsCompleted || prog.SuccessCount != 1 {
		t.Fatalf("HCA 音乐导出异常: %+v", prog)
	}
	got, err := os.ReadFile(filepath.Join(audDir, "205_星海回响_序章.wav"))
	if err != nil || len(got) < 44 || string(got[0:4]) != "RIFF" || string(got[8:12]) != "WAVE" {
		t.Fatalf("CRI HCA 曲目应自动解码导出为有效 .wav: len=%d err=%v", len(got), err)
	}
}
