package exporter

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"strconv"
	"sync"

	"github.com/InfSein/xiv-explorer/internal/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	actionImgWidthDIP      = 820
	actionImgScale         = float32(2.0)
	actionImgPadXDIP       = 20
	actionImgLeftColDIP    = 286
	actionImgColGapDIP     = 14
	actionImgRightColW     = actionImgWidthDIP - actionImgPadXDIP*2 - actionImgLeftColDIP - actionImgColGapDIP // 480 DIP
	actionImgDividerDIP    = 1
	actionImgSecGapDIP     = 10
	compactGridCols        = 4
	compactGridGapDIP      = 8
	compactCardWidthDIP    = (actionImgWidthDIP - actionImgPadXDIP*2 - compactGridGapDIP*(compactGridCols-1)) / compactGridCols // 189 DIP
	compactImgSecGapDIP    = 6
	compactImgBottomPadDIP = 8
	actionImgFontZH        = "Google Sans, Microsoft YaHei UI, Microsoft YaHei, PingFang SC, Segoe UI, system-ui"
	actionImgFontJA        = "Google Sans, Yu Gothic UI, Meiryo, Hiragino Sans, Noto Sans JP, Segoe UI, system-ui"
)

var (
	colImgWhite             = style.Hex("#FFFFFF")
	colImgBannerBg          = style.Hex("#2E3B82")
	colImgParchment         = style.Hex("#F4F3EB")
	colImgOuterBorder       = style.Hex("#DAD7CA")
	colImgDivider           = style.Hex("#D8D5C8")
	colImgSectionTitle      = style.Hex("#2E3B82")
	colImgColHeaderBg       = style.Hex("#59659E")
	colImgIconBorder        = style.Hex("#383C4F")
	colImgIconFallbackBg    = style.Hex("#E6E3D7")
	colImgTextMain          = style.Hex("#222531")
	colImgTextBody          = style.Hex("#262934")
	colImgTextSub           = style.Hex("#555A6E")
	colImgTextMuted         = style.Hex("#64697C")
	colImgFooterBg          = style.Hex("#ECEAE0")
	colImgNoticeBg          = style.Hex("#E9ECF5")
	colImgNoticeBorder      = style.Hex("#C9D0E6")
	colImgPillBg            = style.Hex("#EFECE1")
	colImgPillBorder        = style.Hex("#D3CFBE")
	colImgCompactCardBg     = style.Hex("#FAF9F3")
	colImgCompactCardBorder = style.Hex("#DDD9CA")
	colImgCompactSecRule    = style.Hex("#DCD9CC")
	colImgMetaCast          = style.Hex("#C96860")
	colImgMetaRecast        = style.Hex("#7EA95B")
	colImgMetaCost          = style.Hex("#6680C0")
	colImgMetaRange         = style.Hex("#7A8092")
	colImgMetaRadius        = style.Hex("#D0A038")
	rgbaOuterBorder         = color.RGBA{R: 0xDA, G: 0xD7, B: 0xCA, A: 0xFF}
	rgbaDivider             = color.RGBA{R: 0xD8, G: 0xD5, B: 0xC8, A: 0xFF}
	rgbaParchment           = color.RGBA{R: 0xF4, G: 0xF3, B: 0xEB, A: 0xFF}
	svgActionMetaCast       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="1.5" y="4.5" width="9" height="7" rx="1.5"/><path d="M12.2 4.5h1.8a.5.5 0 0 1 .5.5v6a.5.5 0 0 1-.5.5h-1.8z" opacity="0.55"/></svg>`))
	svgActionMetaRecast     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><circle cx="8" cy="8" r="6.2" opacity="0.25"/><path d="M8 1.8A6.2 6.2 0 1 1 2.6 11.1L8 8Z"/></svg>`))
	svgActionMetaCost       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="2" y="3" width="12" height="2.4" rx="1"/><rect x="2" y="6.8" width="9.5" height="2.4" rx="1"/><rect x="2" y="10.6" width="6.5" height="2.4" rx="1"/></svg>`))
	svgActionMetaRange      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="2.8" y1="8" x2="13.2" y2="8"/><polyline points="5.5 5 2.5 8 5.5 11"/><polyline points="10.5 5 13.5 8 10.5 11"/></svg>`))
	svgActionMetaRadius     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><circle cx="8" cy="8" r="5.5" opacity="0.22"/><circle cx="8" cy="8" r="2.6"/></svg>`))
	svgActionIconFallback   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polygon points="13 2 4 14 11 14 11 22 20 10 13 10 13 2"/></svg>`))
)

// ActionSheetImageSlice 表示切分后的单页技能图片及其覆盖的条目区间。
type ActionSheetImageSlice struct {
	Index     int
	Total     int
	Width     int
	Height    int
	ItemStart int // 含，全局扁平条目起始下标
	ItemEnd   int // 不含，全局扁平条目结束下标
	ItemCount int
	PNG       []byte
}

// ActionSheetImageBundle 包含完整长图与满足大小上限和条目完整性原则的多张均匀切分图片。
type ActionSheetImageBundle struct {
	FullPNG    []byte
	FullWidth  int
	FullHeight int
	Slices     []ActionSheetImageSlice
}

// ActionCompactImageResult 保存仅包含图标与名称的精简网格技能图结果。
type ActionCompactImageResult struct {
	PNG       []byte
	Width     int
	Height    int
	ItemCount int
}

type flatActionRow struct {
	sectionIdx int
	row        ActionSheetRow
	img        *image.RGBA
	heightPx   int
}

type pageSliceRange struct {
	start int
	end   int
}

type renderedActionAssets struct {
	svc         *ActionService
	doc         *ActionSheetDocument
	icons       map[int]*ui.Bitmap
	noticeImg   *image.RGBA
	secHeaders  [][2]*image.RGBA // [sectionIdx][0=首出, 1=续页]
	items       []flatActionRow
	scalePx     int
	dividerPx   int
	sectionGap  int
	fontFamily  string
	bcpLang     string
	blockRender *blockRenderer
}

type builtActionPage struct {
	idx    int
	rgba   *image.RGBA
	png    []byte
	height int
	width  int
}

// RenderActionSheetImages 将职业技能表文档同时渲染为完整长图与多张均匀切分图（每张严格不超过 4 MB 且不切断任何技能）。
func RenderActionSheetImages(
	ctx context.Context,
	doc *ActionSheetDocument,
	opts ActionExportOptions,
	loadIcon func(iconID int) (*image.RGBA, error),
) (*ActionSheetImageBundle, error) {
	svc := &ActionService{iconLoader: loadIcon}
	bundle, _, err := svc.renderActionImagesWithProgress(ctx, doc, opts, nil)
	return bundle, err
}

