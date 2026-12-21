# Changelog

## Unreleased

- Licence changed from Apache-2.0 to PolyForm Noncommercial 1.0.0. Copies published before 2026-12-20 stay under Apache-2.0.

## 0.1.0 - 2026-11-18

- Cloudflare Worker that creates or updates a hardened Access app and its allow policy from a small JSON config; re-running the same config changes nothing.
- The allow policy points at a shared Access group, so adding a person means editing the group.
- Account audit classifies every app as `only-allowlisted`, `broad`, `no-allow-policy` or `everyone`.
- Live check of whether an email is in an Access group.
- Unknown config keys are rejected; the worker refuses to create an empty group.
