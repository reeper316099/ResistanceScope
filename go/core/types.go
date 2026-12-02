// Package core is the Go port of src/core and src/shared: data types, validation, statistics,
// queries, search, CSV export, narrative text, history and the data loader. It has no UI code.
package core

import (
	"cmp"
	"sort"
	"strings"
	"sync"
)

// IsolationSources are the five buckets the pipeline sorts every isolate into, in display order.
var IsolationSources = []string{"clinical", "food", "environmental", "animal", "other"}

// IsolationSource is one of IsolationSources.
type IsolationSource = string

var geneTypes = []string{"gene", "point_mutation", "point_disruption"}
var geneScopes = []string{"core", "plus"}

// Source is one data source listed in the manifest.
type Source struct {
	Name       string `json:"name"`
	URL        string `json:"url"`
	Version    string `json:"version"`
	AccessedAt string `json:"accessedAt"`
	License    string `json:"license"`
	Citation   string `json:"citation"`
}

// Thresholds are the hide / low-confidence cut-offs from manifest.json.
type Thresholds struct {
	// MinCellN: below this many isolates a number is hidden.
	MinCellN int `json:"minCellN"`
	// LowConfidenceN: below this many isolates a number is shown but flagged "low".
	LowConfidenceN int `json:"lowConfidenceN"`
}

// ManifestCounts are the headline totals.
type ManifestCounts struct {
	Organisms   int `json:"organisms"`
	Genes       int `json:"genes"`
	DrugClasses int `json:"drugClasses"`
	Isolates    int `json:"isolates"`
}

// ManifestFile records one shipped data file with its size and checksum.
type ManifestFile struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Manifest is manifest.json.
type Manifest struct {
	DataVersion string         `json:"dataVersion"`
	BuiltAt     string         `json:"builtAt"`
	Sources     []Source       `json:"sources"`
	Counts      ManifestCounts `json:"counts"`
	Thresholds  Thresholds     `json:"thresholds"`
	Files       []ManifestFile `json:"files"`
}

// OrganismInfo is one organism row of index.json.
type OrganismInfo struct {
	TaxonID      int     `json:"taxonId"`
	Name         string  `json:"name"`
	CommonName   *string `json:"commonName"`
	IsolateCount int     `json:"isolateCount"`
	YearMin      *int    `json:"yearMin"`
	YearMax      *int    `json:"yearMax"`
}

// GeneInfo is one resistance gene row of index.json.
type GeneInfo struct {
	GeneID        string   `json:"geneId"`
	Symbol        string   `json:"symbol"`
	Aliases       []string `json:"aliases"`
	Family        string   `json:"family"`
	GeneType      string   `json:"geneType"`
	Scope         string   `json:"scope"`
	ProductName   *string  `json:"productName"`
	DrugClasses   []string `json:"drugClasses"`
	RefseqProtein *string  `json:"refseqProtein"`
}

// DrugClassInfo is a drug class (ParentID nil) or a subclass.
type DrugClassInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parentId"`
}

// Index is index.json.
type Index struct {
	Organisms   []OrganismInfo  `json:"organisms"`
	Genes       []GeneInfo      `json:"genes"`
	DrugClasses []DrugClassInfo `json:"drugClasses"`

	once    sync.Once
	geneMap map[string]*GeneInfo
}

// Gene looks a gene up by ID (the lookup is built once and cached).
func (ix *Index) Gene(id string) (*GeneInfo, bool) {
	ix.once.Do(func() {
		ix.geneMap = make(map[string]*GeneInfo, len(ix.Genes))
		for i := range ix.Genes {
			ix.geneMap[ix.Genes[i].GeneID] = &ix.Genes[i]
		}
	})
	g, ok := ix.geneMap[id]
	return g, ok
}

// ShardGene holds the numerators for one gene inside one organism.
type ShardGene struct {
	GeneID       string         `json:"geneId"`
	IsolatesWith int            `json:"isolatesWith"`
	ByYear       map[string]int `json:"byYear"`
	ByCountry    map[string]int `json:"byCountry"`
	BySource     map[string]int `json:"bySource"`
}

// Shard is organisms/<taxonId>.json: denominators and per-gene numerators for one organism.
type Shard struct {
	TaxonID              int                       `json:"taxonId"`
	Name                 string                    `json:"name"`
	IsolateCount         int                       `json:"isolateCount"`
	ByYear               map[string]int            `json:"byYear"`
	ByCountry            map[string]int            `json:"byCountry"`
	BySource             map[string]int            `json:"bySource"`
	Genes                []ShardGene               `json:"genes"`
	DrugClassIsolates    map[string]int            `json:"drugClassIsolates"`
	DrugClassIsolatesAll map[string]int            `json:"drugClassIsolatesAll"`
	DrugClassByYear      map[string]map[string]int `json:"drugClassByYear"`
	DrugClassByYearAll   map[string]map[string]int `json:"drugClassByYearAll"`

	once    sync.Once
	geneMap map[string]*ShardGene
}

// Gene returns this organism's counts for a gene, or false if the shard does not list it.
func (s *Shard) Gene(id string) (*ShardGene, bool) {
	s.once.Do(func() {
		s.geneMap = make(map[string]*ShardGene, len(s.Genes))
		for i := range s.Genes {
			s.geneMap[s.Genes[i].GeneID] = &s.Genes[i]
		}
	})
	g, ok := s.geneMap[id]
	return g, ok
}

// ---- small helpers shared by the package ----

// sortedKeys returns map keys in ascending order, so output never depends on map iteration order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sumValues(m map[string]int) int {
	total := 0
	for _, v := range m {
		total += v
	}
	return total
}

// localeCompare approximates JavaScript's localeCompare for the ASCII-heavy names in this data:
// case-insensitive first, then lower case before upper case. It only decides tie order.
func localeCompare(a, b string) int {
	if c := cmp.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	// ICU puts "a" before "A".
	return -cmp.Compare(a, b)
}