// RenderActionCompactImage 将职业技能表文档渲染为仅含图标与名称的紧凑四列网格长图。
func RenderActionCompactImage(
	ctx context.Context,
	doc *ActionSheetDocument,
	loadIcon func(iconID int) (*image.RGBA, error),
) (*ActionCompactImageResult, error) {
	svc := &ActionService{iconLoader: loadIcon}
	return svc.renderActionCompactImageWithProgress(ctx, doc, nil, nil, nil)
}

func (s *ActionService) loadActionIconRGBA(iconID int) (*image.RGBA, error) {
	if iconID <= 0 {
		return nil, nil
	}
	if s.iconLoader != nil {
		return s.iconLoader(iconID)
	}
	if s.gameSvc == nil {
		return nil, nil
	}
	return s.gameSvc.GetIconImage(iconID, false)
}

func (s *ActionService) renderActionImagesWithProgress(
	ctx context.Context,
	doc *ActionSheetDocument,
	opts ActionExportOptions,
	onUpdate func(ActionExportProgress),
) (*ActionSheetImageBundle, map[int]*ui.Bitmap, error) {
	if doc == nil || doc.TotalItems == 0 {
		return nil, nil, fmt.Errorf("无可用职业技能数据")
	}
	maxSliceBytes := opts.MaxSliceBytes
	if maxSliceBytes <= 0 {
		maxSliceBytes = DefaultMaxActionSliceBytes
	}
	targetHeightDIP := opts.TargetPageHeightDIP
	if targetHeightDIP <= 0 {
		targetHeightDIP = DefaultActionPageHeightDIP
	}

	// 1. 并发预解码去重后的全部技能、特性与职业图标
	if onUpdate != nil {
		s.updateProgress(func(p *ActionExportProgress) {
			p.Percent = 12
			p.Stage = i18n.T(doc.Lang, "actions_export.stage_icons")
		}, onUpdate)
	}
	iconMap, err := s.preloadDocumentIcons(ctx, doc)
	if err != nil {
		return nil, nil, err
	}

	// 2. 初始化单个 headless 渲染器，逐块渲染横幅、分组表头与每一条完整技能/特性行
	if onUpdate != nil {
		s.updateProgress(func(p *ActionExportProgress) {
			p.Percent = 22
			p.Stage = i18n.T(doc.Lang, "actions_export.stage_render")
		}, onUpdate)
	}

	fontFamily := actionImgFontZH
	if doc.Lang == i18n.LangJA {
		fontFamily = actionImgFontJA
	}
	assets := &renderedActionAssets{
		svc:        s,
		doc:        doc,
		icons:      iconMap,
		secHeaders: make([][2]*image.RGBA, len(doc.Sections)),
		scalePx:    int(actionImgScale),
		dividerPx:  actionImgDividerDIP * int(actionImgScale),
		sectionGap: actionImgSecGapDIP * int(actionImgScale),
		fontFamily: fontFamily,
		bcpLang:    i18n.BCP47Tag(doc.Lang),
	}
	blockRender, brErr := newBlockRenderer(ctx, assets.bcpLang, opts.RunOnUI)
	if brErr != nil {
		return nil, nil, brErr
	}
	assets.blockRender = blockRender

	if doc.PvPHasteNotice != "" {
		assets.noticeImg = assets.renderNoticeBlock(doc.PvPHasteNotice)
	}
	for sIdx, sec := range doc.Sections {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		assets.secHeaders[sIdx][0] = assets.renderSectionHeaderBlock(sec, false)
		assets.secHeaders[sIdx][1] = assets.renderSectionHeaderBlock(sec, true)
	}

	assets.items = make([]flatActionRow, 0, doc.TotalItems)
	rendered := 0
	for sIdx, sec := range doc.Sections {
		for _, row := range sec.Rows {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			var img *image.RGBA
			if sec.IsTrait {
				img = assets.renderTraitRowBlock(row)
			} else {
				img = assets.renderActionRowBlock(row)
			}
			assets.items = append(assets.items, flatActionRow{
				sectionIdx: sIdx,
				row:        row,
				img:        img,
				heightPx:   img.Bounds().Dy(),
			})
			rendered++
			if onUpdate != nil && (rendered == doc.TotalItems || rendered%6 == 0) {
				pct := 22 + (rendered*40)/max(doc.TotalItems, 1)
				itemName := row.Name
				s.updateProgress(func(p *ActionExportProgress) {
					p.Percent = pct
					p.CurrentItem = itemName
				}, onUpdate)
			}
		}
	}

	// 3. 拼装并编码完整版长图
	if onUpdate != nil {
		s.updateProgress(func(p *ActionExportProgress) {
			p.Percent = 66
			p.Stage = i18n.T(doc.Lang, "actions_export.stage_slice")
			p.CurrentItem = ActionFullImageFileName(DefaultActionExportBaseName(doc.Job, doc.Mode), doc.Lang)
		}, onUpdate)
	}

	fullBanner := assets.renderBannerBlock(i18n.Tf(doc.Lang, "actions_export.full_badge", "count", strconv.Itoa(doc.TotalItems)))
	fullFooter := assets.renderFooterBlock(i18n.Tf(doc.Lang, "actions_export.full_badge", "count", strconv.Itoa(doc.TotalItems)))
	fullRGBA := assets.stitchPageRGBA(0, len(assets.items), fullBanner, fullFooter)
	fullPNG, err := encodePNGWithLevel(fullRGBA, png.DefaultCompression)
	if err != nil {
		return nil, nil, err
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	// 4. 计算均衡切分方案，并在编码后闭环校验每张切片严格 <= maxSliceBytes
	slices, err := assets.buildBalancedSlices(ctx, len(fullPNG), fullRGBA.Bounds().Dy(), maxSliceBytes, targetHeightDIP, onUpdate)
	if err != nil {
		return nil, nil, err
	}

	return &ActionSheetImageBundle{
		FullPNG:    fullPNG,
		FullWidth:  fullRGBA.Bounds().Dx(),
		FullHeight: fullRGBA.Bounds().Dy(),
		Slices:     slices,
	}, iconMap, nil
}

func (s *ActionService) renderActionCompactImageWithProgress(
	ctx context.Context,
	doc *ActionSheetDocument,
	preloadedIcons map[int]*ui.Bitmap,
	runOnUI func(ctx context.Context, fn func()) bool,
	onUpdate func(ActionExportProgress),
) (*ActionCompactImageResult, error) {
	if doc == nil || doc.TotalItems == 0 {
		return nil, fmt.Errorf("无可用职业技能数据")
	}

	iconMap := preloadedIcons
	if iconMap == nil {
		if onUpdate != nil {
			s.updateProgress(func(p *ActionExportProgress) {
				p.Percent = 18
				p.Stage = i18n.T(doc.Lang, "actions_export.stage_icons")
			}, onUpdate)
		}
		var err error
		iconMap, err = s.preloadDocumentIcons(ctx, doc)
		if err != nil {
			return nil, err
		}
	}

	if onUpdate != nil {
		s.updateProgress(func(p *ActionExportProgress) {
			p.Percent = 38
			p.Stage = i18n.T(doc.Lang, "actions_export.stage_render")
		}, onUpdate)
	}

	fontFamily := actionImgFontZH
	if doc.Lang == i18n.LangJA {
		fontFamily = actionImgFontJA
	}
	assets := &renderedActionAssets{
		svc:        s,
		doc:        doc,
		icons:      iconMap,
		scalePx:    int(actionImgScale),
		fontFamily: fontFamily,
		bcpLang:    i18n.BCP47Tag(doc.Lang),
	}
	blockRender, brErr := newBlockRenderer(ctx, assets.bcpLang, runOnUI)
	if brErr != nil {
		return nil, brErr
	}
	assets.blockRender = blockRender

	badge := i18n.Tf(doc.Lang, "actions_export.compact_badge", "count", strconv.Itoa(doc.TotalItems))
	banner := assets.renderBannerBlock(badge)
	footer := assets.renderFooterBlock(badge)

	type compactOp struct {
		img *image.RGBA
		gap int
	}
	var ops []compactOp
	ops = append(ops, compactOp{img: banner})
	totalH := banner.Bounds().Dy()

	if doc.PvPHasteNotice != "" {
		notice := assets.renderNoticeBlock(doc.PvPHasteNotice)
		ops = append(ops, compactOp{img: notice})
		totalH += notice.Bounds().Dy()
	}

	secGapPx := compactImgSecGapDIP * assets.scalePx
	rendered := 0
	for sIdx, sec := range doc.Sections {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if sIdx > 0 {
			ops = append(ops, compactOp{gap: secGapPx})
			totalH += secGapPx
		}
		hdr := assets.renderCompactSectionHeaderBlock(sec)
		ops = append(ops, compactOp{img: hdr})
		totalH += hdr.Bounds().Dy()

		for start := 0; start < len(sec.Rows); start += compactGridCols {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			end := min(start+compactGridCols, len(sec.Rows))
			gridRow := assets.renderCompactGridRowBlock(sec.Rows[start:end])
			ops = append(ops, compactOp{img: gridRow})
			totalH += gridRow.Bounds().Dy()
			rendered += end - start
			if onUpdate != nil {
				pct := 38 + (rendered*42)/max(doc.TotalItems, 1)
				lastName := sec.Rows[end-1].Name
				s.updateProgress(func(p *ActionExportProgress) {
					p.Percent = pct
					p.CurrentItem = lastName
				}, onUpdate)
			}
		}
	}

	bottomPadPx := compactImgBottomPadDIP * assets.scalePx
	ops = append(ops, compactOp{gap: bottomPadPx})
	totalH += bottomPadPx
	ops = append(ops, compactOp{img: footer})
	totalH += footer.Bounds().Dy()

	w := banner.Bounds().Dx()
	out := image.NewRGBA(image.Rect(0, 0, w, totalH))
	y := 0
	borderW := assets.scalePx
	for idx, op := range ops {
		if op.img != nil {
			copyRGBAStrips(out, y, op.img)
			if idx > 0 {
				drawVerticalBorders(out, y, op.img.Bounds().Dy(), borderW, rgbaOuterBorder)
			}
			y += op.img.Bounds().Dy()
		} else if op.gap > 0 {
			fillParchmentRows(out, y, op.gap, rgbaParchment)
			drawVerticalBorders(out, y, op.gap, borderW, rgbaOuterBorder)
			y += op.gap
		}
	}
	if totalH >= borderW {
		fillHorizontalBand(out, totalH-borderW, borderW, 0, w, rgbaOuterBorder)
	}

	if onUpdate != nil {
		s.updateProgress(func(p *ActionExportProgress) {
			p.Percent = 85
			p.Stage = i18n.T(doc.Lang, "actions_export.stage_slice")
			p.CurrentItem = ActionCompactImageFileName(DefaultActionExportBaseName(doc.Job, doc.Mode), doc.Lang)
		}, onUpdate)
	}

	pngData, err := encodePNGWithLevel(out, png.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if len(pngData) > DefaultMaxActionSliceBytes {
		if best, bErr := encodePNGWithLevel(out, png.BestCompression); bErr == nil {
			pngData = best
		}
	}

	return &ActionCompactImageResult{
		PNG:       pngData,
		Width:     w,
		Height:    totalH,
		ItemCount: doc.TotalItems,
	}, nil
}

func (s *ActionService) preloadDocumentIcons(ctx context.Context, doc *ActionSheetDocument) (map[int]*ui.Bitmap, error) {
	seen := make(map[int]bool)
	var ids []int
	addID := func(id int) {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	addID(doc.Job.IconID)
	for _, sec := range doc.Sections {
		for _, r := range sec.Rows {
			addID(r.IconID)
			addID(r.ClassJobIconID)
		}
	}

	out := make(map[int]*ui.Bitmap, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	workers := min(len(ids), max(2, runtime.NumCPU()))
	jobCh := make(chan int, len(ids))
	for _, id := range ids {
		jobCh <- id
	}
	close(jobCh)

	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for id := range jobCh {
				if ctx.Err() != nil {
					return
				}
				img, err := s.loadActionIconRGBA(id)
				if err == nil && img != nil {
					bmp := ui.NewBitmap(img)
					mu.Lock()
					out[id] = bmp
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, nil
}

type blockRenderer struct {
	ctx      context.Context
	runOnUI  func(ctx context.Context, fn func()) bool
	tt       *ui.Tester
	w        int
	h        int
	seq      int
	seqSig   *ui.Signal[int]
	bgSig    *ui.Signal[style.Color]
	curBuild func()
	colEl    ui.Element
}

func execOnUI(ctx context.Context, runOnUI func(context.Context, func()) bool, fn func()) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if runOnUI != nil {
		return runOnUI(ctx, fn)
	}
	fn()
	return true
}

func newBlockRenderer(ctx context.Context, bcpLang string, runOnUI func(context.Context, func()) bool) (*blockRenderer, error) {
	r := &blockRenderer{
		ctx:     ctx,
		runOnUI: runOnUI,
		w:       actionImgWidthDIP,
		h:       480,
	}
	ok := execOnUI(ctx, runOnUI, func() {
		r.seqSig = ui.NewSignal(0)
		r.bgSig = ui.NewSignal(colImgParchment)
		r.tt = ui.NewTester(func() {
			c := ui.Current()
			c.Root().Style(style.Background(r.bgSig))
			ui.DynamicOn(r.seqSig.Get, func(seq int) {
				if r.curBuild == nil {
					return
				}
				col := ui.Column().Key(fmt.Sprintf("exp-blk-%d", seq)).
					Label("__exp_block__").
					Ref(&r.colEl).
					Style(style.Width(float32(r.w)), style.NoShrink(true))
				col.Children(func() {
					r.curBuild()
				})
			})
		}, float32(r.w), float32(r.h))
		r.tt.SetScale(actionImgScale)
		if bcpLang != "" {
			r.tt.SetLocale(bcpLang)
		}
	})
	if !ok {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, context.Canceled
	}
	return r, nil
}

// renderBlock 复用单个 headless Tester 与字形图集，动态测量并无裁切地光栅化单个排版区块。
func (r *blockRenderer) renderBlock(bg style.Color, build func()) *image.RGBA {
	var dst *image.RGBA
	ok := execOnUI(r.ctx, r.runOnUI, func() {
		r.seq++
		r.colEl = ui.Element{}
		r.curBuild = build
		r.bgSig.Set(bg)
		r.seqSig.Set(r.seq)
		r.tt.Frame()

		measuredH := r.colEl.Bounds().H
		if rect, ok := r.tt.Find("__exp_block__"); ok && rect.H > measuredH {
			measuredH = rect.H
		}
		needH := int(math.Ceil(float64(measuredH))) + 8
		if needH > r.h {
			r.h = needH
			r.tt.Resize(float32(r.w), float32(r.h))
			if r.colEl.Bounds().H > measuredH {
				measuredH = r.colEl.Bounds().H
			}
			if rect, ok := r.tt.Find("__exp_block__"); ok && rect.H > measuredH {
				measuredH = rect.H
			}
		}
		if measuredH <= 0 {
			measuredH = 1
		}

		src := r.tt.Image()
		cropW := min(src.Bounds().Dx(), int(float32(r.w)*actionImgScale))
		cropH := min(src.Bounds().Dy(), max(1, int(math.Ceil(float64(measuredH*actionImgScale)))))
		dst = image.NewRGBA(image.Rect(0, 0, cropW, cropH))
		for y := 0; y < cropH; y++ {
			sOff := src.PixOffset(0, y)
			dOff := dst.PixOffset(0, y)
			copy(dst.Pix[dOff:dOff+cropW*4], src.Pix[sOff:sOff+cropW*4])
		}
	})
	if !ok || dst == nil {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	return dst
}

func (a *renderedActionAssets) renderBannerBlock(rightBadge string) *image.RGBA {
	doc := a.doc
	title := fmt.Sprintf("%s · %s", doc.Job.NameCn, doc.SheetTitle)
	if doc.Job.Abbreviation != "" {
		title = fmt.Sprintf("%s (%s) · %s", doc.Job.NameCn, doc.Job.Abbreviation, doc.SheetTitle)
	}
	sub := ""
	if doc.Mode == ActionExportPvP {
		sub = "PvP"
	} else {
		sub = "PvE"
	}
	if doc.GameVersion != "" {
		sub += " · v" + doc.GameVersion
	}

	return a.blockRender.renderBlock(colImgBannerBg, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(14, actionImgPadXDIP), style.Gap(12), style.Background(colImgBannerBg), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				if bmp := a.icons[doc.Job.IconID]; bmp != nil {
					ui.Box().Style(style.Width(36), style.Height(36), style.Radius(6), style.Background(colImgWhite.Alpha(0.14)), style.BorderWidth(1), style.BorderColor(colImgWhite.Alpha(0.28)), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
						ui.Image(bmp).Fit(ui.Contain).Style(style.Width(32), style.Height(32))
					})
				}
				ui.Column().Style(style.Gap(2), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
					ui.Text(title).Style(style.Font(a.fontFamily), style.FontSize(18), style.FontWeight(700), style.TextColor(colImgWhite))
					if sub != "" {
						ui.Text(sub).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(colImgWhite.Alpha(0.78)))
					}
				})
			})
			if rightBadge != "" {
				ui.Box().Style(style.Padding(5, 11), style.Radius(999), style.Background(colImgWhite.Alpha(0.16)), style.BorderWidth(1), style.BorderColor(colImgWhite.Alpha(0.28)), style.NoShrink(true)).Children(func() {
					ui.Text(rightBadge).Style(style.Font(a.fontFamily), style.FontSize(12), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(colImgWhite), style.SingleLine(true))
				})
			}
		})
	})
}

