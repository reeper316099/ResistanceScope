package core

import (
	"strings"
	"testing"
)

func TestBuildOrganismViewDefaults(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	v := BuildOrganismView(ix, A, T, OrganismFilter{Scope: ScopeCore})
	if v.Facts.Years != "2019–2021" || v.Facts.Name != "Fixture bacterium A" || *v.Facts.CommonName != "Bug A" || v.Facts.IsolateCount != 100 {
		t.Errorf("%+v", v.Facts)
	}
	var ids []string
	for _, g := range v.Genes {
		ids = append(ids, g.GeneID)
	}
	eq(t, ids, []string{"geneA", "geneD", "geneB"})
	eq(t, v.DefaultTrendIDs, []string{"geneA", "geneD", "geneB"})
	// geneA per year: 2/10 (low), 18/40, 30/50 over the shared years 2019-2021.
	eq(t, v.SparkYears, []int{2019, 2020, 2021})
	eq(t, v.Genes[0].Spark, Sparkline{P: []float64{0.2, 0.45, 0.6}, Flags: "lo" + "o"})
	// geneB has no isolates in 2019 (n=10 there, so the year is shown as 0 of 10, low) and 4/40, 6/50 after.
	if len(v.Genes[2].Spark.P) != 3 || len(v.Genes[2].Spark.Flags) != 3 {
		t.Errorf("%+v", v.Genes[2].Spark)
	}
	// Subclasses fold into their top-level class: geneD is Beta-lactam (not also Carbapenem).
	eq(t, v.Genes[1].Classes, []string{"Beta-lactam"})
	if v.ClassesState != "ready" || len(v.Classes) != 2 || v.Classes[0].ID != "BETA-LACTAM" || !strings.Contains(v.ClassesText, "Beta-lactam (60.0%, n = 100)") {
		t.Errorf("%s %+v", v.ClassesState, v.Classes)
	}
	var opts []string
	for _, o := range v.ClassOptions {
		opts = append(opts, o.Value)
	}
	eq(t, opts, []string{"", "BETA-LACTAM", "QUINOLONE"})
	if len(v.Sources) != 3 || v.Sources[0].Label != "Clinical / human" || v.SourceNote != "" {
		t.Errorf("%+v", v.Sources)
	}
	if !strings.Contains(v.GenesText, "geneA (50.0%, 50 of 100)") || !strings.Contains(v.CoverageText, "100.0%") && !strings.Contains(v.CoverageText, "100%") {
		t.Errorf("%q / %q", v.GenesText, v.CoverageText)
	}
}

func TestBuildOrganismViewFilters(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	food := BuildOrganismView(ix, A, T, OrganismFilter{Scope: ScopeCore, Source: "food"})
	if len(food.Genes) != 1 || food.Genes[0].Estimate.K != 10 || food.Genes[0].Estimate.N != 20 {
		t.Errorf("%+v", food.Genes)
	}
	if !strings.Contains(food.SourceNote, "Showing only Food isolates in the gene table (20 isolates)") {
		t.Error(food.SourceNote)
	}
	if !strings.Contains(food.GenesText, "Among 20 Fixture bacterium A isolates") {
		t.Error(food.GenesText)
	}
	// The default trend genes ignore the source filter.
	if len(food.DefaultTrendIDs) != 3 {
		t.Error(food.DefaultTrendIDs)
	}
	q := BuildOrganismView(ix, A, T, OrganismFilter{Scope: ScopeCore, DrugClassID: "QUINOLONE", Text: "geneb"})
	if len(q.Genes) != 1 || q.Genes[0].GeneID != "geneB" {
		t.Errorf("%+v", q.Genes)
	}
	none := BuildOrganismView(ix, A, T, OrganismFilter{Scope: ScopeCore, Text: "zzz"})
	if len(none.Genes) != 0 || none.Genes == nil || !strings.Contains(none.GenesText, "No gene is carried") {
		t.Errorf("%+v", none.Genes)
	}
	all := BuildOrganismView(ix, A, T, OrganismFilter{Scope: ScopeAll})
	if all.Genes[0].GeneID != "geneC" || all.Classes[0].ID != "EFFLUX" {
		t.Error("intrinsic genes included in 'all' scope")
	}
}

func TestOrganismViewTinyOrganismIsInsufficient(t *testing.T) {
	ix := fixtureIndex(t)
	tiny := clone(t, shardB(t))
	tiny.IsolateCount = 4
	tiny.ByYear, tiny.ByCountry = map[string]int{}, map[string]int{}
	tiny.BySource = map[string]int{"clinical": 4}
	tiny.Genes = nil
	tiny.DrugClassIsolates = map[string]int{"QUINOLONE": 4}
	tiny.DrugClassIsolatesAll = tiny.DrugClassIsolates
	tiny.DrugClassByYear, tiny.DrugClassByYearAll = map[string]map[string]int{}, map[string]map[string]int{}
	tiny.TaxonID = 2
	tiny.once = tinyOnce()
	v := BuildOrganismView(ix, tiny, T, OrganismFilter{Scope: ScopeCore})
	if v.ClassesState != "insufficient" || v.ClassesText != "" {
		t.Errorf("%s %q", v.ClassesState, v.ClassesText)
	}
	if m := BuildMap(ix, tiny, T, ScopeCore, "count", ""); !m.Empty {
		t.Error("no countries: map is empty")
	}
}

