# Phase 6: packaging, CI and release

## What was done
| Piece | Where |
|---|---|
| Installers: macOS universal DMG + ZIP, Windows setup .exe (NSIS) + portable ZIP, Linux .deb + .tar.gz | `go/scripts/package-*.sh`, `go/build/windows/`, `go/build/darwin/Info.plist` |
| Go CI (format, vet, unit tests with the race detector, headless Chrome UI tests, notices up to date; build + smoke test on macOS, Windows, Linux) | `.github/workflows/go-ci.yml` |
| Release workflow (tag `go-vX.Y.Z` publishes; "Run workflow" by hand only produces downloadable build artifacts) | `.github/workflows/go-release.yml` |
| Smoke test of the built app: hidden window, reads the app's own log for "data loaded through Go" and "CSP blocked inline script and eval" | `go/scripts/smoke.sh` |
| Third-party notices generated from the modules actually linked on each OS; shipped inside every installer; CI fails if out of date | `go/cmd/notices`, `go/THIRD-PARTY-NOTICES.md` |
| README for the Go edition (build, test, install, unsigned-app instructions) | `go/README.md` |

Choices:
- **Go tags are `go-v*`**, so the old Electron release workflow (tags `v*`) cannot fire by accident while both editions live in the repo.
- Installers are **unsigned** (macOS: ad-hoc signed only), exactly like the Electron ones. No certificates are configured.
- **Linux needs the system web view** (`libgtk-3-0`, `libwebkit2gtk-4.1-0`); the .deb declares them. This is the trade for not bundling a browser. The .tar.gz does not install them.
- Windows needs the WebView2 runtime (normally already on Windows 10/11); the setup .exe installs it if missing.

## What the GitHub runners proved
Everything below ran on real GitHub-hosted machines, not just here:
- **Go CI is green** on all jobs: tests, Chrome UI tests, notices check, and the built app starts and passes the smoke test on **Linux (virtual display) and macOS**. On Windows the app builds (the GUI app prints no log, so no smoke test there).
- **The release workflow built all six installers** (run with version 0.6.0, artifacts only, nothing published).

Problems found and fixed on the way (these are the kind of thing only a real CI run shows): the smoke test caught that my Phase 3 rewrite had **dropped the page's built-in security self-check** (restored); Ubuntu 24.04 blocked Chrome's sandbox (same fix the Electron CI needed); the very first Chrome start on a cold runner exceeded 20 s (timeout raised); the NSIS installer tool was not on the PATH after `choco install` (fixed).

## Not tested
- The Windows and Linux installers were **built but not installed and run** on real Windows or Linux machines. Only the plain build was smoke-tested (Linux, macOS).
- The macOS DMG was verified, unpacked and run on this Mac (ad-hoc signed, universal binary, correct bundle id).
- The publish step (creating a release from a tag) was skipped in the test run, so it has not run yet; it mirrors the Electron one that worked.

## Size of what a user downloads (real release files)

| Installer | Electron (v0.1.0 release) | Go (0.6.0 test build) | Change |
|---|---|---|---|
| macOS universal DMG | 226.9 MB | 10.5 MB | **95.4% smaller** |
| Windows setup .exe | 122.0 MB | 7.5 MB | **93.9% smaller** |
| Windows portable | 111.0 MB | 5.4 MB (ZIP) | **95.1% smaller** |
| Linux .deb | 102.7 MB | 4.1 MB | **96.0% smaller** |
| Linux AppImage vs .tar.gz | 127.0 MB | 4.6 MB | 96.4% smaller (not the same kind of package) |

Download size is the biggest, most reliable win of the whole port. The Linux numbers do not count the web view libraries the user must have installed.

## Side finding (not caused by the port)
The **old Electron CI has been failing before the port started**: one test ("dark mode toggles, is remembered across restarts") times out on the GitHub Ubuntu runner. It is unrelated to the Go work, and it may stop mattering depending on what happens to the Electron code. I added `go/` and `docs/go-port/` to `.prettierignore` because the format check was also tripping on the Go files.

## Next
Phase 7: the final back-to-back comparison (both apps measured the same way on the same day, including real-app view-switch times), and the decision on the old Electron/TypeScript code.
