package uiapp

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/InfSein/xiv-explorer/internal/changelog"
	"github.com/InfSein/xiv-explorer/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type changelogCategoryFilter struct {
	key  string
	kind changelog.CategoryKind
}

var changelogCategoryDefs = []changelogCategoryFilter{
	{key: "added", kind: changelog.CategoryAdded},
	{key: "changed", kind: changelog.CategoryChanged},
	{key: "fixed", kind: changelog.CategoryFixed},
	{key: "engineering", kind: changelog.CategoryEngineering},
}

func (a *App) resolveChangelogFS() fs.FS {
	if a.changelogFS != nil {
		return a.changelogFS
	}
	// 单元测试场景下未通过 main 注入时，尝试从仓库根目录只读加载。
	for _, cand := range []string{".", filepath.Join("..", "..")} {
		if _, err := os.Stat(filepath.Join(cand, "CHANGELOG.md")); err == nil {
			return os.DirFS(cand)
		}
	}
	return nil
}

func (a *App) loadCurrentChangelog() (changelog.Document, bool) {
	lang := a.Language()
	if a.changelogDocs == nil {
		a.changelogDocs = make(map[i18n.Lang]changelog.Document)
	}
	if doc, ok := a.changelogDocs[lang]; ok {
		return doc, true
	}
	fsys := a.resolveChangelogFS()
	if fsys == nil {
		a.changelogErr = a.t("changelog.err_not_configured")
		return changelog.Document{}, false
	}
	doc, err := changelog.LoadForLang(fsys, lang)
	if err != nil {
		a.changelogErr = err.Error()
		return changelog.Document{}, false
	}
	a.changelogErr = ""
	a.changelogDocs[lang] = doc
	return doc, true
}

func (a *App) hasChangelogFilter() bool {
	return strings.TrimSpace(a.changelogSearch) != "" ||
		(a.changelogCatFilter != "" && a.changelogCatFilter != "all") ||
		a.changelogVerFilter != ""
}

func (a *App) resetChangelogFilters() {
	a.changelogSearch = ""
	a.changelogCatFilter = "all"
	a.changelogVerFilter = ""
	resetScroll(a.changelogScroll)
}

func (a *App) changelogCategoryLabel(kind changelog.CategoryKind) string {
	switch kind {
	case changelog.CategoryAdded:
		return a.t("changelog.cat_added")
	case changelog.CategoryChanged:
		return a.t("changelog.cat_changed")
	case changelog.CategoryFixed:
		return a.t("changelog.cat_fixed")
	case changelog.CategoryEngineering:
		return a.t("changelog.cat_engineering")
	default:
		return a.t("common.other")
	}
}

// changelogCategoryTitleColor 返回更新日志章节标题的语义文字色。
func changelogCategoryTitleColor(t uiTokens, kind changelog.CategoryKind) s.Color {
	switch kind {
	case changelog.CategoryAdded:
		return t.successText
	case changelog.CategoryChanged:
		return t.infoText
	case changelog.CategoryFixed:
		return t.warningText
	case changelog.CategoryRemoved:
		return t.dangerText
	default:
		return t.subdued
	}
}

func filterChangelogReleases(releases []changelog.Release, verFilter, catFilter, query string) []changelog.Release {
	q := strings.ToLower(strings.TrimSpace(query))
	var wantKind changelog.CategoryKind
	hasCatFilter := false
	for _, def := range changelogCategoryDefs {
		if def.key == catFilter {
			wantKind = def.kind
			hasCatFilter = true
			break
		}
	}

	out := make([]changelog.Release, 0, len(releases))
	for _, rel := range releases {
		if verFilter != "" && rel.Version != verFilter {
			continue
		}
		verMatched := q != "" && (strings.Contains(strings.ToLower(rel.Version), q) ||
			strings.Contains(strings.ToLower(rel.Date), q) ||
			strings.Contains(strings.ToLower(rel.RawHeading), q))

		var filteredSecs []changelog.Section
		total := 0
		for _, sec := range rel.Sections {
			if hasCatFilter && sec.Kind != wantKind {
				continue
			}
			var items []changelog.ChangeItem
			if q == "" || verMatched {
				items = sec.Items
			} else {
				for _, it := range sec.Items {
					if strings.Contains(strings.ToLower(it.PlainText), q) ||
						strings.Contains(strings.ToLower(sec.Heading), q) {
						items = append(items, it)
					}
				}
			}
			if len(items) == 0 {
				continue
			}
			filteredSecs = append(filteredSecs, changelog.Section{
				Kind:    sec.Kind,
				Heading: sec.Heading,
				Items:   items,
			})
			total += len(items)
		}
		if len(filteredSecs) == 0 {
			continue
		}
		rel.Sections = filteredSecs
		rel.TotalItems = total
		out = append(out, rel)
	}
	return out
}

