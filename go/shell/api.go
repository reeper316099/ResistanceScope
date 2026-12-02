package shell

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/ResistanceScope/go/core"
)

// ErrCancelled is returned by a Dialogs implementation when the user dismisses the save dialog.
var ErrCancelled = errors.New("cancelled")

// Dialogs is what the API needs from the operating system. The Wails build supplies native dialogs; the
// test server and unit tests supply fakes.
type Dialogs interface {
	// SaveFile asks the user where to save; it returns ErrCancelled if they back out.
	SaveFile(suggestedName, kind string) (path string, err error)
	// OpenURL opens an already-validated URL in the system browser.
	OpenURL(url string) error
}

// AppInfo describes the running app.
type AppInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Runtime   string `json:"runtime"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
	// Bench is true only when the app was started with RS_METRICS=1 and RS_BENCH=1 (the benchmark harness does this);
	// the page then switches to the Organism view by itself and reports how long that took.
	Bench bool `json:"bench"`
}

// SaveFileRequest is a CSV (Text) or a PNG (DataBase64) plus a suggested file name.
type SaveFileRequest struct {
	Kind          string `json:"kind"` // "csv" or "png"
	SuggestedName string `json:"suggestedName"`
	Text          string `json:"text"`
	DataBase64    string `json:"dataBase64"`
}

// SaveFileResult mirrors the Electron app: ok with a path, or a reason.
type SaveFileResult struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path,omitempty"`
	Reason  string `json:"reason,omitempty"` // cancelled | invalid | write-failed
	Message string `json:"message,omitempty"`
}

