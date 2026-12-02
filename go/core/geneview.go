package core

// View models for the Gene and Drug class pages. Go computes every number, order and sentence.

import (
	"fmt"
	"sort"
)

// ClassLabel is "Parent / Name" for a subclass, or just the name for a class (or the id if unknown).
func ClassLabel(ix *Index, id string) string {
	var c, parent *DrugClassInfo
	for i := range ix.DrugClasses {
		if ix.DrugClasses[i].ID == id {
			c = &ix.DrugClasses[i]
		}
	}
	if c == nil {
		return id
	}
	if c.ParentID != nil {
		for i := range ix.DrugClasses {
			if ix.DrugClasses[i].ID == *c.ParentID {
				parent = &ix.DrugClasses[i]
			}
		}
	}
	if parent != nil {
		return parent.Name + " / " + c.Name
	}
	return c.Name
}

// GeneList lists genes alphabetically for the picker (intrinsic genes only when scope is "all"), at most 3000.
func GeneList(ix *Index, scope GeneScope) []GeneChoice {
	out := []GeneChoice{}
	for i := range ix.Genes {
		if g := &ix.Genes[i]; inScope(g, scope) {
			out = append(out, GeneChoice{g.GeneID, g.Symbol})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return localeCompare(out[i].Symbol, out[j].Symbol) < 0 })
	if len(out) > 3000 {
		out = out[:3000]
	}
	return out
}

// GeneHeader is the fact sheet of one gene.
type GeneHeader struct {
	GeneID        string   `json:"geneId"`
	Symbol        string   `json:"symbol"`
	Aliases       []string `json:"aliases"`
	Family        string   `json:"family"`
	TypeLabel     string   `json:"typeLabel"`
	ProductName   *string  `json:"productName"`
	Classes       []string `json:"classes"` // "Parent / Name" labels
	RefseqProtein *string  `json:"refseqProtein"`
	ScopeNote     string   `json:"scopeNote"`
}

// OrgRow is one organism's share of isolates carrying the gene (or a class).
type OrgRow struct {
	TaxonID  int      `json:"taxonId"`
	Name     string   `json:"name"`
	Estimate Estimate `json:"estimate"`
}

// GeneView is everything the Gene page needs except the map.
type GeneView struct {
	Header       GeneHeader   `json:"header"`
	Related      []GeneChoice `json:"related"`
	RelatedMore  int          `json:"relatedMore"`
	OrgState     string       `json:"orgState"` // ready | insufficient
	OrgMessage   string       `json:"orgMessage"`
	Organisms    []OrgRow     `json:"organisms"`
	NotReported  []string     `json:"notReported"`
	OrgText      string       `json:"orgText"`
	TrendState   string       `json:"trendState"`
	TrendMessage string       `json:"trendMessage"`
	Trend        []TrendPoint `json:"trend"`
	TrendText    string       `json:"trendText"`
	Failures     []string     `json:"failures"`
	MapOrganisms []Option     `json:"mapOrganisms"`
}

// BuildGeneView computes the Gene page (header, related genes, organisms, pooled trend).
func BuildGeneView(ix *Index, shards []*Shard, t Thresholds, geneID string) (GeneView, error) {
	g, ok := ix.Gene(geneID)
	if !ok {
		return GeneView{}, fmt.Errorf("gene %q is not in the data", geneID)
	}
	v := GeneView{Header: GeneHeader{GeneID: g.GeneID, Symbol: g.Symbol, Aliases: g.Aliases, Family: g.Family, TypeLabel: GeneTypeLabel(g),
		ProductName: g.ProductName, RefseqProtein: g.RefseqProtein, Classes: []string{}}}
	for _, id := range g.DrugClasses {
		v.Header.Classes = append(v.Header.Classes, ClassLabel(ix, id))
	}
	if g.Scope == "plus" {
		v.Header.ScopeNote = "Intrinsic ('plus') gene: carried by most members of a species, so it says little about acquired resistance."
	}
	v.Related = []GeneChoice{}
	rel := RelatedGenes(ix, geneID)
	for i, r := range rel {
		if i < 60 {
			v.Related = append(v.Related, GeneChoice{r.GeneID, r.Symbol})
		}
	}
	if len(rel) > 60 {
		v.RelatedMore = len(rel) - 60
	}

	across := GeneAcross(shards, geneID, t, "")
	v.Organisms = []OrgRow{}
	for _, r := range across.Rows {
		v.Organisms = append(v.Organisms, OrgRow{r.TaxonID, r.Name, r.Estimate})
	}
	v.NotReported = []string{}
	for _, o := range across.NotReported {
		v.NotReported = append(v.NotReported, o.Name)
	}
	if len(v.Organisms) == 0 {
		v.OrgState = "insufficient"
		v.OrgMessage = fmt.Sprintf("%s was seen in fewer than %d isolates of every organism in the data.", g.Symbol, t.MinCellN)
	} else {
		v.OrgState = "ready"
		top := v.Organisms[0]
		v.OrgText = DescribeGeneShare(top.Name, g.Symbol, top.Estimate) + " Organisms are not equally well sampled, so compare percentages with their sample sizes (n)."
	}

	pts := PooledGeneTrend(shards, geneID, t)
	if trimmed := TrimThinEnds([][]TrendPoint{pts}, t); len(trimmed) > 0 {
		pts = trimmed[0]
	}
	solid := 0
	for _, p := range pts {
		if p.Estimate.Flag != FlagHidden {
			solid++
		}
	}
	v.Trend = pts
	if solid < 2 {
		v.TrendState = "insufficient"
		v.TrendMessage = "Fewer than two years have enough isolates for a trend."
	} else {
		v.TrendState = "ready"
		v.TrendText = DescribeTrend(g.Symbol, pts, false) + " Pooled over every organism in the data, weighted by how many isolates each contributed, so this describes the database rather than any real population."
	}
	v.MapOrganisms = []Option{{"0", "All organisms pooled"}}
	for _, s := range shards {
		v.MapOrganisms = append(v.MapOrganisms, Option{fmt.Sprint(s.TaxonID), s.Name})
	}
	v.Failures = []string{}
	return v, nil
}

