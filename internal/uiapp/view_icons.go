package uiapp

import (
	"container/list"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/InfSein/xiv-explorer/internal/exporter"
	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/sqpack"
)

type cachedIconPreview struct {
	bmp     *ui.Bitmap
	hdr     sqpack.TextureHeader
	rawSize int
	loading bool
	err     string
}

// iconTileBitmapCache 为「图标」网格提供按多变体/分辨率索引的 O(1) LRU 异步贴图缓存，
// 使用固定 6 Worker 池 + 有界 LIFO 栈与代际号防污染，消除快速滚动网格时的数千协程堆积。
type iconTileBitmapCache struct {
	mu      sync.Mutex
	gen     uint64
	maxSize int
	lru     *list.List
	items   map[string]*list.Element
	sigs    map[string]*ui.Signal[*ui.Bitmap]
	missing map[string]bool
	pending map[string]bool

	workMu   sync.Mutex
	workCond *sync.Cond
	workLIFO []bitmapDecodeJob
	started  bool
}

func newIconTileBitmapCache(maxSize int) *iconTileBitmapCache {
	if maxSize <= 0 {
		maxSize = 600
	}
	c := &iconTileBitmapCache{
		maxSize: maxSize,
		lru:     list.New(),
		items:   make(map[string]*list.Element, maxSize),
		sigs:    make(map[string]*ui.Signal[*ui.Bitmap], maxSize),
		missing: make(map[string]bool),
		pending: make(map[string]bool),
	}
	c.workCond = sync.NewCond(&c.workMu)
	return c
}

func (c *iconTileBitmapCache) enqueue(job bitmapDecodeJob) {
	const maxPendingTiles = 160
	c.workMu.Lock()
	if !c.started {
		c.started = true
		for range 6 {
			go c.workerLoop()
		}
	}
	if len(c.workLIFO) >= maxPendingTiles {
		dropped := c.workLIFO[0]
		copy(c.workLIFO, c.workLIFO[1:])
		c.workLIFO = c.workLIFO[:len(c.workLIFO)-1]
		c.mu.Lock()
		if dropped.gen == c.gen {
			delete(c.pending, dropped.key)
		}
		c.mu.Unlock()
	}
	c.workLIFO = append(c.workLIFO, job)
	c.workCond.Signal()
	c.workMu.Unlock()
}

func (c *iconTileBitmapCache) workerLoop() {
	for {
		c.workMu.Lock()
		for len(c.workLIFO) == 0 {
			c.workCond.Wait()
		}
		last := len(c.workLIFO) - 1
		job := c.workLIFO[last]
		c.workLIFO[last] = bitmapDecodeJob{}
		c.workLIFO = c.workLIFO[:last]
		c.workMu.Unlock()

		c.mu.Lock()
		stale := job.gen != c.gen
		c.mu.Unlock()
		if stale {
			continue
		}

		bmp := job.decode()

		c.mu.Lock()
		if job.gen != c.gen {
			c.mu.Unlock()
			continue
		}
		delete(c.pending, job.key)
		if bmp == nil {
			c.missing[job.key] = true
		} else {
			if el, exists := c.items[job.key]; exists {
				el.Value.(*bitmapLRUEntry).bmp = bmp
				c.lru.MoveToFront(el)
			} else {
				for c.lru.Len() >= c.maxSize {
					oldest := c.lru.Back()
					if oldest == nil {
						break
					}
					c.lru.Remove(oldest)
					evKey := oldest.Value.(*bitmapLRUEntry).key
					delete(c.items, evKey)
					delete(c.sigs, evKey)
				}
				c.items[job.key] = c.lru.PushFront(&bitmapLRUEntry{key: job.key, bmp: bmp})
			}
		}
		targetSig := c.sigs[job.key]
		c.mu.Unlock()

		if targetSig != nil && bmp != nil && job.win != nil {
			job.win.Update(func() {
				targetSig.Set(bmp)
			})
		}
	}
}

func (c *iconTileBitmapCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.gen++
	c.lru = list.New()
	c.items = make(map[string]*list.Element, c.maxSize)
	c.sigs = make(map[string]*ui.Signal[*ui.Bitmap], c.maxSize)
	clear(c.missing)
	clear(c.pending)
	c.mu.Unlock()

	c.workMu.Lock()
	c.workLIFO = c.workLIFO[:0]
	c.workMu.Unlock()
}

func (c *iconTileBitmapCache) GetSignal(svc *gamedata.Service, win *mygo.Window, langTag string, iconID int, variant string, hr1 bool) *ui.Signal[*ui.Bitmap] {
	if c == nil || svc == nil || iconID < 0 {
		return nil
	}
	key := fmt.Sprintf("%s|%d|%s|%v", langTag, iconID, variant, hr1)

	c.mu.Lock()
	sig, hasSig := c.sigs[key]
	if el, ok := c.items[key]; ok {
		c.lru.MoveToFront(el)
		bmp := el.Value.(*bitmapLRUEntry).bmp
		if !hasSig {
			sig = ui.NewSignal(bmp)
			c.sigs[key] = sig
		}
		c.mu.Unlock()
		return sig
	}
	if !hasSig {
		sig = ui.NewSignal[*ui.Bitmap](nil)
		c.sigs[key] = sig
	}
	// 无窗口的测试上下文跳过后台协程解码，保持渲染帧确定且无并发残留
	if c.missing[key] || c.pending[key] || win == nil {
		c.mu.Unlock()
		return sig
	}
	c.pending[key] = true
	gen := c.gen
	c.mu.Unlock()

	c.enqueue(bitmapDecodeJob{
		gen: gen,
		key: key,
		win: win,
		decode: func() *ui.Bitmap {
			img, _, err := svc.GetIconVariantImage(iconID, variant, hr1, 128)
			if err == nil && img != nil {
				return ui.NewBitmap(img)
			}
			return nil
		},
	})

	return sig
}

func (c *iconTileBitmapCache) Get(svc *gamedata.Service, win *mygo.Window, langTag string, iconID int, variant string, hr1 bool) (*ui.Bitmap, bool) {
	sig := c.GetSignal(svc, win, langTag, iconID, variant, hr1)
	if sig == nil {
		return nil, false
	}
	bmp := sig.Peek()
	return bmp, bmp != nil
}

func (a *App) hasIconGroup(groupID int) bool {
	if a.service == nil || groupID < 0 {
		return false
	}
	target := sqpack.IconGroupID(groupID)
	for _, g := range a.service.GetIconGroups() {
		if g.GroupID == target {
			return true
		}
	}
	return false
}

func (a *App) refreshIcons(resetScroll bool) {
	if a.service == nil {
		a.iconRes = gamedata.IconSearchResponse{}
		a.iconGridSelIdx = -1
		a.selectedIconID = -1
		a.selectedIconDetail = nil
		return
	}
	a.iconRes = a.service.SearchIcons(a.iconQuery)
	items := a.iconRes.Items

	matchedIdx := -1
	if a.selectedIconID >= 0 {
		for i, ic := range items {
			if ic.ID == a.selectedIconID {
				matchedIdx = i
				break
			}
		}
	}

	switch {
	case matchedIdx >= 0:
		a.iconGridSelIdx = matchedIdx
		a.selectIconEntry(items[matchedIdx], true)
	case len(items) > 0:
		a.iconGridSelIdx = 0
		a.selectIconEntry(items[0], false)
	default:
		a.iconGridSelIdx = -1
		a.selectedIconID = -1
		a.selectedIconDetail = nil
	}

	if resetScroll && a.iconGridScroll != nil {
		a.iconGridScroll.ScrollTo(0, 0)
	}
	a.markSearchDirty()
}

func (a *App) restorePersistedIconSelection() bool {
	if a.service == nil || !a.service.IconsReady() || a.records.LastVisited.IconID == nil {
		return false
	}
	targetID := *a.records.LastVisited.IconID
	if targetID < 0 || a.service.GetIconDetail(targetID) == nil {
		return false
	}
	if a.records.LastVisited.IconGroupID != nil {
		grp := *a.records.LastVisited.IconGroupID
		if grp >= 0 && a.hasIconGroup(grp) {
			a.iconQuery.GroupID = grp
		} else {
			a.iconQuery.GroupID = -1
		}
	} else {
		a.iconQuery.GroupID = -1
	}
	a.selectedIconID = targetID
	a.refreshIcons(false)
	if a.iconGridSelIdx < 0 {
		a.iconQuery.GroupID = -1
		a.selectedIconID = targetID
		a.refreshIcons(false)
	}
	if a.iconGridSelIdx >= 0 {
		a.iconPendingScrollToSel = true
	}
	return a.selectedIconID == targetID
}

