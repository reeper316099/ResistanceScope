# Final comparison: Electron + TypeScript vs Go + Wails

Everything below was measured on one Mac (Apple Silicon, macOS), both apps built for arm64, **back to back in the same session**
(Electron, then Go, then Electron, then Go, over several rounds; 7 launches each, median of launches 2-7, windows hidden).
Raw files: `docs/go-port/bench/final/`. The Electron app is the packaged build from before the port (same data, same screens).
Absolute times are about 50% higher than on the quiet day of the Phase 0 baseline because the Mac was busier today, so **only the
side-by-side ratios from this session mean anything**.

## Verdict in one paragraph
The Go edition is **about 95% smaller to download and install, uses about half the memory, and starts the first screen at least
as fast** (heatmap about 16% faster, shell equal). It is **slower when switching to the Organism view (129 ms vs 60 ms)**, depends on the
operating system's web view, and has two weaker security guards (no host-level network filter or navigation lock, only the page's
content-security policy and link handling). It is a good trade for a small offline tool, and not a clear win on every measure.

## Size

| | Electron | Go | Change |
|---|---|---|---|
| Installed app (macOS arm64) | 263 MB | 11.9 MB | **95.5% smaller** |
| macOS universal DMG | 226.9 MB | 10.5 MB | 95.4% smaller |
| Windows setup .exe | 122.0 MB | 7.5 MB | 93.9% smaller |
| Windows portable | 111.0 MB | 5.4 MB (ZIP) | 95.1% smaller |
| Linux .deb | 102.7 MB | 4.1 MB | 96.0% smaller (needs the system WebKitGTK) |

## Speed and memory (same session, medians)

| | Electron | Go | Change |
|---|---|---|---|
| Shell on screen (from process start) | ~560 ms | ~565 ms | about equal |
| Heatmap drawn (from process start) | ~902 ms | ~755 ms | **~16% faster** |
| First launch after build/boot (heatmap), range over rounds | 0.8-2.1 s | 0.75-0.98 s | similar, both noisy |
| Switch to the Organism view (all panels + map) | **60 ms** | **129 ms** | **~2.1x slower** |
| Memory, whole process tree, at the heatmap | ~563 MB | ~247 MB | **~56% less** |
| Memory after opening the Organism view | ~596 MB | ~297 MB | ~50% less |
| Processes | 4 | 4 (app + 3 WebKit helpers) | equal |

How the Organism switch was measured in the real app: the benchmark runs the app with `RS_BENCH=1`, and then the page switches to
the Organism view by itself once and reports the time between the switch and the last panel being drawn (the Electron benchmark
measures the same span inside the page). Finding this made me look: the Organism call was sending **2.8 MB** of data per open
(sparkline points for every gene row). Compacting that to 0.2 MB brought the real-app switch from 204 ms to 129 ms. What remains is
request round trips through the bridge plus drawing about 40 table rows with sparklines and a 960-wide SVG map; Electron already
had the data in memory and only drew.

## Code, tests and tooling

| | Electron + TypeScript | Go edition |
|---|---|---|
| App code | 8,043 lines TypeScript (incl. a 433-line country table) | 5,345 lines Go (incl. a generated 430-line country table and the bench/devserver/notices tools) + 1,881 lines plain JavaScript/HTML |
| Styles | 943 lines CSS | the same CSS (951 lines) |
| Test code | 3,242 lines TypeScript | 3,188 lines Go |
| Tests | 273 unit cases + about 54 Electron end-to-end tests + 4 packaged-app tests | 107 Go test functions (table-driven, hundreds of cases) of which 31 are headless-Chrome tests of the real page |
| Measured coverage | not measured | core 95.9%, shell 85.9% |
| Third-party code in the app | Electron/Chromium, Chart.js, d3-geo, topojson, zod, world-atlas | Wails + 7 small Go modules; no third-party JavaScript |
| Dependency footprint | 478 npm packages (251 MB `node_modules`) for development | 8 Go modules linked (3 more for tests) |
| Runtime | needs nothing | needs WebView2 (Windows), WebKitGTK (Linux); macOS has WKWebView |
| CI: tests | about 3-4 min when it passes, flaky end-to-end | 99 s |
| CI: build all three installers | 67 s Linux, 327 s Windows, 138 s macOS | 77 s Linux, 84 s Windows, 111 s macOS |

Production code is roughly 10% smaller (7,226 vs 8,043 lines). The data rules, statistics and every sentence shown now live in tested Go
instead of in the page, which is what the port was for.

## What got worse or changed (be aware)
- Opening the Organism view is about 2x slower (see above).
- **Security:** same CSP, strict asset handler, link allowlist and validated API, but Wails v2 has **no network request filter and no
  host-side navigation lock**. "No network" rests on the CSP; "never navigate away" rests on the page code. Both are tested in
  headless Chrome and the CSP is checked inside the real web view by a self-check on every smoke test, but this is weaker than Electron's.
- The app's look depends on the operating system's web view (WKWebView, WebView2, WebKitGTK), which differ by OS version. I only looked at it
  on macOS (headless Chrome screenshots and the real macOS app); Windows and Linux were built and, for Linux, smoke-tested, not inspected.
- Windows and Linux installers were built on GitHub's runners but not installed on real machines.
- Smaller differences: window position is not restored (size is); the gene-table CSV is in default order, not the last-clicked sort; long map
  borders are drawn as projected straight segments rather than curved; sparkline tooltips show the percent only (no "k of n" and interval).
- Installers are unsigned, like before.
- A "Mechanism" and CARD data are still not shown (licence), same as before.

## Things I fixed along the way
Phase 0: `.gitignore` swallowed the page files. Phase 3 to 6: map ocean, trend overflow, the dropped security self-check, benchmark harness hang,
CI sandbox/timeouts/NSIS path. Phase 7: the 2.8 MB payload, the Electron `eslint` step tripping on the Go page files (they are now ignored; format,
typecheck, lint and all 273 unit tests pass locally with the Go edition in the repo).

## Still failing, unrelated to the port
The old Electron CI is flaky on GitHub's runners: the end-to-end test "dark mode toggles, is remembered across restarts" times out, and the packaged-app
"renders an organism view" test passes and fails on alternate runs with no code change. They predate the port.

## Decision on the old code
You chose to **remove** the Electron + TypeScript app. It is gone from the repository (everything is still in git history, last version v0.1.0),
together with its build, lint and test tooling, its CI jobs, its release workflow and its screenshots. The data, the Python pipeline and the
Go edition remain; the README, changelog, data-refresh workflow and data-source notes were updated to match. The Electron measurements above
come from the packaged v0.1.0-era build that was kept for the comparison; they can no longer be re-run from this repository.
