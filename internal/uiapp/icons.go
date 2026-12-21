package uiapp

import (
	"container/list"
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

type bitmapLRUEntry struct {
	key string
	bmp *ui.Bitmap
}

type bitmapDecodeJob struct {
	gen    uint64
	key    string
	win    *mygo.Window
	decode func() *ui.Bitmap
}

// BitmapCache 管理游戏图标与地图贴图的异步解码与 O(1) LRU GPU 位图缓存。
// 内部使用固定 Worker 池 + 有界 LIFO 栈（优先解码最新进入视口的图标，彻底消除快速滚动时的数千协程风暴），
// 并以代际号 gen 防止切换客户端 Clear() 后过期异步结果回写污染缓存。
type BitmapCache struct {
	mu      sync.Mutex
	gen     uint64
	maxSize int
	lru     *list.List
	items   map[string]*list.Element
	bitmaps map[string]*ui.Bitmap
	sigs    map[string]*ui.Signal[*ui.Bitmap]
	mapSigs map[string]*ui.Signal[mapBitmapState]
	missing map[string]bool
	pending map[string]bool

	workMu   sync.Mutex
	workCond *sync.Cond
	workLIFO []bitmapDecodeJob
	started  bool
}

// NewBitmapCache 创建容量上限为 maxSize 的 GPU 位图缓存。
func NewBitmapCache(maxSize int) *BitmapCache {
	if maxSize <= 0 {
		maxSize = 600
	}
	b := &BitmapCache{
		maxSize: maxSize,
		lru:     list.New(),
		items:   make(map[string]*list.Element, maxSize),
		bitmaps: make(map[string]*ui.Bitmap, maxSize),
		sigs:    make(map[string]*ui.Signal[*ui.Bitmap], maxSize),
		mapSigs: make(map[string]*ui.Signal[mapBitmapState]),
		missing: make(map[string]bool),
		pending: make(map[string]bool),
	}
	b.workCond = sync.NewCond(&b.workMu)
	return b
}

func (b *BitmapCache) enqueue(job bitmapDecodeJob) {
	const maxPendingJobs = 128
	b.workMu.Lock()
	if !b.started {
		b.started = true
		for range 4 {
			go b.workerLoop()
		}
	}
	if len(b.workLIFO) >= maxPendingJobs {
		// 丢弃最旧已滚出视口的任务，并释放其 pending 标记以便回滚时可重新加载
		dropped := b.workLIFO[0]
		copy(b.workLIFO, b.workLIFO[1:])
		b.workLIFO = b.workLIFO[:len(b.workLIFO)-1]
		b.mu.Lock()
		if dropped.gen == b.gen {
			delete(b.pending, dropped.key)
		}
		b.mu.Unlock()
	}
	b.workLIFO = append(b.workLIFO, job)
	b.workCond.Signal()
	b.workMu.Unlock()
}

func (b *BitmapCache) workerLoop() {
	for {
		b.workMu.Lock()
		for len(b.workLIFO) == 0 {
			b.workCond.Wait()
		}
		last := len(b.workLIFO) - 1
		job := b.workLIFO[last]
		b.workLIFO[last] = bitmapDecodeJob{}
		b.workLIFO = b.workLIFO[:last]
		b.workMu.Unlock()

		b.mu.Lock()
		stale := job.gen != b.gen
		b.mu.Unlock()
		if stale {
			continue
		}

		bmp := job.decode()
		targetSig, mapSig, accepted := b.putGen(job.gen, job.key, bmp)
		if !accepted || job.win == nil {
			continue
		}
		if targetSig != nil && bmp != nil {
			job.win.Update(func() {
				targetSig.Set(bmp)
			})
		} else if mapSig != nil {
			job.win.Update(func() {
				mapSig.Set(mapBitmapState{bmp: bmp, loading: false})
			})
		}
	}
}

// Clear 清空所有缓存位图并递增代际号（切换客户端路径重新加载数据时调用，阻断在途旧结果写入）。
func (b *BitmapCache) Clear() {
	b.mu.Lock()
	b.gen++
	b.lru = list.New()
	b.items = make(map[string]*list.Element, b.maxSize)
	b.bitmaps = make(map[string]*ui.Bitmap, b.maxSize)
	b.sigs = make(map[string]*ui.Signal[*ui.Bitmap], b.maxSize)
	b.mapSigs = make(map[string]*ui.Signal[mapBitmapState])
	b.missing = make(map[string]bool)
	b.pending = make(map[string]bool)
	b.mu.Unlock()

	b.workMu.Lock()
	b.workLIFO = b.workLIFO[:0]
	b.workMu.Unlock()
}

func (b *BitmapCache) put(key string, bmp *ui.Bitmap) (*ui.Signal[*ui.Bitmap], *ui.Signal[mapBitmapState]) {
	b.mu.Lock()
	gen := b.gen
	b.mu.Unlock()
	s1, s2, _ := b.putGen(gen, key, bmp)
	return s1, s2
}

func (b *BitmapCache) putGen(gen uint64, key string, bmp *ui.Bitmap) (*ui.Signal[*ui.Bitmap], *ui.Signal[mapBitmapState], bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if gen != b.gen {
		return nil, nil, false
	}
	delete(b.pending, key)
	if bmp == nil {
		b.missing[key] = true
		return b.sigs[key], b.mapSigs[key], true
	}
	if el, exists := b.items[key]; exists {
		el.Value.(*bitmapLRUEntry).bmp = bmp
		b.lru.MoveToFront(el)
	} else {
		if b.lru.Len() >= b.maxSize {
			if oldest := b.lru.Back(); oldest != nil {
				b.lru.Remove(oldest)
				evKey := oldest.Value.(*bitmapLRUEntry).key
				delete(b.items, evKey)
				delete(b.bitmaps, evKey)
				delete(b.sigs, evKey)
				delete(b.mapSigs, evKey)
			}
		}
		el = b.lru.PushFront(&bitmapLRUEntry{key: key, bmp: bmp})
		b.items[key] = el
	}
	b.bitmaps[key] = bmp
	return b.sigs[key], b.mapSigs[key], true
}

// GetIconSignal 返回指定图标对应的响应式位图信号；未命中时异步解码，完成后仅更新该图标信号，不重建外层滚动容器。
func (b *BitmapCache) GetIconSignal(svc *gamedata.Service, win *mygo.Window, iconID int, isHQ bool) *ui.Signal[*ui.Bitmap] {
	if svc == nil || iconID <= 0 {
		return nil
	}
	key := fmt.Sprintf("icon:%d:%v", iconID, isHQ)
	b.mu.Lock()
	sig, hasSig := b.sigs[key]
	if el, ok := b.items[key]; ok {
		b.lru.MoveToFront(el)
		bmp := el.Value.(*bitmapLRUEntry).bmp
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
	gen := b.gen
	b.mu.Unlock()

	b.enqueue(bitmapDecodeJob{
		gen: gen,
		key: key,
		win: win,
		decode: func() *ui.Bitmap {
			img, err := svc.GetIconImage(iconID, isHQ)
			if err == nil && img != nil {
				return ui.NewBitmap(img)
			}
			return nil
		},
	})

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
	if el, ok := b.items[key]; ok {
		b.lru.MoveToFront(el)
		bmp := el.Value.(*bitmapLRUEntry).bmp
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
	gen := b.gen
	b.mu.Unlock()

	b.enqueue(bitmapDecodeJob{
		gen: gen,
		key: key,
		win: win,
		decode: func() *ui.Bitmap {
			img, err := svc.GetMapImage(mapPath)
			if err == nil && img != nil {
				return ui.NewBitmap(img)
			}
			return nil
		},
	})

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
