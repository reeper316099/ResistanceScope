# Phase 1: Go core library

## What was done
`go/core` is a pure-Go port of the logic in `src/core` and `src/shared` (no UI, no Electron, no Node):

| TypeScript | Go |
|---|---|
| `schemas.ts` (zod) | `validate.go` (hand-written validation with the same rules and the same error wording) |
| `stats.ts` | `stats.go` (Wilson interval, flags, formatting, trend guard) |
| `queries.ts` | `queries.go` (every selector, same ordering) |
| `search.ts` | `search.go` |
| `export.ts` | `export.go` (CSV escaping and formula defusing) |
| `narrative.ts`, `history.ts` | `narrative.go`, `history.go` |
| `dataLoader.ts` | `store.go` (lazy, cached, failures not cached; reads any `fs.FS`) |

Not ported yet (by design, later phases): `colors.ts`, `countryData.ts`, `storage.ts`, which belong with the views and preferences.

Design points that keep the statistics honest:
- A hidden estimate has **no** `p` or `ci` fields at all, in Go and in the JSON sent to the screen, so a noisy number cannot be shown by accident. A test checks the JSON.
- A gene missing from a shard is "not reported" (`ok=false`), never 0%.
- Map iteration order is never relied on (keys are sorted), so output is deterministic.

## Tests
- 46 Go test functions (table cases inside), **95.7% statement coverage**, clean under the race detector.
- Ported from the TS suite with the same hand-worked numbers: stats (12 Wilson reference values), queries, search, CSV, narrative, history, schema rejection cases, store.
- **Contract test:** the real `data/` folder (written by Python) passes the Go validation, matches the manifest checksums and counts, stays inside the size budget and holds no sample accessions.
- A test runs every query over every real organism and gene, to be sure nothing panics on real data.
- Run with `cd go && go test ./core/`; benchmarks with `go test -bench . ./core/`.

## Speed and size (this Mac, Apple M2)

| Measure | TypeScript (Node + zod) | Go | Result |
|---|---|---|---|
| Load + validate manifest, index and all 14 shards (median) | 291 ms | 182 ms | Go **~1.6x faster** |
| First (cold) load | 504 ms | n/a (benchmark is steady state) | not compared |
| Build the overview heatmap table | 0.043 ms | 0.055 ms | about equal (both negligible) |
| One search over the whole index | 62 ms | 8.0 ms | Go **~7.8x faster** |
| Memory of the benchmark process | 213 MB (Node, includes vitest) | 76 MB allocated per full load | not like-for-like |
| Unit test run, wall clock | 3.1 s (273 cases, 17 files, includes modules not ported) | 2.6 s (46 test functions) | similar |
| Source lines for the ported modules | 1,517 | 2,165 | Go is **43% more code** |
| Runtime dependencies for this layer | zod (plus Node itself) | `golang.org/x/text` only | fewer |

## Honest notes
- Go is **more code**, mostly explicit error handling and hand-written validation instead of zod.
- Heatmap queries are fast in both. The real win here is load/validate and search, and not needing Node.
- The JS numbers were measured in a throwaway copy with dependencies installed outside this repo (then deleted); raw output is in `bench/phase1-js-core-bench.log`. The JS timings run inside Vitest, so they include a little test-runner overhead. The Go numbers come from `go test -bench`.
- `localeCompare` is approximated (case-insensitive, then lower before upper). It only decides the order of ties, and the real data has not shown a difference, but non-English names could sort differently from the JS app.
- Search at 8 ms per query is fine for typing, but it can be made faster (the typo check runs on every key). If it matters it will be tuned in a later phase.
- Not yet verified: byte-for-byte equality of Go outputs with the TS outputs on the real data (the tests use hand-checked fixtures). A cross-check using exported JSON from both sides is planned for the Tests phase.
