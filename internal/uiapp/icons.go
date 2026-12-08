package uiapp

import (
	"fmt"
	"sync"

	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/resources"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	appLogoOnce sync.Once
	appLogoBmp  *ui.Bitmap
)

// appLogoBitmap 返回内嵌的应用品牌图标 GPU 位图（缩放到 128×128 以兼顾高分屏清晰度与内存占用）。
func appLogoBitmap() *ui.Bitmap {
	appLogoOnce.Do(func() {
		if len(resources.IconPNG) == 0 {
			return
		}
		if bmp, err := ui.DecodeBitmapScaled(resources.IconPNG, 128); err == nil {
			appLogoBmp = bmp
		}
	})
	return appLogoBmp
}

// mapBitmapState 表示单张地图贴图的当前位图与异步加载状态（可比较，用于局部响应式渲染）。
type mapBitmapState struct {
	bmp     *ui.Bitmap
	loading bool
}

// BitmapCache 管理游戏图标与地图贴图的异步解码与 GPU 位图缓存，通过按 key 独立的响应式信号局部刷新，防止整页重建打断滚动。
type BitmapCache struct {
	mu      sync.Mutex
	maxSize int
	order   []string
	bitmaps map[string]*ui.Bitmap
	sigs    map[string]*ui.Signal[*ui.Bitmap]
	mapSigs map[string]*ui.Signal[mapBitmapState]
	missing map[string]bool
	pending map[string]bool
	sem     chan struct{}
}

// NewBitmapCache 创建容量上限为 maxSize 的 GPU 位图缓存。
func NewBitmapCache(maxSize int) *BitmapCache {
	if maxSize <= 0 {
		maxSize = 600
	}
	return &BitmapCache{
		maxSize: maxSize,
		order:   make([]string, 0, maxSize),
		bitmaps: make(map[string]*ui.Bitmap, maxSize),
		sigs:    make(map[string]*ui.Signal[*ui.Bitmap], maxSize),
		mapSigs: make(map[string]*ui.Signal[mapBitmapState]),
		missing: make(map[string]bool),
		pending: make(map[string]bool),
		sem:     make(chan struct{}, 4),
	}
}

// Clear 清空所有缓存位图（切换客户端路径重新加载数据时调用）。
func (b *BitmapCache) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.order = b.order[:0]
	b.bitmaps = make(map[string]*ui.Bitmap, b.maxSize)
	b.sigs = make(map[string]*ui.Signal[*ui.Bitmap], b.maxSize)
	b.mapSigs = make(map[string]*ui.Signal[mapBitmapState])
	b.missing = make(map[string]bool)
	b.pending = make(map[string]bool)
}

func (b *BitmapCache) put(key string, bmp *ui.Bitmap) (*ui.Signal[*ui.Bitmap], *ui.Signal[mapBitmapState]) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, key)
	if bmp == nil {
		b.missing[key] = true
		return b.sigs[key], b.mapSigs[key]
	}
	if _, exists := b.bitmaps[key]; !exists {
		if len(b.order) >= b.maxSize {
			oldest := b.order[0]
			b.order = b.order[1:]
			delete(b.bitmaps, oldest)
			delete(b.sigs, oldest)
			delete(b.mapSigs, oldest)
		}
		b.order = append(b.order, key)
	}
	b.bitmaps[key] = bmp
	return b.sigs[key], b.mapSigs[key]
}

// GetIconSignal 返回指定图标对应的响应式位图信号；未命中时异步解码，完成后仅更新该图标信号，不重建外层滚动容器。
func (b *BitmapCache) GetIconSignal(svc *gamedata.Service, win *mygo.Window, iconID int, isHQ bool) *ui.Signal[*ui.Bitmap] {
	if svc == nil || iconID <= 0 {
		return nil
	}
	key := fmt.Sprintf("icon:%d:%v", iconID, isHQ)
	b.mu.Lock()
	sig, hasSig := b.sigs[key]
	if bmp, ok := b.bitmaps[key]; ok {
		if !hasSig {
			sig = ui.NewSignal(bmp)
			b.sigs[key] = sig
		}
		b.mu.Unlock()
		return sig
	}
	if !hasSig {
		sig = ui.NewSignal[*ui.Bitmap](nil)
		b.sigs[key] = sig
	}
	if b.missing[key] || b.pending[key] || win == nil {
		b.mu.Unlock()
		return sig
	}
	b.pending[key] = true
	b.mu.Unlock()

	go func() {
		b.sem <- struct{}{}
		img, err := svc.GetIconImage(iconID, isHQ)
		<-b.sem

		var bmp *ui.Bitmap
		if err == nil && img != nil {
			bmp = ui.NewBitmap(img)
		}
		targetSig, _ := b.put(key, bmp)
		if targetSig != nil && bmp != nil {
			win.Update(func() {
				targetSig.Set(bmp)
			})
		}
	}()

	return sig
}

