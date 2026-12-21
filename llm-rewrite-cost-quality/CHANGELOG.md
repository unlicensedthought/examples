# Changelog

## Unreleased

- Licence changed from Apache-2.0 to PolyForm Noncommercial 1.0.0. Copies published before 2026-12-20 stay under Apache-2.0.

## 0.2.0 - 2026-12-04

- The harness is now Go (1.23 or newer): `cmd/analyze`, `cmd/make-synthetic-run`, `cmd/select-corpus` and the packages `analyze` and `rubric`. The JavaScript sources and `package.json` are removed.
- Reports, synthetic runs, corpus samples and rubric score files are byte-identical to 0.1.0 on the golden inputs under `testdata`.
- Stricter on bad input: non-numeric usage, score or seed values and negative selection sizes are errors with a structured stderr line. A failed flagger call is now logged.
- `rubric.CallJudge` returns raw JSON; `RunPanel` writes rows in batch order at any concurrency.

## 0.1.0 - 2026-11-18

- Harness that reads candidates, judged units and scores for an LLM rewrite pipeline and prints one report.
- Report: judge agreement, cost and quality per config cell, the Pareto-optimal cells, and a check on which backend served each call.
- `npm run report` writes and reports a synthetic run, whose numbers are not measurements; `npm test` runs 56 tests with no network.
- No dependencies; Node 20 or newer.
