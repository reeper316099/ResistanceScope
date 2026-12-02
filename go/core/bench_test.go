package core

import (
	"os"
	"path/filepath"
	"testing"
)

func benchStore(b *testing.B) (*Store, *Index, Thresholds) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		b.Skip("data/ not found")
	}
	s := NewStore(os.DirFS(dir))
	ix, _ := s.Index()
	m, _ := s.Manifest()
	return s, ix, m.Thresholds
}

// BenchmarkLoadAll: read + validate + cross-check manifest, index and every shard from disk (cold store each time).
func BenchmarkLoadAll(b *testing.B) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		b.Skip("data/ not found")
	}
	fsys := os.DirFS(dir)
	for i := 0; i < b.N; i++ {
		if _, err := NewStore(fsys).AllOrganisms(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkOverviewQueries: the numbers the overview heatmap needs, from loaded shards.
func BenchmarkOverviewQueries(b *testing.B) {
	s, ix, th := benchStore(b)
	all, _ := s.AllOrganisms()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		BuildDrugClassMatrix(ix, all.Shards, th, ScopeCore)
	}
}

// BenchmarkSearch: one search over the whole index.
func BenchmarkSearch(b *testing.B) {
	_, ix, _ := benchStore(b)
	entries := BuildSearchIndex(ix)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Search(entries, "ctx-m-15", 20, nil)
	}
}