// GeneOrganismsCSV is the "by organism" table as CSV text.
func GeneOrganismsCSV(symbol string, rows []OrgRow, meta CsvMeta) string {
	t := CsvTable{Title: symbol + ": share of isolates by organism", Columns: append([]string{"organism"}, EstimateColumns...)}
	for _, r := range rows {
		t.Rows = append(t.Rows, append([]Cell{r.Name}, EstimateCells(r.Estimate)...))
	}
	return ToCsv(t, meta)
}

// BuildGeneMap is the Gene page's map: one gene's prevalence (or isolates sampled) per country, for all
// organisms pooled (organismID 0) or one organism.
func BuildGeneMap(ix *Index, shards []*Shard, t Thresholds, geneID string, organismID int, mode string) (MapModel, error) {
	g, ok := ix.Gene(geneID)
	if !ok {
		return MapModel{}, fmt.Errorf("gene %q is not in the data", geneID)
	}
	var shard *Shard
	if organismID != 0 {
		for _, s := range shards {
			if s.TaxonID == organismID {
				shard = s
			}
		}
		if shard == nil {
			return MapModel{}, fmt.Errorf("organism %d is not in the data", organismID)
		}
	}
	var counts []CountryCount
	var prevalence []CountryEstimate
	if shard != nil {
		counts = SampleSizeByCountry(shard, t)
		prevalence, _ = GeneByCountry(shard, geneID, t)
	} else {
		counts = PooledSampleSizeByCountry(shards, t)
		prevalence = PooledGeneByCountry(shards, geneID, t)
	}
	m := MapModel{Mode: mode, Data: []MapDatum{}, Genes: []GeneChoice{}, GeneID: geneID, GeneSymbol: g.Symbol, AriaLabel: "World map for " + g.Symbol}
	if mode == "count" {
		for _, c := range counts {
			m.Data = append(m.Data, MapDatum{ISO3: c.ISO3, Name: CountryName(c.ISO3), N: c.N, Flag: c.Flag})
		}
	} else {
		for _, r := range prevalence {
			e := r.Estimate
			m.Data = append(m.Data, MapDatum{r.ISO3, CountryName(r.ISO3), e.N, e.Flag, &e})
		}
	}
	drawn := DrawnCountries()
	named := []NamedCount{}
	total := 0
	for _, c := range counts {
		named = append(named, NamedCount{CountryName(c.ISO3), c.N})
		total += c.N
	}
	for _, d := range m.Data {
		if d.N > 0 && !drawn[d.ISO3] {
			m.Undrawn++
		}
	}
	name := "pooled"
	if shard != nil {
		name = shard.Name
	}
	m.Narrative = DescribeGeography(name, named, total)
	m.Empty = len(counts) == 0
	return m, nil
}

// ---- drug class ----

// GeneRowInfo is one gene listed under a drug class.
type GeneRowInfo struct {
	GeneID      string   `json:"geneId"`
	Symbol      string   `json:"symbol"`
	Family      string   `json:"family"`
	TypeLabel   string   `json:"typeLabel"`
	Classes     []string `json:"classes"`
	ProductName *string  `json:"productName"`
}

// DrugClassView is everything the Drug class page needs except the per-organism trend.
type DrugClassView struct {
	ClassID         string        `json:"classId"`
	Label           string        `json:"label"`
	Intro           string        `json:"intro"`
	Genes           []GeneRowInfo `json:"genes"`
	OrgState        string        `json:"orgState"` // ready | empty
	OrgMessage      string        `json:"orgMessage"`
	Organisms       []OrgRow      `json:"organisms"`
	OrgText         string        `json:"orgText"`
	TrendOrganisms  []Option      `json:"trendOrganisms"`
	DefaultOrganism int           `json:"defaultOrganism"`
}

