package uiapp

import (
	"sync"
	"time"
)

// debouncedSaver 为配置、浏览历史与 AI 会话提供统一防抖异步串行落盘器，
// 将高频连续变更（如拖拽音量条、连续点击列表项）合并为单次原子写盘，并在退出时 Flush 落尽。
type debouncedSaver[T any] struct {
	delay time.Duration

	mu      sync.Mutex
	next    T
	pending bool
	running bool
	timer   *time.Timer
	done    chan struct{}
	saveFn  func(T)
}

func (s *debouncedSaver[T]) Schedule(val T, immediate bool, fn func(T)) {
	if immediate {
		fn(val)
		return
	}
	s.mu.Lock()
	s.next = val
	s.pending = true
	s.saveFn = fn
	if s.running {
		// 工作协程正在落盘，待其循环结束时自动再写入最新值
		s.mu.Unlock()
		return
	}
	if s.timer != nil {
		s.timer.Reset(s.delay)
		s.mu.Unlock()
		return
	}
	delay := s.delay
	if delay <= 0 {
		delay = 300 * time.Millisecond
	}
	s.timer = time.AfterFunc(delay, s.startWorker)
	s.mu.Unlock()
}

func (s *debouncedSaver[T]) startWorker() {
	s.mu.Lock()
	s.timer = nil
	if !s.pending || s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	done := make(chan struct{})
	s.done = done
	s.mu.Unlock()

	go s.runWorker(done)
}

func (s *debouncedSaver[T]) runWorker(done chan struct{}) {
	defer close(done)
	for {
		s.mu.Lock()
		if !s.pending {
			s.running = false
			s.mu.Unlock()
			return
		}
		v := s.next
		fn := s.saveFn
		s.pending = false
		s.mu.Unlock()
		if fn != nil {
			fn(v)
		}
	}
}

// Flush 在应用退出前立即取消防抖等待并同步完成所有待落盘快照。
func (s *debouncedSaver[T]) Flush() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.running {
		done := s.done
		s.mu.Unlock()
		if done != nil {
			<-done
		}
		return
	}
	if !s.pending {
		s.mu.Unlock()
		return
	}
	v := s.next
	fn := s.saveFn
	s.pending = false
	s.mu.Unlock()
	if fn != nil {
		fn(v)
	}
}