func (a *renderedActionAssets) renderNoticeBlock(notice string) *image.RGBA {
	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, actionImgPadXDIP, 2, actionImgPadXDIP), style.Background(colImgParchment)).Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Padding(9, 12), style.Radius(6), style.Background(colImgNoticeBg), style.BorderWidth(1), style.BorderColor(colImgNoticeBorder)).Children(func() {
				ui.Text(notice).Style(style.Font(a.fontFamily), style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(colImgSectionTitle))
			})
		})
	})
}

func (a *renderedActionAssets) renderSectionHeaderBlock(sec ActionSheetSection, continued bool) *image.RGBA {
	title := sec.Title
	if continued {
		title += i18n.T(a.doc.Lang, "actions_export.continued_suffix")
	}
	leftColTitle := i18n.T(a.doc.Lang, "actions_export.col_action_name")
	if sec.IsTrait {
		leftColTitle = i18n.T(a.doc.Lang, "actions_export.col_trait_name")
	}
	rightColTitle := i18n.T(a.doc.Lang, "actions_export.col_effect")
	countText := i18n.Tf(a.doc.Lang, "common.items_count", "count", strconv.Itoa(len(sec.Rows)))

	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(14, actionImgPadXDIP, 6, actionImgPadXDIP), style.Gap(8), style.Background(colImgParchment)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Baseline)).Children(func() {
				ui.Text(title).Style(style.Font(a.fontFamily), style.FontSize(17), style.FontWeight(700), style.TextColor(colImgSectionTitle))
				ui.Text(countText).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(colImgTextMuted), style.SingleLine(true))
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(actionImgColGapDIP)).Children(func() {
				ui.Box().Style(style.Width(actionImgLeftColDIP), style.Height(30), style.Radius(6), style.Background(colImgColHeaderBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(leftColTitle).Style(style.Font(a.fontFamily), style.FontSize(13), style.FontWeight(600), style.TextColor(colImgWhite), style.SingleLine(true))
				})
				ui.Box().Style(style.Width(actionImgRightColW), style.Height(30), style.Radius(6), style.Background(colImgColHeaderBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(rightColTitle).Style(style.Font(a.fontFamily), style.FontSize(13), style.FontWeight(600), style.TextColor(colImgWhite), style.SingleLine(true))
				})
			})
		})
	})
}

