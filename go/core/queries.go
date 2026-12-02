package core

// Selectors: turn the loaded index + organism shards into the numbers each view shows. Every
// proportion is an Estimate (k, n, CI, flag), so the UI never recomputes statistics.
//
// Two facts about the shipped data that these functions respect:
//  1. A gene missing from an organism's shard was seen in fewer than minCellN isolates there (or none).
//     We never turn "missing" into "0%".
//  2. Counts are broken down by year, by country and by source separately (no cross-tables), so
//     "filter by source" only applies to overall numbers, never to year or country breakdowns.

import (
	"cmp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// GeneScope: "core" = acquired genes only; "all" also counts intrinsic ("plus") genes.
type GeneScope string

// The two scopes.
const (
	ScopeCore GeneScope = "core"
	ScopeAll  GeneScope = "all"
)

// GeneRow is one gene with its estimate.
type GeneRow struct {
	Gene     *GeneInfo `json:"gene"`
	Estimate Estimate  `json:"estimate"`
}

// TrendPoint is one year: isolates collected (the denominator) and the estimate.
type TrendPoint struct {
	Year     int      `json:"year"`
	Isolates int      `json:"isolates"`
	Estimate Estimate `json:"estimate"`
}

// CountryEstimate is one country's estimate.
type CountryEstimate struct {
	ISO3     string   `json:"iso3"`
	Estimate Estimate `json:"estimate"`
}

// CountryCount is the sample size in a country with its confidence bucket.
type CountryCount struct {
	ISO3 string `json:"iso3"`
	N    int    `json:"n"`
	Flag Flag   `json:"flag"`
}

// SourceEstimate is one isolation source's estimate.
type SourceEstimate struct {
	Source   string   `json:"source"`
	Estimate Estimate `json:"estimate"`
}

// DrugClassRow is one drug class with its estimate.
type DrugClassRow struct {
	DrugClass *DrugClassInfo `json:"drugClass"`
	Estimate  Estimate       `json:"estimate"`
}

// OrganismLabel identifies an organism.
type OrganismLabel struct {
	TaxonID int    `json:"taxonId"`
	Name    string `json:"name"`
}

// OrganismEstimate is an organism with an estimate.
type OrganismEstimate struct {
	OrganismLabel
	Estimate Estimate `json:"estimate"`
}

func inScope(g *GeneInfo, scope GeneScope) bool { return scope == ScopeAll || g.Scope == "core" }

// byPrevalence orders shown estimates first (high to low), hidden ones last by count.
func byPrevalence(a, b Estimate) int {
	switch {
	case a.Shown() && b.Shown():
		return cmp.Or(cmp.Compare(b.Pct(), a.Pct()), cmp.Compare(b.K, a.K))
	case a.Shown():
		return -1
	case b.Shown():
		return 1
	}
	return cmp.Compare(b.K, a.K)
}

// geneKN is the numerator and denominator for a gene in one organism, optionally for one source.
func geneKN(s *Shard, g *ShardGene, source string) (k, n int) {
	if source == "" {
		return g.IsolatesWith, s.IsolateCount
	}
	return g.BySource[source], s.BySource[source]
}

// TopGenesOptions control TopGenes. Empty Source means all sources; empty DrugClassID means all classes.
type TopGenesOptions struct {
	Scope       GeneScope
	Source      string
	DrugClassID string
	Text        string
	Limit       int // 0 = no limit
}

// TopGenes ranks the genes carried by an organism's isolates by prevalence.
func TopGenes(ix *Index, s *Shard, t Thresholds, o TopGenesOptions) []GeneRow {
	needle := strings.ToLower(strings.TrimSpace(o.Text))
	rows := []GeneRow{}
	for i := range s.Genes {
		sg := &s.Genes[i]
		gene, ok := ix.Gene(sg.GeneID)
		if !ok || !inScope(gene, o.Scope) {
			continue
		}
		if o.DrugClassID != "" && !slices.Contains(gene.DrugClasses, o.DrugClassID) {
			continue
		}
		if needle != "" {
			parts := []string{gene.Symbol, gene.Family, deref(gene.ProductName)}
			parts = append(parts, gene.Aliases...)
			if !strings.Contains(strings.ToLower(strings.Join(parts, "\n")), needle) {
				continue
			}
		}
		k, n := geneKN(s, sg, o.Source)
		if k == 0 {
			continue // never seen in this slice: nothing to rank
		}
		rows = append(rows, GeneRow{Gene: gene, Estimate: est(k, n, t)})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return cmp.Or(byPrevalence(rows[i].Estimate, rows[j].Estimate), localeCompare(rows[i].Gene.Symbol, rows[j].Gene.Symbol)) < 0
	})
	if o.Limit > 0 && len(rows) > o.Limit {
		rows = rows[:o.Limit]
	}
	return rows
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// GenePrevalence is the share of one gene among an organism's isolates; ok=false if not reported.
func GenePrevalence(s *Shard, geneID string, t Thresholds, source string) (Estimate, bool) {
	g, ok := s.Gene(geneID)
	if !ok {
		return Estimate{}, false
	}
	k, n := geneKN(s, g, source)
	return est(k, n, t), true
}

// yearRange lists every year from the first to the last with data (gaps included).
func yearRange(byYear map[string]int) []int {
	if len(byYear) == 0 {
		return nil
	}
	lo, hi := 1<<31-1, -1<<31
	for k := range byYear {
		y, _ := strconv.Atoi(k)
		lo, hi = min(lo, y), max(hi, y)
	}
	years := make([]int, 0, hi-lo+1)
	for y := lo; y <= hi; y++ {
		years = append(years, y)
	}
	return years
}

// TrimThinEnds drops leading and trailing years with fewer than MinCellN isolates from several series
// that share the same denominators, so every series is cut in the same place. Gaps inside are kept.
func TrimThinEnds(series [][]TrendPoint, t Thresholds) [][]TrendPoint {
	if len(series) == 0 {
		return series
	}
	ref := series[0]
	start, end := 0, len(ref)-1
	for start <= end && ref[start].Isolates < t.MinCellN {
		start++
	}
	for end >= start && ref[end].Isolates < t.MinCellN {
		end--
	}
	if start > end {
		return series // nothing has enough isolates: leave as is (the panel will say so)
	}
	out := make([][]TrendPoint, len(series))
	for i, pts := range series {
		out[i] = pts[start : end+1]
	}
	return out
}

// YearCount is isolates in one year.
type YearCount struct {
	Year     int `json:"year"`
	Isolates int `json:"isolates"`
}

// IsolatesPerYear lists isolates per year over a continuous range (years with none are 0).
func IsolatesPerYear(s *Shard) []YearCount {
	out := []YearCount{}
	for _, y := range yearRange(s.ByYear) {
		out = append(out, YearCount{y, s.ByYear[strconv.Itoa(y)]})
	}
	return out
}

func trend(s *Shard, perYear map[string]int, t Thresholds) []TrendPoint {
	out := []TrendPoint{}
	for _, y := range yearRange(s.ByYear) {
		key := strconv.Itoa(y)
		n := s.ByYear[key]
		out = append(out, TrendPoint{y, n, est(perYear[key], n, t)})
	}
	return out
}

// GeneTrend is a gene's prevalence per year; thin years come back hidden so they draw as gaps.
func GeneTrend(s *Shard, geneID string, t Thresholds) ([]TrendPoint, bool) {
	g, ok := s.Gene(geneID)
	if !ok {
		return nil, false
	}
	return trend(s, g.ByYear, t), true
}

func countsDesc(m map[string]int) []string {
	keys := sortedKeys(m)
	sort.SliceStable(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	return keys
}

// GeneByCountry is a gene's prevalence in each country, largest sample first.
func GeneByCountry(s *Shard, geneID string, t Thresholds) ([]CountryEstimate, bool) {
	g, ok := s.Gene(geneID)
	if !ok {
		return nil, false
	}
	out := []CountryEstimate{}
	for _, iso := range countsDesc(s.ByCountry) {
		out = append(out, CountryEstimate{iso, est(g.ByCountry[iso], s.ByCountry[iso], t)})
	}
	return out, true
}

// SampleSizeByCountry lists isolates per country with their confidence bucket.
func SampleSizeByCountry(s *Shard, t Thresholds) []CountryCount {
	out := []CountryCount{}
	for _, iso := range countsDesc(s.ByCountry) {
		out = append(out, CountryCount{iso, s.ByCountry[iso], FlagFor(s.ByCountry[iso], t)})
	}
	return out
}

// GeneBySource is a gene's prevalence within each isolation source, in the fixed source order.
func GeneBySource(s *Shard, geneID string, t Thresholds) ([]SourceEstimate, bool) {
	g, ok := s.Gene(geneID)
	if !ok {
		return nil, false
	}
	out := []SourceEstimate{}
	for _, src := range IsolationSources {
		if s.BySource[src] > 0 {
			out = append(out, SourceEstimate{src, est(g.BySource[src], s.BySource[src], t)})
		}
	}
	return out, true
}

// SourceShares is how an organism's isolates split across isolation sources.
func SourceShares(s *Shard, t Thresholds) []SourceEstimate {
	out := []SourceEstimate{}
	for _, src := range IsolationSources {
		if s.BySource[src] > 0 {
			out = append(out, SourceEstimate{src, est(s.BySource[src], s.IsolateCount, t)})
		}
	}
	return out
}

// Coverage is the share of isolates with a known year and a known country.
type Coverage struct {
	WithYear    Estimate `json:"withYear"`
	WithCountry Estimate `json:"withCountry"`
}

// OrganismCoverage computes data coverage for an organism.
func OrganismCoverage(s *Shard, t Thresholds) Coverage {
	return Coverage{
		WithYear:    est(sumValues(s.ByYear), s.IsolateCount, t),
		WithCountry: est(sumValues(s.ByCountry), s.IsolateCount, t),
	}
}

// ---- drug classes ----

func classTotals(s *Shard, scope GeneScope) map[string]int {
	if scope == ScopeCore {
		return s.DrugClassIsolates
	}
	return s.DrugClassIsolatesAll
}

// DrugClassRows is the share of isolates carrying >=1 gene per class ("class") or subclass ("subclass").
func DrugClassRows(ix *Index, s *Shard, t Thresholds, scope GeneScope, level string) []DrugClassRow {
	totals := classTotals(s, scope)
	rows := []DrugClassRow{}
	for i := range ix.DrugClasses {
		dc := &ix.DrugClasses[i]
		if (dc.ParentID == nil) != (level == "class") {
			continue
		}
		if k := totals[dc.ID]; k > 0 {
			rows = append(rows, DrugClassRow{dc, est(k, s.IsolateCount, t)})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return cmp.Or(byPrevalence(rows[i].Estimate, rows[j].Estimate), localeCompare(rows[i].DrugClass.Name, rows[j].DrugClass.Name)) < 0
	})
	return rows
}

// DrugClassTrend is the prevalence of a drug class per year in one organism.
func DrugClassTrend(s *Shard, classID string, t Thresholds, scope GeneScope) []TrendPoint {
	table := s.DrugClassByYearAll
	if scope == ScopeCore {
		table = s.DrugClassByYear
	}
	return trend(s, table[classID], t)
}

// MatrixOrganism is one heatmap row label.
type MatrixOrganism struct {
	OrganismLabel
	IsolateCount int `json:"isolateCount"`
}

// DrugClassMatrix is the organism x drug-class table for the heatmap.
type DrugClassMatrix struct {
	Organisms []MatrixOrganism `json:"organisms"`
	Classes   []*DrugClassInfo `json:"classes"`
	Cells     [][]Estimate     `json:"cells"`
}

// BuildDrugClassMatrix builds the heatmap table (top-level classes seen in at least one organism).
func BuildDrugClassMatrix(ix *Index, shards []*Shard, t Thresholds, scope GeneScope) DrugClassMatrix {
	ordered := slices.Clone(shards)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].IsolateCount > ordered[j].IsolateCount })
	classes := []*DrugClassInfo{}
	for i := range ix.DrugClasses {
		dc := &ix.DrugClasses[i]
		if dc.ParentID != nil {
			continue
		}
		for _, s := range ordered {
			if classTotals(s, scope)[dc.ID] > 0 {
				classes = append(classes, dc)
				break
			}
		}
	}
	sort.SliceStable(classes, func(i, j int) bool { return localeCompare(classes[i].Name, classes[j].Name) < 0 })
	m := DrugClassMatrix{Organisms: []MatrixOrganism{}, Classes: classes, Cells: [][]Estimate{}}
	for _, s := range ordered {
		m.Organisms = append(m.Organisms, MatrixOrganism{OrganismLabel{s.TaxonID, s.Name}, s.IsolateCount})
		row := make([]Estimate, len(classes))
		for j, dc := range classes {
			row[j] = est(classTotals(s, scope)[dc.ID], s.IsolateCount, t)
		}
		m.Cells = append(m.Cells, row)
	}
	return m
}

