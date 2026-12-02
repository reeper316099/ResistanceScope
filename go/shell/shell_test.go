package shell

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/reeper316099/ResistanceScope/go/core"
)

func TestCheckExternalURL(t *testing.T) {
	if c := CheckExternalURL("https://github.com/reeper316099/ResistanceScope"); !c.OK {
		t.Error("allowlisted https link rejected")
	}
	for name, u := range map[string]string{
		"http (not https)": "http://github.com/x", "unlisted host": "https://evil.example.com/x",
		"look-alike host": "https://github.com.evil.example/x", "subdomain of an allowed host": "https://gist.github.com/x",
		"credentials in URL": "https://user:pw@github.com/x", "custom port": "https://github.com:8443/x",
		"javascript: scheme": "javascript:alert(1)", "file: scheme": "file:///etc/passwd",
		"app: scheme": "app://app/index.html", "not a URL": "github.com", "empty": "",
		"wails scheme": "wails://wails/index.html",
	} {
		if CheckExternalURL(u).OK {
			t.Errorf("should reject %s: %s", name, u)
		}
	}
	if CheckExternalURL("nonsense").Reason != ReasonInvalidURL || CheckExternalURL("https://evil.example.com").Reason != ReasonNotAllowed {
		t.Error("invalid vs not-allowed")
	}
}

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://wails.localhost"+target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAssetHandler(t *testing.T) {
	root := fstest.MapFS{
		"index.html": {Data: []byte("<h1>hi</h1>")}, "main.js": {Data: []byte("x")}, "assets/a.css": {Data: []byte("y")},
		".env": {Data: []byte("secret")}, "script.sh": {Data: []byte("rm")}, "noext": {Data: []byte("z")},
	}
	h := AssetHandler(root)
	r := serve(h, "GET", "/")
	if r.Code != 200 || !strings.Contains(r.Body.String(), "hi") || r.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("root: %d %s", r.Code, r.Header())
	}
	if serve(h, "GET", "/assets/a.css").Code != 200 {
		t.Error("nested file")
	}
	// Every response carries the security headers, including errors.
	for _, target := range []string{"/", "/nope.js", "/.env"} {
		hd := serve(h, "GET", target).Header()
		if hd.Get("Content-Security-Policy") != CSP || hd.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s missing security headers", target)
		}
	}
	for name, target := range map[string]string{
		"encoded slash traversal": "/..%2f..%2fetc%2fpasswd.json", "encoded backslash": "/..%5c..%5csecret.json",
		"NUL byte": "/index.html%00.png", "drive letter": "/C:/Windows/win.ini", "dotfile": "/.env",
		"unknown type": "/script.sh", "no extension": "/noext",
	} {
		if c := serve(h, "GET", target).Code; c < 400 {
			t.Errorf("%s should be refused, got %d", name, c)
		}
	}
	if _, status := resolve("/%E0%A4%A"); status != http.StatusBadRequest {
		t.Error("a broken percent escape must be a 400")
	}
	if serve(h, "GET", "/%2e%2e/%2e%2e/index.html").Code != 200 {
		t.Error("dot segments collapse inside the root")
	}
	if serve(h, "POST", "/").Code != http.StatusMethodNotAllowed || serve(h, "GET", "/missing.js").Code != 404 {
		t.Error("method / missing file")
	}
	if rec := serve(h, "HEAD", "/"); rec.Code != 200 || rec.Body.Len() != 0 {
		t.Error("HEAD must have no body")
	}
	if strings.Contains(CSP, "unsafe-inline") || strings.Contains(CSP, "unsafe-eval") || !strings.Contains(CSP, "default-src 'none'") {
		t.Error("CSP must stay strict")
	}
}

type fakeDialogs struct {
	dir       string
	cancel    bool
	opened    []string
	openErr   error
	saveNames []string
}

func (f *fakeDialogs) SaveFile(name, kind string) (string, error) {
	f.saveNames = append(f.saveNames, name)
	if f.cancel {
		return "", ErrCancelled
	}
	return filepath.Join(f.dir, name), nil
}
func (f *fakeDialogs) OpenURL(u string) error { f.opened = append(f.opened, u); return f.openErr }

func newTestApi(t *testing.T) (*Api, *fakeDialogs) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, src := range map[string]string{"manifest.json": "manifest.json", "index.json": "index.json", "organisms/1.json": "shard-a.json", "organisms/2.json": "shard-b.json"} {
		b, err := os.ReadFile("../core/testdata/" + src)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: b}
	}
	d := &fakeDialogs{dir: t.TempDir()}
	a, err := NewApi(core.NewStore(fsys), d, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	return a, d
}

