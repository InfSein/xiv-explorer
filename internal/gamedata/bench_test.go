package gamedata

import (
	"fmt"
	"testing"
)

func buildBenchService(itemCount int) *Service {
	items := make([]ItemSummary, itemCount)
	byID := make(map[int]ItemSummary, itemCount)
	icons := make([]IconEntry, itemCount)
	iconByID := make(map[int]IconEntry, itemCount)
	for i := 0; i < itemCount; i++ {
		id := i + 1
		it := ItemSummary{
			ID:         id,
			NameCn:     fmt.Sprintf("绝境幻想神兵武器 %05d", id),
			NameZh:     fmt.Sprintf("绝境幻想神兵武器 %05d", id),
			NameEn:     fmt.Sprintf("Ultimate Relic Weapon of Light %05d", id),
			NameJa:     fmt.Sprintf("アルテマウェポン・レリック %05d", id),
			IconID:     20000 + (i % 5000),
			ItemLevel:  600 + (i % 150),
			EquipLevel: 90 + (i % 11),
			Rarity:     1 + (i % 4),
		}
		items[i] = it
		byID[id] = it
		ic := IconEntry{
			ID:      id,
			GroupID: (id / 1000) * 1000,
		}
		icons[i] = ic
		iconByID[id] = ic
	}
	store := &Store{
		ItemSummaries:   items,
		ItemSummaryByID: byID,
		Icons:           icons,
		IconByID:        iconByID,
	}
	return NewService(store)
}

func BenchmarkSearchItems(b *testing.B) {
	svc := buildBenchService(45000)
	q := ItemSearchQuery{
		Q:        "Weapon",
		Filter:   "all",
		Sort:     "ilvl_desc",
		Page:     1,
		PageSize: 30,
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := svc.SearchItems(q)
		if res.Total == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkSearchGlobal(b *testing.B) {
	svc := buildBenchService(45000)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := svc.SearchGlobal("Relic", 50)
		if res.TotalMatched == 0 {
			b.Fatal("expected matches")
		}
	}
}

func BenchmarkSearchIcons(b *testing.B) {
	svc := buildBenchService(50000)
	q := IconSearchQuery{
		Q:       "025",
		GroupID: -1,
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := svc.SearchIcons(q)
		if res.Total == 0 {
			b.Fatal("expected matches")
		}
	}
}
