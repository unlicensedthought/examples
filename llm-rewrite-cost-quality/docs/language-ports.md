# Language ports

Triage of this repo's Node/Python tooling, 2026-12-04.
Inventory line: 5 `.mjs` files and 3 `package.json` scripts. There is no Python, no Worker,
no browser code, and the package was never published (`"private": true`), so nothing qualified
to stay in JavaScript. Nothing was dead: every file had a caller.

| path | verdict | target | evidence (callers before the port) |
|---|---|---|---|
| `src/analyze.mjs` | port, done | `analyze/`, `cmd/analyze` | `package.json` `report`, `scripts/verify.sh`, README, `tests/analyze.test.mjs` |
| `src/stats.mjs` | port, done | `analyze/stats.go` | imported by `src/analyze.mjs` |
| `src/select-corpus.mjs` | port, done | `internal/corpus`, `cmd/select-corpus` | README; `mulberry32` imported by the fixture writer; three test files |
| `src/rubric-judge-panel.mjs` | port, done | `rubric/` | README "How it works"; two test files. A library with an injected model call, so it is a Go package, not a command |
| `scripts/make-synthetic-run.mjs` | port, done | `cmd/make-synthetic-run` | `package.json` `fixture` and `report`, `scripts/verify.sh`, `tests/analyze.test.mjs` |
| `tests/*.test.mjs` (6 files) | port, done | `*_test.go` beside each package | `package.json` `test` |
| `package.json` scripts `fixture`, `report`, `test` | delete, done | `go run ./cmd/...`, `go test ./...` | README, `scripts/verify.sh` |
| `scripts/verify.sh` | keep (shell) | runs the Go gates | `.github/workflows/verify.yml` |

Instruction text: the repo tracks no `AGENTS.md`, `CLAUDE.md` or `.claude/`, so there were no
python/node JSON snippets to replace.

## Parity

`testdata/golden` was captured from the JavaScript at commit 722775b (Node 24.23.0,
`LANG=en_US.UTF-8`) before it was deleted: the synthetic run and its report, a report over a
hand-built edge-case run (`testdata/odd-run`), five corpus samples, a rubric panel run with its
log, and oracle tables for number formatting, collation and the non-prose filter. `go test ./...`
compares against them. A one-time differential over 150 random run directories also matched
the old `analyze` output byte for byte.

Where Go differs on purpose: invalid input that JavaScript coerced silently (a string cost, a
string score, `seed` that is not a number, negative sizes) is now an error.