func (a *App) selectIconGroup(groupID int) {
	if groupID >= 0 {
		groupID = sqpack.IconGroupID(groupID)
	} else {
		groupID = -1
	}
	if a.iconQuery.GroupID == groupID {
		return
	}
	a.iconQuery.GroupID = groupID
	a.iconExportTaskCountKey = ""
	a.refreshIcons(true)
	if a.selectedIconID >= 0 {
		a.persistLastVisitedIcon(a.selectedIconID, a.iconQuery.GroupID)
	}
}

func (a *App) selectIconEntry(entry gamedata.IconEntry, keepVariant bool) {
	prevID := a.selectedIconID
	cp := entry
	a.selectedIconID = entry.ID
	a.selectedIconDetail = &cp
	if prevID != entry.ID {
		resetScroll(a.iconInspectorScroll)
		a.iconSingleExportMsg = ""
		a.iconSingleExportIsErr = false
	}
	a.syncIconInspectorSelection(keepVariant)
	a.ensureSelectedIconPreviewLoaded()
}

func (a *App) syncIconInspectorSelection(keepVariant bool) {
	detail := a.selectedIconDetail
	if detail == nil || len(detail.Variants) == 0 {
		a.iconInspectorVariant = ""
		a.iconInspectorHR1 = false
		return
	}
	picked := detail.Variants[0]
	found := false
	if keepVariant {
		for _, v := range detail.Variants {
			if v.Variant == a.iconInspectorVariant {
				picked = v
				found = true
				break
			}
		}
	}
	if !found {
		for _, v := range detail.Variants {
			if v.Variant == detail.DefaultVariant {
				picked = v
				found = true
				break
			}
		}
	}
	a.iconInspectorVariant = picked.Variant
	if !keepVariant {
		// 详情页默认优先展示高清分辨率（_hr1）；仅存在标准分辨率时回退标准图
		a.iconInspectorHR1 = picked.HasHR1
	}
	if a.iconInspectorHR1 && !picked.HasHR1 {
		a.iconInspectorHR1 = false
	}
	if !a.iconInspectorHR1 && !picked.HasStd && picked.HasHR1 {
		a.iconInspectorHR1 = true
	}
}

func (a *App) selectedIconPreviewKey() string {
	return fmt.Sprintf("%s|%d|%s|%v", a.Language(), a.selectedIconID, a.iconInspectorVariant, a.iconInspectorHR1)
}

func (a *App) ensureSelectedIconPreviewLoaded() {
	if a.service == nil || a.selectedIconID < 0 {
		return
	}
	if a.iconPreviewCache == nil {
		a.iconPreviewCache = make(map[string]*cachedIconPreview)
	}
	key := a.selectedIconPreviewKey()
	if cur, ok := a.iconPreviewCache[key]; ok && cur != nil {
		return
	}

	svc := a.service
	iconID := a.selectedIconID
	variant := a.iconInspectorVariant
	hr1 := a.iconInspectorHR1

	decodePreview := func() *cachedIconPreview {
		raw, hdr, err := svc.ReadIconVariantRaw(iconID, variant, hr1)
		if err != nil {
			return &cachedIconPreview{hdr: hdr, err: err.Error()}
		}
		if len(raw) == 0 {
			return &cachedIconPreview{hdr: hdr}
		}
		img, decErr := sqpack.DecodeTexToRGBA(raw)
		if decErr != nil {
			return &cachedIconPreview{hdr: hdr, rawSize: len(raw), err: decErr.Error()}
		}
		return &cachedIconPreview{
			bmp:     ui.NewBitmap(img),
			hdr:     hdr,
			rawSize: len(raw),
		}
	}

	if a.win == nil {
		a.iconPreviewCache[key] = decodePreview()
		return
	}

	a.iconPreviewCache[key] = &cachedIconPreview{loading: true}
	win := a.win
	go func() {
		res := decodePreview()
		win.Update(func() {
			if a.service != svc {
				return
			}
			// 限制高清预览 GPU 位图缓存上限，防止长时间浏览图标检查器造成显存泄漏
			if len(a.iconPreviewCache) >= 64 {
				removed := 0
				for oldKey := range a.iconPreviewCache {
					if oldKey == key {
						continue
					}
					delete(a.iconPreviewCache, oldKey)
					removed++
					if removed >= 16 {
						break
					}
				}
			}
			a.iconPreviewCache[key] = res
			a.markIconInspectDirty()
			if a.iconLightboxOpen {
				a.markModalDirty()
			}
		})
	}()
}

func (a *App) iconVariantLabel(variant string) string {
	switch strings.Trim(strings.ToLower(strings.TrimSpace(variant)), "/") {
	case "":
		return a.t("icons.variant_default")
	case "hq":
		return a.t("icons.variant_hq")
	case "chs":
		return a.t("icons.variant_chs")
	case "en":
		return a.t("icons.variant_en")
	case "ja":
		return a.t("icons.variant_ja")
	case "de":
		return a.t("icons.variant_de")
	case "fr":
		return a.t("icons.variant_fr")
	case "cht":
		return a.t("icons.variant_cht")
	case "ko":
		return a.t("icons.variant_ko")
	case "tc":
		return a.t("icons.variant_tc")
	default:
		return variant + "/"
	}
}

func (a *App) iconSourceLabel(src gamedata.IconReaderSource) string {
	switch src {
	case gamedata.IconSourceCN:
		return a.t("icons.source_cn")
	case gamedata.IconSourceGlobal:
		return a.t("icons.source_global")
	default:
		return a.t("icons.source_primary")
	}
}

func (a *App) iconCellMetaTag(ic gamedata.IconEntry) string {
	switch {
	case ic.HasHR1:
		return a.t("icons.badge_hr1")
	case ic.HasHQ:
		return a.t("icons.badge_hq")
	case ic.HasLocalized:
		return a.t("icons.badge_loc")
	default:
		return a.t("icons.badge_std")
	}
}

func formatIconBytes(size int) string {
	switch {
	case size <= 0:
		return "--"
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024.0)
	default:
		return fmt.Sprintf("%.2f MB", float64(size)/(1024.0*1024.0))
	}
}

// renderIconsView 绘制【资源 -> 图标】浏览、属性预览与 SaintCoinach 规范导出工作台。
func (a *App) renderIconsView() {
	kitPanel(a.panelRadius()).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.renderIconsHeader()

		// 若后台全量图标索引仍在静默扫描中（或失败），向用户展示清晰加载状态提示
		if a.isIconIndexPending() {
			if a.iconIndexError != "" && !a.iconIndexLoading {
				kitEmpty(icoAlertCircle, a.t("icons.title"), a.tf("icons.loading_error", "err", a.iconIndexError), func() {
					kitButton("icons-retry-load-btn", a.t("icons.retry_load"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
						a.startBackgroundIconIndexLoad()
						a.markDirty()
					})
				})
			} else {
				kitLoading(a.t("icons.loading_title"), a.t("icons.loading_desc"))
			}
			return
		}

		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			kitResizer("icons-group-split", &a.iconGroupListW, iconGroupListMinWidth, iconGroupListMaxWidth, 0, a.t("shell.resize_icon_groups"),
				func() { a.renderIconGroupPane() },
				func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						a.renderIconGridPane()
						ui.DynamicOn(a.rx.iconInspectRev.Get, func(uint64) {
							a.renderIconInspectorPane()
						})
					})
				},
			)
		})
	})
}

