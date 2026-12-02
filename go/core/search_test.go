package core

import (
	"testing"
)

func top(t *testing.T, q string, n int) []string {
	t.Helper()
	entries := BuildSearchIndex(fixtureIndex(t))
	out := []string{}
	for _, r := range Search(entries, q, n, nil) {
		out = append(out, string(r.Entry.Kind)+":"+r.Entry.ID)
	}
	return out
}

func TestNormalizeAndEditDistance(t *testing.T) {
	for in, want := range map[string]string{"E. coli": "ecoli", "blaCTX-M-15": "blactxm15", "Côte d’Ivoire": "cotedivoire"} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q)=%q want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		a, b string
		cap  int
		want int
	}{{"kitten", "sitting", 3, 3}, {"abcd", "abdc", 2, 1}, {"abc", "abc", 2, 0}, {"abc", "abcdefg", 2, 3}} {
		if got := EditDistance(c.a, c.b, c.cap); got != c.want {
			t.Errorf("EditDistance(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSearch(t *testing.T) {
	entries := BuildSearchIndex(fixtureIndex(t))
	for _, q := range []string{"", "  --  ", "zzzzzz"} {
		if len(Search(entries, q, 20, nil)) != 0 {
			t.Errorf("query %q should find nothing", q)
		}
	}
	eq(t, top(t, "bug a", 1), []string{"organism:1"})
	eq(t, top(t, "bacterium", 2), []string{"organism:1", "organism:2"}) // larger organism first
	eq(t, top(t, "gene-a-old", 1), []string{"gene:geneA"})
	eq(t, top(t, "TEST-15", 1), []string{"gene:blaTEST-15"})
	eq(t, top(t, "blatest15", 1), []string{"gene:blaTEST-15"})
	eq(t, top(t, "beta lactam", 2), []string{"drug-class:BETA-LACTAM", "drug-class:BETA-LACTAM/CARBAPENEM"})

	if r := Search(entries, "genea", 20, nil); r[0].Entry.ID != "geneA" || r[0].Score != 100 {
		t.Error("exact match")
	}
	if Search(entries, "gene", 20, nil)[0].Score != 85 {
		t.Error("prefix match")
	}
	if Search(entries, "eneA", 20, nil)[0].Score != 50 {
		t.Error("contains match")
	}
	eq(t, top(t, "bacterum", 2), []string{"organism:1", "organism:2"}) // one typo
	if len(Search(entries, "bacxxxxx", 20, nil)) != 0 {
		t.Error("wild typo must not match")
	}
	if len(Search(entries, "gene", 20, []SearchKind{KindOrganism})) != 0 {
		t.Error("kind filter")
	}
	if len(Search(entries, "gene", 2, nil)) != 2 {
		t.Error("limit")
	}
}
