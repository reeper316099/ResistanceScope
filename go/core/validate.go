package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Validation replaces zod. The shipped JSON comes from Python, so every file is checked at load time.
// These rules mirror pipeline/validate.py; the contract test runs the REAL data/ folder through them.

var (
	yearKeyRe = regexp.MustCompile(`^\d{4}$`)
	iso3KeyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	sha256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// zod's iso.datetime() accepts UTC ("Z") timestamps only.
	datetimeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$`)
)

// issues collects validation problems; the first one is what the user sees.
type issues struct{ list []string }

func (is *issues) fail(path []string, msg string) {
	field := "(top level)"
	if len(path) > 0 {
		field = strings.Join(path, ".")
	}
	is.list = append(is.list, fmt.Sprintf("field %q: %s", field, msg))
}

func (is *issues) err(file string) error {
	if len(is.list) == 0 {
		return nil
	}
	extra := ""
	if len(is.list) > 1 {
		extra = fmt.Sprintf(" (+%d more problems)", len(is.list)-1)
	}
	return fmt.Errorf("%s: %s%s", file, is.list[0], extra)
}

func p(parts ...any) []string {
	out := make([]string, len(parts))
	for i, x := range parts {
		out[i] = fmt.Sprint(x)
	}
	return out
}

func (is *issues) nonEmpty(path []string, s string) {
	if s == "" {
		is.fail(path, "must not be empty")
	}
}

func (is *issues) count(path []string, n int) {
	if n < 0 {
		is.fail(path, "must not be negative")
	}
}

func (is *issues) countMap(path []string, m map[string]int, keyRe *regexp.Regexp, keyMsg string, allowedKeys []string) {
	if m == nil {
		is.fail(path, "required")
		return
	}
	for _, k := range sortedKeys(m) {
		kp := append(slices.Clone(path), k)
		switch {
		case allowedKeys != nil && !slices.Contains(allowedKeys, k):
			is.fail(kp, "unknown key")
		case keyRe != nil && !keyRe.MatchString(k):
			is.fail(kp, keyMsg)
		case keyRe == nil && allowedKeys == nil && k == "":
			is.fail(kp, "key must not be empty")
		}
		is.count(kp, m[k])
	}
}

// decodeJSON decodes data into v, rejecting trailing junk. Unknown fields are ignored (as zod does).
func decodeJSON(file string, data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: is not valid JSON or has a value of the wrong type (%s).", file, err.Error())
	}
	if dec.More() {
		return fmt.Errorf("%s: is not valid JSON.", file)
	}
	return nil
}

// ParseManifest decodes and validates manifest.json.
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := decodeJSON("manifest.json", data, &m); err != nil {
		return nil, err
	}
	var is issues
	is.nonEmpty(p("dataVersion"), m.DataVersion)
	if !datetimeRe.MatchString(m.BuiltAt) {
		is.fail(p("builtAt"), "must be an ISO 8601 UTC datetime")
	}
	if len(m.Sources) == 0 {
		is.fail(p("sources"), "needs at least 1 source")
	}
	for i, s := range m.Sources {
		for name, v := range map[string]string{"name": s.Name, "url": s.URL, "version": s.Version, "accessedAt": s.AccessedAt, "license": s.License, "citation": s.Citation} {
			is.nonEmpty(p("sources", i, name), v)
		}
	}
	is.count(p("counts", "organisms"), m.Counts.Organisms)
	is.count(p("counts", "genes"), m.Counts.Genes)
	is.count(p("counts", "drugClasses"), m.Counts.DrugClasses)
	is.count(p("counts", "isolates"), m.Counts.Isolates)
	is.count(p("thresholds", "minCellN"), m.Thresholds.MinCellN)
	is.count(p("thresholds", "lowConfidenceN"), m.Thresholds.LowConfidenceN)
	if m.Thresholds.MinCellN > m.Thresholds.LowConfidenceN {
		is.fail(p("thresholds"), "minCellN must not be larger than lowConfidenceN")
	}
	if len(m.Files) == 0 {
		is.fail(p("files"), "needs at least 1 file")
	}
	for i, f := range m.Files {
		is.nonEmpty(p("files", i, "path"), f.Path)
		is.count(p("files", i, "bytes"), f.Bytes)
		if !sha256Re.MatchString(f.SHA256) {
			is.fail(p("files", i, "sha256"), "must be 64 lowercase hex characters")
		}
	}
	if err := is.err("manifest.json"); err != nil {
		return nil, err
	}
	return &m, nil
}

// ParseIndex decodes and validates index.json.
func ParseIndex(data []byte) (*Index, error) {
	var ix Index
	if err := decodeJSON("index.json", data, &ix); err != nil {
		return nil, err
	}
	var is issues
	if ix.Organisms == nil || ix.Genes == nil || ix.DrugClasses == nil {
		is.fail(nil, "organisms, genes and drugClasses are all required")
		return nil, is.err("index.json")
	}
	for i, o := range ix.Organisms {
		if o.TaxonID <= 0 {
			is.fail(p("organisms", i, "taxonId"), "must be a positive integer")
		}
		is.nonEmpty(p("organisms", i, "name"), o.Name)
		is.count(p("organisms", i, "isolateCount"), o.IsolateCount)
		if o.YearMin != nil && *o.YearMin < 0 {
			is.fail(p("organisms", i, "yearMin"), "must not be negative")
		}
		if o.YearMax != nil && *o.YearMax < 0 {
			is.fail(p("organisms", i, "yearMax"), "must not be negative")
		}
	}
	for i, g := range ix.Genes {
		is.nonEmpty(p("genes", i, "geneId"), g.GeneID)
		is.nonEmpty(p("genes", i, "symbol"), g.Symbol)
		is.nonEmpty(p("genes", i, "family"), g.Family)
		if g.Aliases == nil {
			is.fail(p("genes", i, "aliases"), "required")
		}
		if g.DrugClasses == nil {
			is.fail(p("genes", i, "drugClasses"), "required")
		}
		if !slices.Contains(geneTypes, g.GeneType) {
			is.fail(p("genes", i, "geneType"), "invalid option")
		}
		if !slices.Contains(geneScopes, g.Scope) {
			is.fail(p("genes", i, "scope"), "invalid option")
		}
		for _, dc := range g.DrugClasses {
			is.nonEmpty(p("genes", i, "drugClasses"), dc)
		}
	}
	for i, c := range ix.DrugClasses {
		is.nonEmpty(p("drugClasses", i, "id"), c.ID)
		is.nonEmpty(p("drugClasses", i, "name"), c.Name)
	}
	if len(is.list) > 0 { // structural problems first, like zod; the cross-checks need clean data
		return nil, is.err("index.json")
	}
	classIDs := map[string]bool{}
	for i, c := range ix.DrugClasses {
		if classIDs[c.ID] {
			is.fail(p("drugClasses", i, "id"), fmt.Sprintf("duplicate drug class id %q", c.ID))
		}
		classIDs[c.ID] = true
	}
	for i, c := range ix.DrugClasses {
		if c.ParentID != nil && !classIDs[*c.ParentID] {
			is.fail(p("drugClasses", i, "parentId"), fmt.Sprintf("unknown parent %q", *c.ParentID))
		}
	}
	geneIDs := map[string]bool{}
	for i, g := range ix.Genes {
		if geneIDs[g.GeneID] {
			is.fail(p("genes", i, "geneId"), fmt.Sprintf("duplicate geneId %q", g.GeneID))
		}
		geneIDs[g.GeneID] = true
		for _, dc := range g.DrugClasses {
			if !classIDs[dc] {
				is.fail(p("genes", i, "drugClasses"), fmt.Sprintf("unknown drug class %q", dc))
			}
		}
	}
	taxa := map[int]bool{}
	for i, o := range ix.Organisms {
		if taxa[o.TaxonID] {
			is.fail(p("organisms", i, "taxonId"), fmt.Sprintf("duplicate taxonId %d", o.TaxonID))
		}
		taxa[o.TaxonID] = true
	}
	if err := is.err("index.json"); err != nil {
		return nil, err
	}
	return &ix, nil
}

// ParseShard decodes and validates one organism shard (file is its name, used in error messages).
func ParseShard(file string, data []byte) (*Shard, error) {
	var s Shard
	if err := decodeJSON(file, data, &s); err != nil {
		return nil, err
	}
	if err := ValidateShard(file, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ValidateShard checks one shard against the structural and arithmetic rules.
func ValidateShard(file string, s *Shard) error {
	var is issues
	if s.TaxonID <= 0 {
		is.fail(p("taxonId"), "must be a positive integer")
	}
	is.nonEmpty(p("name"), s.Name)
	is.count(p("isolateCount"), s.IsolateCount)
	is.countMap(p("byYear"), s.ByYear, yearKeyRe, "year must be 4 digits", nil)
	is.countMap(p("byCountry"), s.ByCountry, iso3KeyRe, "country must be an ISO 3166-1 alpha-3 code", nil)
	is.countMap(p("bySource"), s.BySource, nil, "", IsolationSources)
	if s.Genes == nil {
		is.fail(p("genes"), "required")
	}
	for i, g := range s.Genes {
		at := p("genes", i)
		is.nonEmpty(append(slices.Clone(at), "geneId"), g.GeneID)
		is.count(append(slices.Clone(at), "isolatesWith"), g.IsolatesWith)
		is.countMap(append(slices.Clone(at), "byYear"), g.ByYear, yearKeyRe, "year must be 4 digits", nil)
		is.countMap(append(slices.Clone(at), "byCountry"), g.ByCountry, iso3KeyRe, "country must be an ISO 3166-1 alpha-3 code", nil)
		is.countMap(append(slices.Clone(at), "bySource"), g.BySource, nil, "", IsolationSources)
	}
	for name, table := range map[string]map[string]int{"drugClassIsolates": s.DrugClassIsolates, "drugClassIsolatesAll": s.DrugClassIsolatesAll} {
		is.countMap(p(name), table, nil, "", nil)
	}
	for name, table := range map[string]map[string]map[string]int{"drugClassByYear": s.DrugClassByYear, "drugClassByYearAll": s.DrugClassByYearAll} {
		if table == nil {
			is.fail(p(name), "required")
			continue
		}
		for _, id := range sortedKeys(table) {
			if id == "" {
				is.fail(p(name), "key must not be empty")
			}
			is.countMap(p(name, id), table[id], yearKeyRe, "year must be 4 digits", nil)
		}
	}
	if len(is.list) > 0 {
		return is.err(file)
	}

	checkSum := func(path []string, m map[string]int, total int) {
		if sum := sumValues(m); sum > total {
			is.fail(path, fmt.Sprintf("parts sum to %d, more than the total %d", sum, total))
		}
	}
	n := s.IsolateCount
	checkSum(p("byYear"), s.ByYear, n)
	checkSum(p("byCountry"), s.ByCountry, n)
	checkSum(p("bySource"), s.BySource, n)

	seen := map[string]bool{}
	for i, g := range s.Genes {
		at := func(extra ...any) []string { return p(append([]any{"genes", i}, extra...)...) }
		if seen[g.GeneID] {
			is.fail(at("geneId"), fmt.Sprintf("duplicate gene entry %q", g.GeneID))
		}
		seen[g.GeneID] = true
		if g.IsolatesWith > n {
			is.fail(at("isolatesWith"), fmt.Sprintf("%d exceeds isolateCount %d", g.IsolatesWith, n))
		}
		checkSum(at("byYear"), g.ByYear, g.IsolatesWith)
		checkSum(at("byCountry"), g.ByCountry, g.IsolatesWith)
		checkSum(at("bySource"), g.BySource, g.IsolatesWith)
		// A numerator can never exceed the organism's denominator for the same year/country/source.
		for _, d := range []struct {
			name      string
			nums, den map[string]int
		}{{"byYear", g.ByYear, s.ByYear}, {"byCountry", g.ByCountry, s.ByCountry}, {"bySource", g.BySource, s.BySource}} {
			for _, key := range sortedKeys(d.nums) {
				if d.nums[key] > d.den[key] {
					is.fail(at(d.name, key), fmt.Sprintf("%d exceeds the organism total %d", d.nums[key], d.den[key]))
				}
			}
		}
	}
	for _, name := range []string{"drugClassIsolates", "drugClassIsolatesAll"} {
		table := s.DrugClassIsolates
		if name == "drugClassIsolatesAll" {
			table = s.DrugClassIsolatesAll
		}
		for _, id := range sortedKeys(table) {
			if table[id] > n {
				is.fail(p(name, id), fmt.Sprintf("%d exceeds isolateCount %d", table[id], n))
			}
		}
	}
	for _, id := range sortedKeys(s.DrugClassIsolates) {
		if s.DrugClassIsolates[id] > s.DrugClassIsolatesAll[id] {
			is.fail(p("drugClassIsolates", id), "core-only count exceeds the all-genes count")
		}
	}
	for _, t := range []struct {
		name   string
		table  map[string]map[string]int
		totals map[string]int
	}{{"drugClassByYear", s.DrugClassByYear, s.DrugClassIsolates}, {"drugClassByYearAll", s.DrugClassByYearAll, s.DrugClassIsolatesAll}} {
		for _, id := range sortedKeys(t.table) {
			checkSum(p(t.name, id), t.table[id], t.totals[id])
			for _, y := range sortedKeys(t.table[id]) {
				if k := t.table[id][y]; k > s.ByYear[y] {
					is.fail(p(t.name, id, y), fmt.Sprintf("%d exceeds the organism total %d for that year", k, s.ByYear[y]))
				}
			}
		}
	}
	for _, id := range sortedKeys(s.DrugClassByYear) {
		for _, y := range sortedKeys(s.DrugClassByYear[id]) {
			if s.DrugClassByYear[id][y] > s.DrugClassByYearAll[id][y] {
				is.fail(p("drugClassByYear", id, y), "core-only count exceeds the all-genes count")
			}
		}
	}
	return is.err(file)
}

// CheckShardAgainstIndex runs the cross-file checks. It returns "" if the shard agrees with the index,
// otherwise a message describing the first problem.
func CheckShardAgainstIndex(s *Shard, ix *Index, maxYear, minYear int) string {
	var org *OrganismInfo
	for i := range ix.Organisms {
		if ix.Organisms[i].TaxonID == s.TaxonID {
			org = &ix.Organisms[i]
		}
	}
	if org == nil {
		return fmt.Sprintf("organism %d is not listed in index.json", s.TaxonID)
	}
	if org.IsolateCount != s.IsolateCount {
		return "isolateCount differs from index.json"
	}
	for _, g := range s.Genes {
		if _, ok := ix.Gene(g.GeneID); !ok {
			return fmt.Sprintf("gene %q is not listed in index.json", g.GeneID)
		}
	}
	classIDs := map[string]bool{}
	for _, c := range ix.DrugClasses {
		classIDs[c.ID] = true
	}
	var ids []string
	ids = append(ids, sortedKeys(s.DrugClassIsolates)...)
	ids = append(ids, sortedKeys(s.DrugClassIsolatesAll)...)
	ids = append(ids, sortedKeys(s.DrugClassByYear)...)
	ids = append(ids, sortedKeys(s.DrugClassByYearAll)...)
	for _, id := range ids {
		if !classIDs[id] {
			return fmt.Sprintf("unknown drug class %q", id)
		}
	}
	years := sortedKeys(s.ByYear)
	for _, table := range []map[string]map[string]int{s.DrugClassByYear, s.DrugClassByYearAll} {
		for _, id := range sortedKeys(table) {
			years = append(years, sortedKeys(table[id])...)
		}
	}
	for _, y := range years {
		if v, _ := strconv.Atoi(y); v < minYear || v > maxYear {
			return "implausible year " + y
		}
	}
	return ""
}

// SaveFileRequest-style validation for exports: a safe file name has no path separators.
var safeFileNameRe = regexp.MustCompile(`^[\w .()-]+$`)

// ValidateExportName checks a suggested export file name (no path separators, right extension).
func ValidateExportName(name, ext string) error {
	switch {
	case name == "" || len(name) > 120:
		return fmt.Errorf("file name must be 1-120 characters")
	case !safeFileNameRe.MatchString(name):
		return fmt.Errorf("file name may only contain letters, digits, space and . _ ( ) -")
	case !strings.HasSuffix(name, ext):
		return fmt.Errorf("file name must end with %s", ext)
	}
	return nil
}
