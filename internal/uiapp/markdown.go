package uiapp

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mdBlockKind uint8

const (
	mdParagraph mdBlockKind = iota
	mdHeading
	mdBullet
	mdOrdered
	mdQuote
	mdCode
	mdTable
	mdRule
)

type mdBlock struct {
	kind   mdBlockKind
	level  int // heading 1..3
	marker string
	text   string
	lang   string
	rows   [][]string // table rows (rows[0] 为表头)
}

// parseMarkdownBlocks 将智能助手输出的常见 Markdown 文本解析为块级渲染节点（支持标题、列表、表格、引用与代码块）。
func parseMarkdownBlocks(raw string) []mdBlock {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var blocks []mdBlock

	i := 0
	for i < len(lines) {
		startI := i
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		// 1. 围栏代码块 ```
		if strings.HasPrefix(trimmed, "```") {
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			i++
			var codeLines []string
			for i < len(lines) {
				if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
					i++
					break
				}
				codeLines = append(codeLines, lines[i])
				i++
			}
			blocks = append(blocks, mdBlock{
				kind: mdCode,
				lang: lang,
				text: strings.Join(codeLines, "\n"),
			})
			continue
		}

		// 2. 分割线 --- / *** / ___
		if isMarkdownRule(trimmed) {
			blocks = append(blocks, mdBlock{kind: mdRule})
			i++
			continue
		}

		// 3. 标题 # .. ######（支持 1~6 级）
		if lvl, title, ok := splitMarkdownHeading(trimmed); ok {
			blocks = append(blocks, mdBlock{
				kind:  mdHeading,
				level: lvl,
				text:  title,
			})
			i++
			continue
		}

		// 4. Markdown 表格（当前行含 | 且下一行为对齐分隔行 |---|---）
		if strings.Contains(trimmed, "|") && i+1 < len(lines) && isMarkdownTableSeparator(lines[i+1]) {
			var rows [][]string
			rows = append(rows, splitMarkdownTableRow(trimmed))
			i += 2 // 跳过分隔行
			for i < len(lines) {
				rowTrim := strings.TrimSpace(lines[i])
				if rowTrim == "" || !strings.Contains(rowTrim, "|") {
					break
				}
				rows = append(rows, splitMarkdownTableRow(rowTrim))
				i++
			}
			blocks = append(blocks, mdBlock{kind: mdTable, rows: rows})
			continue
		}

		// 5. 引用块 >
		if strings.HasPrefix(trimmed, ">") {
			var qLines []string
			for i < len(lines) {
				lt := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(lt, ">") {
					break
				}
				qLines = append(qLines, strings.TrimSpace(strings.TrimPrefix(lt, ">")))
				i++
			}
			blocks = append(blocks, mdBlock{kind: mdQuote, text: strings.Join(qLines, "\n")})
			continue
		}

		// 6. 无序列表 - / * / •
		if body, ok := splitMarkdownBullet(trimmed); ok {
			blocks = append(blocks, mdBlock{kind: mdBullet, text: body})
			i++
			continue
		}

		// 7. 有序列表 1. / 2.
		if marker, body, ok := splitOrderedListItem(trimmed); ok {
			blocks = append(blocks, mdBlock{kind: mdOrdered, marker: marker, text: body})
			i++
			continue
		}

		// 8. 普通段落（第一行无条件消费，后续行遇到空行或明确的新块起始再中断，杜绝流式半截语法导致死循环）
		var para []string
		for i < len(lines) {
			lt := strings.TrimSpace(lines[i])
			if len(para) > 0 {
				if lt == "" || strings.HasPrefix(lt, "```") || isMarkdownRule(lt) ||
					strings.HasPrefix(lt, ">") {
					break
				}
				if _, _, ok := splitMarkdownHeading(lt); ok {
					break
				}
				if _, ok := splitMarkdownBullet(lt); ok {
					break
				}
				if _, _, ok := splitOrderedListItem(lt); ok {
					break
				}
				if strings.Contains(lt, "|") && i+1 < len(lines) && isMarkdownTableSeparator(lines[i+1]) {
					break
				}
			}
			para = append(para, lt)
			i++
		}
		if len(para) > 0 {
			blocks = append(blocks, mdBlock{kind: mdParagraph, text: strings.Join(para, "\n")})
		}
		// 硬保底：确保外层循环索引在任何异常输入下都严格前进
		if i == startI {
			i++
		}
	}
	return blocks
}

