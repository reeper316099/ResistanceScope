package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strconv"
	"sync"
)

// AllShards is the result of loading every organism shard: the ones that worked and the ones that did not.
type AllShards struct {
	Shards   []*Shard
	Failures []ShardFailure
}

// ShardFailure says which shard failed and why.
type ShardFailure struct {
	TaxonID int
	Message string
}

// Store gives lazy, cached access to manifest.json, index.json and the per-organism shards, read from
// any fs.FS (the embedded data folder in the app, a temp dir in tests). Successful loads are cached;
// failures are NOT cached, so a retry really retries.
type Store struct {
	fsys     fs.FS
	mu       sync.Mutex
	manifest *Manifest
	index    *Index
	shards   map[int]*Shard
}

// NewStore creates a store over a data folder (files "manifest.json", "index.json", "organisms/<id>.json").
func NewStore(fsys fs.FS) *Store { return &Store{fsys: fsys, shards: map[int]*Shard{}} }

func (s *Store) read(file string) ([]byte, error) {
	b, err := fs.ReadFile(s.fsys, file)
	if err != nil {
		return nil, fmt.Errorf("%s: could not be read from the app's data folder.", file)
	}
	return b, nil
}

// Manifest loads manifest.json.
func (s *Store) Manifest() (*Manifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.manifestLocked()
}

func (s *Store) manifestLocked() (*Manifest, error) {
	if s.manifest != nil {
		return s.manifest, nil
	}
	b, err := s.read("manifest.json")
	if err != nil {
		return nil, err
	}
	m, err := ParseManifest(b)
	if err != nil {
		return nil, err
	}
	s.manifest = m
	return m, nil
}

// Index loads index.json.
func (s *Store) Index() (*Index, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indexLocked()
}

func (s *Store) indexLocked() (*Index, error) {
	if s.index != nil {
		return s.index, nil
	}
	b, err := s.read("index.json")
	if err != nil {
		return nil, err
	}
	ix, err := ParseIndex(b)
	if err != nil {
		return nil, err
	}
	s.index = ix
	return ix, nil
}

// Organism loads one shard, validates it, and checks it agrees with index.json.
func (s *Store) Organism(taxonID int) (*Shard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := "organisms/" + strconv.Itoa(taxonID) + ".json"
	if sh, ok := s.shards[taxonID]; ok {
		return sh, nil
	}
	if taxonID <= 0 {
		return nil, fmt.Errorf("%s: not a valid organism ID.", file)
	}
	m, err := s.manifestLocked()
	if err != nil {
		return nil, err
	}
	ix, err := s.indexLocked()
	if err != nil {
		return nil, err
	}
	known := false
	for _, o := range ix.Organisms {
		known = known || o.TaxonID == taxonID
	}
	if !known {
		return nil, fmt.Errorf("%s: organism %d is not in index.json.", file, taxonID)
	}
	b, err := s.read(file)
	if err != nil {
		return nil, err
	}
	sh, err := ParseShard(file, b)
	if err != nil {
		return nil, err
	}
	maxYear, _ := strconv.Atoi(m.BuiltAt[:4])
	if problem := CheckShardAgainstIndex(sh, ix, maxYear, 1950); problem != "" {
		return nil, fmt.Errorf("%s: %s.", file, problem)
	}
	s.shards[taxonID] = sh
	return sh, nil
}

// AllOrganisms loads every shard (needed for the heatmap and the gene view); bad shards are reported, not fatal.
func (s *Store) AllOrganisms() (*AllShards, error) {
	ix, err := s.Index()
	if err != nil {
		return nil, err
	}
	res := &AllShards{}
	for _, o := range ix.Organisms {
		if sh, err := s.Organism(o.TaxonID); err != nil {
			res.Failures = append(res.Failures, ShardFailure{o.TaxonID, err.Error()})
		} else {
			res.Shards = append(res.Shards, sh)
		}
	}
	return res, nil
}

// VerifyManifestFiles checks every file listed in the manifest exists with the recorded size and sha256.
func VerifyManifestFiles(fsys fs.FS, m *Manifest) error {
	for _, f := range m.Files {
		b, err := fs.ReadFile(fsys, f.Path)
		if err != nil {
			return fmt.Errorf("%s: missing", f.Path)
		}
		if len(b) != f.Bytes {
			return fmt.Errorf("%s: size %d does not match the manifest (%d)", f.Path, len(b), f.Bytes)
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			return fmt.Errorf("%s: sha256 does not match the manifest", f.Path)
		}
	}
	return nil
}