func (a *App) renderIconsHeader() {
	t := themeOf()
	pending := a.isIconIndexPending()
	totalIcons := 0
	totalGroups := 0
	if a.status != nil {
		totalIcons = a.status.Stats.TotalIcons
		totalGroups = a.status.Stats.TotalIconGroups
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(8), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
		// 顶栏：页面标题、有效总量统计、导出弹窗入口
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Baseline), s.Wrap(true)).Children(func() {
				ui.Text(a.t("icons.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
				if pending {
					ui.Text(a.t("icons.loading_badge")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				} else {
					numText(a.tf("icons.summary_stats",
						"groups", formatInt(totalGroups),
						"icons", formatInt(totalIcons),
					)).Style(s.FontSize(t.text.xs), s.TextColor(t.muted), s.SingleLine(true))
				}
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if a.iconQuery.GroupID >= 0 {
					kitButton("icons-export-group-btn", a.t("icons.export_group_btn"), btnOpts{
						variant:  btnOutline,
						size:     btnSizeSm,
						icon:     icoFolder,
						disabled: pending,
					}).OnClick(func() {
						a.openIconExportModal(true)
						a.markDirty()
					})
				}
				kitButton("icons-export-all-btn", a.t("icons.export_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					icon:     icoDownload,
					disabled: pending,
				}).OnClick(func() {
					a.openIconExportModal(false)
					a.markDirty()
				})
			})
		})

		// 次栏：编号/名称检索框 + 变体特征筛选胶囊
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(220)).Children(func() {
				a.renderPageSearchInput("icons-page-search", &a.iconQuery.Q,
					a.t("icons.search_placeholder"), a.t("icons.search_label"), func() {
						a.refreshIcons(true)
					})
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				filters := []struct {
					id    string
					label string
				}{
					{id: "all", label: a.t("icons.filter_all")},
					{id: "localized", label: a.t("icons.filter_localized")},
				}
				for _, flt := range filters {
					active := a.iconQuery.VariantFilter == flt.id || (a.iconQuery.VariantFilter == "" && flt.id == "all")
					kitToggleChip("icons-flt-"+flt.id, flt.label, "", active, nil).OnClick(func() {
						a.iconQuery.VariantFilter = flt.id
						a.refreshIcons(true)
						a.markDirty()
					})
				}
				a.renderLatestFilterChip("icons-flt-latest-new", a.latestIconCount(), a.iconQuery.NewOnly, func() {
					a.iconQuery.NewOnly = !a.iconQuery.NewOnly
					a.refreshIcons(true)
				})
			})
		})
	})
}

func (a *App) renderIconGroupPane() {
	t := themeOf()
	var groups []gamedata.IconGroupInfo
	totalIcons := 0
	if a.service != nil {
		groups = a.service.GetIconGroups()
	}
	if a.status != nil {
		totalIcons = a.status.Stats.TotalIcons
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(t.sidebar), s.BorderColor(t.border), s.BorderWidth(0, hairline, 0, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(a.t("icons.groups_title")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
					numText(a.tf("icons.groups_count", "count", formatInt(len(groups)))).
						Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				})
				ui.Text(a.t("icons.groups_subtitle")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
			})
			grpInp := kitInput("icons-group-filter", &a.iconGroupFilterQ, kitInputOpts{
				placeholder: a.t("icons.groups_filter_placeholder"),
				label:       a.t("icons.groups_filter_placeholder"),
				size:        btnSizeXs,
				tintBg:      true,
				clearable:   true,
				sig:         a.strSig(&a.iconGroupFilterQ),
			})
			grpInp.OnChange(func() {
				resetScroll(a.iconGroupScroll)
				a.markSearchDirty()
			})
		})

		ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
			grpQ := strings.TrimSpace(strings.TrimPrefix(a.iconGroupFilterQ, "#"))
			ui.ScrollView().Key("icons-group-scroll").TrackScroll(a.iconGroupScroll).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(2)).Children(func() {
					if grpQ == "" {
						allSelected := a.iconQuery.GroupID < 0
						a.renderIconGroupRow("ic-grp-all", a.t("icons.group_all"), "", formatInt(totalIcons), allSelected).OnClick(func() {
							a.selectIconGroup(-1)
							a.markContentDirty()
						})
					}
					for _, g := range groups {
						if grpQ != "" && !strings.Contains(g.Code, grpQ) && !strings.Contains(g.RangeLabel, grpQ) {
							continue
						}
						sel := a.iconQuery.GroupID == g.GroupID
						gid := g.GroupID
						a.renderIconGroupRow("ic-grp-"+g.Code, g.Code, g.RangeLabel, formatInt(g.Count), sel).OnClick(func() {
							a.selectIconGroup(gid)
							a.markContentDirty()
						})
					}
				})
			})
		})
	})
}

func (a *App) renderIconGroupRow(key, title, subtitle, countText string, selected bool) ui.Element {
	t := themeOf()
	row := ui.ButtonBase().Key(key).Group().Style(
		s.Width(s.Fill), s.Padding(7, 10), s.Radius(t.radius.lg),
		s.Cursor(s.CursorPointer), colorTransition(motionFast), kitListRowStyle(selected),
	)
	titleCol := t.subdued
	fw := 500
	if selected {
		titleCol = t.foreground
		fw = 600
	}
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Column().Style(s.Gap(1), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
				tx := numText(title).Style(s.FontSize(t.text.xs), s.FontWeight(s.Weight(fw)), s.TextColor(titleCol), s.SingleLine(true))
				if !selected {
					tx.Style(s.GroupHover(s.TextColor(t.foreground)))
				}
				if subtitle != "" {
					numText(subtitle).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
			})
			numText(countText).Style(s.FontSize(t.text.micro), s.FontWeight(500), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
		})
	})
	return row
}

