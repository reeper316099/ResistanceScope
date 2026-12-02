package core

// View models for the Overview page: the organism x drug-class heatmap (arranged by the user's sort
// choices) and the two-organism comparison. The page only draws what these return.

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Option is one entry of a select box.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// OverviewModel is everything the heatmap panel needs.
type OverviewModel struct {
	Matrix        DrugClassMatrix `json:"matrix"`
	ColumnOptions []Option        `json:"columnOptions"`
	RowOptions    []Option        `json:"rowOptions"`
	Narrative     string          `json:"narrative"`
}

// ArrangeMatrix reorders and trims a matrix. colSort: "highest" | "name" | "org:<taxonId>".
// rowSort: "isolates" | "name" | "class:<id>". colLimit <= 0 means all columns.
func ArrangeMatrix(m DrugClassMatrix, colSort, rowSort string, colLimit int) DrugClassMatrix {
	pOf := func(ri, ci int) float64 {
		if ri < 0 || ci < 0 || ri >= len(m.Cells) || ci >= len(m.Cells[ri]) {
			return -1
		}
		if e := m.Cells[ri][ci]; e.Shown() {
			return e.Pct()
		}
		return -1
	}
	colOrder := make([]int, len(m.Classes))
	for i := range colOrder {
		colOrder[i] = i
	}
	switch {
	case colSort == "name":
		sort.SliceStable(colOrder, func(a, b int) bool {
			return localeCompare(m.Classes[colOrder[a]].Name, m.Classes[colOrder[b]].Name) < 0
		})
	case strings.HasPrefix(colSort, "org:"):
		ri := slices.IndexFunc(m.Organisms, func(o MatrixOrganism) bool { return strconv.Itoa(o.TaxonID) == colSort[4:] })
		sort.SliceStable(colOrder, func(a, b int) bool { return pOf(ri, colOrder[a]) > pOf(ri, colOrder[b]) })
	default: // highest prevalence anywhere
		best := func(ci int) float64 {
			v := -1.0
			for ri := range m.Organisms {
				v = max(v, pOf(ri, ci))
			}
			return v
		}
		sort.SliceStable(colOrder, func(a, b int) bool { return best(colOrder[a]) > best(colOrder[b]) })
	}
	if colLimit > 0 && len(colOrder) > colLimit {
		colOrder = colOrder[:colLimit]
	}
	rowOrder := make([]int, len(m.Organisms))
	for i := range rowOrder {
		rowOrder[i] = i
	}
	switch {
	case rowSort == "name":
		sort.SliceStable(rowOrder, func(a, b int) bool {
			return localeCompare(m.Organisms[rowOrder[a]].Name, m.Organisms[rowOrder[b]].Name) < 0
		})
	case strings.HasPrefix(rowSort, "class:"):
		ci := slices.IndexFunc(m.Classes, func(c *DrugClassInfo) bool { return c.ID == rowSort[6:] })
		sort.SliceStable(rowOrder, func(a, b int) bool { return pOf(rowOrder[a], ci) > pOf(rowOrder[b], ci) })
	}
	out := DrugClassMatrix{Organisms: []MatrixOrganism{}, Classes: []*DrugClassInfo{}, Cells: [][]Estimate{}}
	for _, ci := range colOrder {
		out.Classes = append(out.Classes, m.Classes[ci])
	}
	for _, ri := range rowOrder {
		out.Organisms = append(out.Organisms, m.Organisms[ri])
		row := make([]Estimate, 0, len(colOrder))
		for _, ci := range colOrder {
			row = append(row, m.Cells[ri][ci])
		}
		out.Cells = append(out.Cells, row)
	}
	return out
}

// BuildOverview arranges the matrix and writes the "what this shows" sentence from the arranged cells.
func BuildOverview(ix *Index, shards []*Shard, t Thresholds, scope GeneScope, colSort, rowSort string, colLimit int) OverviewModel {
	full := BuildDrugClassMatrix(ix, shards, t, scope)
	arranged := ArrangeMatrix(full, colSort, rowSort, colLimit)
	res := OverviewModel{Matrix: arranged, ColumnOptions: []Option{{"highest", "Highest prevalence anywhere"}, {"name", "Name"}}, RowOptions: []Option{{"isolates", "Number of isolates"}, {"name", "Name"}}}
	for _, o := range full.Organisms {
		res.ColumnOptions = append(res.ColumnOptions, Option{"org:" + strconv.Itoa(o.TaxonID), "Prevalence in " + o.Name})
	}
	for _, c := range full.Classes {
		res.RowOptions = append(res.RowOptions, Option{"class:" + c.ID, "Prevalence of " + c.Name})
	}
	type cell struct {
		org, cls string
		e        Estimate
	}
	var cells []cell
	for ri, o := range arranged.Organisms {
		for ci, c := range arranged.Classes {
			if e := arranged.Cells[ri][ci]; e.Shown() && e.Flag == FlagOK {
				cells = append(cells, cell{o.Name, c.Name, e})
			}
		}
	}
	sort.SliceStable(cells, func(i, j int) bool { return cells[i].e.Pct() > cells[j].e.Pct() })
	if len(cells) == 0 {
		res.Narrative = "No cell has enough isolates to summarise."
	} else {
		b := cells[0]
		res.Narrative = fmt.Sprintf("In the data, the highest share among well-sampled cells is %s in %s: %s of %s isolates (%.1f%%). Gene presence is a genotype prediction, and public databases over-represent outbreaks and some countries.",
			b.cls, b.org, FormatCount(b.e.K), FormatCount(b.e.N), b.e.Pct()*100)
	}
	return res
}

