# Changelog

## Unreleased

- Licence changed from Apache-2.0 to PolyForm Noncommercial 1.0.0. Copies published before 2026-12-20 stay under Apache-2.0.

## 0.1.0 - 2026-11-18

- `vmq` builds one candidate commit on the current trunk tip, runs your verify command on that exact commit, and pushes that commit as a fast-forward.
- If trunk moved while verifying, the pass is discarded and the request is rebuilt and verified again.
- Land requests are pushed to `refs/land/<n>`; `--shadow` verifies and records without changing anything.
- The verify command must exit 0 pass, 1 fail, anything else could-not-run, and print a `VERIFY {json}` last line.
