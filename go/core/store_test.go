package core

import (
	"strings"
	"testing"
	"testing/fstest"
)

func fixtureFS(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"manifest.json":    {Data: readFixture(t, "manifest.json")},
		"index.json":       {Data: readFixture(t, "index.json")},
		"organisms/1.json": {Data: readFixture(t, "shard-a.json")},
		"organisms/2.json": {Data: readFixture(t, "shard-b.json")},
	}
}

func TestStoreLoadsAndCaches(t *testing.T) {
	fsys := fixtureFS(t)
	s := NewStore(fsys)
	m, err := s.Manifest()
	if err != nil || m.DataVersion != "2026.01.01" {
		t.Fatal(err)
	}
	a1, err := s.Organism(1)
	if err != nil {
		t.Fatal(err)
	}
	delete(fsys, "organisms/1.json") // a cached success must not touch the file again
	a2, err := s.Organism(1)
	if err != nil || a1 != a2 {
		t.Error("expected the cached shard")
	}
	all, err := s.AllOrganisms()
	if err != nil || len(all.Shards) != 2 || len(all.Failures) != 0 {
		t.Errorf("%+v %v", all, err)
	}
}

func TestStoreErrors(t *testing.T) {
	fsys := fixtureFS(t)
	s := NewStore(fsys)
	if _, err := s.Organism(0); err == nil || !strings.Contains(err.Error(), "not a valid organism ID") {
		t.Error(err)
	}
	if _, err := s.Organism(99); err == nil || !strings.Contains(err.Error(), "not in index.json") {
		t.Error(err)
	}
	// A broken shard is reported, but the other shards still load.
	fsys["organisms/2.json"] = &fstest.MapFile{Data: []byte(`{"taxonId":2}`)}
	all, err := s.AllOrganisms()
	if err != nil || len(all.Shards) != 1 || len(all.Failures) != 1 || all.Failures[0].TaxonID != 2 {
		t.Errorf("%+v %v", all, err)
	}
	// Failures are not cached: fixing the file makes a retry succeed.
	fsys["organisms/2.json"] = &fstest.MapFile{Data: readFixture(t, "shard-b.json")}
	if _, err := s.Organism(2); err != nil {
		t.Errorf("retry should succeed: %v", err)
	}
	// Missing index.
	empty := NewStore(fstest.MapFS{})
	if _, err := empty.Index(); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Error(err)
	}
	if _, err := empty.AllOrganisms(); err == nil {
		t.Error("missing index must fail AllOrganisms")
	}
	// Shard that disagrees with the index.
	bad := fixtureFS(t)
	var m map[string]any
	_ = m
	bad["organisms/1.json"] = &fstest.MapFile{Data: mutate(t, "shard-a.json", func(m map[string]any) { m["isolateCount"] = 100; m["taxonId"] = 2 })}
	if _, err := NewStore(bad).Organism(1); err == nil {
		t.Error("taxon mismatch should fail (file says 2, index says organism 1 has other counts)")
	}
}