func (a *App) renderChangelogView() {
	t := themeOf()
	doc, ok := a.loadCurrentChangelog()
	releases := doc.NonEmptyReleases()

	if a.changelogCatFilter == "" {
		a.changelogCatFilter = "all"
	}

	// 计算各分类总数（不受分类筛选影响，用于筛选芯片角标）
	totalEntries := 0
	catCounts := make(map[changelog.CategoryKind]int, 4)
	latestReleasedVer := ""
	for _, rel := range releases {
		if !rel.IsUnreleased && latestReleasedVer == "" {
			latestReleasedVer = rel.Version
		}
		totalEntries += rel.TotalItems
		for _, sec := range rel.Sections {
			catCounts[sec.Kind] += len(sec.Items)
		}
	}

	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// 1. 统一页头：标题 + 版本选择 + 搜索框 + 分类筛选
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(a.t("changelog.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
						if a.hasChangelogFilter() {
							kitButton("cl-reset", a.t("common.reset"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
								a.resetChangelogFilters()
								a.markDirty()
							})
						}
					})

					verOpts := []selectOption[string]{{value: "", label: a.t("changelog.all_versions")}}
					for _, rel := range releases {
						lbl := "v" + rel.Version
						if rel.IsUnreleased {
							lbl = a.t("changelog.unreleased_title")
						} else if rel.Date != "" {
							lbl += " (" + rel.Date + ")"
						}
						verOpts = append(verOpts, selectOption[string]{value: rel.Version, label: lbl})
					}
					kitSelect("cl-ver-select", &a.changelogVerFilter, verOpts, 186, 236, true, func() {
						resetScroll(a.changelogScroll)
						a.markDirty()
					})
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(200), s.MaxWidth(360)).Children(func() {
					a.renderPageSearchInput("changelog-page-search", &a.changelogSearch, a.t("changelog.search_placeholder"), a.t("changelog.search_label"), func() {
						resetScroll(a.changelogScroll)
					})
				})

				ui.Row().Style(s.Gap(4), s.Wrap(true), s.Align(s.Center)).Children(func() {
					kitToggleChip("cl-cat-all", a.t("changelog.cat_all"), formatInt(totalEntries), a.changelogCatFilter == "all", nil).OnClick(func() {
						a.changelogCatFilter = "all"
						resetScroll(a.changelogScroll)
						a.markDirty()
					})
					for _, def := range changelogCategoryDefs {
						cnt := catCounts[def.kind]
						if cnt == 0 && a.changelogCatFilter != def.key {
							continue
						}
						kitToggleChip("cl-cat-"+def.key, a.changelogCategoryLabel(def.kind), formatInt(cnt), a.changelogCatFilter == def.key, nil).OnClick(func() {
							a.changelogCatFilter = def.key
							resetScroll(a.changelogScroll)
							a.markDirty()
						})
					}
				})
			})
		})

		// 2. 主内容区（随 searchRev 局部刷新，保持页头搜索框焦点）
		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				if !ok {
					kitEmpty(icoChangelog, a.t("changelog.load_error_title"), a.changelogErr, nil)
					return
				}
				filtered := filterChangelogReleases(releases, a.changelogVerFilter, a.changelogCatFilter, a.changelogSearch)
				if len(filtered) == 0 {
					kitEmpty(icoChangelog, a.t("changelog.empty_title"), a.t("changelog.empty_desc"), func() {
						if a.hasChangelogFilter() {
							kitButton("cl-empty-reset", a.t("common.reset_filters"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
								a.resetChangelogFilters()
								a.markDirty()
							})
						}
					})
					return
				}

				cleanAppVer := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(a.appVersion), "v"), "V")

				ui.ScrollView().Key("changelog-scroll").TrackScroll(a.changelogScroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 24, 32, 24)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(16)).Children(func() {
							if !a.hasChangelogFilter() && len(doc.IntroSpans) > 0 {
								kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center)), toneCard).Children(func() {
									ui.Icon(icoInfo).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.primary))
									ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
										renderChangelogRichText(doc.IntroSpans, t.text.xs, 400, t.subdued, lineProse, t)
									})
								})
							}

							for _, rel := range filtered {
								a.renderChangelogReleaseCard(t, rel, cleanAppVer, latestReleasedVer)
							}
						})
					})
				})
			})
		})
	})
}

