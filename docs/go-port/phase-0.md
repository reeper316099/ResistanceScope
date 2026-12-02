# Phase 0: baseline and skeleton

## What was done
- Measured the existing Electron app (arm64, 7 runs) with `bench/electron-bench.mjs`.
- Added three `performance.mark` lines to the JS app so both versions are timed the same way.
- Built an empty Wails app (`go/`) and a Go benchmark harness (`go/cmd/bench`).

## Results (this Mac, median of runs 2-7)

| Metric | Electron (JS) | Go + Wails (empty skeleton) | Change |
|---|---|---|---|
| Installed `.app` | 264 MB | 8.3 MB | **~97% smaller** |
| Memory (whole process tree) | ~571 MB (at overview) | ~169 MB (shell only) | **~70% less** |
| Time to shell ready | 387 ms | 533 ms | **~38% slower** |
| First launch ever (cold) | 4.8 s shell | 1.3 s shell | 3.7x faster |
| Dev dependencies | `node_modules` 251 MB | Go modules, no Node | n/a |

## Honest caveats
- The Go number is an **empty page**; the Electron number is the full app. Memory will rise as real views are added, and the Electron memory figure was taken at the overview, so it is not yet a like-for-like comparison. The final report will redo this with the finished app.
- Warm start-up is currently **slower** in Go: starting WKWebView and its helper processes costs more than Electron's already-bundled Chromium here. We will see if the finished app changes that; we will not hide it if not.
- Installer size is not measured yet (needs packaging, a later phase).

Raw data: `bench/electron-baseline.json`, `bench/wails-hello.json`.
