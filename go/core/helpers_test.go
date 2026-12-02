package core

// FIXTURE DATA lives in testdata/: tiny, invented, hand-checkable numbers. Not real surveillance data.
// Thresholds are minCellN = 5 and lowConfidenceN = 30.

import (
	"encoding/json"
	"os"
	"reflect"
	"sync"
	"testing"
)

var T = Thresholds{MinCellN: 5, LowConfidenceN: 30}

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixtureIndex(t testing.TB) *Index {
	t.Helper()
	ix, err := ParseIndex(readFixture(t, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

func fixtureShard(t testing.TB, name string) *Shard {
	t.Helper()
	s, err := ParseShard(name, readFixture(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func shardA(t testing.TB) *Shard { return fixtureShard(t, "shard-a.json") }
func shardB(t testing.TB) *Shard { return fixtureShard(t, "shard-b.json") }

// clone makes a deep copy of a shard (the equivalent of structuredClone in the TS tests).
func clone(t testing.TB, s *Shard) *Shard {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var c Shard
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return &c
}

func geneOf(t testing.TB, s *Shard, id string) *ShardGene {
	t.Helper()
	g, ok := s.Gene(id)
	if !ok {
		t.Fatalf("fixture gene %s missing", id)
	}
	return g
}

func eq(t testing.TB, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func geneIDs(rows []GeneRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Gene.GeneID)
	}
	return out
}

func toJSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// tinyOnce gives a clone a fresh lookup (the copied sync.Once would otherwise keep a stale gene map).
func tinyOnce() (o sync.Once) { return }
