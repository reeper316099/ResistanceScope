# ResistanceScope, Go edition

The same app as the Electron one, rebuilt in Go with the system web view (WKWebView, WebView2, WebKitGTK) through
[Wails](https://wails.io). No Electron, no Node at runtime or at build time. The Python data pipeline (`../pipeline`) is unchanged.

See `../docs/go-port/` for the phase-by-phase reports with size and speed comparisons.

```
core/        pure Go: validation, statistics, queries, search, CSV, narrative text, map projection, view models
shell/       API the page can call, strict asset handler, link allowlist, window state (no GUI code, tested headless)
frontend/    plain HTML/CSS/JS page (no bundler, no third-party JavaScript)
embeddata/   the data files, embedded into the binary (a build-time copy of ../data)
e2e/         headless Chrome tests of the real page against the real data
cmd/         devserver (loopback test server), bench (start-up benchmark), notices (licence file generator)
scripts/     data sync, versioning, packaging, smoke test
```

## Build and test

You need Go and, for the app itself, the [Wails CLI](https://wails.io/docs/gettingstarted/installation)
(`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`).

```bash
cd go
./scripts/sync-data.sh        # copy ../data into the embedded folder (run again after the data changes)
go test ./...                 # unit tests + headless Chrome UI tests (no window opens; Chrome must be installed)
wails build                   # the app, in build/bin/
RS_BACKGROUND=1 RS_METRICS=1 build/bin/ResistanceScope.app/Contents/MacOS/ResistanceScope   # hidden window, prints timing marks
```

Linux needs `libgtk-3-dev libwebkit2gtk-4.1-dev` to build and `wails build -tags webkit2_41`; the installed app needs
`libgtk-3-0` and `libwebkit2gtk-4.1-0` (the `.deb` declares them). On macOS keep the checkout outside iCloud Drive,
which breaks code signing (extended attributes).

## Installers

`.github/workflows/go-release.yml` builds a universal macOS DMG and ZIP, a Windows setup .exe and portable ZIP, and a Linux
.deb and .tar.gz. Push a tag named `go-vX.Y.Z` to publish them as a GitHub Release, or run the workflow by hand to get them
as build artifacts without publishing anything. The scripts in `scripts/` do the packaging and can be run locally.

### Unsigned apps

No signing certificates are configured, so the installers are unsigned (macOS builds are only ad-hoc signed).
- **macOS:** open the DMG, drag the app to Applications, then right-click it and choose Open the first time (or allow it in
  System Settings > Privacy & Security).
- **Windows:** SmartScreen may say "unknown publisher"; choose More info, then Run anyway. The app needs the WebView2 runtime,
  which Windows 10/11 normally has; the setup .exe installs it if it is missing.
- **Linux:** `sudo apt install ./resistancescope_<version>_amd64.deb`, or unpack the .tar.gz and run `ResistanceScope`.

Check downloads against `SHA256SUMS` on the release page.

## Licences

`THIRD-PARTY-NOTICES.md` is generated (`go run ./cmd/notices > THIRD-PARTY-NOTICES.md`) and CI fails if it is out of date.
It ships inside every installer.
