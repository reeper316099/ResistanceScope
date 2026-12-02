package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// mutate decodes a fixture to a generic map, applies f, and re-encodes it (so tests can delete fields
// and set wrong types, which a typed struct cannot express).
func mutate(t *testing.T, file string, f func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(readFixture(t, file), &m); err != nil {
		t.Fatal(err)
	}
	f(m)
	b, _ := json.Marshal(m)
	return b
}

func obj(v any) map[string]any { return v.(map[string]any) }
func arr(v any) []any          { return v.([]any) }

func TestShardSchemaAcceptsFixtures(t *testing.T) {
	shardA(t)
	shardB(t)
}

func TestShardSchemaRejects(t *testing.T) {
	gene0 := func(m map[string]any) map[string]any { return obj(arr(m["genes"])[0]) }
	cases := []struct {
		name string
		f    func(m map[string]any)
	}{
		{"missing isolateCount", func(m map[string]any) { delete(m, "isolateCount") }}, // zero value => parts exceed total
		{"missing drugClassByYear", func(m map[string]any) { delete(m, "drugClassByYear") }},
		{"isolateCount as text", func(m map[string]any) { m["isolateCount"] = "100" }},
		{"negative count", func(m map[string]any) { obj(m["byYear"])["2019"] = -1 }},
		{"fractional count", func(m map[string]any) { obj(m["byCountry"])["USA"] = 1.5 }},
		{"year parts exceed total", func(m map[string]any) { obj(m["byYear"])["2020"] = 41 }},
		{"country parts exceed total", func(m map[string]any) { obj(m["byCountry"])["USA"] = 78 }},
		{"source parts exceed total", func(m map[string]any) { obj(m["bySource"])["clinical"] = 71 }},
		{"bad country code", func(m map[string]any) { obj(m["byCountry"])["United States"] = 1 }},
		{"bad year key", func(m map[string]any) { obj(m["byYear"])["20x0"] = 1 }},
		{"unknown source", func(m map[string]any) { obj(m["bySource"])["moon"] = 1 }},
		{"gene more isolates than organism", func(m map[string]any) { gene0(m)["isolatesWith"] = 101 }},
		{"gene year parts exceed gene total", func(m map[string]any) { obj(gene0(m)["byYear"])["2021"] = 31 }},
		{"gene numerator above organism denominator", func(m map[string]any) { obj(gene0(m)["byYear"])["2019"] = 11 }},
		{"duplicate gene", func(m map[string]any) { m["genes"] = append(arr(m["genes"]), gene0(m)) }},
		{"class count above isolate count", func(m map[string]any) { obj(m["drugClassIsolates"])["BETA-LACTAM"] = 101 }},
		{"core class count above all-genes count", func(m map[string]any) { obj(m["drugClassIsolates"])["QUINOLONE"] = 11 }},
		{"class-year above organism year", func(m map[string]any) { obj(obj(m["drugClassByYear"])["BETA-LACTAM"])["2019"] = 11 }},
		{"class-year parts above class total", func(m map[string]any) { obj(obj(m["drugClassByYear"])["QUINOLONE"])["2019"] = 1 }},
		{"core class-year above all-genes class-year", func(m map[string]any) { obj(obj(m["drugClassByYearAll"])["QUINOLONE"])["2020"] = 3 }},
		{"null map", func(m map[string]any) { m["byYear"] = nil }},
	}
	for _, c := range cases {
		if _, err := ParseShard("organisms/1.json", mutate(t, "shard-a.json", c.f)); err == nil {
			t.Errorf("should reject: %s", c.name)
		}
	}
}

func TestShardErrorNamesTheField(t *testing.T) {
	_, err := ParseShard("organisms/1.json", mutate(t, "shard-a.json", func(m map[string]any) {
		obj(arr(m["genes"])[0])["isolatesWith"] = 101
	}))
	if err == nil || !strings.Contains(err.Error(), `field "genes.0.isolatesWith"`) {
		t.Errorf("error should name the field: %v", err)
	}
}