func (a *App) renderIconGridPane() {
	t := themeOf()

	ui.DynamicOn(a.rx.searchRev.Get, func(uint64) {
		items := a.iconRes.Items
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			// 当前展示状态条
			banner := a.tf("icons.grid_banner_all", "shown", formatInt(len(items)))
			if a.iconQuery.GroupID >= 0 {
				code := sqpack.IconGroupCode(a.iconQuery.GroupID)
				rangeText := fmt.Sprintf("%s – %06d", code, a.iconQuery.GroupID+sqpack.IconGroupSize-1)
				banner = a.tf("icons.grid_banner_group",
					"group", code,
					"range", rangeText,
					"shown", formatInt(len(items)),
				)
			}
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 16), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderColor(t.border), s.BorderWidth(0, 0, hairline, 0)).Children(func() {
				numText(banner).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
			})

			if len(items) == 0 {
				kitEmpty(icoImage, a.t("icons.empty_title"), a.t("icons.empty_desc"), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						if a.iconQuery.GroupID >= 0 {
							kitButton("icons-empty-show-all", a.t("icons.empty_show_all"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
								a.selectIconGroup(-1)
								a.markDirty()
							})
						}
						if a.iconQuery.Q != "" || (a.iconQuery.VariantFilter != "" && a.iconQuery.VariantFilter != "all") || a.iconQuery.NewOnly {
							kitButton("icons-empty-reset", a.t("icons.empty_reset"), btnOpts{variant: btnDefault, size: btnSizeSm}).OnClick(func() {
								a.iconQuery.Q = ""
								a.iconQuery.VariantFilter = "all"
								a.iconQuery.NewOnly = false
								a.refreshIcons(true)
								a.markDirty()
							})
						}
					})
				})
				return
			}

			langTag := string(a.Language())
			selSig := ui.NewSignal(a.selectedIconID)
			ui.Box().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(8, 12)).Children(func() {
				grid := ui.GridView(items, func(ic gamedata.IconEntry) int {
					return ic.ID
				}, func(ic gamedata.IconEntry, r ui.ListRow) {
					tileSig := a.iconTileCache.GetSignal(a.service, a.win, langTag, ic.ID, ic.DefaultVariant, ic.DefaultHR1)

					// 外层 GridView 单元格已带 6px 内边距，此处不再叠加垂直内边距并锁定 48×48 正方形槽位不压缩
					cell := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(3), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						box := ui.Box().Style(
							s.Width(48),
							s.Height(48),
							s.NoShrink(true),
							s.Radius(t.radius.md),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Overflow(s.Clip),
							s.Dynamic(func() s.Attr {
								if r.Selected() {
									return s.Of(s.BorderWidth(strokeWidth), s.BorderColor(t.primaryText.Alpha(0.55)), s.Background(t.background))
								}
								return s.Of(s.BorderWidth(hairline), s.BorderColor(t.border), s.Background(t.card))
							}),
						)
						box.Children(func() {
							ui.DynamicOn(func() *ui.Bitmap {
								if tileSig == nil {
									return nil
								}
								return tileSig.Get()
							}, func(bmp *ui.Bitmap) {
								if bmp != nil {
									ui.Image(bmp).Fit(ui.Contain).Style(s.Width(42), s.Height(42), s.NoShrink(true))
								} else {
									ui.Icon(icoImage).Style(s.Width(18), s.Height(18), s.TextColor(t.muted))
								}
							})
						})

						numText(ic.Code).Style(
							s.FontSize(t.text.micro),
							s.SingleLine(true),
							s.Dynamic(func() s.Attr {
								if r.Selected() {
									// 选中时继承 GridView 单元格前景色（聚焦为 AccentText、失焦为 Text），避免蓝底蓝字难以辨认
									return s.FontWeight(600)
								}
								return s.Of(s.FontWeight(500), s.TextColor(t.foreground))
							}),
						)
						if a.isNewIcon(ic.ID) {
							ui.Text(a.latestCompactBadgeLabel()).Style(
								s.FontSize(t.text.micro),
								s.FontWeight(600),
								s.SingleLine(true),
								s.Dynamic(func() s.Attr {
									if r.Selected() {
										return s.Opacity(0.92)
									}
									return s.TextColor(t.successText)
								}),
							)
						} else {
							numText(a.iconCellMetaTag(ic)).Style(
								s.FontSize(t.text.micro),
								s.SingleLine(true),
								s.Dynamic(func() s.Attr {
									if r.Selected() {
										return s.Opacity(0.85)
									}
									return s.TextColor(t.muted)
								}),
							)
						}
					})
					a.attachIconContextMenu(cell, ic)
				}).CellSize(84, 102).ItemLabel(func(ic gamedata.IconEntry) string {
					return ic.Code
				}).Select(selSig).OnActivate(func(ic gamedata.IconEntry) {
					a.selectIconEntry(ic, false)
					a.persistLastVisitedIcon(a.selectedIconID, a.iconQuery.GroupID)
					a.openIconInspectorLightbox()
					a.markDirty()
				}).Style(s.Width(s.Fill), s.Height(s.Fill))
				grid.TrackScroll(a.iconGridScroll)

				if a.iconPendingScrollToSel && a.iconGridSelIdx >= 0 && a.iconGridSelIdx < len(items) {
					grid.ScrollTo(a.iconGridSelIdx, s.Center)
					a.iconPendingScrollToSel = false
				}

				ui.Watch(selSig.Get, func(id, _ int) {
					if id == a.selectedIconID {
						return
					}
					for idx, ic := range items {
						if ic.ID == id {
							a.iconGridSelIdx = idx
							a.selectIconEntry(ic, false)
							a.persistLastVisitedIcon(a.selectedIconID, a.iconQuery.GroupID)
							a.markIconInspectDirty()
							break
						}
					}
				})
			})
		})
	})
}

func (a *App) renderIconInspectorPane() {
	t := themeOf()
	ui.Column().Style(s.Width(292), s.NoShrink(true), s.Height(s.Fill), s.Background(t.background), s.BorderColor(t.border), s.BorderWidth(0, 0, 0, hairline)).Children(func() {
		detail := a.selectedIconDetail
		if detail == nil || a.selectedIconID < 0 {
			kitEmpty(icoImage, a.t("icons.title"), a.t("icons.inspector_empty"), nil)
			return
		}

		ui.ScrollView().Key("icons-inspector-scroll").TrackScroll(a.iconInspectorScroll).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(12)).Children(func() {
				// 顶部横向概览：左侧高清/标准大图预览（点击放大）+ 右侧编号、相对路径与单图保存按钮
				relPath := sqpack.IconExportRelPath(detail.ID, a.iconInspectorVariant, a.iconInspectorHR1)
				a.ensureSelectedIconPreviewLoaded()
				var prev *cachedIconPreview
				if a.iconPreviewCache != nil {
					prev = a.iconPreviewCache[a.selectedIconPreviewKey()]
				}

				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
					previewBtn := ui.ButtonBase().Key("icon-insp-preview-zoom").Label(a.t("icons.preview_zoom_tip")).Style(
						s.Width(92), s.Height(92), s.Radius(t.radius.lg), s.Background(t.card),
						s.BorderWidth(hairline), s.BorderColor(t.border),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Overflow(s.Clip), s.Cursor(s.CursorPointer), colorTransition(motionFast),
						s.Hover(s.BorderWidth(strokeWidth), s.BorderColor(t.primary), s.Background(t.accentSoft)),
					)
					previewBtn.Children(func() {
						switch {
						case prev != nil && prev.bmp != nil:
							ui.Image(prev.bmp).Fit(ui.Contain).Style(s.Width(84), s.Height(84))
						case prev != nil && prev.err != "":
							ui.Text(a.tf("icons.insp_preview_err", "err", prev.err)).
								Style(s.FontSize(t.text.micro), s.TextColor(t.dangerText))
						case prev != nil && prev.loading:
							ui.Text(a.t("icons.insp_preview_loading")).
								Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
						default:
							ui.Icon(icoImage).Style(s.Width(28), s.Height(28), s.TextColor(t.muted))
						}
					})
					previewBtn.OnClick(func() {
						a.openIconInspectorLightbox()
					})
					kitTooltip(previewBtn, a.t("icons.preview_zoom_tip"))

					ui.Column().Style(s.Gap(5), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							numTextf("#%s", detail.Code).Style(s.FontSize(t.text.xl), s.FontWeight(600), s.TextColor(t.foreground), s.SingleLine(true))
							if a.isNewIcon(detail.ID) {
								a.drawLatestBadge()
							}
							if a.iconInspectorHR1 {
								drawPill("HD", pillAccent)
							} else {
								drawPill("PNG", pillNeutral)
							}
						})
						ui.Text(relPath).Style(s.FontSize(t.text.micro), s.TextColor(t.muted)).Selectable()
						kitButton("icon-save-single-png", a.t("icons.export_single_btn"), btnOpts{
							variant: btnDefault,
							size:    btnSizeXs,
							icon:    icoDownload,
						}).OnClick(func() {
							a.exportSingleIconPNG(detail.ID, a.iconInspectorVariant, a.iconInspectorHR1)
							a.markDirty()
						})
					})
				})

				if a.iconSingleExportMsg != "" {
					tone := toneSuccess
					if a.iconSingleExportIsErr {
						tone = toneDanger
					}
					kitAlert(tone, a.iconSingleExportMsg)
				}

				// 清晰度与目录变体切换（仅显示当前图标实际存在的资源）
				curVar, hasCurVar := findIconVariantInfo(detail, a.iconInspectorVariant)
				a.renderIconVariantAndResolutionControls("icon", detail, &a.iconInspectorVariant, &a.iconInspectorHR1, func() {
					a.iconSingleExportMsg = ""
					a.ensureSelectedIconPreviewLoaded()
				})

				// 贴图与文件路径元数据
				dimText := emptyPlaceholder
				fmtText := emptyPlaceholder
				mipText := emptyPlaceholder
				rawSizeText := emptyPlaceholder
				if prev != nil {
					if prev.hdr.Width > 0 && prev.hdr.Height > 0 {
						dimText = fmt.Sprintf("%d × %d", prev.hdr.Width, prev.hdr.Height)
					}
					if prev.hdr.Format != 0 {
						fmtText = sqpack.TexFormatName(prev.hdr.Format)
					}
					if prev.hdr.MipLevels > 0 {
						mipText = fmt.Sprintf("%d", prev.hdr.MipLevels)
					}
					rawSizeText = formatIconBytes(prev.rawSize)
				}
				srcLabel := a.iconSourceLabel(gamedata.IconSourcePrimary)
				if hasCurVar {
					if a.iconInspectorHR1 {
						srcLabel = a.iconSourceLabel(curVar.HR1Source)
					} else {
						srcLabel = a.iconSourceLabel(curVar.StdSource)
					}
				}

				drawDetailSection(a.t("icons.meta_title"), "", nil, func() {
					kitBlock(ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8)), toneCard).Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
							a.renderIconMetaCell(a.t("icons.meta_id"), detail.Code, true)
							a.renderIconMetaCell(a.t("icons.meta_group"), sqpack.IconGroupCode(detail.GroupID), true)
							a.renderIconMetaCell(a.t("icons.meta_dimensions"), dimText, true)
							a.renderIconMetaCell(a.t("icons.meta_format"), fmtText, true)
							a.renderIconMetaCell(a.t("icons.meta_mips"), mipText, true)
							a.renderIconMetaCell(a.t("icons.meta_size"), rawSizeText, true)
						})
						a.renderIconMetaRow(a.t("icons.meta_source"), srcLabel, false)
					})
				})

				// 关联游戏数据反查
				usages := a.service.GetIconUsages(detail.ID)
				usageMeta := ""
				if len(usages) > 0 {
					usageMeta = a.tf("icons.usages_count", "count", formatInt(len(usages)))
				}
				drawDetailSection(a.t("icons.usages_title"), usageMeta, nil, func() {
					if len(usages) == 0 {
						ui.Text(a.t("icons.usages_empty")).
							Style(s.FontSize(t.text.xs), s.LineHeight(lineProse), s.TextColor(t.muted))
						return
					}
					const maxVisibleUsages = 40
					showCount := min(len(usages), maxVisibleUsages)
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for idx := 0; idx < showCount; idx++ {
							u := usages[idx]
							kindLabel, kindPill := a.iconUsageKindBadge(u.Kind)
							btn := ui.ButtonBase().Key(fmt.Sprintf("icon-usage-%s-%d-%d", u.Kind, u.ID, idx)).Style(
								s.Width(s.Fill), s.Padding(6, 8), s.Radius(t.radius.md),
								s.Cursor(s.CursorPointer), colorTransition(motionFast),
								s.Hover(s.Background(t.card)),
							)
							btn.Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
									drawPill(kindLabel, kindPill)
									ui.Text(u.Name).Style(s.FontSize(t.text.xs), s.TextColor(t.foreground), s.SingleLine(true), s.Grow(1), s.Shrink(1))
									numTextf("#%d", u.ID).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
								})
							})
							btn.OnClick(func() {
								a.openIconUsageRef(u)
							})
						}
						if len(usages) > maxVisibleUsages {
							numText(a.tf("icons.usages_more", "count", formatInt(len(usages)-maxVisibleUsages))).
								Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.Padding(4, 0, 0, 0))
						}
					})
				})
			})
		})
	})
}

