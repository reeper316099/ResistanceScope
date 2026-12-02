// Package e2e drives the real front end in headless Chrome (no window, no focus stealing) against the
// same Go API the packaged app uses, served over loopback HTTP.
package e2e

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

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
		chromedp.Flag("headless", true), chromedp.Flag("disable-gpu", true), chromedp.Flag("mute-audio", true))...)
	t.Cleanup(cancelAlloc)
	ctx, cancel := chromedp.NewContext(alloc, chromedp.WithErrorf(func(string, ...any) {}))
	t.Cleanup(cancel)
	ctx, cancelTimeout := context.WithTimeout(ctx, 60*time.Second)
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
	acts = append(acts, chromedp.Navigate(e.url), chromedp.WaitVisible("#data-version", chromedp.ByQuery))
	if err := chromedp.Run(ctx, acts...); err != nil {
		t.Fatalf("page did not load: %v", err)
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

func TestPageShowsDataFromGo(t *testing.T) {
	e := start(t, realData(), "")
	if got := e.text(t, "#data-version"); !strings.HasPrefix(got, "Data version ") {
		t.Error(got)
	}
	if got := e.text(t, "#data-counts"); !strings.Contains(got, "14 organisms") {
		t.Error(got)
	}
	if got := e.text(t, "#info"); !strings.Contains(got, "ResistanceScope") {
		t.Error(got)
	}
	if errs := e.consoleErrors(); len(errs) != 0 {
		t.Errorf("console errors: %v", errs)
	}
}

func TestSearchAndExport(t *testing.T) {
	e := start(t, realData(), "")
	if err := chromedp.Run(e.ctx, chromedp.SendKeys("#search", "escherichia", chromedp.ByQuery), chromedp.WaitVisible("#results li", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if got := e.text(t, "#results li"); !strings.Contains(strings.ToLower(got), "escherichia") {
		t.Errorf("first result: %q", got)
	}
	if err := chromedp.Run(e.ctx, chromedp.Click("#export", chromedp.ByQuery), chromedp.WaitVisible("#status:not(:empty)", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if got := e.text(t, "#status"); !strings.HasPrefix(got, "Saved ") {
		t.Fatal(got)
	}
	b, err := os.ReadFile(filepath.Join(e.dialogs.dir, "search-results.csv"))
	if err != nil || !strings.HasPrefix(string(b), "kind,id,label\r\n") || !strings.Contains(strings.ToLower(string(b)), "escherichia") {
		t.Errorf("saved file: %q %v", b, err)
	}
}

func TestSecurityInTheBrowser(t *testing.T) {
	e := start(t, realData(), "")
	var res map[string]any
	e.eval(t, `(async () => {
	  const out = {};
	  try { await fetch("https://example.com/"); out.network = "reached"; } catch { out.network = "blocked"; }
	  try { await fetch("/data/manifest.json").then(r => { out.dataStatus = r.status; }); } catch { out.dataStatus = "error"; }
	  out.eval = await Promise.resolve().then(() => { try { eval("1+1"); return "ran"; } catch { return "blocked"; } });
	  const violations = [];
	  document.addEventListener("securitypolicyviolation", (e) => violations.push(e.violatedDirective));
	  const s = document.createElement("script"); s.textContent = "window.__injected = 1"; document.head.append(s);
	  const img = new Image(); img.src = "https://example.com/x.png";
	  await new Promise(r => setTimeout(r, 300));
	  out.inlineScript = window.__injected === 1 ? "ran" : "blocked";
	  out.violations = violations;
	  out.windowOpen = window.open("https://example.com") === null ? "blocked" : "opened";
	  return out;
	})()`, &res)
	if res["network"] != "blocked" {
		t.Errorf("page reached the network: %v", res)
	}
	if res["dataStatus"] != float64(404) {
		t.Errorf("raw data files must not be served to the page: %v", res["dataStatus"])
	}
	if res["eval"] != "blocked" || res["inlineScript"] != "blocked" || res["windowOpen"] != "blocked" {
		t.Errorf("eval/inline script/window.open must be blocked: %v", res)
	}
}

func TestLinksGoThroughTheAllowlist(t *testing.T) {
	e := start(t, realData(), "")
	var before string
	e.eval(t, `location.href`, &before)
	// The allowlisted link is handed to Go to open in the system browser; the page itself never navigates.
	if err := chromedp.Run(e.ctx, chromedp.Click("#github", chromedp.ByQuery), chromedp.WaitVisible("#status:not(:empty)", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if got := e.text(t, "#status"); !strings.HasPrefix(got, "Opened https://github.com/") {
		t.Error(got)
	}
	// A link to a host that is not allowlisted is refused by Go.
	var status string
	e.eval(t, `(async () => {
	  const a = document.createElement("a"); a.href = "https://evil.example.com/phish"; a.textContent = "x"; a.id = "evil"; document.body.append(a);
	  a.click();
	  await new Promise(r => setTimeout(r, 400));
	  return document.getElementById("status").textContent;
	})()`, &status)
	if !strings.HasPrefix(status, "Blocked:") {
		t.Errorf("evil link status: %q", status)
	}
	var after string
	e.eval(t, `location.href`, &after)
	if before != after {
		t.Errorf("page navigated from %s to %s", before, after)
	}
	opened := e.dialogs.openedURLs()
	if len(opened) != 1 || !strings.HasPrefix(opened[0], "https://github.com/") {
		t.Errorf("only the allowlisted URL may be opened: %v", opened)
	}
}

func TestMenuBridgeOnlyAcceptsKnownActions(t *testing.T) {
	stub := `window.runtime = { EventsOn: (name, cb) => { if (name === "rs:menu") window.__emit = cb; } };`
	e := start(t, realData(), stub)
	var focused, ignored bool
	e.eval(t, `(() => { window.__emit("focus-search"); return document.activeElement.id === "search"; })()`, &focused)
	e.eval(t, `(() => { let hit = false; document.addEventListener("rs:menu:evil", () => { hit = true; }); window.__emit("evil"); window.__emit({x:1}); return !hit; })()`, &ignored)
	if !focused || !ignored {
		t.Errorf("focus-search worked: %v; unknown actions ignored: %v", focused, ignored)
	}
	var theme string
	e.eval(t, `(() => { window.__emit("toggle-dark-mode"); return document.documentElement.dataset.theme; })()`, &theme)
	if theme != "dark" {
		t.Error(theme)
	}
}

func TestBrokenDataShowsAnErrorNotACrash(t *testing.T) {
	// Index loads (so the API starts) but a manifest that fails validation must show a clear message.
	good := os.DirFS("../core/testdata")
	broken := mapFS{"index.json": {Data: mustRead(t, good, "index.json")}, "manifest.json": {Data: []byte(`{"dataVersion": ""}`)}}
	store := core.NewStore(broken)
	api, err := shell.NewApi(store, &fakeDialogs{dir: t.TempDir()}, "e2e", false)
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
	if err := chromedp.Run(ctx, chromedp.Navigate(srv.URL), chromedp.WaitVisible("#data-error", chromedp.ByQuery), chromedp.Text("#data-error", &msg, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "manifest.json") {
		t.Errorf("error should name the file: %q", msg)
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
	// The API refuses a request that claims a foreign Host (DNS rebinding).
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
