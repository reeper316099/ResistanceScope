package core

// Every expected number below was worked out by hand from testdata/ (same as the TypeScript tests).

import (
	"slices"
	"strconv"
	"testing"
)

type nk struct {
	name string
	k, n int
}

func TestTopGenes(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	base := TopGenesOptions{Scope: ScopeCore}
	rows := TopGenes(ix, A, T, base)
	eq(t, geneIDs(rows), []string{"geneA", "geneD", "geneB"}) // 50%, 20%, 10%
	if e := rows[0].Estimate; e.K != 50 || e.N != 100 || e.Pct() != 0.5 || e.Flag != FlagOK {
		t.Error(e)
	}
	all := base
	all.Scope = ScopeAll
	eq(t, geneIDs(TopGenes(ix, A, T, all)), []string{"geneC", "geneA", "geneD", "geneB"})

	src := base
	src.Source = "clinical"
	clin := TopGenes(ix, A, T, src)
	eq(t, geneIDs(clin), []string{"geneA", "geneD", "geneB"})
	if clin[0].Estimate.K != 40 || clin[0].Estimate.N != 70 {
		t.Error(clin[0].Estimate)
	}
	src.Source = "food"
	food := TopGenes(ix, A, T, src)
	eq(t, geneIDs(food), []string{"geneA"})
	if e := food[0].Estimate; e.K != 10 || e.N != 20 || e.Flag != FlagLow {
		t.Error(e)
	}
	src.Source = "animal"
	if len(TopGenes(ix, A, T, src)) != 0 {
		t.Error("never seen in animal isolates")
	}
}

func TestTopGenesFilters(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	o := func(f func(*TopGenesOptions)) []string {
		x := TopGenesOptions{Scope: ScopeCore}
		f(&x)
		return geneIDs(TopGenes(ix, A, T, x))
	}
	eq(t, o(func(x *TopGenesOptions) { x.DrugClassID = "QUINOLONE" }), []string{"geneB"})
	eq(t, o(func(x *TopGenesOptions) { x.DrugClassID = "BETA-LACTAM" }), []string{"geneA", "geneD"})
	eq(t, o(func(x *TopGenesOptions) { x.Text = "gene-a-old" }), []string{"geneA"})
	eq(t, o(func(x *TopGenesOptions) { x.Text = "FAMA" }), []string{"geneA", "geneB"})
	eq(t, o(func(x *TopGenesOptions) { x.Limit = 1 }), []string{"geneA"})
}

func TestTopGenesKeepsHiddenRowsOrderedByCount(t *testing.T) {
	ix := fixtureIndex(t)
	thin := clone(t, shardA(t))
	thin.BySource = map[string]int{"clinical": 70, "food": 27, "animal": 3}
	geneOf(t, thin, "geneA").BySource = map[string]int{"clinical": 40, "food": 8, "animal": 2}
	geneOf(t, thin, "geneB").BySource = map[string]int{"clinical": 9, "animal": 1}
	rows := TopGenes(ix, thin, T, TopGenesOptions{Scope: ScopeCore, Source: "animal"})
	var got []nk
	for _, r := range rows {
		got = append(got, nk{r.Gene.GeneID + ":" + string(r.Estimate.Flag), r.Estimate.K, 0})
	}
	eq(t, got, []nk{{"geneA:hidden", 2, 0}, {"geneB:hidden", 1, 0}})
}

func TestHiddenSortsAfterShown(t *testing.T) {
	tiny := clone(t, shardB(t))
	tiny.IsolateCount = 4
	tiny.ByYear, tiny.ByCountry = map[string]int{}, map[string]int{}
	tiny.BySource = map[string]int{"clinical": 4}
	tiny.Genes = nil
	tiny.DrugClassIsolates = map[string]int{"QUINOLONE": 4}
	tiny.DrugClassIsolatesAll = map[string]int{"QUINOLONE": 4}
	rows := OrganismsForDrugClass([]*Shard{tiny, shardA(t)}, "QUINOLONE", T, ScopeCore)
	eq(t, []string{rows[0].Name, string(rows[0].Estimate.Flag), rows[1].Name, string(rows[1].Estimate.Flag)},
		[]string{"Fixture bacterium A", "ok", "Fixture bacterium B", "hidden"})
}