func (a *renderedActionAssets) renderCompactSectionHeaderBlock(sec ActionSheetSection) *image.RGBA {
	countText := i18n.Tf(a.doc.Lang, "common.items_count", "count", strconv.Itoa(len(sec.Rows)))
	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, actionImgPadXDIP, 6, actionImgPadXDIP), style.Background(colImgParchment)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 5, 0), style.BorderColor(colImgCompactSecRule), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(3), style.Height(15), style.Radius(2), style.Background(colImgSectionTitle), style.NoShrink(true))
					ui.Text(sec.Title).Style(style.Font(a.fontFamily), style.FontSize(15.5), style.FontWeight(700), style.TextColor(colImgSectionTitle))
				})
				ui.Text(countText).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(colImgTextMuted), style.SingleLine(true))
			})
		})
	})
}

func (a *renderedActionAssets) renderCompactGridRowBlock(rows []ActionSheetRow) *image.RGBA {
	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(4, actionImgPadXDIP), style.Gap(compactGridGapDIP), style.Background(colImgParchment), style.Align(style.Stretch)).Children(func() {
			for i, row := range rows {
				ui.Row().Key(fmt.Sprintf("cg-card-%d", i)).
					Style(style.Width(compactCardWidthDIP), style.NoShrink(true), style.Padding(6, 8), style.Gap(8), style.Radius(6), style.Background(colImgCompactCardBg), style.BorderWidth(1), style.BorderColor(colImgCompactCardBorder), style.Align(style.Center)).Children(func() {
					a.drawExportGameIcon(row.IconID, 38, 5)
					ui.Text(row.Name).Style(style.Font(a.fontFamily), style.FontSize(13), style.FontWeight(600), style.LineHeight(1.3), style.TextColor(colImgTextMain), style.Grow(1), style.Shrink(1))
				})
			}
			for pad := len(rows); pad < compactGridCols; pad++ {
				ui.Box().Key(fmt.Sprintf("cg-pad-%d", pad)).Style(style.Width(compactCardWidthDIP), style.NoShrink(true))
			}
		})
	})
}

