package exporter

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/InfSein/xiv-explorer/internal/backup"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
)

const (
	// ngaCollapseRowThreshold 单表超过该行数时自动放入 [collapse] 折叠块，减轻 NGA 页面初次渲染负担。
	ngaCollapseRowThreshold = 30
	// ngaCollapseTitleMaxRunes 依据 NGA 规范，[collapse=标题] 的标题不能超过 50 个字符。
	ngaCollapseTitleMaxRunes = 50
)

// buildDiffNGABBCode 依据 NGA 论坛 BBSCODE 渲染规范生成可直接粘贴发帖的纯文本（.txt）。
// 严格遵循规范：仅使用白名单颜色、无等号表格宽度语法（[td10]）、单行闭合行内标签、禁止 HTML、禁止嵌套 [collapse]。
func buildDiffNGABBCode(res backup.VersionDiffResponse, query backup.VersionDiffQuery, lang i18n.Lang) ([]byte, error) {
	if lang == "" {
		lang = i18n.LangZH
	}

	var b strings.Builder

	fromLabel := res.FromDisplayName
	if fromLabel == "" {
		fromLabel = res.FromID
	}
	toLabel := res.ToDisplayName
	if toLabel == "" {
		toLabel = res.ToID
	}
	flt := query.Filter
	if flt == "" {
		flt = "all"
	}

	// 1. 帖子主标题与元信息副标题
	colon := ngaColon(lang)
	b.WriteString(fmt.Sprintf("[align=center][size=150%%][b]%s%s%s → %s[/b][/size][/align]\n",
		escapeNGAText(i18n.T(lang, "diff.title")),
		colon,
		escapeNGAText(fromLabel),
		escapeNGAText(toLabel),
	))
	subParts := []string{
		fmt.Sprintf("%s%s%s", i18n.T(lang, "diff_export.md_scope"), colon, localizedEntityLabel(lang, query.EntityType)),
		fmt.Sprintf("%s%s%s", i18n.T(lang, "diff_export.md_filter"), colon, localizedFilterLabel(lang, flt)),
		fmt.Sprintf("%s%s%d", i18n.T(lang, "diff_export.md_total"), colon, len(res.Items)),
	}
	b.WriteString(fmt.Sprintf("[align=center][color=gray]%s[/color][/align]\n\n", escapeNGAText(strings.Join(subParts, " · "))))

	// 2. 概览引用块（[quote] 不带参数，[list] 使用 [*] 条目）
	addedCnt, modifiedCnt, removedCnt := countDiffEntryChanges(res.Items)
	var breakdown []string
	if addedCnt > 0 {
		breakdown = append(breakdown, fmt.Sprintf("[color=green]%s[/color]",
			escapeNGAText(i18n.Tf(lang, "diff_export.nga_count_added", "count", strconv.Itoa(addedCnt)))))
	}
	if modifiedCnt > 0 {
		breakdown = append(breakdown, fmt.Sprintf("[color=orangered]%s[/color]",
			escapeNGAText(i18n.Tf(lang, "diff_export.nga_count_modified", "count", strconv.Itoa(modifiedCnt)))))
	}
	if removedCnt > 0 {
		breakdown = append(breakdown, fmt.Sprintf("[color=crimson]%s[/color]",
			escapeNGAText(i18n.Tf(lang, "diff_export.nga_count_removed", "count", strconv.Itoa(removedCnt)))))
	}

	b.WriteString("[quote]\n")
	b.WriteString(fmt.Sprintf("[b]%s[/b]\n", escapeNGAText(i18n.T(lang, "diff_export.nga_overview"))))
	b.WriteString("[list]\n")
	b.WriteString(fmt.Sprintf("[*]%s%s[b]%s[/b] → [b]%s[/b]\n",
		escapeNGAText(i18n.T(lang, "diff_export.nga_version")),
		colon,
		escapeNGAText(fromLabel),
		escapeNGAText(toLabel),
	))
	b.WriteString(fmt.Sprintf("[*]%s%s%s\n",
		escapeNGAText(i18n.T(lang, "diff_export.md_scope")),
		colon,
		escapeNGAText(localizedEntityLabel(lang, query.EntityType)),
	))
	b.WriteString(fmt.Sprintf("[*]%s%s%s\n",
		escapeNGAText(i18n.T(lang, "diff_export.md_filter")),
		colon,
		escapeNGAText(localizedFilterLabel(lang, flt)),
	))
	if q := strings.TrimSpace(query.Q); q != "" {
		b.WriteString(fmt.Sprintf("[*]%s%s[b]%s[/b]\n",
			escapeNGAText(i18n.T(lang, "diff_export.md_keyword")),
			colon,
			escapeNGAText(q),
		))
	}
	if len(breakdown) > 0 {
		if lang == i18n.LangEN {
			b.WriteString(fmt.Sprintf("[*]%s%s[b]%d[/b] (%s)\n",
				escapeNGAText(i18n.T(lang, "diff_export.md_total")),
				colon,
				len(res.Items),
				strings.Join(breakdown, " / "),
			))
		} else {
			b.WriteString(fmt.Sprintf("[*]%s%s[b]%d[/b]（%s）\n",
				escapeNGAText(i18n.T(lang, "diff_export.md_total")),
				colon,
				len(res.Items),
				strings.Join(breakdown, " / "),
			))
		}
	} else {
		b.WriteString(fmt.Sprintf("[*]%s%s[b]%d[/b]\n",
			escapeNGAText(i18n.T(lang, "diff_export.md_total")),
			colon,
			len(res.Items),
		))
	}
	b.WriteString("[/list]\n")
	b.WriteString("[/quote]\n\n")

	// 3. 按分类渲染主体表格（多分组或超长表使用非嵌套 [collapse=标题] 减轻页面渲染负担）
	switch query.EntityType {
	case "icon":
		title := i18n.Tf(lang, "diff_export.nga_section_count",
			"title", localizedEntityLabel(lang, "icon"),
			"count", strconv.Itoa(len(res.Items)),
		)
		writeNGASection(&b, title, len(res.Items) > ngaCollapseRowThreshold, func(sb *strings.Builder) {
			writeNGAIconTable(sb, res.Items, lang)
		})
	case "text":
		title := i18n.Tf(lang, "diff_export.nga_section_count",
			"title", localizedEntityLabel(lang, "text"),
			"count", strconv.Itoa(len(res.Items)),
		)
		writeNGASection(&b, title, len(res.Items) > ngaCollapseRowThreshold, func(sb *strings.Builder) {
			writeNGATextTable(sb, res.Items, lang)
		})
	case "achievement":
		title := i18n.Tf(lang, "diff_export.nga_section_count",
			"title", localizedEntityLabel(lang, "achievement"),
			"count", strconv.Itoa(len(res.Items)),
		)
		writeNGASection(&b, title, len(res.Items) > ngaCollapseRowThreshold, func(sb *strings.Builder) {
			writeNGAAchievementTable(sb, res.Items, lang)
		})
	case "", "all":
		groups := groupDiffEntriesByEntity(res.Items)
		multiGroup := len(groups) > 1
		for idx, g := range groups {
			if idx > 0 {
				b.WriteByte('\n')
			}
			title := i18n.Tf(lang, "diff_export.nga_section_count",
				"title", localizedEntityLabel(lang, g.entityType),
				"count", strconv.Itoa(len(g.items)),
			)
			useCollapse := multiGroup || len(g.items) > ngaCollapseRowThreshold
			writeNGASection(&b, title, useCollapse, func(sb *strings.Builder) {
				switch g.entityType {
				case "achievement":
					writeNGAAchievementTable(sb, g.items, lang)
				case "icon":
					writeNGAIconTable(sb, g.items, lang)
				case "text":
					writeNGATextTable(sb, g.items, lang)
				default:
					writeNGAEntityTable(sb, g.items, g.entityType, lang)
				}
			})
		}
	default:
		title := i18n.Tf(lang, "diff_export.nga_section_count",
			"title", localizedEntityLabel(lang, query.EntityType),
			"count", strconv.Itoa(len(res.Items)),
		)
		writeNGASection(&b, title, len(res.Items) > ngaCollapseRowThreshold, func(sb *strings.Builder) {
			writeNGAEntityTable(sb, res.Items, query.EntityType, lang)
		})
	}

	return []byte(b.String()), nil
}

