#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.."
gates=0
fail() { echo "VERIFY {\"verdict\":\"fail\",\"failed\":\"$1\"}"; exit 1; }
command -v go >/dev/null 2>&1 || fail go
unformatted=$(gofmt -l .) || fail gofmt
[ -z "$unformatted" ] || { echo "$unformatted" >&2; fail gofmt; }
gates=$((gates+1))
go test -vet=all ./... >&2 || fail test; gates=$((gates+1))
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go run ./cmd/make-synthetic-run "$tmp" >&2 || fail fixture; gates=$((gates+1))
go run ./cmd/analyze "$tmp" > "$tmp/report.md" || fail report
grep -q '^## Pareto-optimal cells' "$tmp/report.md" || fail report-content; gates=$((gates+1))
echo "VERIFY {\"verdict\":\"pass\",\"gates\":$gates}"
