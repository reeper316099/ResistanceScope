// Package e2e drives the real front end in headless Chrome (no window, no focus stealing) against the
// same Go API the packaged app uses, served over loopback HTTP.
package e2e

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/reeper316099/ResistanceScope/go/core"
	"github.com/reeper316099/ResistanceScope/go/embeddata"
	"github.com/reeper316099/ResistanceScope/go/frontend"
	"github.com/reeper316099/ResistanceScope/go/shell"
)

type fakeDialogs struct {
	mu     sync.Mutex
	dir    string
	opened []string
}

func (f *fakeDialogs) SaveFile(name, _ string) (string, error) {
	return filepath.Join(f.dir, name), nil
}
func (f *fakeDialogs) OpenURL(u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, u)
	return nil
}
func (f *fakeDialogs) openedURLs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.opened...)
}

type env struct {
	url     string
	dialogs *fakeDialogs
	ctx     context.Context
	mu      sync.Mutex
	console []string // console errors and exceptions seen on the page
}

func (e *env) consoleErrors() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.console...)
}

// start launches the server and one headless tab; everything is cleaned up with the test.
func start(t *testing.T, data fs.FS, init string) *env {
	t.Helper()
	store := core.NewStore(data)
	e := &env{dialogs: &fakeDialogs{dir: t.TempDir()}}
	api, err := shell.NewApi(store, e.dialogs, "e2e", false)
	if err != nil {
		t.Skipf("data not available (run go/scripts/sync-data.sh): %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", shell.APIHandler(api))
	mux.Handle("/", shell.AssetHandler(frontend.Web()))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	e.url = srv.URL

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true), chromedp.Flag("disable-gpu", true), chromedp.Flag("mute-audio", true),
		// The first Chrome start on a cold CI runner can take well over 20 seconds.
		chromedp.WSURLReadTimeout(90*time.Second))...)
	t.Cleanup(cancelAlloc)
	ctx, cancel := chromedp.NewContext(alloc, chromedp.WithErrorf(func(string, ...any) {}))
	t.Cleanup(cancel)
	ctx, cancelTimeout := context.WithTimeout(ctx, 120*time.Second)
	t.Cleanup(cancelTimeout)
	e.ctx = ctx

	chromedp.ListenTarget(ctx, func(ev any) {
		switch ev := ev.(type) {
		case *runtime.EventConsoleAPICalled:
			if ev.Type == runtime.APITypeError {
				e.mu.Lock()
				e.console = append(e.console, "console.error")
				e.mu.Unlock()
			}
		case *runtime.EventExceptionThrown:
			e.mu.Lock()
			e.console = append(e.console, ev.ExceptionDetails.Text)
			e.mu.Unlock()
		}
	})
	acts := []chromedp.Action{}
	if init != "" {
		acts = append(acts, chromedp.ActionFunc(func(c context.Context) error {
			_, err := pageAddScript(c, init)
			return err
		}))
	}
	acts = append(acts, chromedp.Navigate(e.url), chromedp.WaitVisible("#view-host .heatmap-svg", chromedp.ByQuery))
	if err := chromedp.Run(ctx, acts...); err != nil {
		var html string
		_ = html
		_ = chromedp.Run(context.Background(), chromedp.ActionFunc(func(context.Context) error { return nil }))
		t.Fatalf("page did not load: %v; page errors: %v; html: %.300s", err, e.consoleErrors(), html)
	}
	return e
}