func (a *renderedActionAssets) renderActionRowBlock(row ActionSheetRow) *image.RGBA {
	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(12, actionImgPadXDIP), style.Gap(actionImgColGapDIP), style.Background(colImgParchment), style.Align(style.Start)).Children(func() {
			// 左列：图标 + 技能名 + 标签 + 等级/分类/咏唱/复唱/消耗/距离/范围
			ui.Column().Style(style.Width(actionImgLeftColDIP), style.NoShrink(true), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
					a.drawExportGameIcon(row.IconID, 44, 6)
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						ui.Text(row.Name).Style(style.Font(a.fontFamily), style.FontSize(15), style.FontWeight(700), style.LineHeight(1.3), style.TextColor(colImgTextMain))
						if row.IsDerived || row.IsSpecialist || row.AozNumber > 0 {
							ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
								if row.IsDerived {
									a.drawExportPill(i18n.T(a.doc.Lang, "actions.badge_derived"))
								}
								if row.IsSpecialist {
									a.drawExportPill(i18n.T(a.doc.Lang, "actions.badge_specialist"))
								}
								if row.AozNumber > 0 {
									aozLbl := fmt.Sprintf("#%03d", row.AozNumber)
									if row.AozRank > 0 {
										aozLbl += " · " + i18n.Tf(a.doc.Lang, "common.stars", "stars", strconv.Itoa(row.AozRank))
									}
									a.drawExportPill(aozLbl)
								}
							})
						}
					})
				})

				// 元数据明细行
				ui.Column().Style(style.Width(style.Fill), style.Gap(3), style.Padding(0, 0, 0, 2)).Children(func() {
					if row.Level > 0 || row.ClassJobIconID > 0 {
						ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
							if bmp := a.icons[row.ClassJobIconID]; bmp != nil {
								ui.Box().Style(style.Width(16), style.Height(16), style.Radius(3), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
									ui.Image(bmp).Fit(ui.Contain).Style(style.Width(16), style.Height(16))
								})
							}
							if row.Level > 0 {
								ui.Textf("Lv.%d", row.Level).Style(style.Font(a.fontFamily), style.FontSize(12.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(colImgTextMain), style.SingleLine(true))
							}
							if row.CategoryName != "" {
								ui.Text(row.CategoryName).Style(style.Font(a.fontFamily), style.FontSize(12), style.TextColor(colImgTextSub), style.SingleLine(true))
							}
						})
					} else if row.CategoryName != "" {
						ui.Text(row.CategoryName).Style(style.Font(a.fontFamily), style.FontSize(12.5), style.FontWeight(500), style.TextColor(colImgTextSub), style.SingleLine(true))
					}

					if row.Source != "craft" {
						a.drawMetaIconLine(svgActionMetaCast, colImgMetaCast, i18n.T(a.doc.Lang, "actions_export.meta_cast"), row.CastText)
						recastVal := row.RecastText
						if row.ChargesText != "" {
							recastVal += " · " + row.ChargesText
						}
						a.drawMetaIconLine(svgActionMetaRecast, colImgMetaRecast, i18n.T(a.doc.Lang, "actions_export.meta_recast"), recastVal)
						a.drawMetaIconLine(svgActionMetaCost, colImgMetaCost, i18n.T(a.doc.Lang, "actions_export.meta_cost"), row.CostText)
						a.drawMetaIconLine(svgActionMetaRange, colImgMetaRange, i18n.T(a.doc.Lang, "actions_export.meta_range"), row.RangeText)
						a.drawMetaIconLine(svgActionMetaRadius, colImgMetaRadius, i18n.T(a.doc.Lang, "actions_export.meta_radius"), row.RadiusText)
					} else {
						a.drawMetaIconLine(svgActionMetaCost, colImgMetaCost, i18n.T(a.doc.Lang, "actions_export.meta_cost"), row.CostText)
					}
				})
			})

			// 右列：完整技能效果说明与关联/习得脚注
			ui.Column().Style(style.Width(actionImgRightColW), style.NoShrink(true), style.Gap(6)).Children(func() {
				desc := row.Description
				if desc == "" {
					desc = "-"
				}
				ui.Text(desc).Style(style.Font(a.fontFamily), style.FontSize(13.5), style.LineHeight(1.62), style.FontFeatures("tnum"), style.TextColor(colImgTextBody))
				if row.RelationsText != "" {
					ui.Text(row.RelationsText).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.LineHeight(1.45), style.TextColor(colImgTextMuted))
				}
				if row.AozLore != "" {
					ui.Text(row.AozLore).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.LineHeight(1.45), style.TextColor(colImgTextMuted))
				}
			})
		})
	})
}

