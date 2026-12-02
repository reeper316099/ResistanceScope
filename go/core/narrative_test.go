package core

import (
	"regexp"
	"strings"
	"testing"
)

func est2(k, n int) Estimate { e, _ := NewEstimate(k, n, T); return e }

func TestNarrative(t *testing.T) {
	if got := DescribeGeneShare("Fixture bacterium A", "geneA", est2(50, 100)); got !=
		"In the data, geneA was found in 50.0% (95% CI 40.4%–59.6%), 50 of 100 of Fixture bacterium A isolates." {
		t.Error(got)
	}
	if !strings.Contains(DescribeGeneShare("X", "g", est2(5, 10)), "low confidence") {
		t.Error("low note")
	}
	hidden := DescribeGeneShare("X", "g", est2(1, 3))
	if !strings.Contains(hidden, "only 3 isolates") || regexp.MustCompile(`\d%`).MatchString(hidden) {
		t.Error("hidden must not give a percentage:", hidden)
	}
	top := DescribeTopGenes("Org", []SymbolEstimate{{"a", est2(50, 100)}, {"b", est2(10, 100)}}, 100)
	if !strings.Contains(top, "a (50.0%, 50 of 100)") || !strings.Contains(top, "not true prevalence") {
		t.Error(top)
	}
	if !strings.Contains(DescribeTopGenes("Org", nil, 100), "No gene") {
		t.Error("no genes")
	}
}

func TestNarrativeTrends(t *testing.T) {
	A, B := shardA(t), shardB(t)
	pa, _ := GeneTrend(A, "geneA", T)
	text := DescribeTrend("geneA", pa, false)
	for _, want := range []string{"in 2020", "in 2021", "percentage points higher", "overlap"} {
		if !strings.Contains(text, want) {
			t.Errorf("trend text missing %q: %s", want, text)
		}
	}
	pb, _ := GeneTrend(B, "geneA", T)
	if strings.Contains(DescribeTrend("geneA", pb, true), "left as gaps") {
		t.Error("gap note should be omitted")
	}
	thin := DescribeTrend("geneA", pb, false)
	if !strings.Contains(thin, "not enough years") || !strings.Contains(thin, "1 year(s) with too few isolates are left as gaps") {
		t.Error(thin)
	}
}

func TestNarrativeGeographyAndRest(t *testing.T) {
	g := DescribeGeography("Org", []NamedCount{{"USA", 60}, {"Germany", 20}, {"UK", 3}}, 100)
	for _, want := range []string{"83 of 100", "17 do not", "USA (72.3%)"} {
		if !strings.Contains(g, want) {
			t.Errorf("geography missing %q: %s", want, g)
		}
	}
	if !strings.Contains(DescribeGeography("Org", nil, 100), "no map can be drawn") {
		t.Error("empty geography")
	}
	if got := DescribeCoverage(est2(90, 100), est2(80, 100)); got != "90.0% of isolates have a collection year and 80.0% have a country." {
		t.Error(got)
	}
	if !strings.Contains(DescribeDrugClasses("Org", []NameEstimate{{"Beta-lactam", est2(60, 100)}}), "Beta-lactam (60.0%, n = 100)") {
		t.Error("drug classes")
	}
	if !strings.Contains(DescribeComparison("A", "B", "g", AHigher), "more common in A") ||
		!strings.Contains(DescribeComparison("A", "B", "g", Overlap), "does not show a clear difference") ||
		!strings.Contains(DescribeComparison("A", "B", "g", NotComparable), "too few") ||
		!strings.Contains(DescribeComparison("A", "B", "g", BHigher), "more common in B") {
		t.Error("comparison")
	}
}