func TestGenePrevalence(t *testing.T) {
	A := shardA(t)
	e, ok := GenePrevalence(A, "geneA", T, "")
	if !ok || e.K != 50 || e.N != 100 || e.Flag != FlagOK {
		t.Fatal(e)
	}
	near(t, e.Lo(), 0.403832)
	near(t, e.Hi(), 0.596168)
	if _, ok := GenePrevalence(A, "geneRare", T, ""); ok {
		t.Error("unlisted gene must report not-found, never 0%")
	}
	if f, _ := GenePrevalence(A, "geneA", T, "food"); f.K != 10 || f.N != 20 || f.Flag != FlagLow {
		t.Error(f)
	}
}

func yearsKFlag(pts []TrendPoint) []nk {
	var out []nk
	for _, p := range pts {
		out = append(out, nk{strconv.Itoa(p.Year) + "/" + string(p.Estimate.Flag), p.Estimate.K, p.Isolates})
	}
	return out
}

func TestTrends(t *testing.T) {
	A, B := shardA(t), shardB(t)
	pts, ok := GeneTrend(A, "geneA", T)
	if !ok {
		t.Fatal()
	}
	eq(t, yearsKFlag(pts), []nk{{"2019/low", 2, 10}, {"2020/ok", 18, 40}, {"2021/ok", 30, 50}})
	// Years below the minimum draw as hidden gaps, never as zero.
	pb, _ := GeneTrend(B, "geneA", T)
	eq(t, yearsKFlag(pb), []nk{{"2020/hidden", 0, 3}, {"2021/ok", 20, 37}})
	if pb[0].Estimate.Shown() {
		t.Error("thin year must not be shown")
	}
	if _, ok := GeneTrend(A, "geneRare", T); ok {
		t.Error("unlisted gene")
	}
}

func TestMissingYearsFilledWithZero(t *testing.T) {
	gappy := clone(t, shardA(t))
	gappy.ByYear = map[string]int{"2019": 10, "2021": 50}
	geneOf(t, gappy, "geneA").ByYear = map[string]int{"2019": 2, "2021": 30}
	eq(t, IsolatesPerYear(gappy), []YearCount{{2019, 10}, {2020, 0}, {2021, 50}})
	pts, _ := GeneTrend(gappy, "geneA", T)
	eq(t, pts[1].Estimate, Estimate{Flag: FlagHidden, K: 0, N: 0})
}

func TestDrugClassTrend(t *testing.T) {
	A := shardA(t)
	ks := func(pts []TrendPoint) []int {
		var out []int
		for _, p := range pts {
			out = append(out, p.Estimate.K)
		}
		return out
	}
	eq(t, ks(DrugClassTrend(A, "BETA-LACTAM", T, ScopeCore)), []int{3, 25, 32})
	eq(t, ks(DrugClassTrend(A, "EFFLUX", T, ScopeCore)), []int{0, 0, 0})
	eq(t, ks(DrugClassTrend(A, "EFFLUX", T, ScopeAll)), []int{9, 36, 45})
}

func TestTrimThinEnds(t *testing.T) {
	wide := clone(t, shardA(t))
	wide.ByYear = map[string]int{"2017": 2, "2018": 3, "2019": 10, "2020": 0, "2021": 50, "2022": 4}
	geneOf(t, wide, "geneA").ByYear = map[string]int{"2019": 2, "2021": 30}
	wide.DrugClassByYear = map[string]map[string]int{"BETA-LACTAM": {"2019": 3, "2021": 32}}
	wide.DrugClassByYearAll = wide.DrugClassByYear
	a, _ := GeneTrend(wide, "geneA", T)
	b := DrugClassTrend(wide, "BETA-LACTAM", T, ScopeCore)
	out := TrimThinEnds([][]TrendPoint{a, b}, T)
	years := func(p []TrendPoint) []int {
		var y []int
		for _, x := range p {
			y = append(y, x.Year)
		}
		return y
	}
	eq(t, years(out[0]), []int{2019, 2020, 2021}) // thin ends cut, inner gap kept
	eq(t, years(out[1]), []int{2019, 2020, 2021})
	if out[0][1].Estimate.Flag != FlagHidden {
		t.Error("inner gap stays hidden")
	}

	thin := clone(t, shardB(t))
	thin.ByYear = map[string]int{"2020": 1, "2021": 2}
	thin.Genes[0].ByYear = map[string]int{}
	pts, _ := GeneTrend(thin, "geneA", T)
	if len(TrimThinEnds([][]TrendPoint{pts}, T)[0]) != 2 {
		t.Error("nothing has enough isolates: leave untouched")
	}
	if len(TrimThinEnds(nil, T)) != 0 {
		t.Error("no series")
	}
}

