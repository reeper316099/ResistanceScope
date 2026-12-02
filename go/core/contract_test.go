package core

// Cross-language contract: the REAL data/ folder (written by the Python pipeline) must pass the Go
// validation, exactly as it passes the TypeScript one. pipeline/validate.py enforces the same rules from
// the Python side; if they ever disagree, this test fails in CI.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestRealDataFolder(t *testing.T) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("data/ folder not found")
	}
	fsys := os.DirFS(dir)
	store := NewStore(fsys)
	m, err := store.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	ix, err := store.Index()
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyManifestFiles(fsys, m); err != nil {
		t.Fatal(err)
	}
	all, err := store.AllOrganisms()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all.Failures {
		t.Errorf("shard %d: %s", f.TaxonID, f.Message)
	}
	shardFiles := 0
	for _, f := range m.Files {
		if len(f.Path) > 10 && f.Path[:10] == "organisms/" {
			shardFiles++
		}
	}
	if shardFiles != len(ix.Organisms) {
		t.Errorf("manifest lists %d shards, index lists %d organisms", shardFiles, len(ix.Organisms))
	}
	isolates := 0
	for _, s := range all.Shards {
		isolates += s.IsolateCount
		// The app treats "gene missing from a shard" as "seen in fewer than minCellN isolates".
		for _, g := range s.Genes {
			if g.IsolatesWith < m.Thresholds.MinCellN {
				t.Errorf("organisms/%d.json %s: %d isolates is below minCellN", s.TaxonID, g.GeneID, g.IsolatesWith)
			}
		}
	}
	if m.Counts != (ManifestCounts{len(ix.Organisms), len(ix.Genes), len(ix.DrugClasses), isolates}) {
		t.Errorf("manifest counts %+v do not match the data (isolates %d)", m.Counts, isolates)
	}
}

func TestRealDataBudgetAndNoAccessions(t *testing.T) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("data/ folder not found")
	}
	m, err := NewStore(os.DirFS(dir)).Manifest()
	if err != nil {
		t.Fatal(err)
	}
	accession := regexp.MustCompile(`\b(SAMN|SAMEA|SAMD|PDT0|GCA_|GCF_|SRR|ERR|DRR)\d`)
	total := 0
	for _, f := range m.Files {
		total += f.Bytes
		limit := 2_000_000
		if f.Path == "index.json" {
			limit += 1_000_000
		}
		if f.Bytes >= limit {
			t.Errorf("%s is %d bytes (limit %d)", f.Path, f.Bytes, limit)
		}
		b, _ := os.ReadFile(filepath.Join(dir, f.Path))
		if accession.Match(b) {
			t.Errorf("%s holds a sample accession", f.Path)
		}
	}
	if total >= 25_000_000 {
		t.Errorf("total data size %d exceeds the 25 MB budget", total)
	}
}

// Every shard-derived number must be computable without panicking (est() panics on impossible counts),
// for every organism and gene in the real data. This is the Go equivalent of "the queries never throw".
func TestQueriesRunOverRealData(t *testing.T) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("data/ folder not found")
	}
	store := NewStore(os.DirFS(dir))
	ix, _ := store.Index()
	m, _ := store.Manifest()
	all, err := store.AllOrganisms()
	if err != nil {
		t.Fatal(err)
	}
	th := m.Thresholds
	for _, s := range all.Shards {
		for _, scope := range []GeneScope{ScopeCore, ScopeAll} {
			TopGenes(ix, s, th, TopGenesOptions{Scope: scope})
			for _, src := range IsolationSources {
				TopGenes(ix, s, th, TopGenesOptions{Scope: scope, Source: src})
			}
			DrugClassRows(ix, s, th, scope, "class")
			DrugClassRows(ix, s, th, scope, "subclass")
			for _, dc := range ix.DrugClasses {
				DrugClassTrend(s, dc.ID, th, scope)
			}
		}
		SourceShares(s, th)
		OrganismCoverage(s, th)
		SampleSizeByCountry(s, th)
		IsolatesPerYear(s)
		for _, g := range s.Genes {
			GeneTrend(s, g.GeneID, th)
			GeneByCountry(s, g.GeneID, th)
			GeneBySource(s, g.GeneID, th)
		}
	}
	for _, g := range ix.Genes {
		GeneAcross(all.Shards, g.GeneID, th, "")
		PooledGeneTrend(all.Shards, g.GeneID, th)
		PooledGeneByCountry(all.Shards, g.GeneID, th)
	}
	BuildDrugClassMatrix(ix, all.Shards, th, ScopeCore)
	CountrySkews(all.Shards)
	if len(all.Shards) >= 2 {
		CompareOrganisms(ix, all.Shards[0], all.Shards[1], th, ScopeAll, 20)
	}
	_ = strconv.Itoa
}