// GenesForDrugClass lists genes conferring resistance to a class or subclass under the chosen scope.
func GenesForDrugClass(ix *Index, classID string, scope GeneScope) []*GeneInfo {
	out := []*GeneInfo{}
	for i := range ix.Genes {
		g := &ix.Genes[i]
		if inScope(g, scope) && slices.Contains(g.DrugClasses, classID) {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return localeCompare(out[i].Symbol, out[j].Symbol) < 0 })
	return out
}

func sortOrganismEstimates(rows []OrganismEstimate) {
	sort.SliceStable(rows, func(i, j int) bool {
		return cmp.Or(byPrevalence(rows[i].Estimate, rows[j].Estimate), localeCompare(rows[i].Name, rows[j].Name)) < 0
	})
}

// OrganismsForDrugClass ranks organisms by the share of isolates carrying >=1 gene for a class.
func OrganismsForDrugClass(shards []*Shard, classID string, t Thresholds, scope GeneScope) []OrganismEstimate {
	rows := make([]OrganismEstimate, 0, len(shards))
	for _, s := range shards {
		rows = append(rows, OrganismEstimate{OrganismLabel{s.TaxonID, s.Name}, est(classTotals(s, scope)[classID], s.IsolateCount, t)})
	}
	sortOrganismEstimates(rows)
	return rows
}

