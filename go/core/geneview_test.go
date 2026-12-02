package core

import (
	"strings"
	"testing"
)

func TestClassLabelAndGeneList(t *testing.T) {
	ix := fixtureIndex(t)
	if ClassLabel(ix, "BETA-LACTAM/CARBAPENEM") != "Beta-lactam / Carbapenem" || ClassLabel(ix, "QUINOLONE") != "Quinolone" || ClassLabel(ix, "NOPE") != "NOPE" {
		t.Error("ClassLabel")
	}
	var core, all []string
	for _, g := range GeneList(ix, ScopeCore) {
		core = append(core, g.ID)
	}
	for _, g := range GeneList(ix, ScopeAll) {
		all = append(all, g.ID)
	}
	eq(t, core, []string{"blaTEST-15", "geneA", "geneB", "geneD", "geneRare"})
	if len(all) != 6 {
		t.Error(all)
	}
}

func TestBuildGeneView(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	v, err := BuildGeneView(ix, []*Shard{A, B}, T, "geneA")
	if err != nil {
		t.Fatal(err)
	}
	h := v.Header
	if h.Symbol != "geneA" || h.Family != "famA" || len(h.Aliases) != 1 || len(h.Classes) != 1 || h.Classes[0] != "Beta-lactam" || h.ScopeNote != "" {
		t.Errorf("%+v", h)
	}
	if len(v.Related) != 1 || v.Related[0].ID != "geneB" || v.RelatedMore != 0 {
		t.Errorf("%+v", v.Related)
	}
	if v.OrgState != "ready" || len(v.Organisms) != 2 || v.Organisms[0].Name != "Fixture bacterium A" || !strings.Contains(v.OrgText, "geneA was found in 50.0%") || len(v.NotReported) != 0 {
		t.Errorf("%+v", v.Organisms)
	}
	var got [][3]int
	for _, p := range v.Trend {
		got = append(got, [3]int{p.Year, p.Estimate.K, p.Estimate.N})
	}
	eq(t, got, [][3]int{{2019, 2, 10}, {2020, 18, 43}, {2021, 50, 87}})
	if v.TrendState != "ready" || !strings.Contains(v.TrendText, "Pooled over every organism") {
		t.Error(v.TrendState, v.TrendText)
	}
	if len(v.MapOrganisms) != 3 || v.MapOrganisms[0].Value != "0" {
		t.Errorf("%+v", v.MapOrganisms)
	}
	rare, _ := BuildGeneView(ix, []*Shard{A, B}, T, "geneRare")
	if len(rare.Organisms) != 1 || len(rare.NotReported) != 1 || rare.NotReported[0] != "Fixture bacterium A" {
		t.Errorf("%+v", rare)
	}
	plus, _ := BuildGeneView(ix, []*Shard{A, B}, T, "geneC")
	if !strings.Contains(plus.Header.ScopeNote, "Intrinsic ('plus') gene") {
		t.Error("plus gene note")
	}
	if _, err := BuildGeneView(ix, []*Shard{A}, T, "ghost"); err == nil {
		t.Error("unknown gene")
	}
	// A gene nobody reports: insufficient, not an empty chart.
	none, _ := BuildGeneView(ix, []*Shard{shardA(t)}, T, "geneRare")
	if none.OrgState != "insufficient" || !strings.Contains(none.OrgMessage, "fewer than 5 isolates of every organism") {
		t.Errorf("%s %s", none.OrgState, none.OrgMessage)
	}
	csv := GeneOrganismsCSV("geneA", v.Organisms, CsvMeta{"v1", "x"})
	if !strings.Contains(csv, "geneA: share of isolates by organism") || !strings.Contains(csv, "Fixture bacterium A,50,100,50,") {
		t.Error(csv)
	}
}