func TestIndexSchemaAcceptsFixture(t *testing.T) { fixtureIndex(t) }

func TestIndexSchemaRejects(t *testing.T) {
	gene0 := func(m map[string]any) map[string]any { return obj(arr(m["genes"])[0]) }
	cases := []struct {
		name string
		f    func(m map[string]any)
	}{
		{"missing genes list", func(m map[string]any) { delete(m, "genes") }},
		{"gene with unknown type", func(m map[string]any) { gene0(m)["geneType"] = "plasmid" }},
		{"gene with unknown scope", func(m map[string]any) { gene0(m)["scope"] = "maybe" }},
		{"duplicate gene id", func(m map[string]any) { m["genes"] = append(arr(m["genes"]), gene0(m)) }},
		{"gene with unknown drug class", func(m map[string]any) { gene0(m)["drugClasses"] = append(arr(gene0(m)["drugClasses"]), "NOT-A-CLASS") }},
		{"subclass with unknown parent", func(m map[string]any) { obj(arr(m["drugClasses"])[1])["parentId"] = "NOPE" }},
		{"duplicate drug class", func(m map[string]any) { m["drugClasses"] = append(arr(m["drugClasses"]), arr(m["drugClasses"])[0]) }},
		{"duplicate taxon", func(m map[string]any) { m["organisms"] = append(arr(m["organisms"]), arr(m["organisms"])[0]) }},
		{"negative isolate count", func(m map[string]any) { obj(arr(m["organisms"])[0])["isolateCount"] = -5 }},
		{"aliases not a list", func(m map[string]any) { gene0(m)["aliases"] = "x" }},
	}
	for _, c := range cases {
		if _, err := ParseIndex(mutate(t, "index.json", c.f)); err == nil {
			t.Errorf("should reject: %s", c.name)
		}
	}
}

func TestManifestSchema(t *testing.T) {
	if _, err := ParseManifest(readFixture(t, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(m map[string]any){
		"bad date":         func(m map[string]any) { m["builtAt"] = "yesterday" },
		"no sources":       func(m map[string]any) { m["sources"] = []any{} },
		"bad sha":          func(m map[string]any) { obj(arr(m["files"])[0])["sha256"] = "XYZ" },
		"thresholds order": func(m map[string]any) { obj(m["thresholds"])["minCellN"] = 99 },
		"empty version":    func(m map[string]any) { m["dataVersion"] = "" },
	} {
		if _, err := ParseManifest(mutate(t, "manifest.json", f)); err == nil {
			t.Errorf("should reject manifest: %s", name)
		}
	}
	if _, err := ParseManifest([]byte("not json")); err == nil {
		t.Error("garbage")
	}
}

func TestCheckShardAgainstIndex(t *testing.T) {
	ix, A := fixtureIndex(t), shardA(t)
	if got := CheckShardAgainstIndex(A, ix, 2026, 1950); got != "" {
		t.Error(got)
	}
	if got := CheckShardAgainstIndex(shardB(t), ix, 2026, 1950); got != "" {
		t.Error(got)
	}
	check := func(f func(s *Shard), maxYear int, want string) {
		t.Helper()
		c := clone(t, A)
		f(c)
		if got := CheckShardAgainstIndex(c, ix, maxYear, 1950); !strings.Contains(got, want) {
			t.Errorf("want %q in %q", want, got)
		}
	}
	check(func(s *Shard) { s.TaxonID = 99 }, 2026, "not listed in index.json")
	check(func(s *Shard) { s.IsolateCount = 101 }, 2026, "differs")
	check(func(s *Shard) { s.Genes[0].GeneID = "ghost" }, 2026, `gene "ghost"`)
	check(func(s *Shard) { s.DrugClassIsolates["MAGIC"] = 1 }, 2026, `unknown drug class "MAGIC"`)
	check(func(s *Shard) {}, 2020, "implausible year 2021")
	check(func(s *Shard) { s.ByYear["1801"] = 0 }, 2026, "implausible year 1801")
}
