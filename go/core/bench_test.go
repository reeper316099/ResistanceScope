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

// BenchmarkOrganismView: everything the Organism page asks Go for (view, trend, map) for the largest organism.
func BenchmarkOrganismView(b *testing.B) {
	s, ix, th := benchStore(b)
	all, _ := s.AllOrganisms()
	big := all.Shards[0]
	for _, sh := range all.Shards {
		if sh.IsolateCount > big.IsolateCount {
			big = sh
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v := BuildOrganismView(ix, big, th, OrganismFilter{Scope: ScopeCore})
		BuildTrend(ix, big, th, v.DefaultTrendIDs)
		BuildMap(ix, big, th, ScopeCore, "count", "")
	}
}

// BenchmarkWorldMap: decode and project the world map (done once per run of the app).
func BenchmarkWorldMap(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := buildWorld(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGeneView: the Gene page's data for blaKPC-2 (header, organisms, pooled trend) plus its pooled map.
func BenchmarkGeneView(b *testing.B) {
	s, ix, th := benchStore(b)
	all, _ := s.AllOrganisms()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := BuildGeneView(ix, all.Shards, th, "blaKPC-2"); err != nil {
			b.Fatal(err)
		}
		if _, err := BuildGeneMap(ix, all.Shards, th, "blaKPC-2", 0, "prevalence"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDrugClassView: the Drug class page's data for Beta-lactam (about 1,600 genes) plus one organism's trend.
func BenchmarkDrugClassView(b *testing.B) {
	s, ix, th := benchStore(b)
	all, _ := s.AllOrganisms()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := BuildDrugClassView(ix, all.Shards, th, "BETA-LACTAM", ScopeCore)
		if err != nil {
			b.Fatal(err)
		}
		BuildClassTrend(ix, all.Shards[0], th, "BETA-LACTAM", ScopeCore)
		_ = v
	}
}