func TestGeographyAndSources(t *testing.T) {
	A, B := shardA(t), shardB(t)
	rows, _ := GeneByCountry(A, "geneA", T)
	var got []nk
	for _, r := range rows {
		got = append(got, nk{r.ISO3 + "/" + string(r.Estimate.Flag), r.Estimate.K, r.Estimate.N})
	}
	eq(t, got, []nk{{"USA/ok", 30, 60}, {"DEU/low", 10, 20}, {"GBR/hidden", 2, 3}})
	eq(t, SampleSizeByCountry(A, T), []CountryCount{{"USA", 60, FlagOK}, {"DEU", 20, FlagLow}, {"GBR", 3, FlagHidden}})

	bs, _ := GeneBySource(A, "geneA", T)
	got = nil
	for _, r := range bs {
		got = append(got, nk{r.Source, r.Estimate.K, r.Estimate.N})
	}
	eq(t, got, []nk{{"clinical", 40, 70}, {"food", 10, 20}, {"animal", 0, 10}})
	got = nil
	sum := 0
	for _, r := range SourceShares(A, T) {
		got = append(got, nk{r.Source, r.Estimate.K, r.Estimate.N})
		sum += r.Estimate.K
	}
	eq(t, got, []nk{{"clinical", 70, 100}, {"food", 20, 100}, {"animal", 10, 100}})
	if sum != A.IsolateCount {
		t.Error("source shares must add up to the isolate count")
	}
	sumB := 0
	for _, r := range SourceShares(B, T) {
		sumB += r.Estimate.K
	}
	if sumB != B.IsolateCount {
		t.Error("B source shares")
	}
	c := OrganismCoverage(A, T)
	if c.WithYear.K != 100 || c.WithYear.N != 100 || c.WithCountry.K != 83 || c.WithCountry.N != 100 {
		t.Error(c)
	}
}

func TestPooledAndSkew(t *testing.T) {
	A, B := shardA(t), shardB(t)
	var got []nk
	for _, r := range PooledGeneByCountry([]*Shard{A, B}, "geneA", T) {
		got = append(got, nk{r.ISO3 + "/" + string(r.Estimate.Flag), r.Estimate.K, r.Estimate.N})
	}
	eq(t, got, []nk{{"USA/ok", 50, 100}, {"DEU/low", 10, 20}, {"GBR/hidden", 2, 3}})
	eq(t, PooledSampleSizeByCountry([]*Shard{A, B}, T), []CountryCount{{"USA", 100, FlagOK}, {"DEU", 20, FlagLow}, {"GBR", 3, FlagHidden}})

	skew := CountrySkews([]*Shard{A, B})
	eq(t, skew, []CountrySkew{{2, "Fixture bacterium B", 40, "USA", 40}, {1, "Fixture bacterium A", 83, "USA", 60}})
	noCountry := clone(t, A)
	noCountry.ByCountry = map[string]int{}
	if len(CountrySkews([]*Shard{noCountry})) != 0 {
		t.Error("no countries, no skew row")
	}
}

func TestDrugClasses(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	ids := func(rows []DrugClassRow) []string {
		out := []string{}
		for _, r := range rows {
			out = append(out, r.DrugClass.ID)
		}
		return out
	}
	cls := DrugClassRows(ix, A, T, ScopeCore, "class")
	eq(t, ids(cls), []string{"BETA-LACTAM", "QUINOLONE"})
	eq(t, []int{cls[0].Estimate.K, cls[1].Estimate.K}, []int{60, 10})
	eq(t, ids(DrugClassRows(ix, A, T, ScopeCore, "subclass")), []string{"BETA-LACTAM/CARBAPENEM"})
	eq(t, ids(DrugClassRows(ix, A, T, ScopeAll, "class")), []string{"EFFLUX", "BETA-LACTAM", "QUINOLONE"})

	m := BuildDrugClassMatrix(ix, []*Shard{B, A}, T, ScopeCore)
	eq(t, []string{m.Organisms[0].Name, m.Organisms[1].Name}, []string{"Fixture bacterium A", "Fixture bacterium B"})
	var classIDs []string
	for _, c := range m.Classes {
		classIDs = append(classIDs, c.ID)
	}
	eq(t, classIDs, []string{"BETA-LACTAM", "QUINOLONE", "TETRACYCLINE"})
	var ks, ns [][]int
	for _, row := range m.Cells {
		var k, n []int
		for _, e := range row {
			k, n = append(k, e.K), append(n, e.N)
		}
		ks, ns = append(ks, k), append(ns, n)
	}
	eq(t, ks, [][]int{{60, 10, 0}, {20, 30, 8}})
	eq(t, ns, [][]int{{100, 100, 100}, {40, 40, 40}})
	withEfflux := BuildDrugClassMatrix(ix, []*Shard{A, B}, T, ScopeAll)
	if !slices.ContainsFunc(withEfflux.Classes, func(c *DrugClassInfo) bool { return c.ID == "EFFLUX" }) {
		t.Error("all-scope matrix includes EFFLUX")
	}
}

