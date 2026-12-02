package core

import (
	"math"
	"strings"
	"testing"
)

func TestEscapeCsvCell(t *testing.T) {
	for in, want := range map[string]string{"plain": "plain", "a,b": `"a,b"`, `say "hi"`: `"say ""hi"""`, "line1\nline2": "\"line1\nline2\"", "cr\rhere": "\"cr\rhere\"", "": ""} {
		if got := EscapeCsvCell(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
	if EscapeCsvCell(12.5) != "12.5" || EscapeCsvCell(0) != "0" || EscapeCsvCell(-3) != "-3" || EscapeCsvCell(nil) != "" || EscapeCsvCell(math.NaN()) != "" {
		t.Error("numbers")
	}
	for _, text := range []string{"=SUM(A1)", "+1+1", "-2+3", "@cmd", "\tTAB"} {
		if got := EscapeCsvCell(text); !strings.HasPrefix(got, "'") && !strings.HasPrefix(got, `"'`) {
			t.Errorf("formula text %q not defused: %q", text, got)
		}
	}
	if got := EscapeCsvCell(`=HYPERLINK("http://x","y")`); got != `"'=HYPERLINK(""http://x"",""y"")"` {
		t.Error(got)
	}
}

func TestEstimateCells(t *testing.T) {
	e50, _ := NewEstimate(50, 100, T)
	eq(t, EstimateCells(e50), []Cell{50, 100, 50.0, 40.383, 59.617, "ok"})
	e10, _ := NewEstimate(10, 20, T)
	if EstimateCells(e10)[5] != "low" || len(EstimateColumns) != 6 {
		t.Error("low flag or columns")
	}
	h, _ := NewEstimate(2, 3, T)
	eq(t, EstimateCells(h), []Cell{2, 3, nil, nil, nil, "hidden"})
}

func TestToCsv(t *testing.T) {
	csv := ToCsv(CsvTable{
		Title:   "Top genes, E. coli",
		Columns: []string{"gene", "note"},
		Rows:    [][]Cell{{"blaTEM-1", `has "quotes", commas`}, {"=bad", nil}},
	}, CsvMeta{"2026.01.01", "2026-01-01T00:00:00Z"})
	lines := strings.Split(csv, "\r\n")
	eq(t, lines[0], `"# ResistanceScope export: Top genes, E. coli"`)
	eq(t, lines[1], "# Data version 2026.01.01; built 2026-01-01T00:00:00Z")
	if !strings.Contains(lines[2], "not for clinical decisions") {
		t.Error("disclaimer")
	}
	eq(t, lines[3], "gene,note")
	eq(t, lines[4], `blaTEM-1,"has ""quotes"", commas"`)
	eq(t, lines[5], "'=bad,")
	if !strings.HasSuffix(csv, "\r\n") {
		t.Error("must end with CRLF")
	}
}

func TestExportNames(t *testing.T) {
	if ValidateExportName("top genes (1).csv", ".csv") != nil {
		t.Error("good name rejected")
	}
	for _, bad := range []string{"../x.csv", "a/b.csv", `a\b.csv`, "", "x.png", "bad:name.csv"} {
		if ValidateExportName(bad, ".csv") == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}
