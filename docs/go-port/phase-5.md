# Phase 5: Gene view and Drug class view

## What was done
All five views of the app now exist in the Go edition; the "not ported yet" placeholder is gone.

| Piece | Where |
|---|---|
| Gene view: fact sheet (aliases, family, type, description, drug classes, RefSeq link, "Mechanism: not available" because CARD data is not included), organisms that carry it (bars, table, "not reported" list), related genes, pooled trend, map for all organisms pooled or one organism, CSV and PNG | `go/core/geneview.go`, `go/frontend/web/views/gene.js` |
| Drug class view: class or subclass ("Parent / Name"), gene list (sortable, paged), organisms most affected, class trend for one organism (bar click switches it), CSV for genes and for organisms | same files, `views/drugClass.js` |
| API: 8 new methods (26 listed): `GeneList`, `GeneView`, `ExportGeneCSV`, `GeneMap`, `DrugClassList`, `DrugClassView`, `ExportDrugClassCSV`, `DrugClassTrend` | `go/shell/api.go` |

Choices:
- Unknown gene or class ids, bad scope, bad map mode and bad export kind are refused in Go with a clear message (tested), so a stale "recent search" cannot crash a page.
- A gene that no organism reports shows "seen in fewer than 5 isolates of every organism" (as before). Its pooled trend still draws a flat 0% line, exactly as the Electron app did (pooled numerators add 0 for organisms that do not report the gene); I kept that behaviour rather than silently changing it.
- Like Phase 4, the exported CSV order is the default (gene list alphabetical, organisms by share), not the user's last column sort.

## Tests (all headless, no windows)
- Go: `core` 95.9% coverage. New: gene picker order, gene view (header, related, organisms ranked, "not reported", pooled trend 2/10, 18/43, 50/87, intrinsic-gene note, unknown gene, nobody reports it), gene map (pooled vs one organism, count vs prevalence, bad organism), drug class view (genes, ranking, subclass label, an efflux class with no acquired genes = honest empty state, scope "all", unknown class, both CSVs), class trend. `shell` 85.9%: all 8 new methods and their refusals.
- Headless Chrome, 30 tests against the real data (was 20). New: Gene view shows every panel and the "Mechanism not available" text; map organism picker and mode switch change the map and sentence; related gene and organism-row navigation; gene CSV; Drug class view shows every panel (default Beta-lactam, 1,606 genes); bar click switches the trend organism; a subclass is labelled "Parent / Name"; "include intrinsic genes" changes the class text; both class CSVs; heatmap class label opens the class view and Back returns; compare row opens the gene view; unknown ids give a message.
- Screenshots: `docs/go-port/screenshots/gene-light.png`, `drugclass-light.png`.

## Speed and size (this Mac, Apple Silicon)

| Metric | Electron | Go + Wails | Change |
|---|---|---|---|
| Installed `.app` | 264 MB | 11.9 MB | **~95% smaller** |
| Time until the heatmap is drawn (median of runs 2-7; two back-to-back sets: 499 and 491 ms) | 598 ms | ~495 ms | ~17% faster |
| Time until the shell is on screen | 387 ms | ~383 ms | about equal |
| First launch ever (cold), heatmap | 5.06 s | 0.49-1.24 s | 4x-10x faster |
| Memory, whole process tree, at the heatmap | ~571 MB | ~245 MB | **~57% less** |
| Go work for the Gene page (view + pooled map) | n/a | 0.31 ms | |
| Go work for the Drug class page (1,606 genes + trend) | n/a | 11.5 ms, 22 MB allocated | |

Same caveat as before: the Electron baseline is from another day; the final report re-measures both apps back to back. The cold-start number is a range because the first run after a fresh build varied (1.24 s here, 0.49 s in the second set).

## Not done / next
- Packaging and release (installers for macOS, Windows, Linux), CI, third-party notices.
- Final back-to-back comparison against the Electron app, including the real app's view-switch times.
- Decide what to do with the old Electron/TypeScript code (keep in `legacy/` or remove).
- Window position is still not restored; the app has only been built and run on macOS so far.