func TestGenesForDrugClassAndOrganismRanking(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	syms := func(g []*GeneInfo) []string {
		out := []string{}
		for _, x := range g {
			out = append(out, x.GeneID)
		}
		return out
	}
	eq(t, syms(GenesForDrugClass(ix, "BETA-LACTAM", ScopeCore)), []string{"blaTEST-15", "geneA", "geneD"})
	eq(t, syms(GenesForDrugClass(ix, "BETA-LACTAM/CARBAPENEM", ScopeCore)), []string{"geneD"})
	eq(t, syms(GenesForDrugClass(ix, "EFFLUX", ScopeCore)), []string{})
	eq(t, syms(GenesForDrugClass(ix, "EFFLUX", ScopeAll)), []string{"geneC"})
	rows := OrganismsForDrugClass([]*Shard{A, B}, "QUINOLONE", T, ScopeCore)
	eq(t, []nk{{rows[0].Name, rows[0].Estimate.K, rows[0].Estimate.N}, {rows[1].Name, rows[1].Estimate.K, rows[1].Estimate.N}},
		[]nk{{"Fixture bacterium B", 30, 40}, {"Fixture bacterium A", 10, 100}})
}

func TestGeneView(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	a := GeneAcross([]*Shard{A, B}, "geneA", T, "")
	eq(t, []nk{{a.Rows[0].Name, a.Rows[0].Estimate.K, a.Rows[0].Estimate.N}, {a.Rows[1].Name, a.Rows[1].Estimate.K, a.Rows[1].Estimate.N}},
		[]nk{{"Fixture bacterium A", 50, 100}, {"Fixture bacterium B", 20, 40}})
	eq(t, a.NotReported, []OrganismLabel{})
	rare := GeneAcross([]*Shard{A, B}, "geneRare", T, "")
	if len(rare.Rows) != 1 || rare.Rows[0].Name != "Fixture bacterium B" {
		t.Error(rare)
	}
	eq(t, rare.NotReported, []OrganismLabel{{1, "Fixture bacterium A"}})

	var got [][3]int
	for _, p := range PooledGeneTrend([]*Shard{A, B}, "geneA", T) {
		got = append(got, [3]int{p.Year, p.Estimate.K, p.Estimate.N})
	}
	eq(t, got, [][3]int{{2019, 2, 10}, {2020, 18, 43}, {2021, 50, 87}})

	rel := RelatedGenes(ix, "geneA")
	if len(rel) != 1 || rel[0].GeneID != "geneB" {
		t.Error(rel)
	}
	if len(RelatedGenes(ix, "nope")) != 0 {
		t.Error("unknown gene has no relatives")
	}
}

func TestCompareOrganisms(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	rows := CompareOrganisms(ix, A, B, T, ScopeCore, 10)
	var got [][2]string
	for _, r := range rows {
		got = append(got, [2]string{r.Gene.GeneID, string(r.Difference)})
	}
	eq(t, got, [][2]string{{"geneB", "b-higher"}, {"geneA", "overlap"}, {"geneD", "not-comparable"}, {"geneRare", "not-comparable"}})
	if rows[2].B != nil || rows[3].A != nil {
		t.Error("unreported side must be nil")
	}
	one := CompareOrganisms(ix, A, B, T, ScopeAll, 1)
	if len(one) != 1 || one[0].Gene.GeneID != "geneC" {
		t.Error(one)
	}
	if len(CompareOrganisms(ix, A, B, T, ScopeCore, 2)) != 2 {
		t.Error("limit")
	}
}