func (a *App) renderIconMetaCell(label, value string, numeric bool) {
	t := themeOf()
	ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
		ui.Text(label).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
		var valElem ui.Element
		if numeric {
			valElem = numText(value)
		} else {
			valElem = ui.Text(value)
		}
		valElem.Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground)).Selectable()
	})
}

func (a *App) renderIconMetaRow(label, value string, numeric bool) {
	t := themeOf()
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Baseline), s.Gap(10)).Children(func() {
		ui.Text(label).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true), s.NoShrink(true))
		var valElem ui.Element
		if numeric {
			valElem = numText(value)
		} else {
			valElem = ui.Text(value)
		}
		valElem.Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.foreground)).Selectable()
	})
}

func (a *App) iconUsageKindBadge(kind string) (string, pillKind) {
	switch kind {
	case "item":
		return a.t("icons.usage_kind_item"), pillNeutral
	case "quest":
		return a.t("icons.usage_kind_quest"), pillAccent
	case "achievement":
		return a.t("icons.usage_kind_achievement"), pillPositive
	case "leve":
		return a.t("icons.usage_kind_leve"), pillWarning
	case "duty":
		return a.t("icons.usage_kind_duty"), pillAccent
	case "mount":
		return a.t("icons.usage_kind_mount"), pillPositive
	case "companion":
		return a.t("icons.usage_kind_companion"), pillAccent
	case "tripletriad":
		return a.t("icons.usage_kind_tripletriad"), pillWarning
	case "action":
		return a.t("icons.usage_kind_action"), pillPositive
	default:
		return kind, pillOutline
	}
}

func (a *App) openIconUsageRef(u gamedata.IconUsageRef) {
	switch u.Kind {
	case "item":
		a.inspectItemFromOtherTab(u.ID)
	case "quest":
		a.inspectQuestFromOtherTab(u.ID)
	case "achievement":
		a.inspectAchievementFromOtherTab(u.ID, 0)
	case "leve":
		a.inspectLeveFromOtherTab(u.ID)
	case "duty":
		a.inspectDutyFromOtherTab(u.ID)
	case "mount":
		a.inspectMountFromOtherTab(u.ID)
	case "companion":
		a.inspectCompanionFromOtherTab(u.ID)
	case "tripletriad":
		a.inspectTripleTriadFromOtherTab(u.ID)
	case "action":
		a.inspectActionFromOtherTab(u.ID)
	}
}

func (a *App) exportSingleIconPNG(iconID int, variant string, hr1 bool) {
	if a.service == nil || iconID < 0 {
		return
	}
	raw, _, err := a.service.ReadIconVariantRaw(iconID, variant, hr1)
	if err != nil {
		a.iconSingleExportMsg = a.tf("icons.export_single_err", "err", err.Error())
		a.iconSingleExportIsErr = true
		return
	}
	if len(raw) == 0 {
		a.iconSingleExportMsg = a.tf("icons.export_single_err", "err", a.t("icons.err_empty_texture"))
		a.iconSingleExportIsErr = true
		return
	}
	pngBytes, decErr := sqpack.DecodeTexToPNGWithCompression(raw, png.DefaultCompression)
	if decErr != nil {
		a.iconSingleExportMsg = a.tf("icons.export_single_err", "err", decErr.Error())
		a.iconSingleExportIsErr = true
		return
	}
	if a.win == nil {
		return
	}

	suffix := ""
	if hr1 {
		suffix = "_hr1"
	}
	defaultName := fmt.Sprintf("%06d%s.png", iconID, suffix)
	title := a.t("icons.export_single_title")
	filterName := a.t("icons.export_single_filter")

	go func() {
		savePath, dlgErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultName,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: filterName, Extensions: []string{"png"}}},
		})
		if dlgErr != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		wErr := os.WriteFile(savePath, pngBytes, 0o644)
		a.dispatchUI(func() {
			if wErr == nil {
				a.revealExportedPath(savePath, true)
			}
			if a.selectedIconID != iconID {
				return
			}
			if wErr != nil {
				a.iconSingleExportMsg = a.tf("icons.export_single_err", "err", wErr.Error())
				a.iconSingleExportIsErr = true
			} else {
				a.iconSingleExportMsg = a.tf("icons.export_single_ok", "path", filepath.Base(savePath))
				a.iconSingleExportIsErr = false
			}
		})
	}()
}

// syncAvailableIconExportVariants 同步客户端实际存在的图标子目录变体并默认全选。
func (a *App) syncAvailableIconExportVariants() {
	if a.iconExportVariants == nil {
		a.iconExportVariants = make(map[string]bool)
	}
	if a.status == nil {
		return
	}
	avail := a.status.AvailableIconVariants
	availSet := make(map[string]bool, len(avail))
	for _, v := range avail {
		availSet[v] = true
	}
	for k := range a.iconExportVariants {
		if !availSet[k] {
			delete(a.iconExportVariants, k)
		}
	}
	anySelected := false
	for _, v := range avail {
		if sel, exists := a.iconExportVariants[v]; exists {
			if sel {
				anySelected = true
			}
		} else {
			a.iconExportVariants[v] = true
			anySelected = true
		}
	}
	if !anySelected {
		for _, v := range avail {
			a.iconExportVariants[v] = true
		}
	}
	a.iconExportTaskCountKey = ""
}

