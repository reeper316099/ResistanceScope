# Phase 2: shell, security and the Go/page API

## What was done
- **`go/shell`** (pure Go, tested without a window): link allowlist, asset handler with strict security headers, the `Api` service (the only thing the page can call), a loopback HTTP twin of that API for tests, and the window-size file.
- **Wails app (`go/main.go`, `go/menu.go`)**: one window, native menu with the same shortcuts as the Electron app, native save dialog, single-instance lock, window size remembered, `RS_BACKGROUND=1` keeps the window hidden.
- **Data is embedded in the binary** (`go/embeddata`, filled by `go/scripts/sync-data.sh`) and read through the validated Go store. The page can no longer read raw data files at all.
- **Page (`go/frontend/web`)**: plain HTML/CSS/JS, no Node, no bundler. A small shell page that proves the pieces: data version from Go, search, CSV export through the native dialog, an allowlisted link, dark-mode toggle, menu bridge. The real views arrive in Phase 3.
- **API choice:** the page talks to Go through `api.js`. In the app that is the Wails binding; in tests the same calls go to `POST /api/<Method>` on `127.0.0.1`. So the real page runs in headless Chrome with no window and no Node.
- **Bug fixed from Phase 0:** the repo's `.gitignore` ignores every `dist/` folder, so the Go page files were never committed. They now live in `go/frontend/web`.

## Security: Electron vs Go (same rules, different tools)

| Rule | Electron app | Go app |
|---|---|---|
| Strict CSP, no inline script/style, no network | CSP header + session request filter | CSP header on every response (the web view has no request-filter hook, see below) |
| No access to raw files | `app://` router with traversal checks | The page gets no file server for data at all; only the validated API |
| Only 3 functions reach the page | preload with 3 IPC calls | Fixed list of 9 API methods; a test fails if a method is added without being listed |
| Every request re-validated | zod | Go validation (file names, base64, PNG magic bytes, sizes, URL allowlist) |
| External links | `checkExternalUrl` allowlist | Same allowlist in Go, same tests, plus the page cancels every link click and asks Go |
| Dialog before any write | native save dialog | native save dialog; invalid requests never reach it |
| New windows / navigation away | blocked in main process | `window.open` disabled; link clicks cancelled in the page; `form-action 'none'`. **Weaker:** there is no main-process navigation hook in Wails v2, so this relies on the page code and CSP |
| Permissions denied | session handler | web view defaults; the app asks for none |
| DevTools off in release | `devTools: false` | Wails release builds have the inspector off |
| Menu actions are a fixed list | preload checks list | page checks the same list (tested) |

**Verified in the real macOS web view** (not just headless Chrome): the built app logged `rs-csp-inline-blocked` and `rs-csp-eval-blocked`, and `rs-data-ok` (embedded data loaded through the Go binding).

**Known gaps to be honest about:** (1) no network request filter, so the "no network" guarantee rests on the CSP; (2) navigation lock is in the page, not in the host; (3) on macOS the hidden-window mode hides the window completely, where Electron only avoided focus. Both gaps get a test or a re-check in the packaging phase.

## Tests (all run headless, no windows)
- `go/shell`: 91.1% coverage. Allowlist cases (ported 1:1), asset handler (traversal, dotfiles, NUL, drive letters, unknown types, HEAD/POST), save/open validation, API surface list equals the exported methods, HTTP dispatch (wrong args, unknown fields, foreign Host/Origin, GET), window state.
- `go/e2e` (headless Chrome via chromedp, 7 tests): data shown from Go; search and CSV export write the right file; CSP blocks network, `eval`, inline script and `window.open` in the browser; raw data files are 404; evil link blocked and the page never navigates; menu bridge ignores unknown actions; broken manifest shows a clear error; headers on every response and rebinding refused.
- `go test ./...` passes: core 95.7%, shell 91.1%, e2e 7/7.

## Size and speed (this Mac, Apple Silicon, median of runs 2-7)

| Metric | Electron (full app) | Go + Wails shell page | Change |
|---|---|---|---|
| Installed `.app` | 264 MB | 11.7 MB | **~96% smaller** |
| Time until the shell is on screen | 387 ms | 520 ms | **~34% slower** |
| First launch ever (cold) | 4.8 s | 0.54 s | ~9x faster |
| Memory, whole process tree | ~571 MB (measured at overview) | ~184 MB (shell only) | not like-for-like yet |

The app grew from 8.3 MB (empty skeleton) to 11.7 MB with the core library, the 2.9 MB of data, and the shell. Warm start is still slower than Electron: starting the system web view costs ~0.5 s. Memory is not comparable until the real views exist (Phase 3 re-measures at the overview and organism views).

## Not done / next
- The real views, charts and map (Phase 3).
- Window position is not restored (only size and maximised state), unlike the Electron app.
- The app is built and run only on macOS here. Windows and Linux builds come with CI in the packaging phase.
- `go/embeddata/data` must be synced before building (`go/scripts/sync-data.sh`); CI will do this.