// GetIcon 获取道具或职业图标位图（同步读取当前缓存快照，未命中时触发异步解码）。
func (b *BitmapCache) GetIcon(svc *gamedata.Service, win *mygo.Window, iconID int, isHQ bool) *ui.Bitmap {
	sig := b.GetIconSignal(svc, win, iconID, isHQ)
	if sig == nil {
		return nil
	}
	return sig.Peek()
}

// GetMapSignal 返回指定地图贴图的响应式加载状态与位图信号；完成后仅更新该地图信号。
func (b *BitmapCache) GetMapSignal(svc *gamedata.Service, win *mygo.Window, mapPath string) *ui.Signal[mapBitmapState] {
	if svc == nil || mapPath == "" {
		return nil
	}
	key := "map:" + mapPath
	b.mu.Lock()
	sig, hasSig := b.mapSigs[key]
	if bmp, ok := b.bitmaps[key]; ok {
		if !hasSig {
			sig = ui.NewSignal(mapBitmapState{bmp: bmp})
			b.mapSigs[key] = sig
		}
		b.mu.Unlock()
		return sig
	}
	if b.missing[key] || win == nil {
		if !hasSig {
			sig = ui.NewSignal(mapBitmapState{})
			b.mapSigs[key] = sig
		}
		b.mu.Unlock()
		return sig
	}
	if !hasSig {
		sig = ui.NewSignal(mapBitmapState{loading: true})
		b.mapSigs[key] = sig
	}
	if b.pending[key] {
		b.mu.Unlock()
		return sig
	}
	b.pending[key] = true
	b.mu.Unlock()

	go func() {
		b.sem <- struct{}{}
		img, err := svc.GetMapImage(mapPath)
		<-b.sem

		var bmp *ui.Bitmap
		if err == nil && img != nil {
			bmp = ui.NewBitmap(img)
		}
		_, targetSig := b.put(key, bmp)
		if targetSig != nil {
			win.Update(func() {
				targetSig.Set(mapBitmapState{bmp: bmp, loading: false})
			})
		}
	}()

	return sig
}

// GetMap 获取游戏地图贴图位图（同步读取当前缓存快照，未命中时触发异步解码）。
func (b *BitmapCache) GetMap(svc *gamedata.Service, win *mygo.Window, mapPath string) (*ui.Bitmap, bool) {
	sig := b.GetMapSignal(svc, win, mapPath)
	if sig == nil {
		return nil, false
	}
	st := sig.Peek()
	return st.bmp, st.loading
}

// drawGameIcon 绘制指定尺寸的游戏图标；未加载完成时显示柔和微灰占位块，异步解码后仅原地更新该图标节点。
func (a *App) drawGameIcon(iconID int, isHQ bool, size float32, radius float32) {
	t := themeOf()
	sig := a.bitmaps.GetIconSignal(a.service, a.win, iconID, isHQ)
	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius), s.Background(t.card), s.BorderWidth(hairline), s.BorderColor(t.border), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center))
	if sig != nil {
		box.Children(func() {
			ui.DynamicOn(sig.Get, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size-2), s.Height(size-2), s.NoShrink(true))
				}
			})
		})
	}
}

// drawInlineGameIcon 绘制嵌入文字行内的紧凑游戏图标（如物品类型图标），无外边框以便与小字号文本自然对齐。
func (a *App) drawInlineGameIcon(iconID int, size float32, radius float32) {
	if iconID <= 0 {
		return
	}
	t := themeOf()
	sig := a.bitmaps.GetIconSignal(a.service, a.win, iconID, false)
	box := ui.Box().Style(
		s.Width(size),
		s.Height(size),
		s.NoShrink(true),
		s.Radius(radius),
		s.Overflow(s.Clip),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(func() s.Attr {
			if sig != nil && sig.Get() != nil {
				return s.Background(s.Transparent)
			}
			return s.Background(t.card)
		}),
	)
	if sig != nil {
		box.Children(func() {
			ui.DynamicOn(sig.Get, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.NoShrink(true))
				}
			})
		})
	}
}