// OpenExternalResult is ok, or a reason (invalid-url | not-allowed | open-failed).
type OpenExternalResult struct {
	OK      bool   `json:"ok"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// SearchHit is one search result for the page.
type SearchHit struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Score  int    `json:"score"`
}

const (
	maxCSVBytes = 20_000_000
	maxPNGBytes = 40_000_000
)

var pngMagic = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}
var base64Re = regexp.MustCompile(`^[A-Za-z0-9+/]+={0,2}$`)

// Api is the only surface the web page can reach. Every method is re-validated here, because the page
// is the less-trusted side. Methods listed in Methods are the whole public interface.
type Api struct {
	store   *core.Store
	search  []*core.SearchEntry
	dialogs Dialogs
	info    AppInfo
	metrics bool
	start   time.Time
}

// NewApi builds the service over a data store.
func NewApi(store *core.Store, dialogs Dialogs, version string, metrics bool) (*Api, error) {
	ix, err := store.Index()
	if err != nil {
		return nil, err
	}
	return &Api{
		store:   store,
		search:  core.BuildSearchIndex(ix),
		dialogs: dialogs,
		metrics: metrics,
		start:   time.Now(),
		info: AppInfo{Name: "ResistanceScope", Version: version, Runtime: "Go + system web view",
			GoVersion: runtime.Version(), Platform: runtime.GOOS, Bench: metrics && os.Getenv("RS_BENCH") == "1"},
	}, nil
}

// Methods is the allowlist of callable API methods. A test checks it equals the set of exported methods,
// so adding a method means consciously listing it here.
var Methods = []string{"AppInfo", "Manifest", "Index", "Search", "Overview", "ExportOverviewCSV", "Compare", "ExportCompareCSV", "About", "OrganismList", "OrganismView", "ExportGenesCSV", "OrganismTrend", "OrganismMap", "WorldMap", "GeneList", "GeneView", "ExportGeneCSV", "GeneMap", "DrugClassList", "DrugClassView", "ExportDrugClassCSV", "DrugClassTrend", "SaveFile", "OpenExternal", "Mark"}

// AppInfo returns the app name, version and platform.
func (a *Api) AppInfo() AppInfo { return a.info }

// Manifest returns the validated manifest.json.
func (a *Api) Manifest() (*core.Manifest, error) { return a.store.Manifest() }

// Index returns the validated index.json.
func (a *Api) Index() (*core.Index, error) { return a.store.Index() }

func parseScope(s string) (core.GeneScope, error) {
	switch core.GeneScope(s) {
	case core.ScopeCore, core.ScopeAll:
		return core.GeneScope(s), nil
	}
	return "", fmt.Errorf(`scope must be "core" or "all"`)
}

func (a *Api) meta() (core.CsvMeta, core.Thresholds, error) {
	m, err := a.store.Manifest()
	if err != nil {
		return core.CsvMeta{}, core.Thresholds{}, err
	}
	return core.CsvMeta{DataVersion: m.DataVersion, BuiltAt: m.BuiltAt}, m.Thresholds, nil
}

// OverviewResult is the heatmap model plus any organism files that failed to load.
type OverviewResult struct {
	core.OverviewModel
	Failures []string `json:"failures"`
}

func (a *Api) overview(scope, colSort, rowSort string, colLimit int) (*OverviewResult, core.CsvMeta, error) {
	sc, err := parseScope(scope)
	if err != nil {
		return nil, core.CsvMeta{}, err
	}
	meta, th, err := a.meta()
	if err != nil {
		return nil, meta, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, meta, err
	}
	all, err := a.store.AllOrganisms()
	if err != nil {
		return nil, meta, err
	}
	res := &OverviewResult{OverviewModel: core.BuildOverview(ix, all.Shards, th, sc, colSort, rowSort, colLimit), Failures: []string{}}
	for _, f := range all.Failures {
		res.Failures = append(res.Failures, f.Message)
	}
	return res, meta, nil
}

// Overview returns the organism x drug-class heatmap, arranged by the sort choices (colLimit 0 = all classes).
func (a *Api) Overview(scope, colSort, rowSort string, colLimit int) (*OverviewResult, error) {
	res, _, err := a.overview(scope, colSort, rowSort, colLimit)
	return res, err
}

// CsvExport is CSV text plus a suggested file name base.
type CsvExport struct {
	FileBase string `json:"fileBase"`
	Text     string `json:"text"`
}

// ExportOverviewCSV returns the heatmap, as arranged on screen, as CSV text.
func (a *Api) ExportOverviewCSV(scope, colSort, rowSort string, colLimit int) (*CsvExport, error) {
	res, meta, err := a.overview(scope, colSort, rowSort, colLimit)
	if err != nil {
		return nil, err
	}
	return &CsvExport{"heatmap", core.OverviewCSV(res.Matrix, meta)}, nil
}

func (a *Api) compare(aID, bID int, scope string) (*core.CompareModel, core.CsvMeta, error) {
	sc, err := parseScope(scope)
	if err != nil {
		return nil, core.CsvMeta{}, err
	}
	if aID == bID {
		return nil, core.CsvMeta{}, errors.New("pick two different organisms")
	}
	meta, th, err := a.meta()
	if err != nil {
		return nil, meta, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, meta, err
	}
	sa, err := a.store.Organism(aID)
	if err != nil {
		return nil, meta, err
	}
	sb, err := a.store.Organism(bID)
	if err != nil {
		return nil, meta, err
	}
	m := core.BuildCompare(ix, sa, sb, th, sc, 30)
	return &m, meta, nil
}

// Compare puts two organisms side by side over their 30 most common genes.
func (a *Api) Compare(aID, bID int, scope string) (*core.CompareModel, error) {
	m, _, err := a.compare(aID, bID, scope)
	return m, err
}

// ExportCompareCSV returns the comparison table as CSV text.
func (a *Api) ExportCompareCSV(aID, bID int, scope string) (*CsvExport, error) {
	m, meta, err := a.compare(aID, bID, scope)
	if err != nil {
		return nil, err
	}
	return &CsvExport{"compare-" + fileSafe(m.A.Name) + "-" + fileSafe(m.B.Name), core.CompareCSV(*m, meta)}, nil
}

var fileSafeRe = regexp.MustCompile(`[^\w.()-]+`)

func fileSafe(s string) string {
	s = strings.Trim(fileSafeRe.ReplaceAllString(s, "_"), "_")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		return "export"
	}
	return s
}

// organism loads what every Organism call needs and validates the filter choices.
func (a *Api) organism(taxonID int, scope, source, classID, text string) (*core.Index, *core.Shard, core.Thresholds, core.CsvMeta, core.OrganismFilter, error) {
	var f core.OrganismFilter
	sc, err := parseScope(scope)
	if err != nil {
		return nil, nil, core.Thresholds{}, core.CsvMeta{}, f, err
	}
	if source != "" && !slices.Contains(core.IsolationSources, source) {
		return nil, nil, core.Thresholds{}, core.CsvMeta{}, f, fmt.Errorf("unknown isolation source %q", source)
	}
	if len(text) > 200 || len(classID) > 200 {
		return nil, nil, core.Thresholds{}, core.CsvMeta{}, f, errors.New("filter text is too long")
	}
	meta, th, err := a.meta()
	if err != nil {
		return nil, nil, th, meta, f, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, nil, th, meta, f, err
	}
	sh, err := a.store.Organism(taxonID)
	if err != nil {
		return nil, nil, th, meta, f, err
	}
	return ix, sh, th, meta, core.OrganismFilter{Scope: sc, Source: source, DrugClassID: classID, Text: text}, nil
}

// OrganismList lists organisms (largest first) for the picker.
func (a *Api) OrganismList() ([]core.OrganismChoice, error) {
	ix, err := a.store.Index()
	if err != nil {
		return nil, err
	}
	return core.OrganismChoices(ix), nil
}

// OrganismView returns the header, sources, drug classes and gene table for one organism.
// source and classID may be empty (no filter).
func (a *Api) OrganismView(taxonID int, scope, source, classID, text string) (*core.OrganismView, error) {
	ix, sh, th, _, f, err := a.organism(taxonID, scope, source, classID, text)
	if err != nil {
		return nil, err
	}
	v := core.BuildOrganismView(ix, sh, th, f)
	return &v, nil
}

// ExportGenesCSV returns the gene table (with the current filters) as CSV text.
func (a *Api) ExportGenesCSV(taxonID int, scope, source, classID, text string) (*CsvExport, error) {
	ix, sh, th, meta, f, err := a.organism(taxonID, scope, source, classID, text)
	if err != nil {
		return nil, err
	}
	return &CsvExport{"genes-" + fileSafe(sh.Name), core.GenesCSV(core.BuildOrganismView(ix, sh, th, f), f, meta)}, nil
}

// OrganismTrend returns the per-year lines (up to five genes) and their sentences.
func (a *Api) OrganismTrend(taxonID int, geneIDs []string) (*core.TrendModel, error) {
	if len(geneIDs) > 10 {
		return nil, errors.New("too many genes")
	}
	ix, sh, th, _, _, err := a.organism(taxonID, "core", "", "", "")
	if err != nil {
		return nil, err
	}
	m := core.BuildTrend(ix, sh, th, geneIDs)
	return &m, nil
}

// OrganismMap returns the Geography panel's data; mode is "count" or "prevalence".
func (a *Api) OrganismMap(taxonID int, scope, mode, geneID string) (*core.MapModel, error) {
	if mode != "count" && mode != "prevalence" {
		return nil, errors.New(`mode must be "count" or "prevalence"`)
	}
	ix, sh, th, _, f, err := a.organism(taxonID, scope, "", "", "")
	if err != nil {
		return nil, err
	}
	m := core.BuildMap(ix, sh, th, f.Scope, mode, geneID)
	return &m, nil
}

// allShards loads the index, thresholds and every shard that loads (bad shards are reported, not fatal).
func (a *Api) allShards() (*core.Index, core.Thresholds, core.CsvMeta, *core.AllShards, error) {
	meta, th, err := a.meta()
	if err != nil {
		return nil, th, meta, nil, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, th, meta, nil, err
	}
	all, err := a.store.AllOrganisms()
	return ix, th, meta, all, err
}

// GeneList lists genes alphabetically for the picker.
func (a *Api) GeneList(scope string) ([]core.GeneChoice, error) {
	sc, err := parseScope(scope)
	if err != nil {
		return nil, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, err
	}
	return core.GeneList(ix, sc), nil
}

func (a *Api) geneView(geneID string) (*core.GeneView, core.CsvMeta, error) {
	if len(geneID) > 200 {
		return nil, core.CsvMeta{}, errors.New("gene id is too long")
	}
	ix, th, meta, all, err := a.allShards()
	if err != nil {
		return nil, meta, err
	}
	v, err := core.BuildGeneView(ix, all.Shards, th, geneID)
	if err != nil {
		return nil, meta, err
	}
	for _, f := range all.Failures {
		v.Failures = append(v.Failures, f.Message)
	}
	return &v, meta, nil
}

// GeneView returns the Gene page: fact sheet, related genes, organisms that carry it and the pooled trend.
func (a *Api) GeneView(geneID string) (*core.GeneView, error) {
	v, _, err := a.geneView(geneID)
	return v, err
}

// ExportGeneCSV returns the "by organism" table of one gene as CSV text.
func (a *Api) ExportGeneCSV(geneID string) (*CsvExport, error) {
	v, meta, err := a.geneView(geneID)
	if err != nil {
		return nil, err
	}
	return &CsvExport{fileSafe(v.Header.Symbol) + "-by-organism", core.GeneOrganismsCSV(v.Header.Symbol, v.Organisms, meta)}, nil
}

// GeneMap returns the Gene page's map for all organisms pooled (organismID 0) or one organism.
func (a *Api) GeneMap(geneID string, organismID int, mode string) (*core.MapModel, error) {
	if mode != "count" && mode != "prevalence" {
		return nil, errors.New(`mode must be "count" or "prevalence"`)
	}
	if len(geneID) > 200 {
		return nil, errors.New("gene id is too long")
	}
	ix, th, _, all, err := a.allShards()
	if err != nil {
		return nil, err
	}
	m, err := core.BuildGeneMap(ix, all.Shards, th, geneID, organismID, mode)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// DrugClassList lists every drug class and subclass ("Parent / Name") alphabetically for the picker.
func (a *Api) DrugClassList() ([]core.Option, error) {
	ix, err := a.store.Index()
	if err != nil {
		return nil, err
	}
	out := []core.Option{}
	for _, c := range ix.DrugClasses {
		out = append(out, core.Option{Value: c.ID, Label: core.ClassLabel(ix, c.ID)})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label) })
	return out, nil
}

func (a *Api) drugClass(classID, scope string) (*core.DrugClassView, core.CsvMeta, error) {
	sc, err := parseScope(scope)
	if err != nil {
		return nil, core.CsvMeta{}, err
	}
	if len(classID) > 200 {
		return nil, core.CsvMeta{}, errors.New("drug class id is too long")
	}
	ix, th, meta, all, err := a.allShards()
	if err != nil {
		return nil, meta, err
	}
	v, err := core.BuildDrugClassView(ix, all.Shards, th, classID, sc)
	if err != nil {
		return nil, meta, err
	}
	return &v, meta, nil
}

// DrugClassView returns the Drug class page: genes, most-affected organisms and the default trend organism.
func (a *Api) DrugClassView(classID, scope string) (*core.DrugClassView, error) {
	v, _, err := a.drugClass(classID, scope)
	return v, err
}

// ExportDrugClassCSV returns the class's gene list (kind "genes") or its organism ranking (kind "organisms").
func (a *Api) ExportDrugClassCSV(classID, scope, kind string) (*CsvExport, error) {
	v, meta, err := a.drugClass(classID, scope)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "genes":
		return &CsvExport{"genes-" + fileSafe(v.Label), core.DrugClassGenesCSV(*v, meta)}, nil
	case "organisms":
		return &CsvExport{fileSafe(v.Label) + "-organisms", core.DrugClassOrganismsCSV(*v, meta)}, nil
	}
	return nil, errors.New(`kind must be "genes" or "organisms"`)
}

// DrugClassTrend returns the class-level prevalence per year for one organism.
func (a *Api) DrugClassTrend(classID string, organismID int, scope string) (*core.ClassTrendModel, error) {
	sc, err := parseScope(scope)
	if err != nil {
		return nil, err
	}
	if len(classID) > 200 {
		return nil, errors.New("drug class id is too long")
	}
	_, th, err := a.meta()
	if err != nil {
		return nil, err
	}
	ix, err := a.store.Index()
	if err != nil {
		return nil, err
	}
	known := false
	for _, c := range ix.DrugClasses {
		known = known || c.ID == classID
	}
	if !known {
		return nil, fmt.Errorf("drug class %q is not in the data", classID)
	}
	sh, err := a.store.Organism(organismID)
	if err != nil {
		return nil, err
	}
	m := core.BuildClassTrend(ix, sh, th, classID, sc)
	return &m, nil
}

// WorldMap returns the projected world map (country outlines as SVG paths). It never changes.
func (a *Api) WorldMap() (*core.WorldMap, error) { return core.World() }

// AboutModel holds the numbers computed from the shipped data for the About page.
type AboutModel struct {
	Skew []string `json:"skew"`
}

// About computes the sampling-bias examples shown on the About page.
func (a *Api) About() (*AboutModel, error) {
	all, err := a.store.AllOrganisms()
	if err != nil {
		return nil, err
	}
	return &AboutModel{Skew: core.SkewSentences(all.Shards, 4)}, nil
}

// Search finds organisms, genes and drug classes. kinds may be empty (all kinds).
func (a *Api) Search(query string, limit int, kinds []string) ([]SearchHit, error) {
	if len(query) > 200 {
		return nil, errors.New("search text is too long")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var ks []core.SearchKind
	for _, k := range kinds {
		switch core.SearchKind(k) {
		case core.KindOrganism, core.KindGene, core.KindDrugClass:
			ks = append(ks, core.SearchKind(k))
		default:
			return nil, fmt.Errorf("unknown search kind %q", k)
		}
	}
	out := []SearchHit{}
	for _, r := range core.Search(a.search, query, limit, ks) {
		out = append(out, SearchHit{string(r.Entry.Kind), r.Entry.ID, r.Entry.Label, r.Entry.Detail, r.Score})
	}
	return out, nil
}

// SaveFile validates the request, lets the user pick a destination, then writes the file. We never write
// silently: the destination always comes from the dialog.
func (a *Api) SaveFile(req SaveFileRequest) SaveFileResult {
	invalid := func(msg string) SaveFileResult { return SaveFileResult{Reason: "invalid", Message: msg} }
	var data []byte
	switch req.Kind {
	case "csv":
		if err := core.ValidateExportName(req.SuggestedName, ".csv"); err != nil {
			return invalid(err.Error())
		}
		if len(req.Text) > maxCSVBytes {
			return invalid("The CSV is too large.")
		}
		data = []byte(req.Text)
	case "png":
		if err := core.ValidateExportName(req.SuggestedName, ".png"); err != nil {
			return invalid(err.Error())
		}
		if len(req.DataBase64) > maxPNGBytes || !base64Re.MatchString(req.DataBase64) {
			return invalid("The image data must be base64.")
		}
		b, err := base64.StdEncoding.DecodeString(req.DataBase64)
		if err != nil || len(b) < len(pngMagic) || !bytes.Equal(b[:len(pngMagic)], pngMagic) {
			return invalid("The image data is not a PNG file.")
		}
		data = b
	default:
		return invalid(`kind must be "csv" or "png"`)
	}
	path, err := a.dialogs.SaveFile(req.SuggestedName, req.Kind)
	if errors.Is(err, ErrCancelled) || (err == nil && path == "") {
		return SaveFileResult{Reason: "cancelled", Message: "Save cancelled."}
	}
	if err != nil {
		return SaveFileResult{Reason: "write-failed", Message: err.Error()}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return SaveFileResult{Reason: "write-failed", Message: err.Error()}
	}
	return SaveFileResult{OK: true, Path: path}
}

// OpenExternal opens an allowlisted https link in the system browser.
func (a *Api) OpenExternal(rawURL string) OpenExternalResult {
	if len(rawURL) == 0 || len(rawURL) > 2048 {
		return OpenExternalResult{Reason: ReasonInvalidURL, Message: "Not a valid URL."}
	}
	c := CheckExternalURL(rawURL)
	if !c.OK {
		return OpenExternalResult{Reason: c.Reason, Message: c.Message}
	}
	if err := a.dialogs.OpenURL(c.URL); err != nil {
		return OpenExternalResult{Reason: ReasonOpenFailed, Message: err.Error()}
	}
	return OpenExternalResult{OK: true}
}

// Mark is called by the page for each performance mark; it prints a line when metrics are on (used by
// the benchmarks and nothing else). It never touches data.
func (a *Api) Mark(name string, pageEpochMs float64) {
	if !a.metrics || len(name) > 64 || strings.ContainsAny(name, " \n\r") {
		return
	}
	fmt.Printf("RS_MARK name=%s page_epoch_ms=%.0f go_epoch_ms=%d\n", name, pageEpochMs, time.Now().UnixMilli())
}
