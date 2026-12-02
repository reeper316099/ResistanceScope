package core

// "What this shows" sentences. They are built ONLY from computed numbers (k, n, intervals, flags),
// always include n, and add a low-confidence note when relevant. No medical claims are generated.

import (
	"cmp"
	"fmt"
	"math"
	"sort"
	"strings"
)

const samplingNote = "These are shares of sequenced isolates in public databases, not true prevalence in any population."

// DescribeGeneShare is one sentence about a gene's share of an organism's isolates.
func DescribeGeneShare(organism, gene string, e Estimate) string {
	if !e.Shown() {
		return fmt.Sprintf("For %s, only %s isolates are available here, too few to show a percentage for %s.", organism, FormatCount(e.N), gene)
	}
	low := ""
	if e.Flag == FlagLow {
		low = " This rests on few isolates, so treat it as low confidence."
	}
	return fmt.Sprintf("In the data, %s was found in %s of %s isolates.%s", gene, DescribeEstimate(e), organism, low)
}

// SymbolEstimate is a labelled estimate.
type SymbolEstimate struct {
	Symbol   string
	Estimate Estimate
}

// DescribeTopGenes summarises the most common genes in an organism (top three shown).
func DescribeTopGenes(organism string, rows []SymbolEstimate, isolateCount int) string {
	var parts []string
	for _, r := range rows {
		if !r.Estimate.Shown() {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%s, %s of %s)", r.Symbol, FormatPercent(r.Estimate.Pct()), FormatCount(r.Estimate.K), FormatCount(r.Estimate.N)))
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("No gene is carried by enough %s isolates (out of %s) to rank.", organism, FormatCount(isolateCount))
	}
	return fmt.Sprintf("Among %s %s isolates, the most frequently detected genes are %s. %s", FormatCount(isolateCount), organism, strings.Join(parts, ", "), samplingNote)
}

// DescribeTrend compares the first and last years that rest on enough isolates; refuses otherwise.
// Set noGapNote to leave out the note about years left as gaps.
func DescribeTrend(label string, points []TrendPoint, noGapNote bool) string {
	var solid []TrendPoint
	gaps := 0
	for _, p := range points {
		if p.Estimate.Flag == FlagOK {
			solid = append(solid, p)
		}
		if !p.Estimate.Shown() {
			gaps++
		}
	}
	gapNote := ""
	if gaps > 0 && !noGapNote {
		gapNote = fmt.Sprintf(" %s year(s) with too few isolates are left as gaps.", FormatCount(gaps))
	}
	if len(solid) == 0 || solid[0].Year == solid[len(solid)-1].Year {
		return fmt.Sprintf("There are not enough years with sufficient isolates to describe a trend for %s in the data available.%s", label, gapNote)
	}
	first, last := solid[0], solid[len(solid)-1]
	change := PercentagePointChange(first.Estimate, last.Estimate)
	if change.Refused {
		return change.Reason + gapNote
	}
	direction := "lower"
	if change.PointsChange >= 0 {
		direction = "higher"
	}
	overlap := "the confidence intervals do not overlap"
	if change.CIOverlap {
		overlap = "the confidence intervals overlap, so the difference may be chance"
	}
	return fmt.Sprintf("In the data available, %s was found in %s of isolates in %d and %s in %d: %.1f percentage points %s; %s.%s Years with more isolates are more reliable (see the bars below).",
		label, DescribeEstimate(first.Estimate), first.Year, DescribeEstimate(last.Estimate), last.Year,
		math.Abs(change.PointsChange), direction, overlap, gapNote)
}

// NamedCount is a country name with its isolate count.
type NamedCount struct {
	Name string
	N    int
}

// DescribeGeography says how concentrated the sampled isolates are in the biggest contributing countries.
func DescribeGeography(organism string, countries []NamedCount, totalIsolates int) string {
	known := 0
	for _, c := range countries {
		known += c.N
	}
	if known == 0 {
		return fmt.Sprintf("No %s isolates have a usable country, so no map can be drawn.", organism)
	}
	top := append([]NamedCount(nil), countries...)
	sort.SliceStable(top, func(i, j int) bool { return cmp.Compare(top[j].N, top[i].N) < 0 })
	if len(top) > 3 {
		top = top[:3]
	}
	parts := make([]string, len(top))
	for i, c := range top {
		parts[i] = fmt.Sprintf("%s (%s)", c.Name, FormatPercent(float64(c.N)/float64(known)))
	}
	return fmt.Sprintf("%s of %s %s isolates have a known country (%s do not). The largest contributors are %s, so the map mostly reflects where sequencing happens, not where the gene is most common.",
		FormatCount(known), FormatCount(totalIsolates), organism, FormatCount(totalIsolates-known), strings.Join(parts, ", "))
}

// DescribeCoverage is the sentence for the header card.
func DescribeCoverage(withYear, withCountry Estimate) string {
	return fmt.Sprintf("%s of isolates have a collection year and %s have a country.",
		FormatPercent(float64(withYear.K)/float64(max(1, withYear.N))), FormatPercent(float64(withCountry.K)/float64(max(1, withCountry.N))))
}

// NameEstimate is a labelled estimate.
type NameEstimate struct {
	Name     string
	Estimate Estimate
}

// DescribeDrugClasses is the sentence for the drug-class bars.
func DescribeDrugClasses(organism string, rows []NameEstimate) string {
	var parts []string
	for _, r := range rows {
		if !r.Estimate.Shown() {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%s, n = %s)", r.Name, FormatPercent(r.Estimate.Pct()), FormatCount(r.Estimate.N)))
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("No drug class has enough %s isolates to describe.", organism)
	}
	return fmt.Sprintf("The share of %s isolates carrying at least one gene for a class is highest for %s. A gene is a genotype prediction, not proof that a drug fails.", organism, strings.Join(parts, ", "))
}

// DescribeHeatmapCell is the sentence for an organism-by-class heatmap cell.
func DescribeHeatmapCell(organism, className string, e Estimate) string {
	return fmt.Sprintf("%s, %s: %s.", organism, className, DescribeEstimate(e))
}

// DescribeComparison compares two organisms for one gene; it calls a difference only when the intervals do not overlap.
func DescribeComparison(a, b, gene string, d Difference) string {
	switch d {
	case AHigher:
		return fmt.Sprintf("%s is clearly more common in %s than in %s in this data (intervals do not overlap).", gene, a, b)
	case BHigher:
		return fmt.Sprintf("%s is clearly more common in %s than in %s in this data (intervals do not overlap).", gene, b, a)
	case Overlap:
		return fmt.Sprintf("%s: the intervals for %s and %s overlap, so the data does not show a clear difference.", gene, a, b)
	}
	return fmt.Sprintf("%s: at least one organism has too few isolates with this gene to compare.", gene)
}