var tinyPNG = base64.StdEncoding.EncodeToString(append([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}, 1, 2, 3))

func TestSaveFile(t *testing.T) {
	a, d := newTestApi(t)
	r := a.SaveFile(SaveFileRequest{Kind: "csv", SuggestedName: "top genes.csv", Text: "a,b\r\n"})
	if !r.OK {
		t.Fatal(r)
	}
	if b, _ := os.ReadFile(r.Path); string(b) != "a,b\r\n" {
		t.Error("file content")
	}
	if r := a.SaveFile(SaveFileRequest{Kind: "png", SuggestedName: "map.png", DataBase64: tinyPNG}); !r.OK {
		t.Error(r)
	}
	bad := map[string]SaveFileRequest{
		"path traversal":  {Kind: "csv", SuggestedName: "../evil.csv", Text: "x"},
		"slash":           {Kind: "csv", SuggestedName: "a/b.csv", Text: "x"},
		"wrong extension": {Kind: "csv", SuggestedName: "a.png", Text: "x"},
		"unknown kind":    {Kind: "exe", SuggestedName: "a.exe"},
		"not base64":      {Kind: "png", SuggestedName: "a.png", DataBase64: "!!!"},
		"not a PNG":       {Kind: "png", SuggestedName: "a.png", DataBase64: base64.StdEncoding.EncodeToString([]byte("GIF89a......"))},
		"too big csv":     {Kind: "csv", SuggestedName: "a.csv", Text: strings.Repeat("x", maxCSVBytes+1)},
	}
	before := len(d.saveNames)
	for name, req := range bad {
		if r := a.SaveFile(req); r.OK || r.Reason != "invalid" {
			t.Errorf("%s: want invalid, got %+v", name, r)
		}
	}
	if len(d.saveNames) != before {
		t.Error("an invalid request must never reach the dialog")
	}
	d.cancel = true
	if r := a.SaveFile(SaveFileRequest{Kind: "csv", SuggestedName: "a.csv", Text: "x"}); r.OK || r.Reason != "cancelled" {
		t.Error(r)
	}
	d.cancel = false
	d.dir = filepath.Join(d.dir, "missing-folder")
	if r := a.SaveFile(SaveFileRequest{Kind: "csv", SuggestedName: "a.csv", Text: "x"}); r.OK || r.Reason != "write-failed" {
		t.Error(r)
	}
}

func TestOpenExternal(t *testing.T) {
	a, d := newTestApi(t)
	if r := a.OpenExternal("https://github.com/x"); !r.OK || !slices.Equal(d.opened, []string{"https://github.com/x"}) {
		t.Error(r, d.opened)
	}
	if r := a.OpenExternal("https://evil.example.com"); r.OK || r.Reason != ReasonNotAllowed {
		t.Error(r)
	}
	if r := a.OpenExternal(""); r.Reason != ReasonInvalidURL {
		t.Error(r)
	}
	if len(d.opened) != 1 {
		t.Error("refused links must never be opened")
	}
	d.openErr = errors.New("no browser")
	if r := a.OpenExternal("https://github.com/y"); r.OK || r.Reason != ReasonOpenFailed {
		t.Error(r)
	}
}

