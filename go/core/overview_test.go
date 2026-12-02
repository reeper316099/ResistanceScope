package core

import (
	"strings"
	"testing"
)

func classIDsOf(m DrugClassMatrix) []string {
	out := []string{}
	for _, c := range m.Classes {
		out = append(out, c.ID)
	}
	return out
}

func orgNamesOf(m DrugClassMatrix) []string {
	out := []string{}
	for _, o := range m.Organisms {
		out = append(out, o.Name)
	}
	return out
}

// Cell values (core scope): A has Beta-lactam 60/100, Quinolone 10/100, Tetracycline 0/100;
// B has 20/40, 30/40, 8/40. Worked out by hand from testdata/.
func TestArrangeMatrix(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	full := BuildDrugClassMatrix(ix, []*Shard{A, B}, T, ScopeCore)
	for _, c := range []struct {
		colSort, rowSort string
		limit            int
		cols, rows       []string
	}{
		{"highest", "isolates", 0, []string{"QUINOLONE", "BETA-LACTAM", "TETRACYCLINE"}, []string{"Fixture bacterium A", "Fixture bacterium B"}},
		{"name", "name", 0, []string{"BETA-LACTAM", "QUINOLONE", "TETRACYCLINE"}, []string{"Fixture bacterium A", "Fixture bacterium B"}},
		{"org:2", "isolates", 0, []string{"QUINOLONE", "BETA-LACTAM", "TETRACYCLINE"}, nil},
		{"org:1", "isolates", 0, []string{"BETA-LACTAM", "QUINOLONE", "TETRACYCLINE"}, nil},
		{"highest", "class:QUINOLONE", 0, nil, []string{"Fixture bacterium B", "Fixture bacterium A"}},
		{"highest", "isolates", 2, []string{"QUINOLONE", "BETA-LACTAM"}, nil},
	} {
		got := ArrangeMatrix(full, c.colSort, c.rowSort, c.limit)
		if c.cols != nil {
			eq(t, classIDsOf(got), c.cols)
		}
		if c.rows != nil {
			eq(t, orgNamesOf(got), c.rows)
		}
		if len(got.Cells) != len(got.Organisms) || len(got.Cells[0]) != len(got.Classes) {
			t.Errorf("cells must match labels: %v", c)
		}
	}
	// Cells move with their labels.
	got := ArrangeMatrix(full, "highest", "class:QUINOLONE", 0)
	if k := got.Cells[0][0].K; got.Organisms[0].Name != "Fixture bacterium B" || got.Classes[0].ID != "QUINOLONE" || k != 30 {
		t.Errorf("first cell should be B/Quinolone 30, got %s/%s %d", got.Organisms[0].Name, got.Classes[0].ID, k)
	}
}

func TestBuildOverviewNarrativeAndOptions(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m := BuildOverview(ix, []*Shard{A, B}, T, ScopeCore, "highest", "isolates", 0)
	if !strings.Contains(m.Narrative, "Quinolone in Fixture bacterium B: 30 of 40 isolates (75.0%)") {
		t.Error(m.Narrative)
	}
	// Selects list every organism and class even when the matrix is trimmed.
	trimmed := BuildOverview(ix, []*Shard{A, B}, T, ScopeCore, "highest", "isolates", 1)
	if len(trimmed.Matrix.Classes) != 1 || len(trimmed.ColumnOptions) != 4 || len(trimmed.RowOptions) != 5 {
		t.Errorf("%d classes, %d col options, %d row options", len(trimmed.Matrix.Classes), len(trimmed.ColumnOptions), len(trimmed.RowOptions))
	}
	// Only thin cells: no headline number is invented.
	thin := clone(t, B)
	thin.IsolateCount = 10
	thin.ByYear, thin.ByCountry, thin.BySource = map[string]int{"2021": 10}, map[string]int{"USA": 10}, map[string]int{"clinical": 10}
	thin.Genes = nil
	thin.DrugClassIsolates = map[string]int{"QUINOLONE": 8}
	thin.DrugClassIsolatesAll = thin.DrugClassIsolates
	thin.DrugClassByYear, thin.DrugClassByYearAll = map[string]map[string]int{}, map[string]map[string]int{}
	if got := BuildOverview(ix, []*Shard{thin}, T, ScopeCore, "highest", "isolates", 0).Narrative; got != "No cell has enough isolates to summarise." {
		t.Error(got)
	}
}

func TestOverviewCSV(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m := BuildOverview(ix, []*Shard{A, B}, T, ScopeCore, "name", "isolates", 0)
	lines := strings.Split(OverviewCSV(m.Matrix, CsvMeta{"v1", "2026-01-01T00:00:00Z"}), "\r\n")
	eq(t, lines[3], "organism,drug_class,isolates_with,isolates_total,percent,ci95_low_percent,ci95_high_percent,confidence")
	if !strings.HasPrefix(lines[4], "Fixture bacterium A,Beta-lactam,60,100,60,") || len(lines) != 3+1+6+1 {
		t.Errorf("rows: %q (%d lines)", lines[4], len(lines))
	}
}

func TestBuildCompare(t *testing.T) {
	ix, A, B := fixtureIndex(t), shardA(t), shardB(t)
	m := BuildCompare(ix, A, B, T, ScopeCore, 30)
	if len(m.Rows) != 4 || m.Rows[0].Gene.GeneID != "geneB" || m.Rows[0].Difference != BHigher || m.AxisMax < 0.1 || m.AxisMax > 1 {
		t.Errorf("%+v", m.Rows[0])
	}
	if !strings.Contains(m.Narrative, "Of the 4 most common genes, 1 differ clearly between Fixture bacterium A (n = 100) and Fixture bacterium B (n = 40)") {
		t.Error(m.Narrative)
	}
	if m.Rows[0].Rank != 0.75 || !strings.Contains(m.Rows[0].Description, "more common in Fixture bacterium B") {
		t.Errorf("rank/description: %v %q", m.Rows[0].Rank, m.Rows[0].Description)
	}
	csv := CompareCSV(m, CsvMeta{"v1", "x"})
	lines := strings.Split(csv, "\r\n")
	if !strings.HasPrefix(lines[3], "gene_id,symbol,a_isolates_with") || !strings.HasSuffix(lines[3], "difference") {
		t.Error(lines[3])
	}
	// Genes the organism does not report export blank cells, not zeros.
	if !strings.Contains(csv, "geneD,geneD,20,100,20,") || !strings.Contains(csv, ",,,,,,not-comparable") {
		t.Errorf("blank cells for unreported genes missing:\n%s", csv)
	}
}

func TestSkewSentences(t *testing.T) {
	got := SkewSentences([]*Shard{shardA(t), shardB(t)}, 4)
	if len(got) != 2 || !strings.HasPrefix(got[0], "Fixture bacterium B: 100% of the 40 isolates with a known country come from "+CountryName("USA")+" alone (40 isolates).") {
		t.Errorf("%v", got)
	}
	if len(SkewSentences([]*Shard{shardA(t), shardB(t)}, 1)) != 1 {
		t.Error("limit")
	}
}