func (a *App) openIconExportModal(scopeCurrentGroup bool) {
	a.syncAvailableIconExportVariants()
	if !a.iconExportIncludeStd && !a.iconExportIncludeHR1 {
		a.iconExportIncludeStd = true
		a.iconExportIncludeHR1 = true
	}
	a.iconExportScopeGroup = scopeCurrentGroup && a.iconQuery.GroupID >= 0
	a.iconExportError = ""
	a.iconExportTaskCountKey = ""
	if strings.TrimSpace(a.iconExportDirDraft) == "" && strings.TrimSpace(a.cfg.IconExportOutputDir) != "" {
		a.iconExportDirDraft = a.cfg.IconExportOutputDir
	}
	a.iconExportOpen = true
}

func (a *App) selectedIconExportVariants() []string {
	if a.status == nil {
		return nil
	}
	var out []string
	for _, v := range a.status.AvailableIconVariants {
		if a.iconExportVariants[v] {
			out = append(out, v)
		}
	}
	return out
}

func (a *App) currentIconExportOptions() (exporter.IconExportOptions, bool) {
	selectedVars := a.selectedIconExportVariants()
	if len(selectedVars) == 0 || (!a.iconExportIncludeStd && !a.iconExportIncludeHR1) {
		return exporter.IconExportOptions{GroupID: -1}, false
	}
	groupID := -1
	if a.iconExportScopeGroup && a.iconQuery.GroupID >= 0 {
		groupID = a.iconQuery.GroupID
	}
	return exporter.IconExportOptions{
		IncludeStandard: a.iconExportIncludeStd,
		IncludeHR1:      a.iconExportIncludeHR1,
		Variants:        selectedVars,
		GroupID:         groupID,
	}, true
}

func (a *App) countIconExportTasksCached() int {
	opts, valid := a.currentIconExportOptions()
	if !valid || a.iconExporterSvc == nil {
		a.iconExportTaskCount = 0
		a.iconExportTaskCountKey = "none"
		return 0
	}
	varsSorted := append([]string(nil), opts.Variants...)
	sort.Strings(varsSorted)
	cacheKey := fmt.Sprintf("%s|%v|%v|%d|%s", a.Language(), opts.IncludeStandard, opts.IncludeHR1, opts.GroupID, strings.Join(varsSorted, ","))
	if a.iconExportTaskCountKey == cacheKey {
		return a.iconExportTaskCount
	}
	cnt := a.iconExporterSvc.CountMatchingTasks(opts)
	a.iconExportTaskCountKey = cacheKey
	a.iconExportTaskCount = cnt
	return cnt
}

func (a *App) persistIconExportDir(dir string) {
	a.cfg.IconExportOutputDir = strings.TrimSpace(dir)
	if strings.TrimSpace(a.dataDir) != "" {
		a.saveConfigAsync()
	}
}

func (a *App) startIconLocalExportFlow() {
	if a.iconExporterSvc == nil {
		return
	}
	dir := strings.TrimSpace(a.iconExportDirDraft)
	if dir == "" {
		a.iconExportError = a.t("icon_export.err_no_dir")
		return
	}
	opts, valid := a.currentIconExportOptions()
	if !valid {
		return
	}
	a.iconExportError = ""
	a.persistIconExportDir(dir)

	revealed := false
	onUpdate := func(p exporter.IconExportProgress) {
		cp := p
		a.dispatchUI(func() {
			a.iconExportProgress = &cp
			if !revealed && cp.IsCompleted && !cp.IsCancelled && cp.ErrorMessage == "" && strings.TrimSpace(cp.OutputPath) != "" {
				revealed = true
				a.revealExportedPath(cp.OutputPath, false)
			}
		})
	}
	if err := a.iconExporterSvc.StartExportToDirectory(dir, opts, onUpdate); err != nil {
		a.iconExportError = err.Error()
	}
}

func (a *App) startIconZipExportFlow() {
	if a.iconExporterSvc == nil || a.win == nil {
		return
	}
	opts, valid := a.currentIconExportOptions()
	if !valid {
		return
	}
	a.iconExportError = ""

	scopeTag := "all"
	if opts.GroupID >= 0 {
		scopeTag = sqpack.IconGroupCode(opts.GroupID)
	}
	defaultName := fmt.Sprintf("ffxiv-icons-%s-%s.zip", scopeTag, time.Now().Format("20060102-150405"))
	title := a.t("icon_export.zip_dialog_title")
	filterName := a.t("icon_export.zip_filter_name")

	go func() {
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:            a.win,
			Title:             title,
			DefaultPath:       defaultName,
			CreateDirectories: true,
			Filters:           []mygo.FileFilter{{Name: filterName, Extensions: []string{"zip"}}},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		a.dispatchUI(func() {
			revealed := false
			onUpdate := func(p exporter.IconExportProgress) {
				cp := p
				a.dispatchUI(func() {
					a.iconExportProgress = &cp
					if !revealed && cp.IsCompleted && !cp.IsCancelled && cp.ErrorMessage == "" && strings.TrimSpace(cp.OutputPath) != "" {
						revealed = true
						a.revealExportedPath(cp.OutputPath, true)
					}
				})
			}
			if expErr := a.iconExporterSvc.StartExportToZipFile(savePath, opts, onUpdate); expErr != nil {
				a.iconExportError = expErr.Error()
			}
		})
	}()
}

