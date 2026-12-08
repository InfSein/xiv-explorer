package exporter

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
)

type xlsxColWidthBounds struct {
	minW float64
	maxW float64
}

// buildDiffXLSX 将版本对比结果生成表头与值均本地化可读、列宽自适应且带上限保护的 Excel (.xlsx) 工作簿。
func buildDiffXLSX(res backup.VersionDiffResponse, query backup.VersionDiffQuery, lang i18n.Lang) ([]byte, error) {
	if lang == "" {
		lang = i18n.LangZH
	}

	var cols []xlsxColumnSpec
	var bounds []xlsxColWidthBounds
	var rows [][]xlsxCell

	switch query.EntityType {
	case "icon":
		cols, bounds, rows = buildDiffIconXLSXTable(res.Items, lang)
	case "text":
		cols, bounds, rows = buildDiffTextXLSXTable(res.Items, lang)
	case "achievement":
		cols, bounds, rows = buildDiffAchievementXLSXTable(res.Items, lang)
	default:
		cols, bounds, rows = buildDiffEntityXLSXTable(res.Items, query.EntityType, lang)
	}

	applyAutoColumnWidths(cols, bounds, rows)

	sheetTitle := localizedEntityLabel(lang, query.EntityType)
	if query.EntityType == "" || query.EntityType == "all" {
		sheetTitle = i18n.T(lang, "diff.title")
	}
	usedNames := make(map[string]bool)
	sheet := xlsxSheetData{
		name: sanitizeExcelSheetName(sheetTitle, usedNames),
		cols: cols,
		rows: rows,
	}
	return renderXLSXWorkbook([]xlsxSheetData{sheet})
}

func buildDiffIconXLSXTable(items []backup.DiffItemEntry, lang i18n.Lang) ([]xlsxColumnSpec, []xlsxColWidthBounds, [][]xlsxCell) {
	cols := []xlsxColumnSpec{
		{header: i18n.T(lang, "diff_export.xlsx_col_change_type")},
		{header: i18n.T(lang, "icons.meta_id")},
		{header: i18n.T(lang, "icons.meta_group")},
		{header: i18n.T(lang, "diff_export.xlsx_col_variants")},
		{header: i18n.T(lang, "diff.col_changes")},
	}
	bounds := []xlsxColWidthBounds{
		{minW: 10, maxW: 18},
		{minW: 10, maxW: 18},
		{minW: 10, maxW: 18},
		{minW: 14, maxW: 32},
		{minW: 20, maxW: 60},
	}

	rows := make([][]xlsxCell, 0, len(items))
	for _, e := range items {
		rows = append(rows, []xlsxCell{
			xlsxStrCell(localizedChangeLabel(lang, e.ChangeType), 3),
			xlsxStrCell(fmt.Sprintf("%06d", e.IconID), 3),
			xlsxStrCell(e.CategoryName, 3),
			xlsxStrCell(e.IconVariantSummary, 2),
			xlsxStrCell(formatFieldChangesForXLSX(e.Changes), 2),
		})
	}
	return cols, bounds, rows
}

func buildDiffTextXLSXTable(items []backup.DiffItemEntry, lang i18n.Lang) ([]xlsxColumnSpec, []xlsxColWidthBounds, [][]xlsxCell) {
	cols := []xlsxColumnSpec{
		{header: i18n.T(lang, "diff_export.xlsx_col_change_type")},
		{header: i18n.T(lang, "diff_export.xlsx_col_sheet")},
		{header: i18n.T(lang, "diff_export.xlsx_col_row_key")},
		{header: i18n.T(lang, "diff_export.xlsx_col_column")},
		{header: i18n.T(lang, "diff.text_before_label")},
		{header: i18n.T(lang, "diff.text_after_label")},
	}
	bounds := []xlsxColWidthBounds{
		{minW: 10, maxW: 18},
		{minW: 14, maxW: 34},
		{minW: 10, maxW: 18},
		{minW: 12, maxW: 28},
		{minW: 22, maxW: 54},
		{minW: 22, maxW: 54},
	}

	rows := make([][]xlsxCell, 0, len(items))
	for _, e := range items {
		rows = append(rows, []xlsxCell{
			xlsxStrCell(localizedChangeLabel(lang, e.ChangeType), 3),
			xlsxStrCell(e.TextSheet, 2),
			xlsxStrCell(gamedata.FormatTextRowKey(e.ID, e.TextSubRow), 3),
			xlsxStrCell(e.TextColName, 2),
			xlsxStrCell(e.TextBefore, 2),
			xlsxStrCell(e.TextAfter, 2),
		})
	}
	return cols, bounds, rows
}