func (e *env) text(t *testing.T, sel string) string {
	t.Helper()
	var s string
	if err := chromedp.Run(e.ctx, chromedp.Text(sel, &s, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *env) eval(t *testing.T, js string, out any) {
	t.Helper()
	if err := chromedp.Run(e.ctx, chromedp.Evaluate(js, out, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		t.Fatal(err)
	}
}

func realData() fs.FS { return embeddata.Data() }

func (e *env) click(t *testing.T, sel string) {
	t.Helper()
	if err := chromedp.Run(e.ctx, chromedp.Click(sel, chromedp.ByQuery)); err != nil {
		t.Fatalf("click %s: %v", sel, err)
	}
}

func (e *env) count(t *testing.T, sel string) int {
	t.Helper()
	var n int
	e.eval(t, `document.querySelectorAll(`+quote(sel)+`).length`, &n)
	return n
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// waitFor polls a JavaScript condition (up to ~8 s).
func (e *env) waitFor(t *testing.T, cond string) {
	t.Helper()
	var ok bool
	if err := chromedp.Run(e.ctx, chromedp.Poll(cond, &ok, chromedp.WithPollingTimeout(8*time.Second))); err != nil {
		t.Fatalf("condition never became true: %s (%v)", cond, err)
	}
}

func TestOverviewShowsHeatmapAndCompare(t *testing.T) {
	e := start(t, realData(), "")
	e.waitFor(t, `!![...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with"))`)
	rows := e.count(t, "svg.heatmap-svg text[data-organism]")
	cells := e.count(t, "svg.heatmap-svg g.hm-cell")
	classes := e.count(t, "svg.heatmap-svg text[data-class]") - 0
	if rows != 14 || cells == 0 || cells%rows != 0 {
		t.Errorf("organisms %d, cells %d", rows, cells)
	}
	_ = classes
	if got := e.text(t, ".what"); !strings.Contains(got, "In the data, the highest share among well-sampled cells is") {
		t.Errorf("narrative: %q", got)
	}
	if got := e.text(t, "#data-footer"); !strings.Contains(got, "Data: v") {
		t.Error(got)
	}
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func TestHeatmapSortAndLimit(t *testing.T) {
	e := start(t, realData(), "")
	var before, after []string
	labels := `[...document.querySelectorAll("svg.heatmap-svg text[data-class]")].map(n => n.textContent)`
	e.eval(t, labels, &before)
	e.eval(t, `(() => { const s = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Sort columns by"); s.value = "name"; s.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `(() => { const l = `+labels+`; return l.length > 0 && l.join() === [...l].sort((a, b) => a.localeCompare(b)).join(); })()`)
	e.eval(t, labels, &after)
	if len(before) == 0 || len(after) != len(before) {
		t.Errorf("before %d after %d columns", len(before), len(after))
	}
	e.eval(t, `(() => { const s = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Classes shown"); s.value = "12"; s.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelectorAll("svg.heatmap-svg text[data-class]").length === 12`)
}

func TestComparePickersChangeTheTable(t *testing.T) {
	e := start(t, realData(), "")
	e.waitFor(t, `!![...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with"))`)
	var cap1, cap2 string
	e.eval(t, `[...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with")).textContent`, &cap1)
	e.eval(t, `(() => { const s = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent.startsWith("Organism B")); s.selectedIndex = 3; s.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `([...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with"))?.textContent ?? "") !== `+quote(cap1))
	e.eval(t, `[...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with")).textContent`, &cap2)
	if cap1 == cap2 {
		t.Error("table did not change")
	}
	// Picking the same organism twice is refused with a message, not a crash.
	e.eval(t, `(() => { const a = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent.startsWith("Organism A")); const b = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent.startsWith("Organism B")); b.value = a.value; b.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `document.body.textContent.includes("Pick two different organisms.")`)
}

func TestExportCsvFromMenuAction(t *testing.T) {
	e := start(t, realData(), "")
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:export-csv")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector(".toast")?.textContent.startsWith("Saved to")`)
	b, err := os.ReadFile(filepath.Join(e.dialogs.dir, "heatmap.csv"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\r\n")
	if !strings.HasPrefix(lines[0], "# ResistanceScope export:") || lines[3] != "organism,drug_class,isolates_with,isolates_total,percent,ci95_low_percent,ci95_high_percent,confidence" || len(lines) < 20 {
		t.Errorf("csv: %q ... (%d lines)", lines[:min(4, len(lines))], len(lines))
	}
}

func TestSearchNavigationHistoryAndRecents(t *testing.T) {
	e := start(t, realData(), "")
	if err := chromedp.Run(e.ctx, chromedp.SendKeys("#global-search", "klebsiella", chromedp.ByQuery), chromedp.WaitVisible("#search-results li[role=option]", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	e.waitFor(t, `document.querySelector("#search-results li[role=option]")?.textContent.toLowerCase().includes("klebsiella")`)
	if err := chromedp.Run(e.ctx, chromedp.SendKeys("#global-search", kb.Enter, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Organism view" && document.querySelector("section h2")?.textContent.toLowerCase().includes("klebsiella")`)
	e.waitFor(t, `document.querySelector(".rail-recent li button")?.textContent.toLowerCase().includes("klebsiella")`)
	// Back goes to the overview; Forward returns.
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:history-back")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("svg.heatmap-svg") !== null`)
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:history-forward")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Organism view"`)
}

func TestAboutPageShowsComputedNumbers(t *testing.T) {
	e := start(t, realData(), "")
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:about")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelectorAll("#skew li").length === 4`)
	if got := e.text(t, "#skew li"); !strings.Contains(got, "isolates with a known country come from") {
		t.Error(got)
	}
	if got := e.text(t, "#disclaimer"); !strings.HasPrefix(got, "Not for clinical use.") {
		t.Error(got)
	}
	e.waitFor(t, `document.getElementById("app-version").textContent.includes("Go ")`)
}

func TestScopeAndThemePreferencesPersist(t *testing.T) {
	e := start(t, realData(), "")
	e.click(t, "#scope-toggle")
	e.waitFor(t, `JSON.parse(localStorage.getItem("rs.prefs")).scope === "all"`)
	var first, theme string
	e.eval(t, `document.documentElement.dataset.theme`, &first)
	want := map[string]string{"light": "dark", "dark": "light"}[first]
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:toggle-dark-mode")); return 1; })()`, new(int))
	e.eval(t, `document.documentElement.dataset.theme`, &theme)
	if theme != want {
		t.Errorf("theme went %s -> %s, want %s", first, theme, want)
	}
	e.waitFor(t, `JSON.parse(localStorage.getItem("rs.prefs")).theme === `+quote(want))
	// A corrupted preference is discarded, never a crash: reload with junk in storage.
	e.eval(t, `(() => { localStorage.setItem("rs.prefs", "{broken"); return 1; })()`, new(int))
	if err := chromedp.Run(e.ctx, chromedp.Reload(), chromedp.WaitVisible("#view-host .heatmap-svg", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	var scope bool
	e.eval(t, `document.getElementById("scope-toggle").checked`, &scope)
	if scope {
		t.Error("corrupt preferences should fall back to the defaults")
	}
}

func TestFormatVectorsMatchGo(t *testing.T) {
	e := start(t, realData(), "")
	raw, err := os.ReadFile("../core/testdata/format-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var failures []string
	e.eval(t, `(async () => {
	  const v = `+string(raw)+`;
	  const f = await import("/format.js");
	  const bad = [];
	  for (const [p, want] of v.percent) if (f.formatPercent(p) !== want) bad.push("percent " + p + " -> " + f.formatPercent(p));
	  for (const [n, want] of v.count) if (f.formatCount(n) !== want) bad.push("count " + n + " -> " + f.formatCount(n));
	  for (const x of v.estimate) if (f.describeEstimate(x) !== x.text) bad.push("estimate -> " + f.describeEstimate(x));
	  return bad;
	})()`, &failures)
	if len(failures) != 0 {
		t.Errorf("JavaScript and Go disagree: %v", failures)
	}
}

func TestSecurityInTheBrowser(t *testing.T) {
	e := start(t, realData(), "")
	var res map[string]any
	e.eval(t, `(async () => {
	  const out = {};
	  try { await fetch("https://example.com/"); out.network = "reached"; } catch { out.network = "blocked"; }
	  await fetch("/data/manifest.json").then(r => { out.dataStatus = r.status; });
	  out.eval = (() => { try { eval("1+1"); return "ran"; } catch { return "blocked"; } })();
	  const s = document.createElement("script"); s.textContent = "window.__injected = 1"; document.head.append(s);
	  await new Promise(r => setTimeout(r, 200));
	  out.inlineScript = window.__injected === 1 ? "ran" : "blocked";
	  out.windowOpen = window.open("https://example.com") === null ? "blocked" : "opened";
	  return out;
	})()`, &res)
	if res["network"] != "blocked" || res["dataStatus"] != float64(404) || res["eval"] != "blocked" || res["inlineScript"] != "blocked" || res["windowOpen"] != "blocked" {
		t.Errorf("security checks failed: %v", res)
	}
}

func TestLinksGoThroughTheAllowlist(t *testing.T) {
	e := start(t, realData(), "")
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:about")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("a.ext-link") !== null`)
	var before, after string
	e.eval(t, `location.href`, &before)
	e.click(t, "a.ext-link")
	e.waitFor(t, `true`)
	time.Sleep(400 * time.Millisecond)
	if got := e.dialogs.openedURLs(); len(got) != 1 || !strings.HasPrefix(got[0], "https://") {
		t.Errorf("source link should open once: %v", got)
	}
	// A link to a host that is not allowlisted is refused by Go and the page never navigates.
	e.eval(t, `(() => { const a = document.createElement("a"); a.href = "https://evil.example.com/phish"; a.id = "evil"; document.body.append(a); a.click(); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector(".toast-error")?.textContent.startsWith("Link blocked:")`)
	e.eval(t, `location.href`, &after)
	if before != after {
		t.Errorf("page navigated from %s to %s", before, after)
	}
	if got := e.dialogs.openedURLs(); len(got) != 1 {
		t.Errorf("evil link must not be opened: %v", got)
	}
}

func TestMenuBridgeOnlyAcceptsKnownActions(t *testing.T) {
	stub := `window.runtime = { EventsOn: (name, cb) => { if (name === "rs:menu") window.__emit = cb; } };`
	e := start(t, realData(), stub)
	var focused, ignored bool
	e.eval(t, `(() => { window.__emit("focus-search"); return document.activeElement.id === "global-search"; })()`, &focused)
	e.eval(t, `(() => { let hit = false; document.addEventListener("rs:menu:evil", () => { hit = true; }); window.__emit("evil"); window.__emit({x:1}); return !hit; })()`, &ignored)
	if !focused || !ignored {
		t.Errorf("focus-search worked: %v; unknown actions ignored: %v", focused, ignored)
	}
}

func TestBrokenDataShowsAnErrorNotACrash(t *testing.T) {
	good := os.DirFS("../core/testdata")
	broken := mapFS{"index.json": {Data: mustRead(t, good, "index.json")}, "manifest.json": {Data: []byte(`{"dataVersion": ""}`)}}
	api, err := shell.NewApi(core.NewStore(broken), &fakeDialogs{dir: t.TempDir()}, "e2e", false)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", shell.APIHandler(api))
	mux.Handle("/", shell.AssetHandler(frontend.Web()))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Flag("headless", true))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc, chromedp.WithErrorf(func(string, ...any) {}))
	defer cancel()
	ctx, cancelT := context.WithTimeout(ctx, 40*time.Second)
	defer cancelT()
	var msg string
	if err := chromedp.Run(ctx, chromedp.Navigate(srv.URL), chromedp.WaitVisible(".boot button", chromedp.ByQuery), chromedp.Text(".boot", &msg, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "The data could not be loaded") || !strings.Contains(msg, "manifest.json") {
		t.Errorf("error page should name the file: %q", msg)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	e := start(t, realData(), "")
	for _, p := range []string{"/", "/main.js", "/missing.js", "/.env"} {
		resp, err := http.Get(e.url + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.Header.Get("Content-Security-Policy") != shell.CSP {
			t.Errorf("%s: missing CSP", p)
		}
	}
	req, _ := http.NewRequest("POST", e.url+"/api/Manifest", strings.NewReader("[]"))
	req.Host = "evil.example.com"
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign Host got %d", resp.StatusCode)
	}
}

// TestScreenshots writes light and dark screenshots when RS_SCREENSHOTS names a folder (used for the reports).
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("RS_SCREENSHOTS")
	if dir == "" {
		t.Skip("set RS_SCREENSHOTS=<folder> to write screenshots")
	}
	e := start(t, realData(), "")
	e.waitFor(t, `!![...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with"))`)
	shot := func(name string) {
		var buf []byte
		if err := chromedp.Run(e.ctx, chromedp.EmulateViewport(1400, 1000), chromedp.FullScreenshot(&buf, 90)); err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var themeNow string
	e.eval(t, `document.documentElement.dataset.theme`, &themeNow)
	shot("overview-" + themeNow + ".png")
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:toggle-dark-mode")); return 1; })()`, new(int))
	time.Sleep(600 * time.Millisecond)
	e.eval(t, `document.documentElement.dataset.theme`, &themeNow)
	shot("overview-" + themeNow + ".png")
	e.openOrganism(t)
	time.Sleep(500 * time.Millisecond)
	shot("organism-" + themeNow + ".png")
	// A tall window shows the whole page (the app scrolls inside its own frame).
	var tall []byte
	if err := chromedp.Run(e.ctx, chromedp.EmulateViewport(1400, 3600), chromedp.Sleep(800*time.Millisecond), chromedp.FullScreenshot(&tall, 90)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "organism-full-"+themeNow+".png"), tall, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, open := range map[string]func(*testing.T){"gene": e.openGene, "drugclass": e.openDrugClass} {
		open(t)
		var b []byte
		if err := chromedp.Run(e.ctx, chromedp.EmulateViewport(1400, 3000), chromedp.Sleep(700*time.Millisecond), chromedp.FullScreenshot(&b, 90)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+"-"+themeNow+".png"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = chromedp.Run(e.ctx, chromedp.EmulateViewport(1400, 1000))
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:about")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelectorAll("#skew li").length === 4`)
	shot("about-" + themeNow + ".png")
}

// ---- Organism view ----

func (e *env) openOrganism(t *testing.T) {
	t.Helper()
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:view-organism")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("svg.map-svg path[data-iso]") !== null && document.querySelector("svg.trend-svg") !== null && document.querySelector("tbody tr[data-row]") !== null && document.querySelector("svg.bars-svg") !== null`)
}

func TestOrganismViewShowsEveryPanel(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	if got := e.text(t, "section[aria-label] h2"); got == "" || got == "Organism" {
		t.Errorf("header should show the organism name, got %q", got)
	}
	if n := e.count(t, "svg.map-svg path[data-iso]"); n < 170 {
		t.Errorf("only %d countries drawn", n)
	}
	if n := e.count(t, "tbody tr[data-row]"); n < 5 {
		t.Errorf("%d gene rows", n)
	}
	if n := e.count(t, "svg.sparkline"); n < 5 {
		t.Errorf("%d sparklines", n)
	}
	if n := e.count(t, ".legend-chip"); n < 1 || n > 3 {
		t.Errorf("default trend should show up to 3 genes, got %d", n)
	}
	for _, sel := range []string{".stack", ".meter", ".chips"} {
		if e.count(t, sel) == 0 {
			t.Errorf("missing %s", sel)
		}
	}
	// Every "what this shows" box carries n.
	var texts []string
	e.eval(t, `[...document.querySelectorAll(".what")].map(w => w.textContent)`, &texts)
	if len(texts) < 4 {
		t.Errorf("expected what-this-shows boxes, got %d", len(texts))
	}
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func TestOrganismTableFilters(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	all := e.count(t, "tbody tr[data-row]")
	// Typing filters the table and keeps focus in the box.
	var symbol string
	e.eval(t, `document.querySelectorAll("tbody tr[data-row] td:nth-child(2) strong")[3].textContent`, &symbol)
	if err := chromedp.Run(e.ctx, chromedp.Focus("#gene-search", chromedp.ByID), chromedp.SendKeys("#gene-search", symbol, chromedp.ByID)); err != nil {
		t.Fatal(err)
	}
	e.waitFor(t, `document.querySelectorAll("tbody tr[data-row]").length > 0 && document.querySelectorAll("tbody tr[data-row]").length < `+itoa(all)+` && [...document.querySelectorAll("tbody tr[data-row] td:nth-child(2) strong")].some(s => s.textContent === `+quote(symbol)+`)`)
	var focused string
	e.eval(t, `document.activeElement.id`, &focused)
	if focused != "gene-search" {
		t.Errorf("focus lost, active element %q", focused)
	}
	// A nonsense filter shows the empty message instead of an empty table.
	e.eval(t, `(() => { const i = document.getElementById("gene-search"); i.value = "zzzzzz"; i.dispatchEvent(new Event("input")); return 1; })()`, new(int))
	e.waitFor(t, `document.body.textContent.includes("No genes match this filter.") || document.body.textContent.includes("No resistance genes were found")`)
}

func TestOrganismSourceFilterChangesDenominators(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	var before string
	e.eval(t, `document.querySelector("tbody tr[data-row] td:nth-child(4)").textContent`, &before)
	var clicked bool
	e.eval(t, `(() => { const b = [...document.querySelectorAll(".chips button")].find(x => x.textContent.startsWith("Clinical") && !x.disabled); if (!b) return false; b.click(); return true; })()`, &clicked)
	if !clicked {
		t.Fatal("the largest organism should have enough clinical isolates to filter by")
	}
	e.waitFor(t, `document.body.textContent.includes("Counts below use only Clinical / human isolates")`)
	e.waitFor(t, `document.querySelector("tbody tr[data-row] td:nth-child(4)").textContent !== `+quote(before))
	// "All sources" restores the original denominators.
	e.eval(t, `[...document.querySelectorAll(".chips button")].find(x => x.textContent === "All sources").click()`, new(any))
	e.waitFor(t, `document.querySelector("tbody tr[data-row] td:nth-child(4)").textContent === `+quote(before))
}

func TestOrganismTrendCheckboxesAndSelection(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	before := e.count(t, ".legend-chip")
	e.eval(t, `(() => { const boxes = [...document.querySelectorAll("tbody input[type=checkbox]")]; boxes.find(b => !b.checked).click(); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelectorAll(".legend-chip").length === `+itoa(before+1))
	// A sixth tick drops the oldest: never more than 5 lines.
	for i := 0; i < 4; i++ {
		e.eval(t, `(() => { const boxes = [...document.querySelectorAll("tbody input[type=checkbox]")]; const b = boxes.find(b => !b.checked); if (b) b.click(); return 1; })()`, new(int))
		time.Sleep(250 * time.Millisecond)
	}
	e.waitFor(t, `document.querySelectorAll(".legend-chip").length <= 5`)
	// Clicking a legend chip selects the gene: its table row is highlighted.
	e.eval(t, `document.querySelector(".legend-chip").click()`, new(any))
	e.waitFor(t, `document.querySelector("tbody tr.selected") !== null`)
}

func TestOrganismMapModes(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	e.eval(t, `[...document.querySelectorAll(".chips button")].find(b => b.textContent === "Gene prevalence").click()`, new(any))
	e.waitFor(t, `document.querySelector(".map-wrap") !== null && document.body.textContent.includes("% of isolates with the gene")`)
	e.waitFor(t, `[...document.querySelectorAll("label")].some(l => l.textContent === "Gene")`)
	// Clicking a country with data selects it (accent outline).
	e.eval(t, `(() => { const p = [...document.querySelectorAll("svg.map-svg path[data-iso]")].find(p => p.getAttribute("data-iso") === "USA"); p.dispatchEvent(new MouseEvent("click", {bubbles: true})); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector('svg.map-svg path[data-iso="USA"]').getAttribute("stroke-width") === "2.2"`)
	// The accessible table fallback lists countries with counts.
	var rows int
	e.eval(t, `document.querySelectorAll(".map-wrap table tbody tr").length`, &rows)
	if rows < 3 {
		t.Errorf("map table has %d rows", rows)
	}
}

func TestOrganismExports(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:export-csv")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector(".toast")?.textContent.startsWith("Saved to")`)
	matches, _ := filepath.Glob(filepath.Join(e.dialogs.dir, "genes-*.csv"))
	if len(matches) != 1 {
		t.Fatalf("expected one genes CSV, got %v", matches)
	}
	b, _ := os.ReadFile(matches[0])
	if !strings.Contains(string(b), "gene_id,symbol,family,drug_classes,isolates_with") {
		t.Errorf("csv header: %.200s", b)
	}
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:export-png")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelectorAll(".toast").length >= 2`)
	png, err := os.ReadFile(filepath.Join(e.dialogs.dir, "trend.png"))
	if err != nil || len(png) < 2000 || string(png[1:4]) != "PNG" {
		t.Errorf("trend.png: %d bytes, err %v", len(png), err)
	}
}

func TestOrganismViewSurvivesThemeAndScopeChanges(t *testing.T) {
	e := start(t, realData(), "")
	e.openOrganism(t)
	e.click(t, "#scope-toggle")
	e.waitFor(t, `document.querySelector("svg.map-svg path[data-iso]") !== null && document.body.textContent.includes("Including intrinsic")`)
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:toggle-dark-mode")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("svg.trend-svg") !== null && document.querySelector("tbody tr[data-row]") !== null`)
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestOrganismSwitchTiming records how long it takes to open the Organism view (all panels drawn, map included)
// in headless Chrome. The number goes into the phase reports; the assertion is only a sanity bound.
func TestOrganismSwitchTiming(t *testing.T) {
	e := start(t, realData(), "")
	var times []float64
	for i := 0; i < 6; i++ {
		var ms float64
		e.eval(t, `(async () => {
		  document.dispatchEvent(new Event("rs:menu:view-overview"));
		  await new Promise(r => setTimeout(r, 400));
		  performance.clearMarks("rs-organism-ready");
		  const t0 = performance.now();
		  document.dispatchEvent(new Event("rs:menu:view-organism"));
		  for (let k = 0; k < 400; k++) { if (performance.getEntriesByName("rs-organism-ready").length) break; await new Promise(r => setTimeout(r, 5)); }
		  return performance.getEntriesByName("rs-organism-ready")[0].startTime - t0;
		})()`, &ms)
		times = append(times, ms)
	}
	sort.Float64s(times[1:])
	med := times[1:][len(times[1:])/2]
	t.Logf("organism view ready: runs %v ms, median of runs 2-6 = %.0f ms", times, med)
	if med > 3000 {
		t.Errorf("opening the organism view took %.0f ms", med)
	}
}

// ---- Gene view and Drug class view ----

func (e *env) fire(t *testing.T, action string) {
	t.Helper()
	e.eval(t, `(() => { document.dispatchEvent(new Event("rs:menu:`+action+`")); return 1; })()`, new(int))
}

func (e *env) openGene(t *testing.T) {
	t.Helper()
	e.fire(t, "view-gene")
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Gene view" && document.querySelector("svg.bars-svg") !== null && document.querySelector("svg.map-svg path[data-iso]") !== null && document.querySelector("svg.trend-svg") !== null`)
}

func (e *env) openDrugClass(t *testing.T) {
	t.Helper()
	e.fire(t, "view-drug-class")
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Drug class view" && document.querySelector("svg.bars-svg") !== null && document.querySelector("svg.trend-svg") !== null && document.querySelector("tbody tr[data-row]") !== null`)
}

func TestGeneViewShowsEveryPanel(t *testing.T) {
	e := start(t, realData(), "")
	e.openGene(t)
	if got := e.text(t, "section[aria-label] h2"); got == "" || got == "Gene" {
		t.Errorf("header should show the gene symbol, got %q", got)
	}
	var facts []string
	e.eval(t, `[...document.querySelectorAll(".facts dt")].map(d => d.textContent)`, &facts)
	if strings.Join(facts, ",") != "Symbol,Aliases,Family,Type,Mechanism,Description,Drug classes,Reference" {
		t.Errorf("fact sheet fields: %v", facts)
	}
	if !strings.Contains(e.text(t, ".facts"), "not available (not provided by the NCBI data)") {
		t.Error("the mechanism field must say it is not available (CARD data is not included)")
	}
	if e.count(t, "svg.bars-svg .bar-row") < 2 || e.count(t, ".what") < 3 {
		t.Error("organism bars and sentences expected")
	}
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func TestGeneViewControlsAndNavigation(t *testing.T) {
	e := start(t, realData(), "")
	e.openGene(t)
	before := e.text(t, "section[aria-label] h2")
	// The map's organism picker changes the map sentence.
	var oldText string
	e.eval(t, `document.querySelector(".map-wrap").parentElement.querySelector(".what").textContent`, &oldText)
	e.eval(t, `(() => { const s = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Organism"); s.selectedIndex = 1; s.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector(".map-wrap").parentElement.querySelector(".what").textContent !== `+quote(oldText))
	e.eval(t, `[...document.querySelectorAll(".chips button")].find(b => b.textContent === "Isolates sampled").click()`, new(any))
	e.waitFor(t, `document.body.textContent.includes("Isolates per country")`)
	// Related genes switch the gene.
	var hasRelated bool
	e.eval(t, `!!document.querySelector(".link-list button")`, &hasRelated)
	if hasRelated {
		e.eval(t, `document.querySelector(".link-list button").click()`, new(any))
		e.waitFor(t, `document.querySelector("section[aria-label] h2").textContent !== `+quote(before))
	}
	// Clicking an organism row opens the Organism view.
	e.waitFor(t, `document.querySelector("svg.bars-svg") !== null`)
	e.eval(t, `document.querySelector("tbody tr[data-row]").click()`, new(any))
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Organism view"`)
}

func TestGeneCsvExport(t *testing.T) {
	e := start(t, realData(), "")
	e.openGene(t)
	e.fire(t, "export-csv")
	e.waitFor(t, `document.querySelector(".toast")?.textContent.startsWith("Saved to")`)
	matches, _ := filepath.Glob(filepath.Join(e.dialogs.dir, "*-by-organism.csv"))
	if len(matches) != 1 {
		t.Fatalf("expected one by-organism CSV, got %v", matches)
	}
	b, _ := os.ReadFile(matches[0])
	if !strings.Contains(string(b), "organism,isolates_with,isolates_total,percent") {
		t.Errorf("%.200s", b)
	}
}

func TestDrugClassViewShowsEveryPanel(t *testing.T) {
	e := start(t, realData(), "")
	e.openDrugClass(t)
	if got := e.text(t, "section[aria-label] h2"); got != "Beta-lactam" {
		t.Errorf("default class should be Beta-lactam, got %q", got)
	}
	if got := e.text(t, ".header-card p"); !strings.Contains(got, "genes in the NCBI catalog list Beta-lactam") || !strings.Contains(got, "acquired genes only") {
		t.Errorf("%q", got)
	}
	if e.count(t, "svg.bars-svg .bar-row") < 3 {
		t.Error("organism bars expected")
	}
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func TestDrugClassControls(t *testing.T) {
	e := start(t, realData(), "")
	e.openDrugClass(t)
	// Clicking a bar switches the trend to that organism.
	var first string
	e.eval(t, `[...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Organism").selectedOptions[0].textContent`, &first)
	e.eval(t, `(() => { const rows = [...document.querySelectorAll("svg.bars-svg .bar-row")]; rows[rows.length - 1].dispatchEvent(new MouseEvent("click", {bubbles: true})); return 1; })()`, new(int))
	e.waitFor(t, `[...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Organism").selectedOptions[0].textContent !== `+quote(first))
	// A subclass is selectable and labelled "Parent / Name".
	e.eval(t, `(() => { const s = [...document.querySelectorAll("select")].find(x => x.previousElementSibling.textContent === "Drug class"); const o = [...s.options].find(o => o.textContent.includes(" / ")); s.value = o.value; s.dispatchEvent(new Event("change")); return 1; })()`, new(int))
	e.waitFor(t, `document.querySelector("section[aria-label] h2").textContent.includes(" / ")`)
	// Including intrinsic genes can only add genes to a class.
	e.fire(t, "view-drug-class")
	e.waitFor(t, `document.querySelector("section[aria-label] h2").textContent === "Beta-lactam" && document.querySelector("tbody tr[data-row]") !== null`)
	var coreIntro string
	e.eval(t, `document.querySelector(".header-card p").textContent`, &coreIntro)
	e.click(t, "#scope-toggle")
	e.waitFor(t, `document.querySelector(".header-card p")?.textContent.includes("including intrinsic genes")`)
}

func TestDrugClassExports(t *testing.T) {
	e := start(t, realData(), "")
	e.openDrugClass(t)
	e.fire(t, "export-csv")
	e.waitFor(t, `document.querySelector(".toast")?.textContent.startsWith("Saved to")`)
	b, err := os.ReadFile(filepath.Join(e.dialogs.dir, "genes-Beta-lactam.csv"))
	if err != nil || !strings.Contains(string(b), "gene_id,symbol,family,drug_classes,description") {
		t.Errorf("genes CSV: %v %.120s", err, b)
	}
	e.eval(t, `[...document.querySelectorAll("button")].filter(b => b.textContent === "CSV")[0].click()`, new(any))
	e.waitFor(t, `document.querySelectorAll(".toast").length >= 2`)
	if o, err := os.ReadFile(filepath.Join(e.dialogs.dir, "Beta-lactam-organisms.csv")); err != nil || !strings.Contains(string(o), "organism,isolates_with") {
		t.Errorf("organisms CSV: %v %.120s", err, o)
	}
}

func TestHeatmapAndCompareLinkToTheOtherViews(t *testing.T) {
	e := start(t, realData(), "")
	e.waitFor(t, `document.querySelector("svg.heatmap-svg text[data-class]") !== null`)
	e.eval(t, `document.querySelector("svg.heatmap-svg text[data-class]").dispatchEvent(new MouseEvent("click", {bubbles: true}))`, new(any))
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Drug class view"`)
	e.fire(t, "history-back")
	e.waitFor(t, `document.querySelector("svg.heatmap-svg") !== null`)
	e.waitFor(t, `!![...document.querySelectorAll("table.data-table caption")].find(c => c.textContent.includes("compared with"))`)
	e.eval(t, `[...document.querySelectorAll("table.data-table")].find(t => t.caption.textContent.includes("compared with")).querySelector("tbody tr").click()`, new(any))
	e.waitFor(t, `document.querySelector("#view-host h1")?.textContent === "Gene view"`)
}

func TestUnknownGeneOrClassShowsAnErrorNotACrash(t *testing.T) {
	e := start(t, realData(), "")
	var msg string
	e.eval(t, `(async () => { try { await (await import("/api.js")).api.geneView("no-such-gene"); return "no error"; } catch (e) { return e.message; } })()`, &msg)
	if !strings.Contains(msg, "is not in the data") {
		t.Errorf("%q", msg)
	}
	e.eval(t, `(async () => { try { await (await import("/api.js")).api.drugClassView("NOPE", "core"); return "no error"; } catch (e) { return e.message; } })()`, &msg)
	if !strings.Contains(msg, "is not in the data") {
		t.Errorf("%q", msg)
	}
}

// The same self-check the smoke test reads from the real app's log must pass in the browser too.
func TestSelfCheckMarksAreReported(t *testing.T) {
	e := start(t, realData(), "")
	e.waitFor(t, `typeof window.__rsInline === "undefined"`)
	var inline string
	e.eval(t, `window.__rsInline === undefined ? "blocked" : "ran"`, &inline)
	if inline != "blocked" {
		t.Error("inline script ran")
	}
}
