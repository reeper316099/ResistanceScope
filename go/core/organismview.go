package core

// View models for the Organism page. Go computes every number, ordering and sentence; the page draws them.

import (
	"fmt"
	"math"
	"sort"
)

// SourceLabels are the display names of the isolation sources.
var SourceLabels = map[string]string{
	"clinical": "Clinical / human", "food": "Food", "environmental": "Environmental",
	"animal": "Animal / livestock", "other": "Other / unknown",
}

// SourceLabel returns the display name of a source ("" for none).
func SourceLabel(s string) string { return SourceLabels[s] }

// TopLevelClassNames lists a gene's top-level drug class names (subclasses are folded into their class).
func TopLevelClassNames(ix *Index, g *GeneInfo) []string {
	byID := map[string]*DrugClassInfo{}
	for i := range ix.DrugClasses {
		byID[ix.DrugClasses[i].ID] = &ix.DrugClasses[i]
	}
	seen := map[string]bool{}
	var names []string
	for _, id := range g.DrugClasses {
		if c := byID[id]; c != nil && c.ParentID == nil && !seen[c.Name] {
			seen[c.Name] = true
			names = append(names, c.Name)
		}
	}
	sort.Strings(names)
	if names == nil {
		names = []string{}
	}
	return names
}

// GeneTypeLabel is the display text for unusual gene types ("" for ordinary genes).
func GeneTypeLabel(g *GeneInfo) string {
	switch g.GeneType {
	case "point_mutation":
		return "point mutation"
	case "point_disruption":
		return "gene disrupted (stop/frameshift)"
	}
	return ""
}

// OrganismFilter holds the user's choices for the gene table.
type OrganismFilter struct {
	Scope       GeneScope
	Source      string // "" = all sources
	DrugClassID string // "" = all classes
	Text        string
}

// Facts are the header card fields.
type Facts struct {
	TaxonID      int     `json:"taxonId"`
	Name         string  `json:"name"`
	CommonName   *string `json:"commonName"`
	IsolateCount int     `json:"isolateCount"`
	Years        string  `json:"years"`
}

// ClassBar is one drug-class bar.
type ClassBar struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Estimate Estimate `json:"estimate"`
}

// Sparkline is a gene's trend in compact form (the page draws a tiny line from it): P holds the share per year
// (rounded to 4 decimals, -1 where the year has too few isolates) and Flags one letter per year:
// "o" ok, "l" low confidence, "h" hidden. The years are shared by every row (OrganismView.SparkYears).
type Sparkline struct {
	P     []float64 `json:"p"`
	Flags string    `json:"flags"`
}

// GeneTableRow is one row of the gene table.
type GeneTableRow struct {
	GeneID    string    `json:"geneId"`
	Symbol    string    `json:"symbol"`
	Family    string    `json:"family"`
	TypeLabel string    `json:"typeLabel"`
	Classes   []string  `json:"classes"`
	Estimate  Estimate  `json:"estimate"`
	Spark     Sparkline `json:"spark"` // always all isolates (the data cannot split years by source)
}

// OrganismView is everything the Organism page needs except the trend chart and the map.
type OrganismView struct {
	Facts           Facts          `json:"facts"`
	Coverage        Coverage       `json:"coverage"`
	CoverageText    string         `json:"coverageText"`
	Sources         []SourceBar    `json:"sources"`
	SourceNote      string         `json:"sourceNote"`
	Classes         []ClassBar     `json:"classes"`
	ClassesState    string         `json:"classesState"` // ready | empty | insufficient
	ClassesText     string         `json:"classesText"`
	ClassOptions    []Option       `json:"classOptions"`
	SparkYears      []int          `json:"sparkYears"`
	Genes           []GeneTableRow `json:"genes"`
	GenesText       string         `json:"genesText"`
	DefaultTrendIDs []string       `json:"defaultTrendIds"`
}

// SourceBar is one isolation source with its share of isolates.
type SourceBar struct {
	Source   string   `json:"source"`
	Label    string   `json:"label"`
	Estimate Estimate `json:"estimate"`
}