// ---- gene view ----

// GeneAcrossOrganisms lists organisms that carry a gene and, apart, those that do not report it.
type GeneAcrossOrganisms struct {
	Rows        []OrganismEstimate `json:"rows"`
	NotReported []OrganismLabel    `json:"notReported"`
}

// GeneAcross ranks organisms by prevalence of a gene; organisms that do not report it are listed apart.
func GeneAcross(shards []*Shard, geneID string, t Thresholds, source string) GeneAcrossOrganisms {
	res := GeneAcrossOrganisms{Rows: []OrganismEstimate{}, NotReported: []OrganismLabel{}}
	for _, s := range shards {
		e, ok := GenePrevalence(s, geneID, t, source)
		if !ok || e.K == 0 {
			res.NotReported = append(res.NotReported, OrganismLabel{s.TaxonID, s.Name})
		} else {
			res.Rows = append(res.Rows, OrganismEstimate{OrganismLabel{s.TaxonID, s.Name}, e})
		}
	}
	sortOrganismEstimates(res.Rows)
	return res
}

// PooledGeneTrend is one gene's prevalence per year pooled over all loaded organisms. This mixes
// organisms in proportion to how many isolates each contributed, so it describes the database, not any
// real population. Organisms that do not report the gene add 0 to the numerator.
func PooledGeneTrend(shards []*Shard, geneID string, t Thresholds) []TrendPoint {
	k, n := map[string]int{}, map[string]int{}
	for _, s := range shards {
		for y, c := range s.ByYear {
			n[y] += c
		}
		if g, ok := s.Gene(geneID); ok {
			for y, c := range g.ByYear {
				k[y] += c
			}
		}
	}
	out := []TrendPoint{}
	for _, y := range yearRange(n) {
		key := strconv.Itoa(y)
		out = append(out, TrendPoint{y, n[key], est(k[key], n[key], t)})
	}
	return out
}