func buildDiffAchievementXLSXTable(items []backup.DiffItemEntry, lang i18n.Lang) ([]xlsxColumnSpec, []xlsxColWidthBounds, [][]xlsxCell) {
	secLangs := activeSecondaryDiffLangs(items, lang)

	cols := make([]xlsxColumnSpec, 0, 9+len(secLangs))
	bounds := make([]xlsxColWidthBounds, 0, 9+len(secLangs))
	addCol := func(header string, minW, maxW float64) {
		cols = append(cols, xlsxColumnSpec{header: header})
		bounds = append(bounds, xlsxColWidthBounds{minW: minW, maxW: maxW})
	}

	addCol(i18n.T(lang, "achievements.col_id"), 8, 14)
	addCol(i18n.T(lang, "diff_export.xlsx_col_change_type"), 10, 18)
	addCol(i18n.T(lang, "achievements.col_name"), 16, 36)
	for _, sl := range secLangs {
		addCol(i18n.T(lang, secondaryNameColKey(sl)), 16, 36)
	}
	addCol(i18n.T(lang, "achievements.col_category"), 14, 34)
	addCol(i18n.T(lang, "achievements.col_points"), 8, 14)
	addCol(i18n.T(lang, "achievements.col_condition"), 20, 56)
	addCol(i18n.T(lang, "diff_export.xlsx_col_title"), 14, 32)
	addCol(i18n.T(lang, "diff_export.xlsx_col_reward_item"), 14, 32)
	addCol(i18n.T(lang, "diff.col_changes"), 20, 58)

	rows := make([][]xlsxCell, 0, len(items))
	for _, e := range items {
		row := make([]xlsxCell, 0, len(cols))
		row = append(row,
			xlsxNumCell(e.ID, 4),
			xlsxStrCell(localizedChangeLabel(lang, e.ChangeType), 3),
			xlsxStrCell(diffEntryDisplayName(e), 2),
		)
		for _, sl := range secLangs {
			row = append(row, xlsxStrCell(diffEntryLangName(e, sl), 2))
		}
		ptsCell := xlsxStrCell("", 4)
		if e.Points > 0 {
			ptsCell = xlsxNumCell(e.Points, 4)
		}
		row = append(row,
			xlsxStrCell(formatDiffAchievementCategory(e), 2),
			ptsCell,
			xlsxStrCell(e.DescriptionCn, 2),
			xlsxStrCell(formatDiffAchievementTitle(e), 2),
			xlsxStrCell(e.RewardItemNameCn, 2),
			xlsxStrCell(formatFieldChangesForXLSX(e.Changes), 2),
		)
		rows = append(rows, row)
	}
	return cols, bounds, rows
}