func geneRows(ix *Index, s *Shard, t Thresholds, f OrganismFilter) []GeneRow {
	return TopGenes(ix, s, t, TopGenesOptions{Scope: f.Scope, Source: f.Source, DrugClassID: f.DrugClassID, Text: f.Text})
}

// BuildOrganismView computes the header, sources, drug classes and gene table for one organism.
func BuildOrganismView(ix *Index, s *Shard, t Thresholds, f OrganismFilter) OrganismView {
	var org *OrganismInfo
	for i := range ix.Organisms {
		if ix.Organisms[i].TaxonID == s.TaxonID {
			org = &ix.Organisms[i]
		}
	}
	years := "not available"
	if org != nil && org.YearMin != nil && org.YearMax != nil {
		years = fmt.Sprintf("%d–%d", *org.YearMin, *org.YearMax)
	}
	v := OrganismView{Facts: Facts{TaxonID: s.TaxonID, Name: s.Name, IsolateCount: s.IsolateCount, Years: years}}
	if org != nil {
		v.Facts.CommonName = org.CommonName
	}
	v.Coverage = OrganismCoverage(s, t)
	v.CoverageText = DescribeCoverage(v.Coverage.WithYear, v.Coverage.WithCountry)

	v.Sources = []SourceBar{}
	for _, r := range SourceShares(s, t) {
		v.Sources = append(v.Sources, SourceBar{r.Source, SourceLabel(r.Source), r.Estimate})
	}
	if f.Source != "" {
		v.SourceNote = fmt.Sprintf("Showing only %s isolates in the gene table (%s isolates). Trends, drug classes and the map cannot be split by source in this data and still show all isolates.",
			SourceLabel(f.Source), FormatCount(s.BySource[f.Source]))
	}

	classRows := DrugClassRows(ix, s, t, f.Scope, "class")
	v.ClassOptions = []Option{{"", "All drug classes"}}
	for _, r := range classRows {
		v.ClassOptions = append(v.ClassOptions, Option{r.DrugClass.ID, r.DrugClass.Name})
	}
	top := classRows
	if len(top) > 14 {
		top = top[:14]
	}
	v.Classes = []ClassBar{}
	var named []NameEstimate
	for _, r := range top {
		v.Classes = append(v.Classes, ClassBar{r.DrugClass.ID, r.DrugClass.Name, r.Estimate})
		named = append(named, NameEstimate{r.DrugClass.Name, r.Estimate})
	}
	switch {
	case len(top) == 0:
		v.ClassesState = "empty"
	case s.IsolateCount < t.MinCellN:
		v.ClassesState = "insufficient"
	default:
		v.ClassesState = "ready"
		v.ClassesText = DescribeDrugClasses(s.Name, named)
	}

	rows := geneRows(ix, s, t, f)
	v.Genes = []GeneTableRow{}
	var sym []SymbolEstimate
	for _, r := range rows {
		spark := Sparkline{P: []float64{}}
		if pts, ok := GeneTrend(s, r.Gene.GeneID, t); ok {
			for _, p := range pts {
				switch {
				case !p.Estimate.Shown():
					spark.P, spark.Flags = append(spark.P, -1), spark.Flags+"h"
				case p.Estimate.Flag == FlagLow:
					spark.P, spark.Flags = append(spark.P, math.Round(p.Estimate.Pct()*1e4)/1e4), spark.Flags+"l"
				default:
					spark.P, spark.Flags = append(spark.P, math.Round(p.Estimate.Pct()*1e4)/1e4), spark.Flags+"o"
				}
			}
		}
		v.Genes = append(v.Genes, GeneTableRow{r.Gene.GeneID, r.Gene.Symbol, r.Gene.Family, GeneTypeLabel(r.Gene), TopLevelClassNames(ix, r.Gene), r.Estimate, spark})
		sym = append(sym, SymbolEstimate{r.Gene.Symbol, r.Estimate})
	}
	v.SparkYears = []int{}
	for _, y := range yearRange(s.ByYear) {
		v.SparkYears = append(v.SparkYears, y)
	}
	n := s.IsolateCount
	if f.Source != "" {
		n = s.BySource[f.Source]
	}
	v.GenesText = DescribeTopGenes(s.Name, sym, n)
	// Default trend genes: the three most common genes over all isolates (not filtered by source).
	v.DefaultTrendIDs = []string{}
	for _, r := range geneRows(ix, s, t, OrganismFilter{Scope: f.Scope}) {
		if len(v.DefaultTrendIDs) < 3 {
			v.DefaultTrendIDs = append(v.DefaultTrendIDs, r.Gene.GeneID)
		}
	}
	return v
}

