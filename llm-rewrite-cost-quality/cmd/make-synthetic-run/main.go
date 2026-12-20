// Command make-synthetic-run writes a small SYNTHETIC run (made-up text, made-up costs,
// made-up scores) in the layout the analyze command reads. It exists to exercise the code
// and to show the report shape. None of its numbers are measurements.
package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/cli"
	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/corpus"
	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

const name = "make-synthetic-run"

type model struct {
	tier, model   string
	q, cost, mult float64
}

var models = []model{
	{"T2", "big-latest", 4.7, 0.00012, 2},
	{"T2", "small-latest", 4.3, 0.00004, 2.5},
	{"T3", "big-latest", 4.4, 0.00004, 2.7},
}

const segments = 24

func obj(kv ...any) *js.Object {
	o := js.NewObject()
	for i := 0; i < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

type cand struct {
	segment, tier, model, original, rewritten string
	cache, ok                                 bool
}

func clamp(v float64) float64 { return math.Max(1, math.Min(5, js.Round(v))) }

func generate() (files map[string]string, nCandidates, nUnits int) {
	rnd := corpus.Mulberry32(7)
	// The float64() conversion forbids fused multiply-add, which would change the last bit on arm64.
	pick := func(lo, hi float64) float64 { return lo + float64((hi-lo)*rnd()) }
	var cands []cand
	var candRows []any
	seed := 1000
	for s := 0; s < segments; s++ {
		id := fmt.Sprintf("s%d", s)
		original := fmt.Sprintf("Synthetic segment %d: the keeper climbed the stairs, lit the lamp, and logged the tide.", s)
		for _, m := range models {
			for _, cache := range []bool{false, true} {
				failRate, passRate, setting, mult := 0.03, 0.97, "off", 1.0
				if cache {
					failRate, passRate, setting, mult = 0.18, 0.8, "on", m.mult
				}
				fail := rnd() < failRate
				// Some calls on the "small" model fall back to a different backend.
				fallback := m.model == "small-latest" && rnd() < 0.3
				rewritten := fmt.Sprintf("Rewrite (%s/%s/%s) of segment %d: the keeper lit the lamp.", m.tier, m.model, setting, s)
				row := obj("segment_id", id, "tier", m.tier, "requested_model", m.model, "cache_requested", cache, "seed", float64(seed))
				seed++
				row.Set("ok", !fail)
				var verifier, version, usage, text any
				if !fail {
					verifier = rnd() < passRate
					backend, price := "vendor-a", 1.0
					if fallback {
						backend, price = "vendor-b", 4
					}
					version = fmt.Sprintf("%s:model-x:seed=%d", backend, seed)
					in, cached := 290.0, 0.0
					if cache {
						in, cached = 2400, 2300
					}
					usage = obj("inputTokens", in, "cachedTokens", cached, "outputTokens", 120.0, "estimatedCostUsd", m.cost*mult*price*pick(0.9, 1.1))
					text = rewritten
				}
				row.Set("verifier_passes", verifier)
				row.Set("model_version", version)
				row.Set("usage", usage)
				row.Set("original_text", original)
				row.Set("rewritten_text", text)
				candRows = append(candRows, row)
				cands = append(cands, cand{id, m.tier, m.model, original, rewritten, cache, !fail})
			}
		}
	}
	// Judge one candidate per (segment, tier, model): the cache-off one when it succeeded.
	var judged []cand
	for _, m := range models {
		for s := 0; s < segments; s++ {
			i := slices.IndexFunc(cands, func(c cand) bool {
				return c.segment == fmt.Sprintf("s%d", s) && c.tier == m.tier && c.model == m.model && c.ok
			})
			if i >= 0 {
				judged = append(judged, cands[i])
			}
		}
	}
	var units []any
	for i, c := range judged {
		units = append(units, obj("uid", fmt.Sprintf("u%d", i), "segment_id", c.segment, "tier", c.tier, "requested_model", c.model,
			"edge_set", []any{}, "original_text", c.original, "rewritten_text", c.rewritten))
	}
	var batches []any
	for chunk := range slices.Chunk(units, 6) {
		batches = append(batches, chunk)
	}
	base := map[string]float64{}
	for _, m := range models {
		base[m.tier+"|"+m.model] = m.q
	}
	judges := []struct {
		name   string
		offset float64
	}{{"vendor-c:lens0", 0}, {"vendor-c:lens1", -0.05}, {"vendor-b-judge", 0.1}}
	latent := make([]float64, len(judged))
	for i, c := range judged {
		latent[i] = base[c.tier+"|"+c.model] + pick(-0.6, 0.4)
	}
	scores := map[string][]any{}
	for i := range judged {
		for _, j := range judges {
			noise := 0.15
			if j.name == "vendor-b-judge" {
				noise = 0.45
			}
			dims := js.NewObject()
			for _, d := range []string{"faithfulness", "causal_preservation", "style_adherence", "fluency", "conciseness"} {
				dims.Set(d, clamp(latent[i]+j.offset+pick(-noise, noise)))
			}
			scores[j.name] = append(scores[j.name], obj("uid", fmt.Sprintf("u%d", i), "judge", j.name, "dims", dims))
		}
	}
	jsonl := func(rows []any) string {
		var b strings.Builder
		for i, r := range rows {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(js.Stringify(r, ""))
		}
		return b.String() + "\n"
	}
	return map[string]string{
		"candidates.jsonl":      jsonl(candRows),
		"judge-batches.json":    js.Stringify(obj("n_units", float64(len(units)), "batches", batches), ""),
		"scores-vendor-c.jsonl": jsonl(append(slices.Clone(scores["vendor-c:lens0"]), scores["vendor-c:lens1"]...)),
		"scores-vendor-b.jsonl": jsonl(scores["vendor-b-judge"]),
	}, len(candRows), len(units)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "" {
		return cli.Usage(stderr, name, "go run ./cmd/make-synthetic-run <outDir>", nil)
	}
	out := args[0]
	if err := os.MkdirAll(out, 0o755); err != nil {
		return cli.Fail(stderr, name, err)
	}
	files, nc, nu := generate()
	for f, content := range files {
		if err := os.WriteFile(filepath.Join(out, f), []byte(content), 0o644); err != nil {
			return cli.Fail(stderr, name, err)
		}
	}
	if _, err := fmt.Fprintf(stdout, "wrote %d candidates, %d judged units to %s\n", nc, nu, out); err != nil {
		return cli.Fail(stderr, name, err)
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