// renderIconExportModal 绘制遵循 SaintCoinach 规范的批量图标导出弹窗（本地目录或 Zip 压缩包）。
func (a *App) renderIconExportModal() {
	isRunning := a.iconExportProgress != nil && a.iconExportProgress.IsRunning
	if !a.iconExportOpen && !isRunning {
		return
	}
	t := themeOf()
	totalTasks := a.countIconExportTasksCached()
	var availableVars []string
	if a.status != nil {
		availableVars = a.status.AvailableIconVariants
	}

	a.kitDialogBase(func() {
		if !isRunning {
			a.iconExportOpen = false
		}
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(580), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 20, 12, 20), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text(a.t("icon_export.title")).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground))
				ui.Text(a.t("icon_export.subtitle")).Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
			})
			kitIconButton("icon-exp-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm, disabled: isRunning}).OnClick(func() {
				a.iconExportOpen = false
				a.markDirty()
			})
		})

		// 可滚动设置区（保证 640px 窗口高度下底栏不裁切）
		ui.ScrollView().Key("icon-exp-body-scroll").Style(s.Width(s.Fill), s.MaxHeight(430)).Children(func() {
			if a.isIconIndexPending() {
				kitLoading(a.t("icons.loading_title"), a.t("icons.loading_desc"))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(4, 20, 16, 20), s.Gap(14)).Children(func() {
				// 1. 导出范围
				if a.iconQuery.GroupID >= 0 {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(a.t("icon_export.scope_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						grpCode := sqpack.IconGroupCode(a.iconQuery.GroupID)
						grpCount := 0
						if a.service != nil {
							for _, g := range a.service.GetIconGroups() {
								if g.GroupID == a.iconQuery.GroupID {
									grpCount = g.Count
									break
								}
							}
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							kitToggleChip("icon-exp-scope-all", a.t("icon_export.scope_all"), "", !a.iconExportScopeGroup, nil).OnClick(func() {
								if !isRunning {
									a.iconExportScopeGroup = false
									a.iconExportTaskCountKey = ""
									a.markModalDirty()
								}
							})
							kitToggleChip("icon-exp-scope-grp",
								a.tf("icon_export.scope_group", "group", grpCode, "count", formatInt(grpCount)),
								"", a.iconExportScopeGroup, nil).OnClick(func() {
								if !isRunning {
									a.iconExportScopeGroup = true
									a.iconExportTaskCountKey = ""
									a.markModalDirty()
								}
							})
						})
					})
				}

				// 2. 分辨率勾选（标准 .png / 高清 _hr1.png）
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.t("icon_export.res_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						kitToggleChip("icon-exp-res-std", a.t("icon_export.res_std"), "", a.iconExportIncludeStd, nil).OnClick(func() {
							if !isRunning {
								a.iconExportIncludeStd = !a.iconExportIncludeStd
								a.iconExportTaskCountKey = ""
								a.markModalDirty()
							}
						})
						kitToggleChip("icon-exp-res-hr1", a.t("icon_export.res_hr1"), "", a.iconExportIncludeHR1, nil).OnClick(func() {
							if !isRunning {
								a.iconExportIncludeHR1 = !a.iconExportIncludeHR1
								a.iconExportTaskCountKey = ""
								a.markModalDirty()
							}
						})
					})
				})

				// 3. 子目录变体勾选（默认全选可用目录，支持切换）
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("icon_export.variants_label")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
						kitButton("icon-exp-var-all", a.t("icon_export.select_all_variants"), btnOpts{
							variant:  btnGhost,
							size:     btnSizeXs,
							disabled: isRunning || len(availableVars) == 0,
						}).OnClick(func() {
							for _, v := range availableVars {
								a.iconExportVariants[v] = true
							}
							a.iconExportTaskCountKey = ""
							a.markDirty()
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
						for _, v := range availableVars {
							active := a.iconExportVariants[v]
							varName := v
							kitToggleChip("icon-exp-var-"+v, a.iconVariantLabel(v), "", active, nil).OnClick(func() {
								if !isRunning {
									a.iconExportVariants[varName] = !active
									a.iconExportTaskCountKey = ""
									a.markModalDirty()
								}
							})
						}
					})
				})

				// 4. 输出文件预估总数
				kitBlock(ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Justify(s.SpaceBetween), s.Align(s.Center)), toneCard).Children(func() {
					ui.Text(a.t("icon_export.summary_label")).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
					numText(a.tf("icon_export.summary_value", "count", formatInt(totalTasks))).
						Style(s.FontSize(t.text.sm), s.FontWeight(600), s.TextColor(t.foreground))
				})

				// 5. 本地输出目录选择
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(a.t("icon_export.output_dir")).Style(s.FontSize(t.text.xs), s.FontWeight(500), s.TextColor(t.subdued))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Grow(1), s.Shrink(1)).Children(func() {
							kitInput("icon-exp-dir-input", &a.iconExportDirDraft, kitInputOpts{
								placeholder: a.t("icon_export.output_placeholder"),
								label:       a.t("icon_export.output_dir"),
								size:        btnSizeMd,
								disabled:    isRunning,
								clearable:   true,
							})
						})
						kitButton("icon-exp-dir-browse", a.t("common.browse_short"), btnOpts{
							variant:  btnOutline,
							size:     btnSizeMd,
							icon:     icoFolder,
							disabled: isRunning,
						}).OnClick(func() {
							cur := a.iconExportDirDraft
							a.pickDirectoryAsync(a.t("icon_export.dialog_dir_title"), cur, func(picked string) {
								a.iconExportDirDraft = picked
								a.persistIconExportDir(picked)
							})
							a.markDirty()
						})
					})
					ui.Text(a.t("icon_export.dir_hint")).Style(s.FontSize(t.text.micro), s.TextColor(t.muted))
				})

				if a.iconExportError != "" {
					kitAlert(toneDanger, a.iconExportError)
				}
			})
		})

		// 实时导出进度条固定在滚动区外、底栏上方，确保任务执行期间始终可见且不被滚动折叠
		if a.iconExportProgress != nil {
			p := a.iconExportProgress
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 20), s.Gap(6), s.Background(t.card), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
					statusTxt := a.t("icon_export.status_idle")
					statusCol := t.muted
					switch {
					case p.IsRunning:
						statusTxt = a.t("icon_export.status_running")
						statusCol = t.primary
					case p.IsCancelled:
						statusTxt = a.t("icon_export.status_cancelled")
						statusCol = t.warningText
					case p.IsCompleted:
						statusTxt = a.t("icon_export.status_done")
						statusCol = t.successText
					}
					ui.Text(statusTxt).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(statusCol))
					ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
						numText(a.tf("icon_export.progress_count",
							"done", formatInt(p.ProcessedTasks),
							"total", formatInt(p.TotalTasks),
						)).Style(s.FontSize(t.text.xs), s.TextColor(t.subdued))
						numTextf("%d%%", p.Percent).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.foreground))
					})
				})

				pct := p.Percent
				if pct < 0 {
					pct = 0
				}
				if pct > 100 {
					pct = 100
				}
				done := float32(pct)
				if p.IsRunning && done < 2 {
					done = 2
				}
				kitProgressBar(done)

				if p.CurrentFile != "" {
					ui.Text(p.CurrentFile).Style(s.FontSize(t.text.micro), s.TextColor(t.muted), s.SingleLine(true))
				}
				if p.ErrorCount > 0 {
					numText(a.tf("icon_export.progress_errors", "count", formatInt(p.ErrorCount))).
						Style(s.FontSize(t.text.micro), s.TextColor(t.warningText))
				}
				if p.ErrorMessage != "" {
					ui.Text(p.ErrorMessage).Style(s.FontSize(t.text.xs), s.TextColor(t.dangerText))
				}
			})
		}

		// 底部按钮栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			if isRunning {
				kitButton("icon-exp-cancel-btn", a.t("icon_export.cancel_task"), btnOpts{variant: btnOutline, size: btnSizeSm}).OnClick(func() {
					if a.iconExporterSvc != nil {
						a.iconExporterSvc.Cancel()
					}
					a.markDirty()
				})
			} else {
				kitButton("icon-exp-close-bottom", a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
					a.iconExportOpen = false
					a.markDirty()
				})
			}

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				canExport := !isRunning && totalTasks > 0
				kitButton("icon-exp-zip-btn", a.t("icon_export.zip_btn"), btnOpts{
					variant:  btnOutline,
					size:     btnSizeSm,
					disabled: !canExport,
				}).OnClick(func() {
					a.startIconZipExportFlow()
					a.markDirty()
				})
				canLocal := canExport && strings.TrimSpace(a.iconExportDirDraft) != ""
				kitButton("icon-exp-local-btn", a.t("icon_export.local_btn"), btnOpts{
					variant:  btnDefault,
					size:     btnSizeSm,
					disabled: !canLocal,
				}).OnClick(func() {
					a.startIconLocalExportFlow()
					a.markDirty()
				})
			})
		})
	})
}

func findIconVariantInfo(detail *gamedata.IconEntry, variant string) (gamedata.IconVariantInfo, bool) {
	if detail == nil || len(detail.Variants) == 0 {
		return gamedata.IconVariantInfo{}, false
	}
	for _, v := range detail.Variants {
		if v.Variant == variant {
			return v, true
		}
	}
	return detail.Variants[0], true
}

// renderIconVariantAndResolutionControls 在详情栏与大图预览弹窗间共享清晰度（标准 / _hr1）与目录变体快捷切换控件。
func (a *App) renderIconVariantAndResolutionControls(

	keyPrefix string,
	detail *gamedata.IconEntry,
	variant *string,
	hr1 *bool,
	onChanged func(),
) {
	if detail == nil {
		return
	}
	t := themeOf()
	curVar, hasCurVar := findIconVariantInfo(detail, *variant)
	if hasCurVar && (curVar.HasStd || curVar.HasHR1) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(a.t("icons.insp_resolution_label")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				if curVar.HasStd {
					kitToggleChip(keyPrefix+"-res-std", a.t("icons.insp_res_std"), "", !*hr1, nil).OnClick(func() {
						*hr1 = false
						if onChanged != nil {
							onChanged()
						}
						a.markDirty()
					})
				}
				if curVar.HasHR1 {
					kitToggleChip(keyPrefix+"-res-hr1", a.t("icons.insp_res_hr1"), "", *hr1, nil).OnClick(func() {
						*hr1 = true
						if onChanged != nil {
							onChanged()
						}
						a.markDirty()
					})
				}
			})
		})
	}

	if len(detail.Variants) > 0 {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(a.t("icons.insp_variants_label")).Style(s.FontSize(t.text.xs), s.FontWeight(600), s.TextColor(t.subdued))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				for _, v := range detail.Variants {
					active := v.Variant == *variant
					kitToggleChip(keyPrefix+"-var-"+v.Variant, a.iconVariantLabel(v.Variant), "", active, nil).OnClick(func() {
						*variant = v.Variant
						if *hr1 && !v.HasHR1 {
							*hr1 = false
						} else if !*hr1 && !v.HasStd && v.HasHR1 {
							*hr1 = true
						}
						if onChanged != nil {
							onChanged()
						}
						a.markDirty()
					})
				}
			})
		})
	}
}