func (a *renderedActionAssets) renderTraitRowBlock(row ActionSheetRow) *image.RGBA {
	return a.blockRender.renderBlock(colImgParchment, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(12, actionImgPadXDIP), style.Gap(actionImgColGapDIP), style.Background(colImgParchment), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Width(actionImgLeftColDIP), style.NoShrink(true), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
					a.drawExportGameIcon(row.IconID, 40, 6)
					ui.Text(row.Name).Style(style.Font(a.fontFamily), style.FontSize(14.5), style.FontWeight(700), style.LineHeight(1.3), style.TextColor(colImgTextMain), style.Grow(1), style.Shrink(1))
				})
				if row.Level > 0 || row.ClassJobIconID > 0 {
					ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Padding(0, 0, 0, 2)).Children(func() {
						if bmp := a.icons[row.ClassJobIconID]; bmp != nil {
							ui.Box().Style(style.Width(16), style.Height(16), style.Radius(3), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
								ui.Image(bmp).Fit(ui.Contain).Style(style.Width(16), style.Height(16))
							})
						}
						if row.Level > 0 {
							ui.Textf("Lv.%d", row.Level).Style(style.Font(a.fontFamily), style.FontSize(12.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(colImgTextMain), style.SingleLine(true))
						}
					})
				}
			})

			ui.Column().Style(style.Width(actionImgRightColW), style.NoShrink(true), style.Gap(6)).Children(func() {
				desc := row.Description
				if desc == "" {
					desc = "-"
				}
				ui.Text(desc).Style(style.Font(a.fontFamily), style.FontSize(13.5), style.LineHeight(1.62), style.FontFeatures("tnum"), style.TextColor(colImgTextBody))
				if row.RelationsText != "" {
					ui.Text(row.RelationsText).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.LineHeight(1.45), style.TextColor(colImgTextMuted))
				}
			})
		})
	})
}

func (a *renderedActionAssets) renderFooterBlock(rightText string) *image.RGBA {
	leftText := "XIV Data Viewer"
	if a.doc.GameVersion != "" {
		leftText += " · v" + a.doc.GameVersion
	}
	return a.blockRender.renderBlock(colImgFooterBg, func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(9, actionImgPadXDIP), style.Background(colImgFooterBg), style.BorderColor(colImgOuterBorder), style.Justify(style.SpaceBetween), style.Align(style.Center), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Text(leftText).Style(style.Font(a.fontFamily), style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(colImgTextMuted), style.SingleLine(true))
			ui.Text(rightText).Style(style.Font(a.fontFamily), style.FontSize(11), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(colImgTextSub), style.SingleLine(true))
		})
	})
}

func (a *renderedActionAssets) drawExportGameIcon(iconID int, size, radius float32) {
	bmp := a.icons[iconID]
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(radius), style.Background(colImgIconFallbackBg), style.BorderWidth(1), style.BorderColor(colImgIconBorder), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center))
	if bmp != nil {
		box.Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(style.Width(size-2), style.Height(size-2))
		})
	} else {
		box.Children(func() {
			ui.Icon(svgActionIconFallback).Style(style.Width(size*0.45), style.Height(size*0.45), style.TextColor(colImgTextMuted))
		})
	}
}

func (a *renderedActionAssets) drawExportPill(label string) {
	ui.Box().Style(style.Padding(1, 6), style.Radius(4), style.Background(colImgPillBg), style.BorderWidth(1), style.BorderColor(colImgPillBorder)).Children(func() {
		ui.Text(label).Style(style.Font(a.fontFamily), style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(colImgTextSub), style.SingleLine(true))
	})
}

func (a *renderedActionAssets) drawMetaIconLine(ico *ui.SVG, icoCol style.Color, label, val string) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Align(style.Center)).Children(func() {
		ui.Icon(ico).Style(style.Width(12.5), style.Height(12.5), style.TextColor(icoCol), style.NoShrink(true))
		ui.Text(label).Style(style.Font(a.fontFamily), style.FontSize(11.5), style.TextColor(colImgTextMuted), style.SingleLine(true), style.NoShrink(true))
		ui.Text(val).Style(style.Font(a.fontFamily), style.FontSize(12), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(colImgTextMain), style.Grow(1), style.Shrink(1))
	})
}

// stitchPageRGBA 将指定区间 [start, end) 的完整条目块与页眉页脚零锯齿拼接为整张 RGBA 画布。
func (a *renderedActionAssets) stitchPageRGBA(start, end int, banner, footer *image.RGBA) *image.RGBA {
	w := banner.Bounds().Dx()
	totalH := banner.Bounds().Dy()
	if start == 0 && a.noticeImg != nil {
		totalH += a.noticeImg.Bounds().Dy()
	}

	type paintOp struct {
		kind int // 0=image, 1=divider, 2=parchmentGap
		img  *image.RGBA
		h    int
	}
	ops := make([]paintOp, 0, (end-start)*2+8)
	ops = append(ops, paintOp{kind: 0, img: banner, h: banner.Bounds().Dy()})
	if start == 0 && a.noticeImg != nil {
		ops = append(ops, paintOp{kind: 0, img: a.noticeImg, h: a.noticeImg.Bounds().Dy()})
	}

	for i := start; i < end; i++ {
		it := a.items[i]
		if i == start {
			cont := start > 0 && a.items[start].sectionIdx == a.items[start-1].sectionIdx
			hdr := a.secHeaders[it.sectionIdx][boolIdx(cont)]
			ops = append(ops, paintOp{kind: 0, img: hdr, h: hdr.Bounds().Dy()})
			totalH += hdr.Bounds().Dy()
		} else if it.sectionIdx != a.items[i-1].sectionIdx {
			ops = append(ops, paintOp{kind: 2, h: a.sectionGap})
			totalH += a.sectionGap
			hdr := a.secHeaders[it.sectionIdx][0]
			ops = append(ops, paintOp{kind: 0, img: hdr, h: hdr.Bounds().Dy()})
			totalH += hdr.Bounds().Dy()
		} else {
			ops = append(ops, paintOp{kind: 1, h: a.dividerPx})
			totalH += a.dividerPx
		}
		ops = append(ops, paintOp{kind: 0, img: it.img, h: it.heightPx})
		totalH += it.heightPx
	}

	if footer != nil {
		ops = append(ops, paintOp{kind: 0, img: footer, h: footer.Bounds().Dy()})
		totalH += footer.Bounds().Dy()
	}

	out := image.NewRGBA(image.Rect(0, 0, w, totalH))
	y := 0
	padPx := actionImgPadXDIP * a.scalePx
	borderW := a.scalePx

	for opIdx, op := range ops {
		switch op.kind {
		case 0:
			copyRGBAStrips(out, y, op.img)
			// 非横幅块两侧补齐连续 1-DIP 边框，避免横跨切分点断线
			if opIdx > 0 {
				drawVerticalBorders(out, y, op.h, borderW, rgbaOuterBorder)
			}
		case 1:
			fillParchmentRows(out, y, op.h, rgbaParchment)
			fillHorizontalBand(out, y, op.h, padPx, w-padPx, rgbaDivider)
			drawVerticalBorders(out, y, op.h, borderW, rgbaOuterBorder)
		case 2:
			fillParchmentRows(out, y, op.h, rgbaParchment)
			drawVerticalBorders(out, y, op.h, borderW, rgbaOuterBorder)
		}
		y += op.h
	}
	// 底部封边
	if totalH >= borderW {
		fillHorizontalBand(out, totalH-borderW, borderW, 0, w, rgbaOuterBorder)
	}
	return out
}

func boolIdx(b bool) int {
	if b {
		return 1
	}
	return 0
}