type ngaEntityGroup struct {
	entityType string
	items      []backup.DiffItemEntry
}

var ngaEntityGroupOrder = []string{
	"item", "quest", "leve", "achievement", "duty",
	"mount", "companion", "tripletriad", "action", "bgm", "icon", "text",
}

func groupDiffEntriesByEntity(items []backup.DiffItemEntry) []ngaEntityGroup {
	bucket := make(map[string][]backup.DiffItemEntry)
	var extraOrder []string
	known := make(map[string]bool, len(ngaEntityGroupOrder))
	for _, k := range ngaEntityGroupOrder {
		known[k] = true
	}
	for _, it := range items {
		et := it.EntityType
		if !known[et] {
			if _, seen := bucket[et]; !seen {
				extraOrder = append(extraOrder, et)
			}
		}
		bucket[et] = append(bucket[et], it)
	}

	order := make([]string, 0, len(ngaEntityGroupOrder)+len(extraOrder))
	order = append(order, ngaEntityGroupOrder...)
	order = append(order, extraOrder...)

	var groups []ngaEntityGroup
	for _, et := range order {
		if list := bucket[et]; len(list) > 0 {
			groups = append(groups, ngaEntityGroup{entityType: et, items: list})
		}
	}
	return groups
}

func countDiffEntryChanges(items []backup.DiffItemEntry) (added, modified, removed int) {
	for _, e := range items {
		switch e.ChangeType {
		case "added":
			added++
		case "modified":
			modified++
		case "removed":
			removed++
		}
	}
	return added, modified, removed
}

