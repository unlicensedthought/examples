# Changelog

## Unreleased

- Licence changed from Apache-2.0 to PolyForm Noncommercial 1.0.0. Copies published before 2026-12-20 stay under Apache-2.0.

## 0.1.0 - 2026-11-18

- Go CLI (standard library only) that checks a graph of decisions against an append-only ledger.
- Checks JSON shape, unique ids, edge targets, cycles, origin and provenance, status against edges, time order, and credential-shaped strings.
- Ledger check: a node may not disappear or change its title, decision, decided_by or source unless a `corrected:` line is appended.
- Directory form with one file per node, plus the single-file form, `--assemble`, `--fingerprint` and `--sync-edges`.
- Port of a Python checker, tested against 215 recorded cases for byte-identical output.
