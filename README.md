# examples

Small example repos from the write-ups at [unlicensedthought.com](https://unlicensedthought.com), one folder each. Every folder keeps the full history of the standalone repo it came from, and each is self-contained: build and test it from inside its own folder.

| Folder | What it is |
|---|---|
| [verified-merge-queue](verified-merge-queue) | A small merge queue that moves trunk only to a commit it has verified. |
| [stage-eval-gate](stage-eval-gate) | A test that fails the build for any LLM post-stage nobody measured. |
| [llm-rewrite-cost-quality](llm-rewrite-cost-quality) | Which model and cache setting gives an LLM rewrite pipeline the best quality per dollar, and whether to trust the quality number. |
| [sampling-params-matrix](sampling-params-matrix) | Which sampling parameters a model actually honours in thinking mode, per provider: a Rust library and CLI. |
| [llm-call-deadline](llm-call-deadline) | A wall-clock deadline for LLM and fetch calls that does not trust AbortSignal. |
| [llm-pii-boundary](llm-pii-boundary) | Take personal details out of text before it reaches a model, put them back in the answer, and test that nothing leaked. |
| [agent-fleet-scheduler](agent-fleet-scheduler) | Admit jobs onto a host by what they will need at their peak, not by how busy the host is right now. |
| [cf-access-provisioner](cf-access-provisioner) | A Cloudflare Worker that provisions hardened Access apps from JSON, idempotently, and audits the account for over-broad policies. |
| [picomatch-extglob-guard](picomatch-extglob-guard) | picomatch 4.0.7 with repeated extglobs refused, plus a sync check that fails the build if a vendored copy drifts. |
| [decisions-dag-check](decisions-dag-check) | Validator for a decisions DAG kept as per-node files, ported from Python to Go with byte-parity golden files. |
| [embedded-port-testing-example](embedded-port-testing-example) | Put the logic of an embedded project behind a port and test it on your laptop. |

Each folder carries its own license file. The standalone repos these came from are archived and read-only.
