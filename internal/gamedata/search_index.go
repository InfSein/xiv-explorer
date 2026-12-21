package gamedata

import (
	"bytes"
	"strings"
)

// foldedSliceRef 描述单个预折叠名称在连续字节池中的位置（零指针，无 GC 扫描负担）。
type foldedSliceRef struct {
	off uint32
	len uint16
}

// foldedItemEntry 为每条 ItemSummary 保存去重后的 4 语小写名称切片偏移。
// slots 依次对应 Cn(0)、Zh(1)、Ja(2)、En(3)；与前槽重复的名称仅存一次以跳过重复扫描。
type foldedItemEntry struct {
	cn    foldedSliceRef
	zh    foldedSliceRef
	ja    foldedSliceRef
	en    foldedSliceRef
	count uint8 // 去重后非空槽位数（用于快速跳过空项）
}

// foldedItemIndex 为全量 ItemSummaries 预构建的零指针小写名称索引，彻底消除每次敲字与排序时的百万级 strings.ToLower 分配。
type foldedItemIndex struct {
	arena   []byte
	entries []foldedItemEntry
}

func appendFoldedLower(arena *[]byte, s string) foldedSliceRef {
	if s == "" {
		return foldedSliceRef{}
	}
	off := uint32(len(*arena))
	// 绝大多数 FF14 名称由 ASCII + CJK/假名组成，单趟小写化仅转换 A-Z，遇到极少数非 ASCII 大写字母时回退 strings.ToLower
	hasNonASCIIUpper := false
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xC0 {
			// 检查是否可能包含拉丁扩展大写（如 É/Ü 等 0xC3 0x80..9E），避免 CJK(0xE0+) 走慢路径
			if s[i] < 0xE0 {
				hasNonASCIIUpper = true
				break
			}
		}
	}
	if !hasNonASCIIUpper {
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			*arena = append(*arena, c)
		}
	} else {
		*arena = append(*arena, strings.ToLower(s)...)
	}
	n := len(*arena) - int(off)
	if n > 0xFFFF {
		n = 0xFFFF
	}
	return foldedSliceRef{off: off, len: uint16(n)}
}

func buildFoldedItemIndex(items []ItemSummary) *foldedItemIndex {
	if len(items) == 0 {
		return &foldedItemIndex{}
	}
	// 预估每条物品约 64 字节去重多语言小写名称
	arena := make([]byte, 0, len(items)*64)
	entries := make([]foldedItemEntry, len(items))
	for i := range items {
		it := &items[i]
		var e foldedItemEntry
		if it.NameCn != "" {
			e.cn = appendFoldedLower(&arena, it.NameCn)
			e.count++
		}
		if it.NameZh != "" && it.NameZh != it.NameCn {
			e.zh = appendFoldedLower(&arena, it.NameZh)
			e.count++
		}
		if it.NameJa != "" && it.NameJa != it.NameCn && it.NameJa != it.NameZh {
			e.ja = appendFoldedLower(&arena, it.NameJa)
			e.count++
		}
		if it.NameEn != "" && it.NameEn != it.NameCn && it.NameEn != it.NameZh && it.NameEn != it.NameJa {
			e.en = appendFoldedLower(&arena, it.NameEn)
			e.count++
		}
		entries[i] = e
	}
	return &foldedItemIndex{
		arena:   arena,
		entries: entries,
	}
}

func (idx *foldedItemIndex) slice(ref foldedSliceRef) []byte {
	if ref.len == 0 {
		return nil
	}
	return idx.arena[ref.off : ref.off+uint32(ref.len)]
}

// matchItem 检查第 i 条物品是否包含已小写的 qBytes，并同时返回是否精确相等（免去排序阶段重复计算）。
func (idx *foldedItemIndex) matchItem(i int, qBytes []byte) (matched bool, exact bool) {
	e := idx.entries[i]
	if e.count == 0 {
		return false, false
	}
	check := func(ref foldedSliceRef) (bool, bool) {
		if ref.len == 0 {
			return false, false
		}
		b := idx.arena[ref.off : ref.off+uint32(ref.len)]
		if len(b) == len(qBytes) && bytes.Equal(b, qBytes) {
			return true, true
		}
		return bytes.Contains(b, qBytes), false
	}
	if m, ex := check(e.cn); m {
		if ex {
			return true, true
		}
		matched = true
	}
	if m, ex := check(e.zh); m {
		if ex {
			return true, true
		}
		matched = true
	}
	if m, ex := check(e.ja); m {
		if ex {
			return true, true
		}
		matched = true
	}
	if m, ex := check(e.en); m {
		if ex {
			return true, true
		}
		matched = true
	}
	return matched, false
}

