package backup

import "strings"

// cachedDiffResult 缓存一次版本对比产出的已排序差异切片、摘要与预折叠检索键，
// 使翻页、筛选、分类切换与页内搜字无需重新比对全量实体或重新排序。
type cachedDiffResult struct {
	fromMeta       VersionBackupMeta
	toMeta         VersionBackupMeta
	summary        DiffSummary
	allEntries     []DiffItemEntry
	allSearchKeys  []string // 与 allEntries 1:1 对应的预小写检索串
	iconEntries    []DiffItemEntry
	iconSearchKeys []string // 与 iconEntries 1:1 对应的预小写检索串
	hasIcons       bool
	seq            uint64
}

func (s *Service) putDiffCacheLocked(key string, res *cachedDiffResult) {
	const maxCachedDiffs = 4
	if len(s.diffCache) >= maxCachedDiffs {
		var oldestKey string
		var oldestSeq uint64 = ^uint64(0)
		for k, v := range s.diffCache {
			if v.seq < oldestSeq {
				oldestSeq = v.seq
				oldestKey = k
			}
		}
		if oldestKey != "" {
			delete(s.diffCache, oldestKey)
		}
	}
	s.diffCacheSeq++
	res.seq = s.diffCacheSeq
	s.diffCache[key] = res
}

func iconChangeRank(ct string) int {
	switch ct {
	case "modified":
		return 0
	case "added":
		return 1
	default:
		return 2
	}
}

func buildDiffSearchKeys(entries []DiffItemEntry) []string {
	keys := make([]string, len(entries))
	var b strings.Builder
	for i := range entries {
		e := &entries[i]
		b.Reset()
		writeField := func(s string) {
			if s == "" {
				return
			}
			if b.Len() > 0 {
				b.WriteByte('\x00')
			}
			b.WriteString(strings.ToLower(s))
		}
		writeField(e.NameCn)
		writeField(e.NameEn)
		writeField(e.NameJa)
		writeField(e.CategoryName)
		writeField(e.File)
		writeField(e.TitleNameCn)
		writeField(e.RewardItemNameCn)
		for _, ch := range e.Changes {
			writeField(ch.Label)
			writeField(ch.After)
		}
		keys[i] = b.String()
	}
	return keys
}