// BuildDrugClassView computes the Drug class page.
func BuildDrugClassView(ix *Index, shards []*Shard, t Thresholds, classID string, scope GeneScope) (DrugClassView, error) {
	known := false
	for _, c := range ix.DrugClasses {
		known = known || c.ID == classID
	}
	if !known {
		return DrugClassView{}, fmt.Errorf("drug class %q is not in the data", classID)
	}
	label := ClassLabel(ix, classID)
	v := DrugClassView{ClassID: classID, Label: label, Genes: []GeneRowInfo{}, Organisms: []OrgRow{}, TrendOrganisms: []Option{}}
	genes := GenesForDrugClass(ix, classID, scope)
	tail := " (acquired genes only)"
	if scope == ScopeAll {
		tail = " (including intrinsic genes)"
	}
	v.Intro = fmt.Sprintf("%s genes in the NCBI catalog list %s among their drug classes%s.", FormatCount(len(genes)), label, tail)
	for _, g := range genes {
		v.Genes = append(v.Genes, GeneRowInfo{g.GeneID, g.Symbol, g.Family, GeneTypeLabel(g), TopLevelClassNames(ix, g), g.ProductName})
	}
	for _, r := range OrganismsForDrugClass(shards, classID, t, scope) {
		if r.Estimate.K > 0 {
			v.Organisms = append(v.Organisms, OrgRow{r.TaxonID, r.Name, r.Estimate})
		}
	}
	if len(v.Organisms) == 0 {
		v.OrgState = "empty"
		v.OrgMessage = "No organism in the data carries a gene for this class."
	} else {
		v.OrgState = "ready"
		top := v.Organisms[0]
		if top.Estimate.Shown() {
			v.OrgText = fmt.Sprintf("In the data, %s has the highest share of isolates with a %s gene: %s of %s isolates. Organisms are sampled very unevenly (see the n next to each bar).",
				top.Name, label, FormatCount(top.Estimate.K), FormatCount(top.Estimate.N))
		}
		v.DefaultOrganism = top.TaxonID
	}
	for _, s := range shards {
		v.TrendOrganisms = append(v.TrendOrganisms, Option{fmt.Sprint(s.TaxonID), s.Name})
	}
	if v.DefaultOrganism == 0 && len(shards) > 0 {
		v.DefaultOrganism = shards[0].TaxonID
	}
	return v, nil
}

// DrugClassGenesCSV lists the class's genes (alphabetical) as CSV text.
func DrugClassGenesCSV(v DrugClassView, meta CsvMeta) string {
	t := CsvTable{Title: "Genes listed for " + v.Label, Columns: []string{"gene_id", "symbol", "family", "drug_classes", "description"}}
	for _, g := range v.Genes {
		var desc Cell
		if g.ProductName != nil {
			desc = *g.ProductName
		}
		t.Rows = append(t.Rows, []Cell{g.GeneID, g.Symbol, g.Family, joinSemi(g.Classes), desc})
	}
	return ToCsv(t, meta)
}

// DrugClassOrganismsCSV lists the organisms ranked by share as CSV text.
func DrugClassOrganismsCSV(v DrugClassView, meta CsvMeta) string {
	t := CsvTable{Title: v.Label + ": share of isolates by organism", Columns: append([]string{"organism"}, EstimateColumns...)}
	for _, r := range v.Organisms {
		t.Rows = append(t.Rows, append([]Cell{r.Name}, EstimateCells(r.Estimate)...))
	}
	return ToCsv(t, meta)
}

// ClassTrendModel is the class-level trend for one organism.
type ClassTrendModel struct {
	State    string        `json:"state"` // ready | insufficient | empty
	Message  string        `json:"message"`
	Label    string        `json:"label"`
	Points   []TrendPoint  `json:"points"`
	Text     string        `json:"text"`
	Organism OrganismLabel `json:"organism"`
}

// BuildClassTrend is the prevalence of a drug class per year in one organism.
func BuildClassTrend(ix *Index, s *Shard, t Thresholds, classID string, scope GeneScope) ClassTrendModel {
	label := ClassLabel(ix, classID)
	m := ClassTrendModel{Label: label, Organism: OrganismLabel{s.TaxonID, s.Name}, Points: []TrendPoint{}}
	pts := DrugClassTrend(s, classID, t, scope)
	if trimmed := TrimThinEnds([][]TrendPoint{pts}, t); len(trimmed) > 0 {
		pts = trimmed[0]
	}
	solid := 0
	for _, p := range pts {
		if p.Estimate.Flag != FlagHidden && p.Estimate.K > 0 {
			solid++
		}
	}
	if solid < 2 {
		m.State = "insufficient"
		m.Message = fmt.Sprintf("Fewer than two years with enough %s isolates carrying a %s gene.", s.Name, label)
		return m
	}
	m.State = "ready"
	m.Points = pts
	m.Text = DescribeTrend(label+" genes in "+s.Name, pts, false)
	return m
}