func buildDiffEntityXLSXTable(items []backup.DiffItemEntry, entityType string, lang i18n.Lang) ([]xlsxColumnSpec, []xlsxColWidthBounds, [][]xlsxCell) {
	isAll := entityType == "" || entityType == "all"
	secLangs := activeSecondaryDiffLangs(items, lang)

	hasIcon := false
	hasItemLevel := false
	hasEquipLevel := false
	hasFile := false
	for _, e := range items {
		if e.IconID > 0 {
			hasIcon = true
		}
		if e.EntityType == "item" {
			if e.ItemLevel > 0 {
				hasItemLevel = true
			}
			if e.EquipLevel > 0 {
				hasEquipLevel = true
			}
		}
		if strings.TrimSpace(e.File) != "" {
			hasFile = true
		}
	}

	showEntityCol := isAll
	showIconCol := entityType == "item" || (entityType != "bgm" && hasIcon)
	showItemLevelCol := entityType == "item" || (isAll && hasItemLevel)
	showEquipLevelCol := entityType == "item" || (isAll && hasEquipLevel)
	showSingleLevelCol := entityType == "quest" || entityType == "leve" || entityType == "duty" || entityType == "action"
	showFileCol := entityType == "bgm" || (isAll && hasFile)

	cols := make([]xlsxColumnSpec, 0, 12)
	bounds := make([]xlsxColWidthBounds, 0, 12)
	addCol := func(header string, minW, maxW float64) {
		cols = append(cols, xlsxColumnSpec{header: header})
		bounds = append(bounds, xlsxColWidthBounds{minW: minW, maxW: maxW})
	}

	if showEntityCol {
		addCol(i18n.T(lang, "diff_export.xlsx_col_entity_type"), 10, 18)
	}
	addCol(i18n.T(lang, "diff_export.xlsx_col_change_type"), 10, 18)
	addCol(i18n.T(lang, "diff.col_id"), 8, 14)
	addCol(i18n.T(lang, "diff.col_name"), 16, 38)
	for _, sl := range secLangs {
		addCol(i18n.T(lang, secondaryNameColKey(sl)), 16, 38)
	}
	addCol(i18n.T(lang, "diff_export.xlsx_col_category"), 12, 34)
	if showIconCol {
		addCol(i18n.T(lang, "icons.meta_id"), 10, 18)
	}
	if showItemLevelCol {
		addCol(i18n.T(lang, "diff_export.xlsx_col_item_level"), 10, 16)
	}
	if showEquipLevelCol {
		addCol(i18n.T(lang, "diff_export.xlsx_col_equip_level"), 10, 16)
	}
	if showSingleLevelCol {
		addCol(i18n.T(lang, "diff_export.xlsx_col_level"), 8, 14)
	}
	if showFileCol {
		addCol(i18n.T(lang, "diff_export.xlsx_col_file"), 16, 46)
	}
	addCol(i18n.T(lang, "diff.col_changes"), 20, 60)

	rows := make([][]xlsxCell, 0, len(items))
	for _, e := range items {
		row := make([]xlsxCell, 0, len(cols))
		if showEntityCol {
			row = append(row, xlsxStrCell(localizedEntityLabel(lang, e.EntityType), 3))
		}
		row = append(row,
			xlsxStrCell(localizedChangeLabel(lang, e.ChangeType), 3),
			xlsxNumCell(e.ID, 4),
			xlsxStrCell(diffEntryDisplayName(e), 2),
		)
		for _, sl := range secLangs {
			row = append(row, xlsxStrCell(diffEntryLangName(e, sl), 2))
		}
		row = append(row, xlsxStrCell(e.CategoryName, 2))
		if showIconCol {
			iconStr := ""
			if e.IconID > 0 {
				iconStr = fmt.Sprintf("%06d", e.IconID)
			}
			row = append(row, xlsxStrCell(iconStr, 3))
		}
		if showItemLevelCol {
			if e.EntityType == "item" && e.ItemLevel > 0 {
				row = append(row, xlsxNumCell(e.ItemLevel, 4))
			} else {
				row = append(row, xlsxStrCell("", 4))
			}
		}
		if showEquipLevelCol {
			if e.EntityType == "item" && e.EquipLevel > 0 {
				row = append(row, xlsxNumCell(e.EquipLevel, 4))
			} else {
				row = append(row, xlsxStrCell("", 4))
			}
		}
		if showSingleLevelCol {
			lv := diffEntrySingleLevel(e)
			if lv > 0 {
				row = append(row, xlsxNumCell(lv, 4))
			} else {
				row = append(row, xlsxStrCell("", 4))
			}
		}
		if showFileCol {
			row = append(row, xlsxStrCell(e.File, 2))
		}
		row = append(row, xlsxStrCell(formatFieldChangesForXLSX(e.Changes), 2))
		rows = append(rows, row)
	}
	return cols, bounds, rows
}

func activeSecondaryDiffLangs(items []backup.DiffItemEntry, lang i18n.Lang) []i18n.Lang {
	candidates := i18n.SecondaryDataLangs(lang)
	out := make([]i18n.Lang, 0, len(candidates))
	for _, sl := range candidates {
		for _, e := range items {
			if diffEntryLangName(e, sl) != "" {
				out = append(out, sl)
				break
			}
		}
	}
	return out
}

func diffEntryLangName(e backup.DiffItemEntry, lang i18n.Lang) string {
	var name string
	switch lang {
	case i18n.LangZH:
		name = strings.TrimSpace(e.NameCn)
	case i18n.LangJA:
		name = strings.TrimSpace(e.NameJa)
	case i18n.LangEN:
		name = strings.TrimSpace(e.NameEn)
	}
	if e.EntityType == "quest" && name != "" {
		if cleaned := strings.TrimSpace(gamedata.CleanQuestTitle(name)); cleaned != "" {
			name = cleaned
		}
	}
	return name
}