func copyRGBAStrips(dst *image.RGBA, dstY int, src *image.RGBA) {
	w := min(dst.Bounds().Dx(), src.Bounds().Dx())
	h := src.Bounds().Dy()
	rowBytes := w * 4
	for y := 0; y < h; y++ {
		sOff := src.PixOffset(0, y)
		dOff := dst.PixOffset(0, dstY+y)
		copy(dst.Pix[dOff:dOff+rowBytes], src.Pix[sOff:sOff+rowBytes])
	}
}

func fillParchmentRows(dst *image.RGBA, startY, h int, col color.RGBA) {
	fillHorizontalBand(dst, startY, h, 0, dst.Bounds().Dx(), col)
}

func fillHorizontalBand(dst *image.RGBA, startY, h, x0, x1 int, col color.RGBA) {
	w := dst.Bounds().Dx()
	x0 = max(0, x0)
	x1 = min(w, x1)
	if x0 >= x1 || h <= 0 {
		return
	}
	for y := startY; y < startY+h; y++ {
		off := dst.PixOffset(x0, y)
		for x := x0; x < x1; x++ {
			dst.Pix[off] = col.R
			dst.Pix[off+1] = col.G
			dst.Pix[off+2] = col.B
			dst.Pix[off+3] = col.A
			off += 4
		}
	}
}

func drawVerticalBorders(dst *image.RGBA, startY, h, borderW int, col color.RGBA) {
	w := dst.Bounds().Dx()
	if w < borderW*2 {
		return
	}
	fillHorizontalBand(dst, startY, h, 0, borderW, col)
	fillHorizontalBand(dst, startY, h, w-borderW, w, col)
}

func (a *renderedActionAssets) buildBalancedSlices(
	ctx context.Context,
	fullPNGBytes int,
	fullHeightPx int,
	maxSliceBytes int,
	targetHeightDIP int,
	onUpdate func(ActionExportProgress),
) ([]ActionSheetImageSlice, error) {
	n := len(a.items)
	if n == 0 {
		return nil, fmt.Errorf("无可用条目")
	}

	targetPx := max(1200, targetHeightDIP*a.scalePx)
	kByHeight := max(1, int(math.Ceil(float64(fullHeightPx)/float64(targetPx))))
	kByBytes := max(1, int(math.Ceil(float64(fullPNGBytes)/(float64(maxSliceBytes)*0.84))))
	k := min(n, max(kByHeight, kByBytes))

	// 构建 O(1) 页面高度估算前缀数组
	bannerSampleH := a.renderBannerBlock("1 / 1").Bounds().Dy()
	footerSampleH := a.renderFooterBlock("1 / 1").Bounds().Dy()
	noticeH := 0
	if a.noticeImg != nil {
		noticeH = a.noticeImg.Bounds().Dy()
	}

	prefixEnd := make([]int, n+1)
	for i := 0; i < n; i++ {
		add := a.items[i].heightPx
		if i == 0 {
			add += a.secHeaders[a.items[0].sectionIdx][0].Bounds().Dy()
		} else if a.items[i].sectionIdx != a.items[i-1].sectionIdx {
			add += a.sectionGap + a.secHeaders[a.items[i].sectionIdx][0].Bounds().Dy()
		} else {
			add += a.dividerPx
		}
		prefixEnd[i+1] = prefixEnd[i] + add
	}

	pageHeightPx := func(l, r int) int {
		h := bannerSampleH + footerSampleH
		if l == 0 {
			h += noticeH + prefixEnd[r]
		} else if a.items[l].sectionIdx == a.items[l-1].sectionIdx {
			h += (prefixEnd[r] - prefixEnd[l] - a.dividerPx) + a.secHeaders[a.items[l].sectionIdx][1].Bounds().Dy()
		} else {
			h += prefixEnd[r] - prefixEnd[l] - a.sectionGap
		}
		return h
	}

	// 记录每个分区的起始/结束索引，用于避免在分组边缘留出孤立 1 条条目
	secStart := make([]int, len(a.doc.Sections))
	secEnd := make([]int, len(a.doc.Sections))
	for sIdx := range a.doc.Sections {
		secStart[sIdx] = -1
	}
	for i, it := range a.items {
		if secStart[it.sectionIdx] < 0 {
			secStart[it.sectionIdx] = i
		}
		secEnd[it.sectionIdx] = i + 1
	}

	planPages := func(numPages int) []pageSliceRange {
		if numPages <= 1 {
			return []pageSliceRange{{start: 0, end: n}}
		}
		if numPages >= n {
			res := make([]pageSliceRange, n)
			for i := 0; i < n; i++ {
				res[i] = pageSliceRange{start: i, end: i + 1}
			}
			return res
		}

		// 估算包含各页页眉页脚与续表头的理想单页高度
		totalEstimatedH := fullHeightPx + (numPages-1)*(bannerSampleH+footerSampleH+a.secHeaders[0][0].Bounds().Dy())
		idealH := float64(totalEstimatedH) / float64(numPages)

		const inf = 1e30
		dp := make([][]float64, numPages+1)
		prev := make([][]int, numPages+1)
		for p := 0; p <= numPages; p++ {
			dp[p] = make([]float64, n+1)
			prev[p] = make([]int, n+1)
			for i := 0; i <= n; i++ {
				dp[p][i] = inf
				prev[p][i] = -1
			}
		}
		dp[0][0] = 0

		for p := 1; p <= numPages; p++ {
			minEnd := p
			maxEnd := n - (numPages - p)
			for i := minEnd; i <= maxEnd; i++ {
				minStart := p - 1
				maxStart := i - 1
				for j := minStart; j <= maxStart; j++ {
					if dp[p-1][j] >= inf/2 {
						continue
					}
					h := float64(pageHeightPx(j, i))
					diff := h - idealH
					cost := diff * diff

					// 轻度倾向于完整保留分组，仅在高度近似时优先在分组边界切分
					if i < n && a.items[i].sectionIdx == a.items[i-1].sectionIdx {
						cost += (0.12 * idealH) * (0.12 * idealH)
						sIdx := a.items[i].sectionIdx
						secLen := secEnd[sIdx] - secStart[sIdx]
						if secLen >= 3 {
							// 避免在页尾留下孤立的分组第一项，或在下一页页首留下孤立的最后一项
							if i-secStart[sIdx] == 1 || secEnd[sIdx]-i == 1 {
								cost += (0.28 * idealH) * (0.28 * idealH)
							}
						}
					}

					cand := dp[p-1][j] + cost
					if cand < dp[p][i] {
						dp[p][i] = cand
						prev[p][i] = j
					}
				}
			}
		}

		ranges := make([]pageSliceRange, numPages)
		cur := n
		for p := numPages; p >= 1; p-- {
			st := prev[p][cur]
			if st < 0 {
				st = p - 1
			}
			ranges[p-1] = pageSliceRange{start: st, end: cur}
			cur = st
		}
		return ranges
	}

	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		ranges := planPages(k)
		totalPages := len(ranges)

		// 先按页码生成页眉页脚横幅与拼装画布（blockRenderer 在单协程中执行）
		built := make([]builtActionPage, totalPages)
		for idx, rg := range ranges {
			badge := i18n.Tf(a.doc.Lang, "actions_export.page_badge",
				"page", strconv.Itoa(idx+1),
				"total", strconv.Itoa(totalPages),
			)
			bn := a.renderBannerBlock(badge)
			ft := a.renderFooterBlock(badge)
			rgba := a.stitchPageRGBA(rg.start, rg.end, bn, ft)
			built[idx] = builtActionPage{
				idx:    idx,
				rgba:   rgba,
				width:  rgba.Bounds().Dx(),
				height: rgba.Bounds().Dy(),
			}
		}

		// 并发执行 PNG 编码
		if err := encodeBuiltPagesParallel(ctx, built, png.DefaultCompression, func(done, maxP int) {
			if onUpdate != nil && a.svc != nil {
				pct := 68 + (done*18)/max(maxP, 1)
				a.svc.updateProgress(func(p *ActionExportProgress) {
					p.Percent = min(pct, 86)
				}, onUpdate)
			}
		}); err != nil {
			return nil, err
		}

		maxBytes := 0
		for _, b := range built {
			if len(b.png) > maxBytes {
				maxBytes = len(b.png)
			}
		}

		// 若存在超限页面，优先使用最高无损压缩重试，避免无谓增加页数
		if maxBytes > maxSliceBytes {
			for idx := range built {
				if len(built[idx].png) > maxSliceBytes {
					if best, err := encodePNGWithLevel(built[idx].rgba, png.BestCompression); err == nil {
						built[idx].png = best
					}
				}
			}
			maxBytes = 0
			for _, b := range built {
				if len(b.png) > maxBytes {
					maxBytes = len(b.png)
				}
			}
		}

		if maxBytes <= maxSliceBytes {
			slices := make([]ActionSheetImageSlice, totalPages)
			for idx, b := range built {
				rg := ranges[idx]
				slices[idx] = ActionSheetImageSlice{
					Index:     idx + 1,
					Total:     totalPages,
					Width:     b.width,
					Height:    b.height,
					ItemStart: rg.start,
					ItemEnd:   rg.end,
					ItemCount: rg.end - rg.start,
					PNG:       b.png,
				}
			}
			return slices, nil
		}

		if k < n {
			nextK := max(k+1, int(math.Ceil(float64(k)*float64(maxBytes)/float64(maxSliceBytes)*1.06)))
			k = min(n, nextK)
			continue
		}

		// 极端兜底：单页仅包含 1 个技能仍超过体积上限时，等比缩放该页后再高压缩编码
		slices := make([]ActionSheetImageSlice, totalPages)
		for idx, b := range built {
			rg := ranges[idx]
			curRGBA := b.rgba
			curPNG := b.png
			for len(curPNG) > maxSliceBytes && curRGBA.Bounds().Dx() > 480 {
				scaledW := max(480, int(float64(curRGBA.Bounds().Dx())*0.85))
				scaledH := max(1, int(float64(curRGBA.Bounds().Dy())*float64(scaledW)/float64(curRGBA.Bounds().Dx())))
				curRGBA = downscaleRGBA(curRGBA, scaledW, scaledH)
				encoded, eErr := encodePNGWithLevel(curRGBA, png.BestCompression)
				if eErr != nil {
					return nil, eErr
				}
				curPNG = encoded
			}
			slices[idx] = ActionSheetImageSlice{
				Index:     idx + 1,
				Total:     totalPages,
				Width:     curRGBA.Bounds().Dx(),
				Height:    curRGBA.Bounds().Dy(),
				ItemStart: rg.start,
				ItemEnd:   rg.end,
				ItemCount: rg.end - rg.start,
				PNG:       curPNG,
			}
		}
		return slices, nil
	}
}

