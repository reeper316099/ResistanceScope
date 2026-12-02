package core

// Fuzzy search across organisms, genes (symbols, aliases, families) and drug classes.
// Ranking: exact > starts-with > word-starts-with > contains > small typos; ties go organism > drug class > gene.

import (
	"cmp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SearchKind is what a search result points at.
type SearchKind string

// The three kinds.
const (
	KindOrganism  SearchKind = "organism"
	KindGene      SearchKind = "gene"
	KindDrugClass SearchKind = "drug-class"
)

var kindOrder = map[SearchKind]int{KindOrganism: 0, KindDrugClass: 1, KindGene: 2}

type searchKey struct {
	norm        string
	tokens      []string
	descriptive bool // product names rank below names and are never fuzzy-matched
}

// SearchEntry is one searchable thing.
type SearchEntry struct {
	Kind   SearchKind `json:"kind"`
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	Detail string     `json:"detail"`
	keys   []searchKey
	weight int
}

// SearchResult is one hit with its score (100 = exact).
type SearchResult struct {
	Entry *SearchEntry `json:"entry"`
	Score int          `json:"score"`
}

// foldASCII lower-cases, removes accents, and returns the text with only a-z0-9 kept as runs, where
// every other character becomes a separator (so callers can either drop or split on them).
func foldASCII(text string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(text) {
		if unicode.Is(unicode.M, r) {
			continue
		}
		r = unicode.ToLower(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// Normalize lower-cases, removes accents and keeps only letters and digits ("E. coli" -> "ecoli").
func Normalize(text string) string { return strings.ReplaceAll(foldASCII(text), " ", "") }

func tokenize(text string) []string { return strings.Fields(foldASCII(text)) }

func makeKeys(texts []string, descriptive bool) []searchKey {
	var keys []searchKey
	for _, text := range texts {
		if text == "" {
			continue
		}
		n := Normalize(text)
		keys = append(keys, searchKey{n, tokenize(text), descriptive})
		// "CTX-M-15" should find "blaCTX-M-15".
		if !descriptive && strings.HasPrefix(n, "bla") && len(n) > 4 {
			rest := n[3:]
			keys = append(keys, searchKey{rest, []string{rest}, descriptive})
		}
	}
	return keys
}

// BuildSearchIndex builds the searchable entries from index.json.
func BuildSearchIndex(ix *Index) []*SearchEntry {
	var entries []*SearchEntry
	for _, o := range ix.Organisms {
		detail := "taxon " + strconv.Itoa(o.TaxonID)
		if o.CommonName != nil {
			detail = *o.CommonName
		}
		entries = append(entries, &SearchEntry{
			Kind: KindOrganism, ID: strconv.Itoa(o.TaxonID), Label: o.Name, Detail: detail,
			keys: makeKeys([]string{o.Name, deref(o.CommonName)}, false), weight: o.IsolateCount,
		})
	}
	classNames := map[string]string{}
	for _, c := range ix.DrugClasses {
		classNames[c.ID] = c.Name
	}
	for _, c := range ix.DrugClasses {
		parent, hasParent := "", false
		if c.ParentID != nil {
			parent, hasParent = classNames[*c.ParentID]
		}
		label, detail, second := c.Name, "Drug class", ""
		if hasParent {
			label, detail, second = c.Name+" ("+parent+")", "Drug subclass", parent+" "+c.Name
		}
		entries = append(entries, &SearchEntry{
			Kind: KindDrugClass, ID: c.ID, Label: label, Detail: detail,
			keys: makeKeys([]string{c.Name, second}, false),
		})
	}
	for _, g := range ix.Genes {
		detail := "Gene family " + g.Family
		if g.Family == g.Symbol {
			detail = "Gene"
		}
		texts := append([]string{g.Symbol}, g.Aliases...)
		texts = append(texts, g.Family)
		keys := append(makeKeys(texts, false), makeKeys([]string{deref(g.ProductName)}, true)...)
		entries = append(entries, &SearchEntry{Kind: KindGene, ID: g.GeneID, Label: g.Symbol, Detail: detail, keys: keys})
	}
	return entries
}

// EditDistance is the optimal-string-alignment distance (insert, delete, replace, swap neighbours);
// it returns cap+1 as soon as the strings cannot be within cap.
func EditDistance(a, b string, limit int) int {
	if abs(len(a)-len(b)) > limit {
		return limit + 1
	}
	rows := make([][]int, len(a)+1)
	for i := range rows {
		rows[i] = make([]int, len(b)+1)
		for j := range rows[i] {
			switch {
			case i == 0:
				rows[i][j] = j
			case j == 0:
				rows[i][j] = i
			}
		}
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			best := min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				best = min(best, rows[i-2][j-2]+1)
			}
			rows[i][j] = best
		}
	}
	return rows[len(a)][len(b)]
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func scoreKey(queryNorm string, queryTokens []string, key searchKey) int {
	limit := 100
	if key.descriptive {
		limit = 45
	}
	score := 0
	switch {
	case key.norm == queryNorm:
		score = 100
	case strings.HasPrefix(key.norm, queryNorm):
		score = 85
	case len(queryTokens) > 0 && allTokensStartWith(queryTokens, key.tokens):
		score = 70
	case len(queryNorm) >= 2 && strings.Contains(key.norm, queryNorm):
		score = 50
	case !key.descriptive && len(queryNorm) >= 4:
		// Typo tolerance: compare against the whole key and against each word (and a same-length key prefix).
		allowed := 1
		if len(queryNorm) >= 8 {
			allowed = 2
		}
		prefix := key.norm
		if len(prefix) > len(queryNorm) {
			prefix = prefix[:len(queryNorm)]
		}
		best := EditDistance(queryNorm, prefix, allowed)
		best = min(best, EditDistance(queryNorm, key.norm, allowed))
		for _, tok := range key.tokens {
			best = min(best, EditDistance(queryNorm, tok, allowed))
		}
		if best <= allowed {
			score = 35 - 5*best
		}
	}
	return min(score, limit)
}

func allTokensStartWith(query, tokens []string) bool {
	for _, q := range query {
		found := false
		for _, t := range tokens {
			if strings.HasPrefix(t, q) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// Search returns the best matches first; an empty query returns nothing. kinds nil = all kinds.
func Search(entries []*SearchEntry, query string, limit int, kinds []SearchKind) []SearchResult {
	queryNorm := Normalize(query)
	if queryNorm == "" {
		return nil
	}
	queryTokens := tokenize(query)
	var results []SearchResult
	for _, e := range entries {
		if kinds != nil && !containsKind(kinds, e.Kind) {
			continue
		}
		best := 0
		for _, k := range e.keys {
			best = max(best, scoreKey(queryNorm, queryTokens, k))
		}
		if best > 0 {
			results = append(results, SearchResult{e, best})
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		a, b := results[i], results[j]
		return cmp.Or(
			cmp.Compare(b.Score, a.Score),
			cmp.Compare(kindOrder[a.Entry.Kind], kindOrder[b.Entry.Kind]),
			cmp.Compare(b.Entry.weight, a.Entry.weight),
			cmp.Compare(len(a.Entry.Label), len(b.Entry.Label)),
			localeCompare(a.Entry.Label, b.Entry.Label),
		) < 0
	})
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	return results
}

func containsKind(kinds []SearchKind, k SearchKind) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}