func isMarkdownRule(trimmed string) bool {
	return trimmed == "---" || trimmed == "***" || trimmed == "___"
}

func splitMarkdownHeading(trimmed string) (int, string, bool) {
	if !strings.HasPrefix(trimmed, "#") {
		return 0, "", false
	}
	lvl := 0
	for lvl < len(trimmed) && lvl < 6 && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl > 0 && lvl < len(trimmed) && trimmed[lvl] == ' ' {
		return lvl, strings.TrimSpace(trimmed[lvl+1:]), true
	}
	return 0, "", false
}

func splitMarkdownBullet(trimmed string) (string, bool) {
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
		return strings.TrimSpace(trimmed[2:]), true
	}
	if strings.HasPrefix(trimmed, "• ") {
		return strings.TrimSpace(strings.TrimPrefix(trimmed, "• ")), true
	}
	return "", false
}

func isMarkdownTableSeparator(line string) bool {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "-") || !strings.Contains(s, "|") {
		return false
	}
	for _, r := range s {
		if r != '|' && r != '-' && r != ':' && r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

func splitMarkdownTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func splitOrderedListItem(trimmed string) (marker, body string, ok bool) {
	dot := strings.IndexByte(trimmed, '.')
	if dot <= 0 || dot > 4 || dot+1 >= len(trimmed) || trimmed[dot+1] != ' ' {
		return "", "", false
	}
	for i := 0; i < dot; i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return "", "", false
		}
	}
	return trimmed[:dot+1], strings.TrimSpace(trimmed[dot+2:]), true
}

// parseInlineMarkdownSpans 解析行内 **加粗** 与 `代码` 片段用于原生 RichText 渲染。
func parseInlineMarkdownSpans(text string, t uiTokens, baseColor style.Color, baseSize float32) []ui.Span {
	if !strings.Contains(text, "**") && !strings.Contains(text, "`") {
		return []ui.Span{{Text: text, Style: style.Of(style.TextColor(baseColor), style.FontSize(baseSize))}}
	}
	var spans []ui.Span
	i := 0
	n := len(text)
	var plain strings.Builder
	flushPlain := func() {
		if plain.Len() > 0 {
			spans = append(spans, ui.Span{Text: plain.String(), Style: style.Of(style.TextColor(baseColor), style.FontSize(baseSize))})
			plain.Reset()
		}
	}
	for i < n {
		if i+1 < n && text[i] == '*' && text[i+1] == '*' {
			end := strings.Index(text[i+2:], "**")
			if end > 0 {
				flushPlain()
				spans = append(spans, ui.Span{
					Text: text[i+2 : i+2+end],
					Style: style.Of(style.TextColor(t.foreground),
						style.FontWeight(600),
						style.FontSize(baseSize)),
				})
				i = i + 2 + end + 2
				continue
			}
		}
		if text[i] == '`' {
			end := strings.IndexByte(text[i+1:], '`')
			if end > 0 {
				flushPlain()
				spans = append(spans, ui.Span{
					Text:  text[i+1 : i+1+end],
					Style: style.Of(style.TextColor(t.infoText), style.Background(t.accentSoft), style.Radius(t.radius.sm), style.FontWeight(500), style.FontSize(max(t.text.micro, baseSize-0.5)), style.Padding(1, 4)),
				})
				i = i + 1 + end + 1
				continue
			}
		}
		plain.WriteByte(text[i])
		i++
	}
	flushPlain()
	if len(spans) == 0 {
		return []ui.Span{{Text: text, Style: style.Of(style.TextColor(baseColor), style.FontSize(baseSize))}}
	}
	return spans
}

func renderMarkdownInlineText(text string, t uiTokens, baseColor style.Color, baseSize float32) {
	spans := parseInlineMarkdownSpans(text, t, baseColor, baseSize)
	if len(spans) == 1 && !strings.Contains(text, "**") && !strings.Contains(text, "`") {
		ui.Text(spans[0].Text).Style(style.FontSize(baseSize), style.LineHeight(lineProse), style.TextColor(baseColor), style.FontFeatures("tnum"), style.Width(style.Fill))
		return
	}
	ui.Spans(spans).Style(style.FontSize(baseSize), style.LineHeight(lineProse), style.FontFeatures("tnum"), style.Width(style.Fill))
}