// GenesCSV is the gene table as CSV text, in the default (prevalence) order.
func GenesCSV(v OrganismView, f OrganismFilter, meta CsvMeta) string {
	title := v.Facts.Name + ": resistance genes"
	if f.Source != "" {
		title += " (" + SourceLabel(f.Source) + " isolates only)"
	}
	t := CsvTable{Title: title, Columns: append([]string{"gene_id", "symbol", "family", "drug_classes"}, EstimateColumns...)}
	for _, r := range v.Genes {
		t.Rows = append(t.Rows, append([]Cell{r.GeneID, r.Symbol, r.Family, joinSemi(r.Classes)}, EstimateCells(r.Estimate)...))
	}
	return ToCsv(t, meta)
}

func joinSemi(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}

// ---- trend ----

// TrendSeries is one gene's per-year estimates.
type TrendSeries struct {
	ID     string       `json:"id"`
	Label  string       `json:"label"`
	Points []TrendPoint `json:"points"`
}

// TrendModel is the trend panel: lines with bands, a companion isolates-per-year bar, and sentences.
type TrendModel struct {
	State   string        `json:"state"` // ready | empty | insufficient
	Message string        `json:"message"`
	Series  []TrendSeries `json:"series"`
	Texts   []string      `json:"texts"`
}

// BuildTrend draws up to five genes over the years (thin years at both ends are trimmed, inner gaps kept).
func BuildTrend(ix *Index, s *Shard, t Thresholds, geneIDs []string) TrendModel {
	dated := len(s.ByYear)
	m := TrendModel{Series: []TrendSeries{}, Texts: []string{}}
	for _, id := range geneIDs {
		if len(m.Series) == 5 {
			break
		}
		gene, ok := ix.Gene(id)
		pts, ok2 := GeneTrend(s, id, t)
		if ok && ok2 {
			m.Series = append(m.Series, TrendSeries{id, gene.Symbol, pts})
		}
	}
	all := make([][]TrendPoint, len(m.Series))
	for i, x := range m.Series {
		all[i] = x.Points
	}
	for i, tp := range TrimThinEnds(all, t) {
		m.Series[i].Points = tp
	}
	switch {
	case dated < 2:
		m.State = "insufficient"
		m.Message = fmt.Sprintf("Only %d collection year(s) with isolates, so no trend can be drawn.", dated)
	case len(m.Series) == 0:
		m.State = "empty"
		m.Message = "Tick genes in the table (up to 5) to see their trend."
	default:
		m.State = "ready"
		for _, x := range m.Series {
			m.Texts = append(m.Texts, DescribeTrend(x.Label, x.Points, true))
		}
		gaps := 0
		for _, p := range m.Series[0].Points {
			if p.Estimate.Flag == FlagHidden {
				gaps++
			}
		}
		if gaps > 0 {
			m.Texts = append(m.Texts, fmt.Sprintf("%d year(s) inside this range have too few isolates and are left as gaps. Years with more isolates are more reliable: see the bars below the chart.", gaps))
		} else {
			m.Texts = append(m.Texts, "Years with more isolates are more reliable: see the bars below the chart.")
		}
	}
	return m
}

// ---- map ----

