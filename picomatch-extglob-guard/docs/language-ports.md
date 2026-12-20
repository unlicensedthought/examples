# Language ports

Epic bf114c6b, row 5a087aca. Triage of Node and Python tooling in this repo.

| path | verdict | target | evidence |
| --- | --- | --- | --- |
| `index.js`, `posix.js`, `lib/*.js` | keep | - | the JS library this repo publishes (`main` in package.json) |
| `scripts/vendor.mjs` | port (done) | Go, `tools/pmguard sync\|check` | CLI called from README, `scripts/verify.sh`, `test/vendor.test.cjs`; deleted in the same commit |
| `scripts/upstream-check.mjs` | port (done) | Go, `tools/pmguard upstream-check` | `package.json` script, README, `vendor.mjs` shipped list; deleted in the same commit |
| `test/vendor.test.cjs` | port (done) | Go, `tools/pmguard/main_test.go` | tested only the vendor CLI; same five cases plus a usage case |
| `test/guard.test.cjs`, `test/negative.test.cjs`, `test/corpus.cjs` | keep | - | exercise the JS library through `require` |
| `test/record-golden.cjs` | keep | - | records golden.json by loading upstream picomatch in Node; the golden is of the JS library |
| `scripts/verify.sh` | keep | - | bash; now also builds and tests `tools/pmguard` |
| instruction text (AGENTS.md, CLAUDE.md, .claude/**) | none exist | - | `git ls-files` shows none, so there are no python/node JSON snippets to replace |

## Parity proof (old Node vendor/upstream-check vs Go pmguard)

Goldens were captured from the Node tool before the port. The Go tool matches byte for byte on:
shipped file contents (`sha256sum` of all vendored files except the removed `upstream-check.mjs`),
`check` on a missing vendor dir (stderr and exit code), `check` on a clean sync (exit 0), `sync` exit
code, `upstream-check` stdout and exit code against the live OSV and npm registry.
The stamp tree differs from the old one because `scripts/upstream-check.mjs` is no longer shipped and
`package.json` lost its `scripts`/`files` entries for it. Measured before the package.json edit, the new
tree hash equalled the old algorithm run over the same nine files (2300014f...).
Negative proof: `go test` drift cases (changed byte, extra file, missing file, forged stamp, unstamped
destination, nothing vendored, bad usage) and the `vendor-smoke` step in `scripts/verify.sh`, which
fails the build if an appended byte is not detected.