func writeNGASection(b *strings.Builder, title string, collapse bool, renderBody func(*strings.Builder)) {
	if collapse {
		safeTitle := sanitizeNGACollapseTitle(title)
		b.WriteString(fmt.Sprintf("[collapse=%s]\n", safeTitle))
		renderBody(b)
		b.WriteString("[/collapse]\n")
		return
	}
	b.WriteString(fmt.Sprintf("===%s===\n", sanitizeNGAHeading(title)))
	renderBody(b)
}

func writeNGAIconTable(b *strings.Builder, items []backup.DiffItemEntry, lang i18n.Lang) {
	b.WriteString("[table]\n")
	b.WriteString("  [tr th]\n")
	b.WriteString(fmt.Sprintf("    [td12][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "icons.meta_id"))))
	b.WriteString(fmt.Sprintf("    [td12][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_change_type"))))
	b.WriteString(fmt.Sprintf("    [td14][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "icons.meta_group"))))
	b.WriteString(fmt.Sprintf("    [td20][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_variants"))))
	b.WriteString(fmt.Sprintf("    [td][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.col_changes"))))
	b.WriteString("  [/tr]\n")

	for _, e := range items {
		b.WriteString("  [tr]\n")
		b.WriteString(fmt.Sprintf("    [td top][align=center]%06d[/align][/td]\n", e.IconID))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", formatNGAChangeBadge(lang, e.ChangeType)))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", escapeNGAText(e.CategoryName)))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", escapeNGAText(e.IconVariantSummary)))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", formatNGAFieldChanges(e.Changes, lang)))
		b.WriteString("  [/tr]\n")
	}
	b.WriteString("[/table]\n")
}

func writeNGATextTable(b *strings.Builder, items []backup.DiffItemEntry, lang i18n.Lang) {
	b.WriteString("[table]\n")
	b.WriteString("  [tr th]\n")
	b.WriteString(fmt.Sprintf("    [td22][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.text_col_source"))))
	b.WriteString(fmt.Sprintf("    [td10][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_change_type"))))
	b.WriteString(fmt.Sprintf("    [td34][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.text_before_label"))))
	b.WriteString(fmt.Sprintf("    [td34][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.text_after_label"))))
	b.WriteString("  [/tr]\n")

	for _, e := range items {
		loc := "#" + gamedata.FormatTextRowKey(e.ID, e.TextSubRow)
		if e.TextColName != "" {
			loc += " (" + e.TextColName + ")"
		}
		srcCell := wrapNGALines(e.TextSheet, "[b]", "[/b]") + "\n" + wrapNGALines(loc, "[color=gray]", "[/color]")

		beforeCell := escapeNGAText(normalizeNGANewlines(e.TextBefore))
		var afterCell string
		if e.ChangeType == "removed" && strings.TrimSpace(e.TextAfter) == "" {
			afterCell = fmt.Sprintf("[color=crimson]%s[/color]", escapeNGAText(i18n.T(lang, "diff.change_removed")))
		} else {
			afterCell = escapeNGAText(normalizeNGANewlines(e.TextAfter))
		}

		b.WriteString("  [tr]\n")
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", srcCell))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", formatNGAChangeBadge(lang, e.ChangeType)))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", beforeCell))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", afterCell))
		b.WriteString("  [/tr]\n")
	}
	b.WriteString("[/table]\n")
}