// renderAssistantMarkdownBlocks 使用已解析好的 Markdown 块列表执行原生渲染（供缓存复用，零重复解析开销）。
func renderAssistantMarkdownBlocks(raw string, blocks []mdBlock) {
	t := themeOf()
	if len(blocks) == 0 {
		ui.Text(raw).Style(style.FontSize(t.text.sm), style.LineHeight(lineProse), style.TextColor(t.foreground), style.Width(style.Fill))
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for _, blk := range blocks {
			switch blk.kind {
			case mdHeading:
				fs := t.text.base
				padTop := float32(6)
				if blk.level == 1 {
					fs = t.text.xl
					padTop = 8
				} else if blk.level >= 3 {
					fs = t.text.sm
					padTop = 4
				}
				ui.Box().Style(style.Width(style.Fill), style.Padding(padTop, 0, 0, 0)).Children(func() {
					renderMarkdownInlineText(blk.text, t, t.foreground, fs)
				})

			case mdRule:
				kitSeparator(false).Style(style.Margin(4, 0))

			case mdQuote:
				kitBlock(ui.Column().Style(style.Width(style.Fill), style.Padding(8, 12), style.BorderWidth(hairline), style.BorderColor(t.border)), toneCard).Children(func() {
					renderMarkdownInlineText(blk.text, t, t.subdued, t.text.xs)
				})

			case mdCode:
				kitCard(ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(4)), toneCard).Children(func() {
					if blk.lang != "" {
						ui.Text(blk.lang).Style(style.FontSize(t.text.micro), style.FontWeight(500), style.TextColor(t.muted))
					}
					ui.Text(blk.text).Style(style.FontSize(t.text.xs), style.LineHeight(lineProse), style.TextColor(t.foreground), style.FontFeatures("tnum"), style.Width(style.Fill))
				})

			case mdBullet:
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start), style.Padding(0, 0, 0, 4)).Children(func() {
					ui.Box().Style(style.Padding(7, 0, 0, 0), style.NoShrink(true)).Children(func() {
						ui.Box().Style(style.Width(4), style.Height(4), style.Radius(t.radius.full), style.Background(t.muted))
					})
					ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						renderMarkdownInlineText(blk.text, t, t.foreground, t.text.sm)
					})
				})

			case mdOrdered:
				ui.Row().Style(style.Width(style.Fill), style.Gap(7), style.Align(style.Start), style.Padding(0, 0, 0, 2)).Children(func() {
					numText(blk.marker).Style(style.FontSize(t.text.xs), style.FontWeight(600), style.TextColor(t.muted), style.Padding(2, 0, 0, 0), style.NoShrink(true))
					ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						renderMarkdownInlineText(blk.text, t, t.foreground, t.text.sm)
					})
				})

			case mdTable:
				renderMarkdownTable(blk.rows, t)

			default:
				renderMarkdownInlineText(blk.text, t, t.foreground, t.text.sm)
			}
		}
	})
}

func renderMarkdownTable(rows [][]string, t uiTokens) {
	if len(rows) == 0 {
		return
	}
	colCount := 0
	for _, r := range rows {
		if len(r) > colCount {
			colCount = len(r)
		}
	}
	if colCount == 0 {
		return
	}
	if colCount > 12 {
		colCount = 12
	}

	kitCard(ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip)), toneOutline).Children(func() {
		for ri, row := range rows {
			if ri > 0 {
				kitSeparator(false)
			}
			bg := t.background
			fg := t.foreground
			fw := 400
			if ri == 0 {
				bg = t.card
				fg = t.subdued
				fw = 600
			}
			ui.Row().Style(style.Width(style.Fill), style.Background(bg), style.Padding(7, 10), style.Gap(10), style.Align(style.Start)).Children(func() {
				for ci := 0; ci < colCount; ci++ {
					cell := ""
					if ci < len(row) {
						cell = row[ci]
					}
					ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						if ri == 0 {
							ui.Text(cell).Style(style.FontSize(t.text.xs), style.FontWeight(style.Weight(fw)), style.TextColor(fg), style.FontFeatures("tnum"), style.Width(style.Fill))
						} else {
							renderMarkdownInlineText(cell, t, fg, t.text.xs)
						}
					})
				}
			})
		}
	})
}