func TestBuildGeneMap(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m, err := BuildGeneMap(ix, []*Shard{A, B}, T, "geneA", 0, "prevalence")
	if err != nil {
		t.Fatal(err)
	}
	var got []nk
	for _, d := range m.Data {
		got = append(got, nk{d.ISO3, d.Estimate.K, d.Estimate.N})
	}
	eq(t, got, []nk{{"USA", 50, 100}, {"DEU", 10, 20}, {"GBR", 2, 3}})
	if !strings.Contains(m.Narrative, "of 123 pooled isolates") && !strings.Contains(m.Narrative, "123") {
		t.Error(m.Narrative)
	}
	one, _ := BuildGeneMap(ix, []*Shard{A, B}, T, "geneA", 2, "prevalence")
	if len(one.Data) != 1 || one.Data[0].Estimate.K != 20 || !strings.Contains(one.Narrative, "Fixture bacterium B") {
		t.Errorf("%+v", one.Data)
	}
	cnt, _ := BuildGeneMap(ix, []*Shard{A, B}, T, "geneA", 0, "count")
	if cnt.Data[0].N != 100 || cnt.Data[0].Estimate != nil {
		t.Errorf("%+v", cnt.Data[0])
	}
	if _, err := BuildGeneMap(ix, []*Shard{A, B}, T, "geneA", 99, "count"); err == nil {
		t.Error("unknown organism")
	}
	if _, err := BuildGeneMap(ix, []*Shard{A, B}, T, "ghost", 0, "count"); err == nil {
		t.Error("unknown gene")
	}
}

func TestBuildDrugClassView(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	v, err := BuildDrugClassView(ix, []*Shard{A, B}, T, "BETA-LACTAM", ScopeCore)
	if err != nil {
		t.Fatal(err)
	}
	var genes []string
	for _, g := range v.Genes {
		genes = append(genes, g.GeneID)
	}
	eq(t, genes, []string{"blaTEST-15", "geneA", "geneD"})
	if v.Label != "Beta-lactam" || !strings.HasPrefix(v.Intro, "3 genes in the NCBI catalog list Beta-lactam among their drug classes (acquired genes only)") {
		t.Error(v.Label, v.Intro)
	}
	if v.OrgState != "ready" || len(v.Organisms) != 2 || v.Organisms[0].TaxonID != 1 || v.DefaultOrganism != 1 ||
		!strings.Contains(v.OrgText, "Fixture bacterium A has the highest share of isolates with a Beta-lactam gene: 60 of 100 isolates") {
		t.Errorf("%+v / %s", v.Organisms, v.OrgText)
	}
	sub, _ := BuildDrugClassView(ix, []*Shard{A, B}, T, "BETA-LACTAM/CARBAPENEM", ScopeCore)
	if sub.Label != "Beta-lactam / Carbapenem" || len(sub.Genes) != 1 {
		t.Errorf("%+v", sub)
	}
	// An efflux class has no acquired genes: an honest empty state, with a default organism for the picker.
	eff, _ := BuildDrugClassView(ix, []*Shard{A, B}, T, "EFFLUX", ScopeCore)
	if eff.OrgState != "empty" || len(eff.Genes) != 0 || eff.DefaultOrganism != 1 {
		t.Errorf("%+v", eff)
	}
	effAll, _ := BuildDrugClassView(ix, []*Shard{A, B}, T, "EFFLUX", ScopeAll)
	if len(effAll.Genes) != 1 || len(effAll.Organisms) != 1 || !strings.Contains(effAll.Intro, "including intrinsic genes") {
		t.Errorf("%+v", effAll)
	}
	if _, err := BuildDrugClassView(ix, []*Shard{A}, T, "NOPE", ScopeCore); err == nil {
		t.Error("unknown class")
	}
	meta := CsvMeta{"v1", "x"}
	if csv := DrugClassGenesCSV(v, meta); !strings.Contains(csv, "gene_id,symbol,family,drug_classes,description") || !strings.Contains(csv, "geneA,geneA,famA,Beta-lactam,") {
		t.Error(csv)
	}
	if csv := DrugClassOrganismsCSV(v, meta); !strings.Contains(csv, "Fixture bacterium B,20,40,50,") {
		t.Error(csv)
	}
}

func TestBuildClassTrend(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m := BuildClassTrend(ix, A, T, "BETA-LACTAM", ScopeCore)
	if m.State != "ready" || len(m.Points) != 3 || m.Points[0].Estimate.K != 3 || !strings.Contains(m.Text, "Beta-lactam genes in Fixture bacterium A") {
		t.Errorf("%+v", m)
	}
	thin := BuildClassTrend(ix, B, T, "EFFLUX", ScopeCore)
	if thin.State != "insufficient" || !strings.Contains(thin.Message, "Fewer than two years") || thin.Points == nil {
		t.Errorf("%+v", thin)
	}
}