func encodeBuiltPagesParallel(
	ctx context.Context,
	pages []builtActionPage,
	level png.CompressionLevel,
	onStep func(done, total int),
) error {
	total := len(pages)
	if total == 0 {
		return nil
	}
	workers := min(total, max(2, min(4, runtime.NumCPU())))
	ch := make(chan int, total)
	for i := range pages {
		ch <- i
	}
	close(ch)

	var (
		mu       sync.Mutex
		doneCnt  int
		firstErr error
		wg       sync.WaitGroup
	)
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for idx := range ch {
				if ctx.Err() != nil {
					return
				}
				data, err := encodePNGWithLevel(pages[idx].rgba, level)
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				if err == nil {
					pages[idx].png = data
				}
				doneCnt++
				cur := doneCnt
				mu.Unlock()
				if onStep != nil {
					onStep(cur, total)
				}
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return firstErr
}

type actionPNGBufPool struct {
	pool sync.Pool
}

func (p *actionPNGBufPool) Get() *png.EncoderBuffer {
	if v := p.pool.Get(); v != nil {
		return v.(*png.EncoderBuffer)
	}
	return nil
}

func (p *actionPNGBufPool) Put(b *png.EncoderBuffer) {
	if b != nil {
		p.pool.Put(b)
	}
}

var sharedActionPNGBufPool actionPNGBufPool

func encodePNGWithLevel(img *image.RGBA, level png.CompressionLevel) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(len(img.Pix) / 4)
	enc := png.Encoder{
		CompressionLevel: level,
		BufferPool:       &sharedActionPNGBufPool,
	}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func downscaleRGBA(src *image.RGBA, dstW, dstH int) *image.RGBA {
	srcB := src.Bounds()
	srcW, srcH := srcB.Dx(), srcB.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := 0; dy < dstH; dy++ {
		sy0 := (dy * srcH) / dstH
		sy1 := max(sy0+1, ((dy+1)*srcH)/dstH)
		if sy1 > srcH {
			sy1 = srcH
		}
		for dx := 0; dx < dstW; dx++ {
			sx0 := (dx * srcW) / dstW
			sx1 := max(sx0+1, ((dx+1)*srcW)/dstW)
			if sx1 > srcW {
				sx1 = srcW
			}
			var rSum, gSum, bSum, aSum, cnt int
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					off := src.PixOffset(sx, sy)
					rSum += int(src.Pix[off])
					gSum += int(src.Pix[off+1])
					bSum += int(src.Pix[off+2])
					aSum += int(src.Pix[off+3])
					cnt++
				}
			}
			dOff := dst.PixOffset(dx, dy)
			dst.Pix[dOff] = uint8(rSum / cnt)
			dst.Pix[dOff+1] = uint8(gSum / cnt)
			dst.Pix[dOff+2] = uint8(bSum / cnt)
			dst.Pix[dOff+3] = uint8(aSum / cnt)
		}
	}
	return dst
}