func diffEntrySingleLevel(e backup.DiffItemEntry) int {
	switch e.EntityType {
	case "quest", "leve":
		return e.ItemLevel
	case "duty", "action":
		return e.EquipLevel
	default:
		return 0
	}
}

func formatDiffAchievementCategory(e backup.DiffItemEntry) string {
	if e.AchKindName != "" && e.AchCategoryName != "" {
		return e.AchKindName + " · " + e.AchCategoryName
	}
	if e.AchKindName != "" {
		return e.AchKindName
	}
	if e.AchCategoryName != "" {
		return e.AchCategoryName
	}
	return e.CategoryName
}

func formatDiffAchievementTitle(e backup.DiffItemEntry) string {
	titleTxt := e.TitleMasculineCn
	if titleTxt == "" {
		titleTxt = e.TitleFeminineCn
	} else if e.TitleFeminineCn != "" && e.TitleFeminineCn != e.TitleMasculineCn {
		titleTxt += " / " + e.TitleFeminineCn
	}
	if titleTxt == "" {
		titleTxt = e.TitleNameCn
	}
	return titleTxt
}

// formatFieldChangesForXLSX 将字段变更明细格式化为适合 Excel 自动换行阅读的多行可读文本。
func formatFieldChangesForXLSX(changes []backup.ItemFieldChange) string {
	if len(changes) == 0 {
		return ""
	}
	lines := make([]string, 0, len(changes))
	for _, ch := range changes {
		switch {
		case ch.Before != "" && ch.After != "":
			lines = append(lines, fmt.Sprintf("%s: %s → %s", ch.Label, ch.Before, ch.After))
		case ch.After != "":
			lines = append(lines, fmt.Sprintf("%s: %s", ch.Label, ch.After))
		case ch.Before != "":
			lines = append(lines, fmt.Sprintf("%s: %s", ch.Label, ch.Before))
		}
	}
	return strings.Join(lines, "\n")
}

// applyAutoColumnWidths 根据表头与全部数据行单行内容宽度自适应调整各列宽，同时受合理上下限约束防止列过宽或过窄。
func applyAutoColumnWidths(cols []xlsxColumnSpec, bounds []xlsxColWidthBounds, rows [][]xlsxCell) {
	for i := range cols {
		minW, maxW := 10.0, 48.0
		if i < len(bounds) {
			if bounds[i].minW > 0 {
				minW = bounds[i].minW
			}
			if bounds[i].maxW > 0 {
				maxW = bounds[i].maxW
			}
		}
		if maxW < minW {
			maxW = minW
		}

		// 表头加粗且带有自动筛选下拉箭头，额外预留 4.5 字符余量避免遮挡
		best := measureExcelTextMaxLineWidth(cols[i].header) + 4.5
		if best < minW {
			best = minW
		}

		for _, row := range rows {
			if i >= len(row) {
				continue
			}
			cell := row[i]
			var cellW float64
			if cell.kind == xlsxCellNumber {
				cellW = measureExcelLineWidth(strconv.Itoa(cell.num)) + 3.0
			} else if cell.str != "" {
				cellW = measureExcelTextMaxLineWidth(cell.str) + 3.0
			}
			if cellW > best {
				best = cellW
				if best >= maxW {
					best = maxW
					break
				}
			}
		}

		if best > maxW {
			best = maxW
		}
		if best < minW {
			best = minW
		}
		cols[i].width = math.Ceil(best*2.0) / 2.0
	}
}

func measureExcelTextMaxLineWidth(s string) float64 {
	if s == "" {
		return 0
	}
	maxW := 0.0
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if w := measureExcelLineWidth(line); w > maxW {
			maxW = w
		}
	}
	return maxW
}

func measureExcelLineWidth(s string) float64 {
	var w float64
	for _, r := range s {
		switch {
		case r == '\t':
			w += 4.0
		case r < 0x20:
			continue
		case isWideExcelRune(r):
			w += 2.1
		case r > 0x7f:
			w += 1.25
		case r >= 'A' && r <= 'Z':
			w += 1.15
		default:
			w += 1.0
		}
	}
	return w
}

func isWideExcelRune(r rune) bool {
	if r < 0x1100 {
		return false
	}
	return r <= 0x115F ||
		r == 0x2329 || r == 0x232A ||
		(r >= 0x2E80 && r <= 0xA4CF && r != 0x303F) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x20000 && r <= 0x3FFFD)
}
