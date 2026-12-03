# Architecture

ResistanceScope is an offline desktop app for exploring antibiotic-resistance genes in public bacterial genome data.
It is written in Go with the system web view (through [Wails](https://wails.io)). The data is prepared ahead of time by a
Python pipeline and embedded in the app. The app never needs the network.

> Educational use only. Counts are sequenced isolates in public databases, not true prevalence, and a gene call is not proof of resistance.

## The big picture

```
 NCBI Pathogen Detection + AMRFinderPlus catalog
                 |
                 v
   pipeline/  (Python, build time)    download -> parse -> aggregate -> validate
                 |
                 v
   data/      manifest.json, index.json, organisms/<taxonId>.json   (counts only)
                 |  go/scripts/sync-data.sh, then go:embed
                 v
 +------------------------------- one app binary -------------------------------+
 |  go/core    validation, statistics, queries, search, view models, map, CSV   |
 |      ^                                                                       |
 |  go/shell   Api (the only door), asset handler + CSP, link allowlist         |
 |      ^  Wails bindings                                                       |
 |  go/frontend/web   plain HTML / CSS / JavaScript in the system web view      |
 +------------------------------------------------------------------------------+
```

The rule that shapes the design: **Go decides, the page draws.** Every number, ordering, threshold and "What this shows"
sentence is computed in Go, where it is tested. The page lays out results and handles input.

## Repository layout

| Path | Contents |
|---|---|
| `pipeline/` | Python pipeline that builds the data |
| `data/` | The aggregated data that ships, with checksums |
| `go/core/` | Pure Go logic, no GUI imports |
| `go/shell/` | API service, asset handler, link allowlist, window state; no GUI imports |
| `go/main.go`, `go/menu.go` | The only code that imports Wails: window, native menu, native dialogs |
| `go/frontend/web/` | The page: ES modules and CSS, no bundler, no third-party code |
| `go/embeddata/` | Embeds a build-time copy of `data/` (git-ignored) |
| `go/e2e/` | Headless Chrome tests of the real page |
| `go/cmd/` | `devserver` (loopback test server), `bench` (timing harness), `notices` (licence file generator) |
| `go/scripts/`, `go/build/` | Data sync, packaging, smoke test; icons and platform build files |
| `.github/workflows/` | CI, release and monthly data refresh |
| `docs/go-port/` | History and measurements of the move from Electron |

## Data

### Pipeline

`download.py` fetches the raw files and logs their checksums. `parse_catalog.py`, `parse_pathogen.py` and `normalizers.py`
clean them and map organism, country and source names. `aggregate.py` writes counts only, never isolate records.
`validate.py` fails the build on any rule violation. See [pipeline/README.md](../pipeline/README.md).

### Shipped files

| File | Holds |
|---|---|
| `manifest.json` | Data version, sources and licences, thresholds, file sizes and SHA-256 |
| `index.json` | Organisms, genes, drug classes |
| `organisms/<taxonId>.json` | Per organism: isolate totals and per-gene counts by year, country and source; drug-class counts |

Two facts follow from this shape and matter everywhere:

- A gene **missing** from an organism file was seen in fewer than 5 isolates there, or none. It is reported as "not reported", never as 0%.
- Year, country and source are counted **separately** (no cross-tables), so the source filter cannot apply to trends or maps.

The same rules are enforced twice: by `pipeline/validate.py` when the data is built, and by `go/core/validate.go` when the app
loads it. A contract test runs the real `data/` folder through the Go rules.

## Core (`go/core`)

| File | Responsibility |
|---|---|
| `types.go`, `validate.go`, `store.go` | Data types, load-time validation, lazy cached loading from any `fs.FS` (failures are not cached) |
| `stats.go` | Wilson 95% interval, confidence flags, number formatting, trend guard |
| `queries.go` | Selectors over the loaded data |
| `overview.go`, `organismview.go`, `geneview.go` | View models: one call returns what a page needs |
| `narrative.go` | Plain sentences built only from computed numbers |
| `search.go` | Fuzzy search over organisms, genes and drug classes |
| `export.go` | CSV with formula-injection defusing |
| `worldmap.go`, `countries.go` | TopoJSON decoding, Natural Earth projection to SVG paths, country names |
| `history.go` | Back/forward history |

### Statistical honesty

An `Estimate` has a flag, `k` and `n`. Below `minCellN` (5) it is `hidden` and has **no** percentage or interval fields at all,
including in the JSON sent to the page. Below `lowConfidenceN` (30) it is `low` and drawn hatched. Thresholds come from
the manifest. Differences between organisms are called only when intervals do not overlap, and a trend change is refused unless
both ends have enough isolates.

## The boundary (`go/shell`)

The page can reach Go only through the `Api` struct. Its public methods must match the `Methods` list in `api.go`; a test
fails if they differ, so a new method is always a deliberate act. Every argument is validated in Go.

| Group | Methods |
|---|---|
| App and data | `AppInfo`, `Manifest`, `Index`, `Search`, `About`, `WorldMap` |
| Overview | `Overview`, `ExportOverviewCSV`, `Compare`, `ExportCompareCSV` |
| Organism | `OrganismList`, `OrganismView`, `OrganismTrend`, `OrganismMap`, `ExportGenesCSV` |
| Gene | `GeneList`, `GeneView`, `GeneMap`, `ExportGeneCSV` |
| Drug class | `DrugClassList`, `DrugClassView`, `DrugClassTrend`, `ExportDrugClassCSV` |
| System | `SaveFile`, `OpenExternal`, `Mark` (timing marks; silent in normal use) |

The page calls these through `api.js`, which uses the Wails bindings (`window.go.shell.Api`) in the app. In tests, the same
calls go to `POST /api/<Method>` on a loopback server (`dispatch.go`), so the real page runs in headless Chrome. That HTTP
handler refuses non-loopback `Host` and `Origin` values and is **not** registered in the shipped app.

Operating-system actions sit behind a two-method `Dialogs` interface (save a file, open a URL): native in the app, fake in tests.

## Page (`go/frontend/web`)

- `main.js` starts the link guard, the menu bridge and `app.js`, then runs a CSP self-check.
- `app.js` owns the shell, routing, history, preferences and menu actions.
- `views/` holds one module per page; `charts/` draws SVG (bars, trend, sparkline, heatmap, map, comparison).
- Text is inserted with `textContent` only, never `innerHTML`.
- Preferences and recent searches live in the web view's local storage and are checked on read.
- Number formatting exists in both Go and `format.js`. Shared test vectors (`core/testdata/format-vectors.json`) are checked against both.

## Security

| Concern | Measure |
|---|---|
| Content | CSP on every response: `default-src 'none'`, no inline script or style, `connect-src 'self'` |
| Files | The asset handler serves only the embedded page (GET/HEAD, no traversal, no dotfiles, known types). Data files are not served |
| Links | The page cancels every external click and asks Go, which opens only `https` URLs on an exact host allowlist |
| Writes | Always through a native save dialog; file name, size and PNG header are validated first |
| Menu | The page accepts only a fixed list of menu actions |

**Known limit:** Wails v2 offers no network request filter or host-side navigation lock. "No network" rests on the CSP, and
"never navigate away" rests on the page code.

## Testing

| Layer | Where | What |
|---|---|---|
| Core | `go/core/*_test.go` | Hand-checked fixtures, plus the real data contract |
| Boundary | `go/shell/shell_test.go` | Validation, refusals, allowlist, asset handler |
| Page | `go/e2e/` | Headless Chrome against the real data; no window opens |
| Built app | `go/scripts/smoke.sh` | Hidden window; the log must show data loaded and CSP enforced |
| Pipeline | `pipeline/tests/` | pytest on small fixtures, no network |

## Build and release

- `go/scripts/sync-data.sh` must run before building or testing.
- `go-ci.yml`: tests on Linux, then a build on macOS, Windows and Linux (smoke test on macOS and Linux only).
- `go-release.yml`: a tag `go-vX.Y.Z` builds and publishes the installers with `SHA256SUMS`. Installers are unsigned.
- `ci.yml`: pipeline lint, tests and data validation.
- `refresh-data.yml`: on the 1st of each month, rebuilds the data and opens a pull request. It never pushes to `main`.

Runtime requirements: WKWebView (macOS, built in), WebView2 (Windows), WebKitGTK (Linux).

## Making common changes

- **New number or sentence on a page:** add it in `go/core` with a test, return it in the view model, draw it in `views/`.
- **New API method:** add it to `Api`, list it in `Methods`, add a wrapper in `api.js`, test the refusals.
- **New data field:** change the pipeline, `validate.py`, `core/types.go` and `core/validate.go` together.
- **New external link:** its host must be in `ExternalHostAllowlist`.

## Related documents

- [go/README.md](../go/README.md): build, test, install
- [DATA-SOURCES.md](../DATA-SOURCES.md): licences and what the data can and cannot say
- [go-port/final-comparison.md](go-port/final-comparison.md): size, speed and trade-offs against the old Electron app
