package i18n

import "testing"

func BenchmarkT(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = T(LangZH, "nav.items")
		_ = T(LangJA, "nav.items")
		_ = T(LangEN, "nav.items")
	}
}

func BenchmarkTf(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Tf(LangZH, "common.items_count", "count", 3580)
	}
}
