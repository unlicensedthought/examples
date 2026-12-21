# Changelog

## Unreleased

- Licence changed from Apache-2.0 to PolyForm Noncommercial 1.0.0. Copies published before 2026-12-20 stay under Apache-2.0.

## Unreleased

- The evaluation harness is a Go program (`go run ./eval`), replacing `eval/stage_eval.py`. Its output is byte for byte the same.
- It refuses, with exit 2, fixtures or a registry with missing or duplicate entries, and non-finite rates.

## 0.1.0 - 2026-11-18

- Rust test that fails the build for any registered LLM post-stage with no verdict, an invalid verdict, a default-on stage judged `trash`, or a prompt hash that differs from the measured one.
- `eval/stage_eval.py` runs every stage over fixtures (offline stub) and writes `advice.json` and `report.md`.
- `scripts/verify.sh` builds, tests, reproduces the evaluation and runs two negative proofs.