func TestDataAndSearch(t *testing.T) {
	a, _ := newTestApi(t)
	if m, err := a.Manifest(); err != nil || m.DataVersion != "2026.01.01" {
		t.Error(err)
	}
	if ix, err := a.Index(); err != nil || len(ix.Organisms) != 2 {
		t.Error(err)
	}
	ov, err := a.Overview("core", "highest", "isolates", 0)
	if err != nil || len(ov.Matrix.Organisms) != 2 || len(ov.Failures) != 0 || ov.Narrative == "" {
		t.Errorf("%+v %v", ov, err)
	}
	if _, err := a.Overview("everything", "highest", "isolates", 0); err == nil {
		t.Error("bad scope must be refused")
	}
	if _, err := a.Compare(1, 2, "core"); err != nil {
		t.Error(err)
	}
	if _, err := a.Compare(1, 1, "core"); err == nil {
		t.Error("same organism twice")
	}
	if _, err := a.Compare(1, 99, "core"); err == nil {
		t.Error("unknown organism")
	}
	csv, err := a.ExportOverviewCSV("core", "name", "name", 0)
	if err != nil || csv.FileBase != "heatmap" || !strings.HasPrefix(csv.Text, "# ResistanceScope export:") {
		t.Errorf("%+v %v", csv, err)
	}
	cc, err := a.ExportCompareCSV(1, 2, "all")
	if err != nil || cc.FileBase != "compare-Fixture_bacterium_A-Fixture_bacterium_B" {
		t.Errorf("%+v %v", cc, err)
	}
	if l, err := a.OrganismList(); err != nil || len(l) != 2 || l[0].TaxonID != 1 {
		t.Errorf("%v %v", l, err)
	}
	if v, err := a.OrganismView(1, "core", "", "", ""); err != nil || len(v.Genes) != 3 {
		t.Errorf("%+v %v", v, err)
	}
	for name, args := range map[string][5]any{
		"bad scope": {1, "x", "", "", ""}, "bad source": {1, "core", "moon", "", ""}, "unknown organism": {99, "core", "", "", ""},
		"long text": {1, "core", "", "", strings.Repeat("a", 201)},
	} {
		if _, err := a.OrganismView(args[0].(int), args[1].(string), args[2].(string), args[3].(string), args[4].(string)); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	if x, err := a.ExportGenesCSV(1, "core", "food", "", ""); err != nil || x.FileBase != "genes-Fixture_bacterium_A" || !strings.Contains(x.Text, "Food isolates only") {
		t.Errorf("%+v %v", x, err)
	}
	if tr, err := a.OrganismTrend(1, []string{"geneA"}); err != nil || tr.State != "ready" {
		t.Errorf("%+v %v", tr, err)
	}
	if _, err := a.OrganismTrend(1, make([]string, 11)); err == nil {
		t.Error("too many genes")
	}
	if m, err := a.OrganismMap(1, "core", "prevalence", ""); err != nil || m.GeneID != "geneA" {
		t.Errorf("%+v %v", m, err)
	}
	if _, err := a.OrganismMap(1, "core", "rainbow", ""); err == nil {
		t.Error("bad mode")
	}
	if g, err := a.GeneList("core"); err != nil || len(g) != 5 {
		t.Errorf("%v %v", g, err)
	}
	if v, err := a.GeneView("geneA"); err != nil || v.Header.Symbol != "geneA" || len(v.Organisms) != 2 {
		t.Errorf("%+v %v", v, err)
	}
	if _, err := a.GeneView("ghost"); err == nil {
		t.Error("unknown gene")
	}
	if x, err := a.ExportGeneCSV("geneA"); err != nil || x.FileBase != "geneA-by-organism" || !strings.Contains(x.Text, "Fixture bacterium A,50,100") {
		t.Errorf("%+v %v", x, err)
	}
	if m, err := a.GeneMap("geneA", 0, "prevalence"); err != nil || len(m.Data) != 3 {
		t.Errorf("%+v %v", m, err)
	}
	if _, err := a.GeneMap("geneA", 0, "rainbow"); err == nil {
		t.Error("bad map mode")
	}
	if l, err := a.DrugClassList(); err != nil || len(l) != 5 || l[0].Label != "Beta-lactam" || l[1].Label != "Beta-lactam / Carbapenem" {
		t.Errorf("%v %v", l, err)
	}
	if v, err := a.DrugClassView("BETA-LACTAM", "core"); err != nil || len(v.Genes) != 3 {
		t.Errorf("%+v %v", v, err)
	}
	if _, err := a.DrugClassView("NOPE", "core"); err == nil {
		t.Error("unknown class")
	}
	if _, err := a.DrugClassView("BETA-LACTAM", "x"); err == nil {
		t.Error("bad scope")
	}
	for kind, base := range map[string]string{"genes": "genes-Beta-lactam", "organisms": "Beta-lactam-organisms"} {
		if x, err := a.ExportDrugClassCSV("BETA-LACTAM", "core", kind); err != nil || x.FileBase != base {
			t.Errorf("%s: %+v %v", kind, x, err)
		}
	}
	if _, err := a.ExportDrugClassCSV("BETA-LACTAM", "core", "all"); err == nil {
		t.Error("bad export kind")
	}
	if m, err := a.DrugClassTrend("BETA-LACTAM", 1, "core"); err != nil || m.State != "ready" {
		t.Errorf("%+v %v", m, err)
	}
	if _, err := a.DrugClassTrend("BETA-LACTAM", 99, "core"); err == nil {
		t.Error("unknown organism")
	}
	if w, err := a.WorldMap(); err != nil || len(w.Countries) < 170 {
		t.Error(err)
	}
	if ab, err := a.About(); err != nil || len(ab.Skew) != 2 {
		t.Errorf("%+v %v", ab, err)
	}
	hits, err := a.Search("bug a", 5, nil)
	if err != nil || len(hits) == 0 || hits[0].ID != "1" || hits[0].Kind != "organism" {
		t.Error(hits, err)
	}
	if _, err := a.Search("x", 5, []string{"nope"}); err == nil {
		t.Error("unknown kind")
	}
	if _, err := a.Search(strings.Repeat("a", 201), 5, nil); err == nil {
		t.Error("long query")
	}
	if got, _ := a.Search("gene", 1000, nil); len(got) > 100 {
		t.Error("limit is capped")
	}
	if a.AppInfo().Name != "ResistanceScope" {
		t.Error("info")
	}
}

func TestMethodsListIsExactlyThePublicSurface(t *testing.T) {
	var exported []string
	typ := reflect.TypeOf(&Api{})
	for i := 0; i < typ.NumMethod(); i++ {
		exported = append(exported, typ.Method(i).Name)
	}
	want := slices.Clone(Methods)
	sort.Strings(want)
	sort.Strings(exported)
	if !slices.Equal(want, exported) {
		t.Errorf("Methods %v != exported %v: list new API methods on purpose", want, exported)
	}
}

func TestDispatchAndHTTP(t *testing.T) {
	a, _ := newTestApi(t)
	post := func(host, origin, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		APIHandler(a).ServeHTTP(rec, req)
		return rec
	}
	r := post("127.0.0.1:9", "", "/api/Compare", `[1,2,"core"]`)
	var cm core.CompareModel
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &cm) != nil || cm.A.TaxonID != 1 || len(cm.Rows) == 0 {
		t.Errorf("Compare over HTTP: %d %s", r.Code, r.Body.String())
	}
	if r := post("localhost:9", "http://localhost:9", "/api/Search", `["bug",3,[]]`); r.Code != 200 {
		t.Error(r.Code, r.Body.String())
	}
	cases := map[string][3]string{ // name -> host, path, body
		"unknown method":  {"127.0.0.1:9", "/api/Delete", "[]"},
		"unexported":      {"127.0.0.1:9", "/api/store", "[]"},
		"wrong arg count": {"127.0.0.1:9", "/api/Organism", "[]"},
		"wrong arg type":  {"127.0.0.1:9", "/api/Organism", `["x"]`},
		"unknown field":   {"127.0.0.1:9", "/api/SaveFile", `[{"kind":"csv","suggestedName":"a.csv","text":"","evil":1}]`},
		"not an array":    {"127.0.0.1:9", "/api/Organism", `{"a":1}`},
		"rebinding host":  {"evil.example.com", "/api/Manifest", "[]"},
		"not api path":    {"127.0.0.1:9", "/other", "[]"},
	}
	for name, c := range cases {
		if rr := post(c[0], "", c[1], c[2]); rr.Code < 400 {
			t.Errorf("%s: want an error, got %d", name, rr.Code)
		}
	}
	if rr := post("127.0.0.1:9", "http://evil.example.com", "/api/Manifest", "[]"); rr.Code != http.StatusForbidden {
		t.Error("foreign origin must be refused")
	}
	get := httptest.NewRecorder()
	APIHandler(a).ServeHTTP(get, httptest.NewRequest("GET", "http://127.0.0.1:9/api/Manifest", nil))
	if get.Code != http.StatusMethodNotAllowed {
		t.Error("GET must be refused")
	}
	if _, err := Dispatch(a, "Compare", []json.RawMessage{json.RawMessage("1"), json.RawMessage("1"), json.RawMessage(`"core"`)}); err == nil {
		t.Error("errors from the API must come back")
	}
}

func TestWindowState(t *testing.T) {
	f := filepath.Join(t.TempDir(), "sub", "state.json")
	if LoadWindowState(f) != DefaultWindowState {
		t.Error("missing file gives defaults")
	}
	want := WindowState{Width: 1400, Height: 900, Maximised: true}
	SaveWindowState(f, want)
	if got := LoadWindowState(f); got != want {
		t.Errorf("round trip: %+v", got)
	}
	for name, content := range map[string]string{"corrupt": "{not json", "too small": `{"width":10,"height":10}`, "absurd": `{"width":99999,"height":900}`} {
		_ = os.WriteFile(f, []byte(content), 0o600)
		if LoadWindowState(f) != DefaultWindowState {
			t.Errorf("%s should give defaults", name)
		}
	}
	SaveWindowState(f, WindowState{Width: 1, Height: 1}) // invalid: ignored
	if LoadWindowState(f) != DefaultWindowState {
		t.Error("invalid state must not be saved")
	}
}