func (a *App) openIconInspectorLightbox() {
	if a.selectedIconDetail == nil || a.selectedIconID < 0 {
		return
	}
	a.iconLightboxID = a.selectedIconID
	a.iconLightboxVariant = a.iconInspectorVariant
	a.iconLightboxHR1 = a.iconInspectorHR1
	a.iconLightboxTitle = "#" + a.selectedIconDetail.Code
	a.iconLightboxSubtitle = ""
	a.iconLightboxBlobKey = ""
	a.iconLightboxThumbPNG = nil
	a.iconLightboxOpen = true
	a.markModalDirty()
}

func (a *App) openIconBlobLightbox(title, subtitle, blobKey string, thumbPNG []byte) {
	a.iconLightboxID = -1
	a.iconLightboxVariant = ""
	a.iconLightboxHR1 = false
	a.iconLightboxTitle = title
	a.iconLightboxSubtitle = subtitle
	a.iconLightboxBlobKey = blobKey
	a.iconLightboxThumbPNG = thumbPNG
	a.iconLightboxOpen = true
	a.markModalDirty()
}

func (a *App) ensureIconLightboxPreviewLoaded(iconID int, variant string, hr1 bool) *cachedIconPreview {
	if a.service == nil || iconID < 0 {
		return nil
	}
	if a.iconPreviewCache == nil {
		a.iconPreviewCache = make(map[string]*cachedIconPreview)
	}
	key := fmt.Sprintf("%s|%d|%s|%v", a.Language(), iconID, variant, hr1)
	if cur, ok := a.iconPreviewCache[key]; ok && cur != nil {
		return cur
	}
	svc := a.service
	decodePreview := func() *cachedIconPreview {
		raw, hdr, err := svc.ReadIconVariantRaw(iconID, variant, hr1)
		if err != nil {
			return &cachedIconPreview{hdr: hdr, err: err.Error()}
		}
		if len(raw) == 0 {
			return &cachedIconPreview{hdr: hdr}
		}
		img, decErr := sqpack.DecodeTexToRGBA(raw)
		if decErr != nil {
			return &cachedIconPreview{hdr: hdr, rawSize: len(raw), err: decErr.Error()}
		}
		return &cachedIconPreview{
			bmp:     ui.NewBitmap(img),
			hdr:     hdr,
			rawSize: len(raw),
		}
	}
	if a.win == nil {
		res := decodePreview()
		a.iconPreviewCache[key] = res
		return res
	}
	placeholder := &cachedIconPreview{loading: true}
	a.iconPreviewCache[key] = placeholder
	go func() {
		res := decodePreview()
		a.dispatchUI(func() {
			if a.service != svc {
				return
			}
			// 限制高清预览 GPU 位图缓存上限，防止长时间浏览图标检查器造成显存泄漏
			if len(a.iconPreviewCache) >= 64 {
				removed := 0
				for oldKey := range a.iconPreviewCache {
					if oldKey == key {
						continue
					}
					delete(a.iconPreviewCache, oldKey)
					removed++
					if removed >= 16 {
						break
					}
				}
			}
			a.iconPreviewCache[key] = res
		})
	}()
	return placeholder
}

// renderIconLightboxModal 绘制图标大图预览弹窗（由图标列表双击或详情预览点击触发，亦兼容版本对比已移除图标预览）。
func (a *App) renderIconLightboxModal() {
	if !a.iconLightboxOpen {
		return
	}
	t := themeOf()

	var detail *gamedata.IconEntry
	if a.iconLightboxID >= 0 && a.service != nil {
		detail = a.service.GetIconDetail(a.iconLightboxID)
	}

	var prev *cachedIconPreview
	var blobBmp *ui.Bitmap
	subtitle := a.iconLightboxSubtitle
	if detail != nil {
		prev = a.ensureIconLightboxPreviewLoaded(detail.ID, a.iconLightboxVariant, a.iconLightboxHR1)
		subtitle = sqpack.IconExportRelPath(detail.ID, a.iconLightboxVariant, a.iconLightboxHR1)
	} else if a.iconLightboxBlobKey != "" || len(a.iconLightboxThumbPNG) > 0 {
		blobBmp = a.loadDiffIconBitmap(a.iconLightboxBlobKey, a.iconLightboxThumbPNG)
	}

	a.kitDialogBase(func() {
		a.iconLightboxOpen = false
	}, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(t.scrim))
		applyOverlaySurface(panel.Style(s.Width(580), s.Radius(t.radius.x2l), s.Overflow(s.Clip)), shadowDialog)

		// 标题栏
		ui.Row().Style(s.Width(s.Fill), s.Padding(16, 20, 12, 20), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					numText(a.iconLightboxTitle).Style(s.FontSize(t.text.base), s.FontWeight(600), s.TextColor(t.foreground))
					if detail != nil {
						if a.iconLightboxHR1 {
							drawPill("HD", pillAccent)
						} else {
							drawPill("PNG", pillNeutral)
						}
					}
					if prev != nil && prev.hdr.Width > 0 && prev.hdr.Height > 0 {
						numTextf("%d × %d · %s", prev.hdr.Width, prev.hdr.Height, sqpack.TexFormatName(prev.hdr.Format)).
							Style(s.FontSize(t.text.xs), s.TextColor(t.muted))
					}
				})
				if subtitle != "" {
					ui.Text(subtitle).Style(s.FontSize(t.text.xs), s.TextColor(t.muted)).Selectable()
				}
			})
			kitIconButton("icon-lb-close-top", icoClose, a.t("common.close"), btnOpts{variant: btnGhost, size: btnSizeSm}).OnClick(func() {
				a.iconLightboxOpen = false
				a.markDirty()
			})
		})

		// 大图展示区（直接置于弹窗内，避免弹窗→灰底→带框白盒的三层嵌套）
		ui.Box().Style(s.Width(s.Fill), s.Padding(16, 20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(260), s.Radius(t.radius.lg), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Align(s.Center), s.Justify(s.Center), s.Padding(16), s.Overflow(s.Clip)).Children(func() {
				switch {
				case prev != nil && prev.bmp != nil:
					ui.Image(prev.bmp).Fit(ui.Contain).Style(s.Width(440), s.Height(228))
				case blobBmp != nil:
					ui.Image(blobBmp).Fit(ui.Contain).Style(s.Width(440), s.Height(228))
				case prev != nil && prev.err != "":
					ui.Text(a.tf("icons.insp_preview_err", "err", prev.err)).Style(s.FontSize(t.text.sm), s.TextColor(t.dangerText))
				case prev != nil && prev.loading:
					ui.Text(a.t("icons.insp_preview_loading")).Style(s.FontSize(t.text.sm), s.TextColor(t.muted))
				default:
					ui.Icon(icoImage).Style(s.Width(48), s.Height(48), s.TextColor(t.muted))
				}
			})
		})

		// 快捷切换当前图标的清晰度（标准 / _hr1）与资源目录变体（默认 / hq / chs / en / ja 等）
		if detail != nil {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Background(t.background), s.BorderColor(t.border), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
				a.renderIconVariantAndResolutionControls("icon-lb", detail, &a.iconLightboxVariant, &a.iconLightboxHR1, func() {
					if a.selectedIconID == detail.ID {
						a.iconInspectorVariant = a.iconLightboxVariant
						a.iconInspectorHR1 = a.iconLightboxHR1
					}
				})
			})
		}

		// 底部按钮
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Background(t.sidebar), s.BorderColor(t.border), s.Justify(s.End), s.Align(s.Center), s.Wrap(true), s.Gap(8), s.BorderWidth(hairline, 0, 0, 0)).Children(func() {
			if detail != nil {
				kitButton("icon-lb-save", a.t("icons.export_single_btn"), btnOpts{
					variant: btnOutline,
					size:    btnSizeSm,
					icon:    icoDownload,
				}).OnClick(func() {
					a.exportSingleIconPNG(detail.ID, a.iconLightboxVariant, a.iconLightboxHR1)
					a.markDirty()
				})
			}
			kitButton("icon-lb-close-btn", a.t("common.close"), btnOpts{variant: btnDefault, size: btnSizeSm}).OnClick(func() {
				a.iconLightboxOpen = false
				a.markDirty()
			})
		})
	})

}
