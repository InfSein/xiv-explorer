package backup

import (
	"fmt"
	"strings"
	"testing"

	"github.com/InfSein/xiv-explorer/internal/gamedata"
	"github.com/InfSein/xiv-explorer/internal/i18n"
)

// TestComputeInlineTextDiffNoInfiniteRecursion 回归验证：超长多行全变动文本不会在 diffTokenSlices 与 diffLineTokenGroups 间无限递归。
func TestComputeInlineTextDiffNoInfiniteRecursion(t *testing.T) {
	var b1, b2 strings.Builder
	for i := 0; i < 6; i++ {
		if i > 0 {
			b1.WriteByte('\n')
			b2.WriteByte('\n')
		}
		for j := 0; j < 60; j++ {
			fmt.Fprintf(&b1, "alpha_%d_%d ", i, j)
			fmt.Fprintf(&b2, "omega_%d_%d ", i, j)
		}
	}
	beforeSpans, afterSpans := ComputeInlineTextDiffSpans(b1.String(), b2.String())
	if len(beforeSpans) == 0 || len(afterSpans) == 0 {
		t.Fatalf("期望返回非空差异区间, got before=%d after=%d", len(beforeSpans), len(afterSpans))
	}
}

func BenchmarkCompareVersionsPagination(b *testing.B) {
	makeStore := func(offset int) *gamedata.Store {
		n := 25000
		items := make([]gamedata.ItemSummary, n)
		byID := make(map[int]gamedata.ItemSummary, n)
		for i := 0; i < n; i++ {
			id := i + 1
			lv := 600 + (i % 100)
			if i%250 == 0 {
				lv += offset
			}
			it := gamedata.ItemSummary{
				ID:        id,
				NameCn:    fmt.Sprintf("基准测试道具 %05d", id),
				NameEn:    fmt.Sprintf("Benchmark Item %05d", id),
				ItemLevel: lv,
			}
			items[i] = it
			byID[id] = it
		}
		return &gamedata.Store{
			ItemSummaries:   items,
			ItemSummaryByID: byID,
		}
	}
	fromSt := makeStore(0)
	toSt := makeStore(10)
	svc := NewService(toSt, b.TempDir())
	svc.SetLang(i18n.LangZH)
	svc.RegisterMemorySnapshot(MemorySnapshot{
		Region:  "cn",
		Patch:   "7.0",
		Version: "2024.07.01",
		Store:   fromSt,
	})
	svc.RegisterMemorySnapshot(MemorySnapshot{
		Region:  "cn",
		Patch:   "7.1",
		Version: "2024.11.01",
		Store:   toSt,
	})

	q := VersionDiffQuery{
		Region:     "cn",
		From:       "7.0",
		To:         "7.1",
		EntityType: "item",
		Filter:     "all",
		Q:          "00",
		Page:       1,
		PageSize:   30,
	}
	// 预热快照加载，专注测量翻页/过滤对比路径
	if _, err := svc.CompareVersions(q); err != nil {
		b.Fatalf("warmup CompareVersions failed: %v", err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		q.Page = (i % 3) + 1
		res, err := svc.CompareVersions(q)
		if err != nil || res.TotalFiltered == 0 {
			b.Fatalf("CompareVersions failed: err=%v total=%d", err, res.TotalFiltered)
		}
	}
}
