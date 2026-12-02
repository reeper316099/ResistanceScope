# Go port of ResistanceScope

Goal: replace Electron + Node with Go, in phases, with a report per phase comparing size and speed.

## Decisions
- **UI:** Wails v2 (Go back end + the system web view: WKWebView / WebView2 / WebKitGTK). No Electron, no Node at runtime.
- **Logic:** all in Go (validation, Wilson intervals, queries, search, CSV export, narrative text). Front end is thin plain JS, no bundler.
- **Data pipeline:** stays Python (`pipeline/`), not ported.
- **Tests:** Go unit tests plus headless Chrome (chromedp) UI tests, so no windows pop up.

## How we measure (same for both versions)
- Both apps set `performance.mark` at `rs-shell-ready`, `rs-overview-ready`, `rs-organism-ready`.
- Time is from process spawn. Memory is RSS of the whole process tree (for Wails this includes the WebKit helper processes).
- Median of runs 2..7; the first (cold) run is reported separately.
- Machine: Apple Silicon Mac, macOS, arm64 builds. Raw data is in `bench/`.
- Local builds happen outside the iCloud-synced Desktop, because iCloud breaks `codesign`.

## Phases
| Phase | What | Report |
|---|---|---|
| 0 | Baseline + Wails skeleton | [phase-0.md](phase-0.md) |
| 1 | Go core library (validation, stats, queries, search, CSV, store) | [phase-1.md](phase-1.md) |
| 2 | Wails shell, security, Go/page API, headless browser tests | [phase-2.md](phase-2.md) |
| 3 | Front-end framework, Overview and About views | [phase-3.md](phase-3.md) |
| 4 | Organism view, SVG charts, world map in Go | [phase-4.md](phase-4.md) |
| 5 | Gene and Drug-class views (all five views ported) | [phase-5.md](phase-5.md) |
| 6 | Packaging, CI, release workflows, installers | [phase-6.md](phase-6.md) |
| 7 | Final back-to-back comparison | [final-comparison.md](final-comparison.md) |