// matchItemGlobal 使用预折叠索引计算全局搜索的匹配等级（与 matchNameByContains 语义 100% 一致，但零堆分配）。
func (idx *foldedItemIndex) matchItemGlobal(i int, it *ItemSummary, qBytes []byte) (rank int, alias string, ok bool) {
	e := idx.entries[i]
	if e.count == 0 || len(qBytes) == 0 {
		return 0, "", false
	}
	rank = 99
	eval := func(ref foldedSliceRef, orig string, isPrimary bool) {
		if ref.len == 0 {
			return
		}
		b := idx.arena[ref.off : ref.off+uint32(ref.len)]
		var r int
		if len(b) == len(qBytes) && bytes.Equal(b, qBytes) {
			if isPrimary {
				r = 0
			} else {
				r = 1
			}
		} else if bytes.HasPrefix(b, qBytes) {
			if isPrimary {
				r = 3
			} else {
				r = 4
			}
		} else if bytes.Contains(b, qBytes) {
			if isPrimary {
				r = 5
			} else {
				r = 6
			}
		} else {
			return
		}
		if r < rank {
			rank = r
			if isPrimary {
				alias = ""
			} else {
				alias = orig
			}
			ok = true
		}
	}
	eval(e.cn, it.NameCn, true)
	if rank == 0 {
		return 0, "", true
	}
	eval(e.zh, it.NameZh, false)
	eval(e.ja, it.NameJa, false)
	eval(e.en, it.NameEn, false)
	return rank, alias, ok
}

// formatSixDigitsToBuf 将非负整数格式化为至少 6 位零填充十进制 ASCII 字节（零堆分配）。
func formatSixDigitsToBuf(buf []byte, n int) []byte {
	if n < 0 {
		n = 0
	}
	if n < 1000000 {
		buf[5] = byte('0' + n%10)
		n /= 10
		buf[4] = byte('0' + n%10)
		n /= 10
		buf[3] = byte('0' + n%10)
		n /= 10
		buf[2] = byte('0' + n%10)
		n /= 10
		buf[1] = byte('0' + n%10)
		n /= 10
		buf[0] = byte('0' + n%10)
		return buf[:6]
	}
	pos := len(buf)
	for n > 0 && pos > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return buf[pos:]
}

// formatIntToBuf 将非负整数格式化为十进制 ASCII 字节（零堆分配）。
func formatIntToBuf(buf []byte, n int) []byte {
	if n == 0 {
		buf[0] = '0'
		return buf[:1]
	}
	pos := len(buf)
	for n > 0 && pos > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return buf[pos:]
}

// globalTopKCollector 为单个模块的全局搜索维护按匹配等级分桶的 Top-K 命中集合，
// 避免短关键词时为 45,000 条命中分配与排序完整 GlobalSearchHit 切片。
type globalTopKCollector struct {
	limit   int
	total   int
	buckets [7][]GlobalSearchHit
}

func newGlobalTopKCollector(limit int) globalTopKCollector {
	return globalTopKCollector{limit: limit}
}

func (c *globalTopKCollector) shouldKeep(rank int, sortLevel, id int) bool {
	if rank < 0 {
		rank = 0
	} else if rank >= len(c.buckets) {
		rank = len(c.buckets) - 1
	}
	// 如果更高优先级桶的累计条目已达到 limit，低优先级桶仅计数不构造对象
	better := 0
	for r := 0; r < rank; r++ {
		better += len(c.buckets[r])
		if better >= c.limit {
			return false
		}
	}
	b := c.buckets[rank]
	rem := c.limit - better
	if len(b) < rem {
		return true
	}
	// 桶已满：仅当新条目优于当前桶最差元素时才保留（保持完全一致的 sortModuleHits 排序顺序）
	worst := &b[len(b)-1]
	if sortLevel != worst.sortLevel {
		return sortLevel > worst.sortLevel
	}
	return id < worst.ID
}

func (c *globalTopKCollector) add(hit GlobalSearchHit) {
	c.total++
	rank := hit.matchRank
	if rank < 0 {
		rank = 0
	} else if rank >= len(c.buckets) {
		rank = len(c.buckets) - 1
	}
	better := 0
	for r := 0; r < rank; r++ {
		better += len(c.buckets[r])
		if better >= c.limit {
			return
		}
	}
	rem := c.limit - better
	b := c.buckets[rank]
	// 二分查找插入位置，使桶内始终按 (sortLevel DESC, ID ASC) 有序，容量不超过 rem
	lo, hi := 0, len(b)
	for lo < hi {
		mid := (lo + hi) >> 1
		if hit.sortLevel > b[mid].sortLevel || (hit.sortLevel == b[mid].sortLevel && hit.ID < b[mid].ID) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if lo >= rem {
		return
	}
	if len(b) < rem {
		b = append(b, GlobalSearchHit{})
	}
	copy(b[lo+1:], b[lo:len(b)-1])
	b[lo] = hit
	c.buckets[rank] = b
}

func (c *globalTopKCollector) finalize() ([]GlobalSearchHit, int) {
	if c.total == 0 {
		return nil, 0
	}
	out := make([]GlobalSearchHit, 0, min(c.total, c.limit))
	for r := range c.buckets {
		for _, h := range c.buckets[r] {
			out = append(out, h)
			if len(out) >= c.limit {
				return out, c.total
			}
		}
	}
	return out, c.total
}