func (a *App) renderChangelogReleaseCard(t uiTokens, rel changelog.Release, cleanAppVer, latestReleasedVer string) {
	collapsed := a.changelogCollapsed[rel.Version]
	card := ui.Column().Key("cl-rel-"+rel.Version).Style(s.Width(s.Fill), s.Radius(t.radius.xl), s.Background(t.background), s.BorderWidth(hairline), s.BorderColor(t.border), s.Overflow(s.Clip))

	card.Children(func() {
		toggleIco := icoChevronDown
		toggleTip := a.t("changelog.collapse_tip")
		if collapsed {
			toggleIco = icoChevronRight
			toggleTip = a.t("changelog.expand_tip")
		}

		// 整条版本卡头栏可点击展开/收起，用克制的纯文本汇总替代多枚彩色统计胶囊
		hdr := ui.ButtonBase().Key("cl-toggle-"+rel.Version).Label(toggleTip).
			Style(s.Width(s.Fill), s.Padding(13, 18), s.Gap(12), s.Background(t.card), s.Hover(s.Background(t.hover)), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Cursor(s.CursorPointer), colorTransition(motionFast))
		if !collapsed {
			hdr.Style(s.BorderWidth(0, 0, hairline, 0), s.BorderColor(t.border))
		}
		hdr.Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.Grow(1), s.Shrink(1)).Children(func() {
				if rel.IsUnreleased {
					ui.Text(a.t("changelog.unreleased_title")).Style(s.FontSize(t.text.xl), s.FontWeight(600), s.LetterSpacing(-0.3), s.TextColor(t.foreground), s.SingleLine(true))
					drawPill(a.t("changelog.badge_unreleased"), pillWarning)
				} else {
					numText("v"+rel.Version).Style(s.FontSize(t.text.xl), s.FontWeight(600), s.LetterSpacing(-0.3), s.TextColor(t.foreground), s.SingleLine(true))
					if cleanAppVer != "" && rel.Version == cleanAppVer {
						drawPill(a.t("changelog.badge_current"), pillPositive)
					} else if latestReleasedVer != "" && rel.Version == latestReleasedVer {
						drawPill(a.t("changelog.badge_latest"), pillAccent)
					}
				}
				if rel.Date != "" {
					numText(rel.Date).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				var summaryParts []string
				for _, sec := range rel.Sections {
					cntStr := formatInt(len(sec.Items))
					switch sec.Kind {
					case changelog.CategoryAdded:
						summaryParts = append(summaryParts, a.tf("changelog.short_added", "count", cntStr))
					case changelog.CategoryChanged:
						summaryParts = append(summaryParts, a.tf("changelog.short_changed", "count", cntStr))
					case changelog.CategoryFixed:
						summaryParts = append(summaryParts, a.tf("changelog.short_fixed", "count", cntStr))
					case changelog.CategoryEngineering:
						summaryParts = append(summaryParts, a.tf("changelog.short_engineering", "count", cntStr))
					}
				}
				if len(summaryParts) > 0 {
					numText(strings.Join(summaryParts, " · ")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
				ui.Icon(toggleIco).Style(s.Width(iconSm), s.Height(iconSm), s.NoShrink(true), s.TextColor(t.muted))
			})
		})
		hdr.OnClick(func() {
			if a.changelogCollapsed == nil {
				a.changelogCollapsed = make(map[string]bool)
			}
			a.changelogCollapsed[rel.Version] = !collapsed
			a.markContentDirty()
		})

		if collapsed {
			return
		}

		// 版本正文区：扁平语义小标题 + 清晰缩进列表，避免卡片内再套彩色横幅框
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 18, 18, 18), s.Gap(18)).Children(func() {
			for i, sec := range rel.Sections {
				col := ui.Column().Style(s.Width(s.Fill), s.Gap(10))
				if i > 0 {
					col.Style(s.Padding(14, 0, 0, 0), s.BorderWidth(hairline, 0, 0, 0), s.BorderColor(t.border))
				}
				col.Children(func() {
					secText := changelogCategoryTitleColor(t, sec.Kind)
					heading := sec.Heading
					if heading == "" {
						heading = a.changelogCategoryLabel(sec.Kind)
					}
					ui.Text(heading).Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(secText), s.SingleLine(true))

					ui.Column().Style(s.Width(s.Fill), s.Padding(0, 4, 0, 4), s.Gap(10)).Children(func() {
						for _, item := range sec.Items {
							renderChangelogItem(t, item)
						}
					})
				})
			}
		})
	})
}