// MapDatum is one country on the map.
type MapDatum struct {
	ISO3     string    `json:"iso3"`
	Name     string    `json:"name"`
	N        int       `json:"n"`
	Flag     Flag      `json:"flag"`
	Estimate *Estimate `json:"estimate,omitempty"` // prevalence mode only
}

// GeneChoice is one gene in the map's gene picker.
type GeneChoice struct {
	ID     string `json:"id"`
	Symbol string `json:"symbol"`
}

// MapModel is the Geography panel's data.
type MapModel struct {
	Mode       string       `json:"mode"` // count | prevalence
	Empty      bool         `json:"empty"`
	Data       []MapDatum   `json:"data"`
	Undrawn    int          `json:"undrawn"`
	GeneID     string       `json:"geneId"`
	GeneSymbol string       `json:"geneSymbol"`
	Genes      []GeneChoice `json:"genes"`
	AriaLabel  string       `json:"ariaLabel"`
	Narrative  string       `json:"narrative"`
}

// BuildMap returns the map data for "count" (isolates sampled) or "prevalence" (one gene per country).
func BuildMap(ix *Index, s *Shard, t Thresholds, scope GeneScope, mode, geneID string) MapModel {
	m := MapModel{Mode: mode, Data: []MapDatum{}, Genes: []GeneChoice{}, Empty: len(s.ByCountry) == 0}
	rows := geneRows(ix, s, t, OrganismFilter{Scope: scope})
	for i, r := range rows {
		if i < 40 {
			m.Genes = append(m.Genes, GeneChoice{r.Gene.GeneID, r.Gene.Symbol})
		}
	}
	if mode == "prevalence" {
		if geneID == "" && len(rows) > 0 {
			geneID = rows[0].Gene.GeneID
		}
		m.GeneID = geneID
		if g, ok := ix.Gene(geneID); ok {
			m.GeneSymbol = g.Symbol
		}
		if cs, ok := GeneByCountry(s, geneID, t); ok {
			for _, c := range cs {
				e := c.Estimate
				m.Data = append(m.Data, MapDatum{c.ISO3, CountryName(c.ISO3), e.N, e.Flag, &e})
			}
		}
		m.AriaLabel = fmt.Sprintf("World map of %s prevalence in %s per country", orDefault(m.GeneSymbol, "gene"), s.Name)
	} else {
		for _, c := range SampleSizeByCountry(s, t) {
			m.Data = append(m.Data, MapDatum{ISO3: c.ISO3, Name: CountryName(c.ISO3), N: c.N, Flag: c.Flag})
		}
		m.AriaLabel = fmt.Sprintf("World map of %s isolates per country", s.Name)
	}
	drawn := DrawnCountries()
	for _, d := range m.Data {
		if d.N > 0 && !drawn[d.ISO3] {
			m.Undrawn++
		}
	}
	var named []NamedCount
	for _, c := range SampleSizeByCountry(s, t) {
		named = append(named, NamedCount{CountryName(c.ISO3), c.N})
	}
	m.Narrative = DescribeGeography(s.Name, named, s.IsolateCount)
	if mode == "prevalence" && m.GeneSymbol != "" {
		m.Narrative += fmt.Sprintf(" Colours show the share of isolates in each country carrying %s; countries with few isolates are hatched or gray.", m.GeneSymbol)
	}
	return m
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// OrganismChoice is one entry of the organism picker.
type OrganismChoice struct {
	TaxonID      int    `json:"taxonId"`
	Label        string `json:"label"`
	Name         string `json:"name"`
	IsolateCount int    `json:"isolateCount"`
}

// OrganismChoices lists organisms by number of isolates (largest first) for the picker.
func OrganismChoices(ix *Index) []OrganismChoice {
	out := make([]OrganismChoice, 0, len(ix.Organisms))
	for _, o := range ix.Organisms {
		out = append(out, OrganismChoice{o.TaxonID, fmt.Sprintf("%s (%s isolates)", o.Name, FormatCount(o.IsolateCount)), o.Name, o.IsolateCount})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].IsolateCount > out[j].IsolateCount })
	return out
}