func writeNGAAchievementTable(b *strings.Builder, items []backup.DiffItemEntry, lang i18n.Lang) {
	secLangs := activeSecondaryDiffLangs(items, lang)

	b.WriteString("[table]\n")
	b.WriteString("  [tr th]\n")
	b.WriteString(fmt.Sprintf("    [td8][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_id"))))
	b.WriteString(fmt.Sprintf("    [td10][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_change_type"))))
	b.WriteString(fmt.Sprintf("    [td22][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_name"))))
	b.WriteString(fmt.Sprintf("    [td14][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_category"))))
	b.WriteString(fmt.Sprintf("    [td8][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_points"))))
	b.WriteString(fmt.Sprintf("    [td22][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_condition"))))
	b.WriteString(fmt.Sprintf("    [td][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "achievements.col_reward"))))
	b.WriteString("  [/tr]\n")

	for _, e := range items {
		nameCell := formatNGAEntryNameCell(e, secLangs)
		ptsText := "-"
		if e.Points > 0 {
			ptsText = strconv.Itoa(e.Points)
		}

		var condParts []string
		if d := strings.TrimSpace(e.DescriptionCn); d != "" {
			condParts = append(condParts, escapeNGAText(normalizeNGANewlines(d)))
		}
		if e.ChangeType == "modified" {
			if chg := formatNGAFieldChanges(e.Changes, lang); chg != "" {
				condParts = append(condParts, chg)
			}
		}
		condCell := strings.Join(condParts, "\n")

		colon := ngaColon(lang)
		var rewParts []string
		if title := formatDiffAchievementTitle(e); title != "" {
			rewParts = append(rewParts, wrapNGALines(i18n.T(lang, "diff_export.xlsx_col_title")+colon+title, "[color=chocolate]", "[/color]"))
		}
		if e.RewardItemNameCn != "" {
			rewParts = append(rewParts, wrapNGALines(i18n.T(lang, "diff_export.xlsx_col_reward_item")+colon+e.RewardItemNameCn, "[color=royalblue]", "[/color]"))
		}
		rewCell := strings.Join(rewParts, "\n")
		if rewCell == "" {
			rewCell = "[color=gray]-[/color]"
		}

		b.WriteString("  [tr]\n")
		b.WriteString(fmt.Sprintf("    [td top][align=center]%d[/align][/td]\n", e.ID))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", formatNGAChangeBadge(lang, e.ChangeType)))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", nameCell))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", escapeNGAText(formatDiffAchievementCategory(e))))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", ptsText))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", condCell))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", rewCell))
		b.WriteString("  [/tr]\n")
	}
	b.WriteString("[/table]\n")
}

func writeNGAEntityTable(b *strings.Builder, items []backup.DiffItemEntry, entityType string, lang i18n.Lang) {
	secLangs := activeSecondaryDiffLangs(items, lang)
	isBGM := entityType == "bgm"

	b.WriteString("[table]\n")
	b.WriteString("  [tr th]\n")
	b.WriteString(fmt.Sprintf("    [td10][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "diff.col_id"))))
	b.WriteString(fmt.Sprintf("    [td10][align=center][b]%s[/b][/align][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_change_type"))))
	b.WriteString(fmt.Sprintf("    [td26][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.col_name"))))
	if isBGM {
		b.WriteString(fmt.Sprintf("    [td24][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_file"))))
	} else {
		b.WriteString(fmt.Sprintf("    [td18][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff_export.xlsx_col_category"))))
	}
	b.WriteString(fmt.Sprintf("    [td][b]%s[/b][/td]\n", escapeNGAText(i18n.T(lang, "diff.col_changes"))))
	b.WriteString("  [/tr]\n")

	for _, e := range items {
		nameCell := formatNGAEntryNameCell(e, secLangs)
		midCell := escapeNGAText(e.CategoryName)
		if isBGM {
			if strings.TrimSpace(e.File) != "" {
				midCell = wrapNGALines(e.File, "[color=gray]", "[/color]")
			} else {
				midCell = escapeNGAText(e.CategoryName)
			}
		}

		b.WriteString("  [tr]\n")
		b.WriteString(fmt.Sprintf("    [td top][align=center]%d[/align][/td]\n", e.ID))
		b.WriteString(fmt.Sprintf("    [td top][align=center]%s[/align][/td]\n", formatNGAChangeBadge(lang, e.ChangeType)))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", nameCell))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", midCell))
		b.WriteString(fmt.Sprintf("    [td top]%s[/td]\n", formatNGAFieldChanges(e.Changes, lang)))
		b.WriteString("  [/tr]\n")
	}
	b.WriteString("[/table]\n")
}

func formatNGAEntryNameCell(e backup.DiffItemEntry, secLangs []i18n.Lang) string {
	mainName := diffEntryDisplayName(e)
	lines := []string{wrapNGALines(mainName, "[b]", "[/b]")}
	for _, sl := range secLangs {
		if sec := diffEntryLangName(e, sl); sec != "" && sec != mainName {
			lines = append(lines, wrapNGALines(sec, "[color=gray]", "[/color]"))
		}
	}
	return strings.Join(lines, "\n")
}

