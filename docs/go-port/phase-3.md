# Phase 3: front-end framework, Overview and About

## Scope (and what is NOT done)
This phase ports the app shell and two of the five views. The Organism, Gene and Drug-class views are bigger (about 1,500 lines of TypeScript between them) and move to the next phases. Until then the rail buttons for those views show a short "not ported yet" page with a link to the Overview.

| Ported now | Where |
|---|---|
| Shell: top bar, rail, banner, footer, history, recent searches, dark mode, "intrinsic genes" toggle, menu actions | `go/frontend/web/app.js` and helpers |
| Search box (matching done in Go) | `searchBox.js`, `shell.Api.Search` |
| Overview: organism x drug-class heatmap (sort, limit, tooltip, table fallback, PNG, CSV) | `views/overview.js`, `charts/heatmap.js`, `core/overview.go` |
| Overview: compare two organisms (shared-axis intervals, differences only when CIs do not overlap, CSV) | same |
| About and limitations (sampling-skew example computed from the real data) | `views/about.js`, `core.SkewSentences` |
| Country names (ISO3 table, 249 names) | `core/countries.go` |

## How the work is split
- **Go does all the maths and all the sentences.** `BuildOverview` sorts and trims the matrix and writes the "what this shows" text; `BuildCompare` ranks genes and decides "clearly higher" vs "overlap"; both build their own CSV text. The page only draws what it is given.
- **The page is plain JavaScript** (no Node, no bundler, no third-party code, no Chart.js or d3). It reuses the existing CSS files unchanged.
- Only number *formatting* (`formatPercent`, `formatCount`, `describeEstimate`) exists on both sides, because the page needs it while drawing. A shared file of test vectors (`core/testdata/format-vectors.json`) is checked by a Go test **and** in headless Chrome, so the two cannot drift apart.
- The raw shard endpoints from Phase 2 were **removed from the API**: the page can no longer ask for raw data files at all, only for finished results. The API is now 12 listed methods.
- Preferences and recent searches stay in the web view's local storage and are validated on read (a corrupt value is dropped).

## Tests (all headless, no windows)
- Go: `core` 95.9% coverage (new: arrange/sort of the matrix, narrative, CSV, compare, skew sentences, country table, shared format vectors); `shell` 88.1%.
- Headless Chrome, 13 tests against the real data: heatmap and compare render (14 organisms), sort and "classes shown" change the columns, compare pickers change the table and "same organism twice" shows a message, File > Export CSV writes the right file, search then Enter then Back and Forward, recents, About numbers, scope and dark-mode preferences persist and a corrupt preference falls back to defaults, link allowlist (the page never navigates, an evil link is never opened), menu bridge ignores unknown actions, CSP blocks network/eval/inline script, broken manifest shows a clear error, JS and Go number formats agree.
- Screenshots (taken in headless Chrome from the real data): `docs/go-port/screenshots/`.

## Speed and size (this Mac, Apple Silicon, median of runs 2-7)

| Metric | Electron | Go + Wails | Change |
|---|---|---|---|
| Installed `.app` | 264 MB | 11.6 MB | **~96% smaller** |
| Time to the shell on screen | 387 ms | 555 ms | ~43% slower |
| Time until the heatmap is drawn | 598 ms | 722 ms | ~21% slower |
| First launch ever (cold), heatmap | 5.06 s | 0.75 s | ~6.8x faster |
| Memory, whole process tree, at the heatmap | ~571 MB | ~244 MB | **~57% less** |

This is the first like-for-like row for memory and heatmap time (same screen, same data, same marks). **The Go app is smaller and lighter but its warm start is still slower**, mainly the system web view starting (about 0.5 s before any of our code runs). The big cold-start win is real, because Electron has to load a 264 MB runtime from disk. Work to try later: preload the first API results into the page so the heatmap needs fewer round trips.

## Known gaps carried forward
- Organism, Gene and Drug-class views and their charts (bars, trend, map, sparkline, source bar) are not ported.
- The World map needs the Natural Earth shapes projected in Go (topojson decoding and the Natural Earth projection); that comes with the Organism view.
- PNG export of charts works through the page (SVG to canvas); only the heatmap has it so far.
- Window position is still not restored (size is).
- Mac only so far; Windows and Linux builds come with CI.
