# Changelog

## 0.1.0 - 2026-11-18

- Rust library and CLI that decides whether a request in a thinking mode should send `temperature`.
- Four classes per model: `honored`, `ignored`, `rejected`, `no_thinking`.
- Output is a record with `requested`, `send` and `not_applied`, so a reader can see when the setting did nothing.
- No dependencies; Rust 2021.