func formatNGAChangeBadge(lang i18n.Lang, changeType string) string {
	label := escapeNGAText(localizedChangeLabel(lang, changeType))
	switch changeType {
	case "added":
		return "[color=green][b]" + label + "[/b][/color]"
	case "modified":
		return "[color=orangered][b]" + label + "[/b][/color]"
	case "removed":
		return "[color=crimson][b]" + label + "[/b][/color]"
	default:
		return "[b]" + label + "[/b]"
	}
}

// formatNGAFieldChanges 将字段变更明细格式化为 NGA BBCode，并确保所有行内标签均在单行内闭合。
func formatNGAFieldChanges(changes []backup.ItemFieldChange, lang i18n.Lang) string {
	if len(changes) == 0 {
		return ""
	}
	noneStr := i18n.T(lang, "common.none")
	colon := ngaColon(lang)
	lines := make([]string, 0, len(changes))
	for _, ch := range changes {
		lbl := escapeNGAText(ch.Label)
		before := normalizeNGANewlines(ch.Before)
		after := normalizeNGANewlines(ch.After)
		switch {
		case before != "" && after != "":
			if before == noneStr || before == "-" {
				lines = append(lines, fmt.Sprintf("[b]%s%s[/b]%s", lbl, colon, escapeNGAText(after)))
			} else if !strings.Contains(before, "\n") && !strings.Contains(after, "\n") {
				lines = append(lines, fmt.Sprintf("[b]%s%s[/b][del]%s[/del] → [color=green]%s[/color]",
					lbl, colon, escapeNGAText(before), escapeNGAText(after)))
			} else {
				lines = append(lines, fmt.Sprintf("[b]%s%s[/b]\n%s\n→\n%s",
					lbl,
					colon,
					wrapNGALines(before, "[del]", "[/del]"),
					wrapNGALines(after, "[color=green]", "[/color]"),
				))
			}
		case after != "":
			lines = append(lines, fmt.Sprintf("[b]%s%s[/b]%s", lbl, colon, escapeNGAText(after)))
		case before != "":
			lines = append(lines, fmt.Sprintf("[b]%s%s[/b]%s", lbl, colon, wrapNGALines(before, "[del]", "[/del]")))
		}
	}
	return strings.Join(lines, "\n")
}

func ngaColon(lang i18n.Lang) string {
	if lang == i18n.LangEN {
		return ": "
	}
	return "："
}

// wrapNGALines 对可能含换行的文本逐行包裹行内 BBCode 标签，避免触发 NGA 换行自动闭合报错红点。
func wrapNGALines(s, openTag, closeTag string) string {
	s = normalizeNGANewlines(s)
	if s == "" {
		return ""
	}
	rawLines := strings.Split(s, "\n")
	out := make([]string, len(rawLines))
	for i, line := range rawLines {
		if line == "" {
			out[i] = ""
			continue
		}
		out[i] = openTag + escapeNGAText(line) + closeTag
	}
	return strings.Join(out, "\n")
}

func normalizeNGANewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// escapeNGAText 防止游戏原始文本中出现类似 [/td]、[table]、[color=...] 等方括号片段破坏 NGA BBSCODE 渲染结构。
func escapeNGAText(s string) string {
	if !strings.ContainsRune(s, '[') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		b.WriteByte(ch)
		if ch == '[' && i+1 < len(s) {
			next := s[i+1]
			// 若 [ 后紧跟可能构成 NGA 标签的字符（字母、/、*、@），插入零宽空格打断正则匹配且视觉无感
			if (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || next == '/' || next == '*' || next == '@' {
				b.WriteString("\u200B")
			}
		}
	}
	return b.String()
}

func sanitizeNGAHeading(raw string) string {
	clean := strings.ReplaceAll(normalizeNGANewlines(raw), "\n", " ")
	clean = strings.ReplaceAll(clean, "===", "==")
	return escapeNGAText(strings.TrimSpace(clean))
}

// sanitizeNGACollapseTitle 清洗 [collapse=标题] 标题：移除换行与 ] 闭合符，并严格截断在 50 字符以内。
func sanitizeNGACollapseTitle(raw string) string {
	clean := strings.ReplaceAll(normalizeNGANewlines(raw), "\n", " ")
	clean = strings.ReplaceAll(clean, "[", "（")
	clean = strings.ReplaceAll(clean, "]", "）")
	clean = strings.TrimSpace(clean)
	if utf8.RuneCountInString(clean) > ngaCollapseTitleMaxRunes {
		runes := []rune(clean)
		clean = string(runes[:ngaCollapseTitleMaxRunes-1]) + "…"
	}
	return clean
}
