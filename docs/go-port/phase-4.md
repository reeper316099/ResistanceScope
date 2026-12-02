# Phase 4: Organism view, charts and world map

## What was done
The Organism view is now fully ported: header and coverage, isolation sources with filter chips, drug-class bars, the gene table (drug-class filter, text search, sorting, paging, sparklines, "Open gene view" links), the trend chart with its isolates-per-year bars, and the Geography panel (sample-size map and per-gene prevalence map, country selection, accessible table). CSV export (File menu or the CSV button) and PNG export (trend, drug classes, map) work.

| Piece | Where | How |
|---|---|---|
| Organism view models (header, sources, classes, gene rows, sparklines, trend, map data, every "what this shows" sentence, CSV) | `go/core/organismview.go` | Go computes; the page draws |
| World map: TopoJSON decode, Natural Earth projection, SVG paths | `go/core/worldmap.go` | Replaces d3-geo + topojson-client; ~110 KB of shapes embedded in the binary |
| Bars, trend (lines, bands, bars), sparkline, source bar, map | `go/frontend/web/charts/*.js` | Plain SVG, no Chart.js, no canvas |
| Organism page | `go/frontend/web/views/organism.js` | |

Notes on choices:
- **Charts are SVG, not canvas.** That makes PNG export one code path and lets the trend chart and its bar chart export as one image. (The Electron app stacked two canvases.)
- **The map is projected in Go once** and sent to the page on first use (country outlines as path strings). Straight edges are subdivided so they bend with the projection; d3 curves them along great circles, so a few long borders look very slightly different.
- The API grew by 6 methods (18 listed). Filters are validated in Go (scope, source, text length, gene count).
- The gene-table CSV is exported in the default prevalence order, not in whatever column the user last sorted by (the Electron app followed the on-screen sort). Small difference, noted.
- Bug found by looking at screenshots: the map's ocean was missing in the middle (the date-line rule broke the sphere outline) and the trend chart overflowed its card (an old fixed-height CSS rule). Both fixed; the map data now has a test that every coordinate stays inside the frame.

## Tests (all headless, no windows)
- Go: `core` 95.9% coverage. New: organism view with filters (source, drug class, text, intrinsic genes), tiny organism = "insufficient", trend (trimmed thin years, unknown genes, 5-gene cap, one-year organism), map modes (undrawn countries counted), CSV, picker order, **world map** (>=170 countries, every country code with a name has a shape, all coordinates inside the frame, projection landmarks). `shell` 88.0%: the new API methods and their refusals.
- Headless Chrome, now 20 tests against the real data. New: every Organism panel renders from the real largest organism (Salmonella enterica, 909,461 isolates, 14 organisms available); table text filter keeps keyboard focus; source chip changes the denominators and "All sources" restores them; trend checkboxes add lines (max 5) and legend click selects the gene row; map mode switch, country click selects, table fallback; File > Export CSV and PNG write the right files; scope and theme changes redraw without errors.
- Screenshots: `docs/go-port/screenshots/` (`organism-full-light.png` shows the whole page).

## Speed and size (this Mac, Apple Silicon)

| Metric | Electron | Go + Wails | Change |
|---|---|---|---|
| Installed `.app` | 264 MB | 11.8 MB | **~96% smaller** |
| Time until the heatmap is drawn (median, runs 2-7) | 598 ms | **484 ms** | ~19% faster |
| Time until the shell is on screen | 387 ms | 379 ms | about equal |
| First launch ever (cold), heatmap | 5.06 s | 1.45 s | ~3.5x faster |
| Memory, whole process tree, at the heatmap | ~571 MB | ~245 MB | **~57% less** |
| Opening the Organism view (all panels + map drawn) | 47 ms | 104 ms (in headless Chrome over HTTP) | ~2x slower |
| Go side of the Organism view (view + trend + map) | n/a | 9.4 ms, 19 MB allocated | |
| Projecting the world map (once per run) | n/a | 2.7 ms | |

**Read these numbers carefully.**
- Start-up now measures *faster* than Electron (three back-to-back runs: 492, 483 and 484 ms). Earlier phases measured 520-722 ms on the same app design, so there is run-to-run and day-to-day noise on this Mac that I cannot fully explain (the Electron baseline is from another day too). The final report will re-measure **both apps back to back** before claiming anything.
- Switching to the Organism view is **slower** than Electron's 47 ms, because Electron already had the shard in memory while Go answers over a request (and the headless test goes over local HTTP, which is slower than the real in-process bindings). The Go work itself is only ~9 ms; the rest is requests, SVG building (the table draws ~40 rows with sparklines) and the first map fetch. I did not measure the real app's switch time, because that needs a way to click inside the packaged app; that comes with the final measurements.

## Not done / next
- Gene view and Drug-class view (placeholders remain), then packaging, CI and release, final comparison.
- Gene-table CSV order and great-circle map edges differ slightly from Electron (above).
- Window position is not restored; Mac only so far.
