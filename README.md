# ResistanceScope

**Which antibiotic-resistance genes are spreading, in which bacteria, where, and how much should you trust the picture?**

ResistanceScope is an offline desktop app (Windows, macOS, Linux) for exploring antibiotic-resistance genes found in publicly
available bacterial genome sequences. A separate Python pipeline turns public NCBI files into a few megabytes of validated JSON
that ships *inside* the app, so the app is fast, fully offline, reproducible, and never touches the network.

> **Educational use only. Not for clinical decisions.** Numbers are shares of *sequenced isolates in public databases*
> (not random samples, not true prevalence). A gene call is a genotype prediction, not proof that a drug fails.

![Overview heatmap: share of isolates with at least one gene for each drug class, by organism](docs/go-port/screenshots/overview-light.png)

## What you can do

- **Organism view:** pick a bacterium and see its resistance genes with confidence intervals, drug-class shares, trends over time
  with isolates per year underneath, a world map, and where the isolates came from (clinical, food, environmental, animal).
- **Gene view:** what a gene is (family, drug classes, RefSeq link), which organisms carry it, its pooled trend and map, related genes.
- **Drug class view:** which genes confer resistance to a class, which organisms are most affected, and a class-level trend.
- **Overview:** an organism x drug-class heatmap and a compare mode for two organisms.
- Global search (typos and aliases tolerated), back/forward, recent searches (stored only on your device), CSV and PNG export, dark mode,
  and a toggle that includes or excludes intrinsic genes such as efflux pumps.

The shipped data (version `2026.11.05`): **14 organisms, 2,790 genes, 114 drug classes and subclasses, 2,471,459 isolates**, in 3 MB.

## Honest statistics, by design

Every percentage comes with its sample size and a 95% Wilson confidence interval. Estimates from fewer than 30 isolates are flagged
"low confidence" (hatched), and below 5 isolates no number is shown at all: the page is never handed a percentage it should not
display. A gene missing from an organism's file means "seen in fewer than 5 isolates", never 0%. Trends say "in the data available",
differences are called only when intervals do not overlap, and every chart has a plain-sentence "What this shows" built from the numbers.
See the About page in the app and [DATA-SOURCES.md](DATA-SOURCES.md) for licences and what the data can and cannot tell you.

## Install

Download the installer for your system from the [Releases](../../releases) page (tags named `go-vX.Y.Z`) and check it against `SHA256SUMS`.
The installers are **unsigned**, so the first launch needs one extra click: see [go/README.md](go/README.md#unsigned-apps).
Linux needs `libgtk-3-0` and `libwebkit2gtk-4.1-0` (the `.deb` pulls them in); Windows needs the WebView2 runtime (normally already there).

## How it is built

The app is written in **Go** with the system web view (through [Wails](https://wails.io)), not Electron: no bundled browser, no Node.
All logic (data validation, statistics, queries, search, CSV export, the sentences shown, the world-map projection) is in tested Go;
the page is plain HTML, CSS and JavaScript with no third-party code. The installers are about 95% smaller than the Electron version this
project started as, and use about half the memory; see [docs/go-port/final-comparison.md](docs/go-port/final-comparison.md) for the
measurements, the trade-offs (for example opening the Organism view is slower) and the phase-by-phase history.

```
go/          the app (see go/README.md): core logic, API, page, tests, packaging
pipeline/    Python data pipeline: NCBI files -> data/*.json (see pipeline/README.md)
data/        the shipped aggregated data and its manifest with checksums
docs/        reports of the Go port and licence texts
```

```bash
cd go
./scripts/sync-data.sh   # copy ../data into the embedded folder
go test ./...            # unit tests + headless Chrome tests of the real page (no window opens)
wails build              # the app, in build/bin/
```

## Data pipeline

```bash
cd pipeline
python3 -m venv .venv && .venv/bin/pip install -r requirements-dev.txt
.venv/bin/python download.py && .venv/bin/python aggregate.py && .venv/bin/python validate.py --require-report
```

A monthly workflow (`refresh-data.yml`) rebuilds the data and opens a pull request; it never pushes to `main`. Details in
[pipeline/README.md](pipeline/README.md).

## Licence and credits

MIT licensed (see [LICENSE](LICENSE)). Data from NCBI (public domain; please acknowledge the National Library of Medicine and cite the
AMRFinderPlus papers), country names from Unicode CLDR, map shapes from Natural Earth. Third-party licence texts ship inside every
installer ([go/THIRD-PARTY-NOTICES.md](go/THIRD-PARTY-NOTICES.md)). CARD data is deliberately not used (its licence forbids
redistribution).