func TestBuildTrend(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m := BuildTrend(ix, A, T, []string{"geneA", "geneB"})
	if m.State != "ready" || len(m.Series) != 2 || m.Series[0].Label != "geneA" || len(m.Series[0].Points) != 3 {
		t.Errorf("%+v", m)
	}
	if len(m.Texts) != 3 || !strings.Contains(m.Texts[0], "geneA was found in") || !strings.HasPrefix(m.Texts[2], "Years with more isolates are more reliable") {
		t.Errorf("%q", m.Texts)
	}
	if e := BuildTrend(ix, A, T, nil); e.State != "empty" || !strings.Contains(e.Message, "Tick genes") {
		t.Error(e)
	}
	oneYear := clone(t, A)
	oneYear.ByYear = map[string]int{"2020": 10}
	for i := range oneYear.Genes {
		oneYear.Genes[i].ByYear = map[string]int{}
	}
	oneYear.DrugClassByYear, oneYear.DrugClassByYearAll = map[string]map[string]int{}, map[string]map[string]int{}
	if o := BuildTrend(ix, oneYear, T, []string{"geneA"}); o.State != "insufficient" || !strings.Contains(o.Message, "Only 1 collection year(s)") {
		t.Error(o)
	}
	// Thin lead year is trimmed (B: 2020 has 3 isolates); unknown genes are skipped; at most 5 series.
	b := BuildTrend(ix, B, T, []string{"geneA", "ghost"})
	if len(b.Series) != 1 || len(b.Series[0].Points) != 1 || b.Series[0].Points[0].Year != 2021 {
		t.Errorf("%+v", b.Series)
	}
	many := BuildTrend(ix, A, T, []string{"geneA", "geneB", "geneC", "geneD", "geneA", "geneB"})
	if len(many.Series) != 5 {
		t.Error(len(many.Series))
	}
}

func TestBuildMap(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	m := BuildMap(ix, A, T, ScopeCore, "count", "")
	if m.Empty || m.Undrawn != 0 || len(m.Data) != 3 || m.Data[0].ISO3 != "USA" || m.Data[0].Name != CountryName("USA") || m.Data[2].Flag != FlagHidden {
		t.Errorf("%+v", m)
	}
	if m.Data[0].Estimate != nil {
		t.Error("count mode has no estimates")
	}
	if len(m.Genes) != 3 || !strings.Contains(m.AriaLabel, "isolates per country") || !strings.Contains(m.Narrative, "83 of 100") {
		t.Errorf("%+v", m)
	}
	p := BuildMap(ix, A, T, ScopeCore, "prevalence", "")
	if p.GeneID != "geneA" || p.GeneSymbol != "geneA" || p.Data[0].Estimate == nil || p.Data[0].Estimate.K != 30 || p.Data[0].Estimate.N != 60 {
		t.Errorf("%+v", p)
	}
	if !strings.Contains(p.Narrative, "carrying geneA") || !strings.Contains(p.AriaLabel, "geneA prevalence") {
		t.Error(p.Narrative, p.AriaLabel)
	}
	// A country code the map cannot draw is counted, so the page can say so.
	odd := clone(t, A)
	odd.ByCountry = map[string]int{"USA": 60, "ZZZ": 3}
	for i := range odd.Genes {
		odd.Genes[i].ByCountry = map[string]int{}
	}
	if u := BuildMap(ix, odd, T, ScopeCore, "count", ""); u.Undrawn != 1 {
		t.Errorf("undrawn %d", u.Undrawn)
	}
}

func TestGenesCSVAndChoices(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	f := OrganismFilter{Scope: ScopeCore, Source: "clinical"}
	csv := GenesCSV(BuildOrganismView(ix, A, T, f), f, CsvMeta{"v1", "x"})
	lines := strings.Split(csv, "\r\n")
	if lines[0] != "# ResistanceScope export: Fixture bacterium A: resistance genes (Clinical / human isolates only)" ||
		!strings.HasPrefix(lines[3], "gene_id,symbol,family,drug_classes,isolates_with") || !strings.HasPrefix(lines[4], "geneA,geneA,famA,Beta-lactam,40,70,") {
		t.Errorf("%q", lines[:5])
	}
	c := OrganismChoices(ix)
	if len(c) != 2 || c[0].TaxonID != 1 || c[0].Label != "Fixture bacterium A (100 isolates)" {
		t.Errorf("%+v", c)
	}
}