// PooledGeneByCountry is one gene's prevalence per country pooled over all loaded organisms.
func PooledGeneByCountry(shards []*Shard, geneID string, t Thresholds) []CountryEstimate {
	k, n := map[string]int{}, map[string]int{}
	for _, s := range shards {
		for c, v := range s.ByCountry {
			n[c] += v
		}
		if g, ok := s.Gene(geneID); ok {
			for c, v := range g.ByCountry {
				k[c] += v
			}
		}
	}
	out := []CountryEstimate{}
	for _, c := range countsDesc(n) {
		out = append(out, CountryEstimate{c, est(k[c], n[c], t)})
	}
	return out
}

// PooledSampleSizeByCountry is isolates per country pooled over all loaded organisms.
func PooledSampleSizeByCountry(shards []*Shard, t Thresholds) []CountryCount {
	n := map[string]int{}
	for _, s := range shards {
		for c, v := range s.ByCountry {
			n[c] += v
		}
	}
	out := []CountryCount{}
	for _, c := range countsDesc(n) {
		out = append(out, CountryCount{c, n[c], FlagFor(n[c], t)})
	}
	return out
}

// CountrySkew says which single country contributes the most isolates for an organism.
type CountrySkew struct {
	TaxonID       int    `json:"taxonId"`
	Name          string `json:"name"`
	KnownCountryN int    `json:"knownCountryN"`
	TopCountry    string `json:"topCountry"`
	TopCountryN   int    `json:"topCountryN"`
}

