package core

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// CSV export. Cells are escaped per RFC 4180, and text a spreadsheet could run as a formula is defused.
// A Cell is a string, an int, a float64, or nil (blank).
type Cell = any

// CsvTable is one table to export.
type CsvTable struct {
	Title   string // short description, written into the header comment
	Columns []string
	Rows    [][]Cell
}

// CsvMeta is the data version stamped into the header.
type CsvMeta struct{ DataVersion, BuiltAt string }

// EstimateColumns names the cells produced by EstimateCells.
var EstimateColumns = []string{"isolates_with", "isolates_total", "percent", "ci95_low_percent", "ci95_high_percent", "confidence"}

// Spreadsheet programs run text starting with these characters as formulas ("CSV injection").
var formulaStart = regexp.MustCompile(`^[=+\-@\t\r]`)

// EscapeCsvCell turns one value into a safe CSV field.
func EscapeCsvCell(cell Cell) string {
	switch v := cell.(type) {
	case nil:
		return ""
	case int:
		return strconv.Itoa(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		text := v
		if formulaStart.MatchString(text) {
			text = "'" + text
		}
		if strings.ContainsAny(text, "\",\r\n") {
			return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
		}
		return text
	}
	return ""
}

// pct rounds a proportion to a percentage with three decimals, so exports are tidy but not lossy.
func pct(p float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(p*100, 'f', 3, 64), 64)
	return f
}

// EstimateCells splits an Estimate into export cells; hidden ones export blank percentages.
func EstimateCells(e Estimate) []Cell {
	if !e.Shown() {
		return []Cell{e.K, e.N, nil, nil, nil, "hidden"}
	}
	conf := "ok"
	if e.Flag == FlagLow {
		conf = "low"
	}
	return []Cell{e.K, e.N, pct(e.Pct()), pct(e.Lo()), pct(e.Hi()), conf}
}

// ToCsv builds the CSV text: three comment rows, the header, then the data rows (CRLF line endings).
func ToCsv(t CsvTable, m CsvMeta) string {
	comment := func(text string) string { return EscapeCsvCell("# " + text) }
	lines := []string{
		comment("ResistanceScope export: " + t.Title),
		comment("Data version " + m.DataVersion + "; built " + m.BuiltAt),
		comment("Percentages are shares of sequenced isolates in public databases; not true prevalence; gene presence is not proof of resistance; educational use only; not for clinical decisions"),
	}
	head := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = EscapeCsvCell(c)
	}
	lines = append(lines, strings.Join(head, ","))
	for _, row := range t.Rows {
		cells := make([]string, len(row))
		for i, c := range row {
			cells[i] = EscapeCsvCell(c)
		}
		lines = append(lines, strings.Join(cells, ","))
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