// OverviewCSV is the heatmap as CSV text (same arrangement as on screen).
func OverviewCSV(m DrugClassMatrix, meta CsvMeta) string {
	t := CsvTable{Title: "Share of isolates with at least one gene per drug class", Columns: append([]string{"organism", "drug_class"}, EstimateColumns...)}
	for ri, o := range m.Organisms {
		for ci, c := range m.Classes {
			t.Rows = append(t.Rows, append([]Cell{o.Name, c.Name}, EstimateCells(m.Cells[ri][ci])...))
		}
	}
	return ToCsv(t, meta)
}

// ---- compare ----

// CompareGene is one row of the comparison table.
type CompareGene struct {
	Gene        *GeneInfo  `json:"gene"`
	A           *Estimate  `json:"a"`
	B           *Estimate  `json:"b"`
	Difference  Difference `json:"difference"`
	Rank        float64    `json:"rank"`
	Description string     `json:"description"`
}

// CompareModel is everything the comparison panel needs.
type CompareModel struct {
	A         OrganismLabel `json:"a"`
	B         OrganismLabel `json:"b"`
	Rows      []CompareGene `json:"rows"`
	AxisMax   float64       `json:"axisMax"`
	Narrative string        `json:"narrative"`
}

// BuildCompare compares two organisms over their most common genes (up to limit).
func BuildCompare(ix *Index, a, b *Shard, t Thresholds, scope GeneScope, limit int) CompareModel {
	rows := CompareOrganisms(ix, a, b, t, scope, limit)
	m := CompareModel{A: OrganismLabel{a.TaxonID, a.Name}, B: OrganismLabel{b.TaxonID, b.Name}, Rows: []CompareGene{}, AxisMax: 0.1}
	clear := 0
	for _, r := range rows {
		rank := 0.0
		for _, e := range []*Estimate{r.A, r.B} {
			if e != nil && e.Shown() {
				rank = max(rank, e.Pct())
				m.AxisMax = max(m.AxisMax, e.Hi())
			}
		}
		if r.Difference == AHigher || r.Difference == BHigher {
			clear++
		}
		m.Rows = append(m.Rows, CompareGene{r.Gene, r.A, r.B, r.Difference, rank, DescribeComparison(a.Name, b.Name, r.Gene.Symbol, r.Difference)})
	}
	m.Narrative = fmt.Sprintf("Of the %d most common genes, %d differ clearly between %s (n = %s) and %s (n = %s) in this data. Differences may reflect who sequenced what, not biology.",
		len(rows), clear, a.Name, FormatCount(a.IsolateCount), b.Name, FormatCount(b.IsolateCount))
	return m
}

// CompareCSV is the comparison table as CSV text.
func CompareCSV(m CompareModel, meta CsvMeta) string {
	cols := []string{"gene_id", "symbol"}
	for _, c := range EstimateColumns {
		cols = append(cols, "a_"+c)
	}
	for _, c := range EstimateColumns {
		cols = append(cols, "b_"+c)
	}
	cols = append(cols, "difference")
	t := CsvTable{Title: "Compare " + m.A.Name + " and " + m.B.Name, Columns: cols}
	blank := func() []Cell { return make([]Cell, len(EstimateColumns)) }
	for _, r := range m.Rows {
		row := []Cell{r.Gene.GeneID, r.Gene.Symbol}
		if r.A != nil {
			row = append(row, EstimateCells(*r.A)...)
		} else {
			row = append(row, blank()...)
		}
		if r.B != nil {
			row = append(row, EstimateCells(*r.B)...)
		} else {
			row = append(row, blank()...)
		}
		t.Rows = append(t.Rows, append(row, string(r.Difference)))
	}
	return ToCsv(t, meta)
}

// SkewSentences are the "sampling is uneven" examples shown on the About page (top n most skewed organisms).
func SkewSentences(shards []*Shard, n int) []string {
	rows := CountrySkews(shards)
	if len(rows) > n {
		rows = rows[:n]
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s: %s of the %s isolates with a known country come from %s alone (%s isolates).",
			r.Name, FormatPercent(float64(r.TopCountryN)/float64(r.KnownCountryN)), FormatCount(r.KnownCountryN), CountryName(r.TopCountry), FormatCount(r.TopCountryN)))
	}
	return out
}