// CountrySkews lists, per organism, its biggest contributing country; most concentrated first.
func CountrySkews(shards []*Shard) []CountrySkew {
	rows := []CountrySkew{}
	for _, s := range shards {
		order := countsDesc(s.ByCountry)
		if len(order) == 0 {
			continue
		}
		rows = append(rows, CountrySkew{s.TaxonID, s.Name, sumValues(s.ByCountry), order[0], s.ByCountry[order[0]]})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return float64(rows[i].TopCountryN)/float64(rows[i].KnownCountryN) > float64(rows[j].TopCountryN)/float64(rows[j].KnownCountryN)
	})
	return rows
}

// RelatedGenes lists the other genes in the same family.
func RelatedGenes(ix *Index, geneID string) []*GeneInfo {
	gene, ok := ix.Gene(geneID)
	if !ok {
		return []*GeneInfo{}
	}
	out := []*GeneInfo{}
	for i := range ix.Genes {
		if g := &ix.Genes[i]; g.Family == gene.Family && g.GeneID != geneID {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return localeCompare(out[i].Symbol, out[j].Symbol) < 0 })
	return out
}

// ---- compare mode ----

// Difference says whether two organisms clearly differ for a gene.
type Difference string

// The four outcomes.
const (
	AHigher       Difference = "a-higher"
	BHigher       Difference = "b-higher"
	Overlap       Difference = "overlap"
	NotComparable Difference = "not-comparable"
)

// CompareRow is one gene for two organisms; A or B is nil if that organism does not report the gene.
type CompareRow struct {
	Gene       *GeneInfo  `json:"gene"`
	A          *Estimate  `json:"a"`
	B          *Estimate  `json:"b"`
	Difference Difference `json:"difference"`
}

// CompareOrganisms puts two organisms side by side; a difference is flagged only when the CIs do not overlap.
func CompareOrganisms(ix *Index, a, b *Shard, t Thresholds, scope GeneScope, limit int) []CompareRow {
	// Same iteration order as the TS Set: a's genes first, then b's new ones.
	var ids []string
	seen := map[string]bool{}
	for _, sh := range []*Shard{a, b} {
		for _, g := range sh.Genes {
			if !seen[g.GeneID] {
				seen[g.GeneID] = true
				ids = append(ids, g.GeneID)
			}
		}
	}
	type scored struct {
		row  CompareRow
		rank float64
	}
	var all []scored
	for _, id := range ids {
		gene, ok := ix.Gene(id)
		if !ok || !inScope(gene, scope) {
			continue
		}
		ea, oka := GenePrevalence(a, id, t, "")
		eb, okb := GenePrevalence(b, id, t, "")
		row := CompareRow{Gene: gene, Difference: NotComparable}
		rank := 0.0
		if oka {
			row.A = &ea
			if ea.Shown() {
				rank = max(rank, ea.Pct())
			}
		}
		if okb {
			row.B = &eb
			if eb.Shown() {
				rank = max(rank, eb.Pct())
			}
		}
		if oka && okb && ea.Shown() && eb.Shown() {
			switch {
			case IntervalsOverlap(ea, eb):
				row.Difference = Overlap
			case ea.Pct() > eb.Pct():
				row.Difference = AHigher
			default:
				row.Difference = BHigher
			}
		}
		all = append(all, scored{row, rank})
	}
	sort.SliceStable(all, func(i, j int) bool {
		return cmp.Or(cmp.Compare(all[j].rank, all[i].rank), localeCompare(all[i].row.Gene.Symbol, all[j].row.Gene.Symbol)) < 0
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	out := make([]CompareRow, len(all))
	for i, x := range all {
		out[i] = x.row
	}
	return out
}