func renderChangelogItem(t uiTokens, item changelog.ChangeItem) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		// 中性小圆点与首行文本中线垂直对齐，避免与章节分组头在视觉上混为一谈
		ui.Box().Style(s.Width(8), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(4), s.Radius(t.radius.full), s.Background(t.idle))
		})

		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			hasTitle := len(item.TitleSpans) > 0
			if hasTitle {
				renderChangelogRichText(item.TitleSpans, t.text.sm, 600, t.foreground, lineUI, t)
			}
			if len(item.BodySpans) > 0 {
				bodyCol := t.subdued
				if !hasTitle {
					bodyCol = t.foreground
				}
				renderChangelogRichText(item.BodySpans, t.text.sm, 400, bodyCol, lineProse, t)
			}
			if len(item.SubItems) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0, 0, 2), s.Gap(6)).Children(func() {
					for _, sub := range item.SubItems {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
							ui.Box().Style(s.Width(10), s.Height(19), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Box().Style(s.Width(5), s.Height(5), s.Radius(t.radius.full), s.BorderWidth(strokeWidth), s.BorderColor(t.muted))
							})
							ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
								renderChangelogRichText(sub.Spans, t.text.xs, 400, t.subdued, lineProse, t)
							})
						})
					}
				})
			}
		})
	})
}

func toChangelogUISpan(sp changelog.InlineSpan, fontSize float32, t uiTokens) ui.Span {
	switch sp.Kind {
	case changelog.SpanCode:
		return ui.Span{
			Text:  sp.Text,
			Style: s.Of(s.LetterSpacing(0), s.FontSize(max(t.text.micro, fontSize-1)), s.FontWeight(500), s.TextColor(t.foreground), s.Background(t.tint(1.35)), s.Radius(t.radius.sm), s.FontFeatures("tnum"), s.Padding(1, 4)),
		}
	case changelog.SpanBold:
		return ui.Span{
			Text: sp.Text,
			Style: s.Of(s.FontWeight(600),
				s.TextColor(t.foreground)),
		}
	default:
		return ui.Span{Text: sp.Text}
	}
}

func renderChangelogRichText(spans []changelog.InlineSpan, fontSize float32, baseWeight int, baseColor s.Color, lh float32, t uiTokens) {
	if len(spans) == 0 {
		return
	}
	hasLink := false
	for _, sp := range spans {
		if sp.Kind == changelog.SpanLink {
			hasLink = true
			break
		}
	}
	if !hasLink {
		uiSpans := make([]ui.Span, 0, len(spans))
		for _, sp := range spans {
			uiSpans = append(uiSpans, toChangelogUISpan(sp, fontSize, t))
		}
		ui.Spans(uiSpans).Style(s.FontSize(fontSize), s.FontWeight(s.Weight(baseWeight)), s.TextColor(baseColor), s.LineHeight(lh), s.FontFeatures("tnum"), s.Width(s.Fill)).Selectable()
		return
	}

	rt := ui.RichText(func() {}).Style(s.FontSize(fontSize), s.FontWeight(s.Weight(baseWeight)), s.TextColor(baseColor), s.LineHeight(lh), s.FontFeatures("tnum"), s.Width(s.Fill)).Selectable()
	rt.Children(func() {
		for _, sp := range spans {
			switch sp.Kind {
			case changelog.SpanLink:
				ui.Link(sp.Text, sp.URL).Style(s.TextColor(t.primary), s.Underline(true))
			case changelog.SpanBold:
				ui.Text(sp.Text).Style(s.FontWeight(600), s.TextColor(t.foreground))
			case changelog.SpanCode:
				ui.Spans([]ui.Span{toChangelogUISpan(sp, fontSize, t)})
			default:
				ui.Text(sp.Text)
			}
		}
	})
}
