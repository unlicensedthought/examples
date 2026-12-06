// Package rubric is a rubric judge panel for rewrite quality: five weighted dimensions,
// a pass rule, a hallucination flagger that caps faithfulness, per-judge z-normalization
// and a Cohen's kappa gate. The model call is injected, so nothing here touches a network.
package rubric

import (
	"io"
	"math"
	"os"
	"sync"
)

// Dims names the dimensions, in the order Scores holds them.
var Dims = [5]string{"D1", "D2", "D3", "D4", "D5"}

// Scores holds D1..D5; nil is a missing score.
type Scores [5]*float64

// TierWeights are the per-tier dimension weights (rows sum to 1.0).
var TierWeights = map[string][5]float64{
	"T1":      {0.30, 0.30, 0.10, 0.20, 0.10},
	"T2":      {0.25, 0.20, 0.30, 0.15, 0.10},
	"T3":      {0.35, 0.30, 0.10, 0.15, 0.10},
	"revoice": {0.25, 0.20, 0.35, 0.15, 0.05},
}

// The float64() conversions below forbid fused multiply-add, which would change
// the last bit of results on arm64.

// WeightedOverall weighs the present scores for a tier; unknown tiers use T1.
func WeightedOverall(s Scores, tier string) float64 {
	w, ok := TierWeights[tier]
	if !ok {
		w = TierWeights["T1"]
	}
	var sum, total float64
	for i, v := range s {
		if v != nil {
			sum += float64(w[i] * *v)
			total += w[i]
		}
	}
	if total > 0 {
		return sum / total
	}
	return 0
}

// Verdict is the outcome of the pass rules. HardFailDimension is "" when no dimension failed.
type Verdict struct {
	Pass, P0          bool
	HardFailDimension string
}

// PassFailRules passes a candidate with overall >= 3.5 and every dimension >= 3.
// D1 or D2 below 3 is a P0.
func PassFailRules(s Scores, overall float64) Verdict {
	var v Verdict
	for i, x := range s {
		if x != nil && *x < 3 {
			if v.HardFailDimension == "" {
				v.HardFailDimension = Dims[i]
			}
			v.P0 = v.P0 || i < 2
		}
	}
	// The epsilon absorbs floating-point imprecision in weighted sums.
	v.Pass = overall >= 3.5-1e-9 && v.HardFailDimension == ""
	return v
}

// DimRow is one candidate's scores from one judge.
type DimRow struct {
	UID  string
	Dims Scores
}

// ZNormalize rescales each dimension to mean 0, sigma 1 across the batch, removing a
// judge's constant leniency. A dimension with zero spread is only centred.
func ZNormalize(rows []DimRow) []DimRow {
	if len(rows) == 0 {
		return rows
	}
	out := make([]DimRow, len(rows))
	for i, r := range rows {
		out[i].UID = r.UID
	}
	for d := range Dims {
		var sum, n float64
		for _, r := range rows {
			if v := r.Dims[d]; v != nil {
				sum += *v
				n++
			}
		}
		if n == 0 {
			continue
		}
		mean := sum / n
		variance := 0.0
		for _, r := range rows {
			if v := r.Dims[d]; v != nil {
				x := *v - mean
				variance += float64(x * x)
			}
		}
		std := math.Sqrt(variance / n)
		if std <= 0 {
			std = 1
		}
		for i, r := range rows {
			if v := r.Dims[d]; v != nil {
				z := (*v - mean) / std
				out[i].Dims[d] = &z
			}
		}
	}
	return out
}

// Log receives the panel's messages. Nil writers mean the process's stdout and stderr.
type Log struct {
	Out, Err io.Writer
	mu       sync.Mutex
}

func (l *Log) line(w, fallback io.Writer, s string) error {
	if w == nil {
		w = fallback
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := io.WriteString(w, s+"\n")
	return err
}

// A failed log write has no better channel than the other stream.
func (l *Log) out(s string) {
	if err := l.line(l.Out, os.Stdout, s); err != nil {
		l.err("[rubric-judge] stdout write failed: " + err.Error() + ": " + s)
	}
}

func (l *Log) err(s string) {
	if err := l.line(l.Err, os.Stderr, s); err != nil {
		panic("rubric: stderr write failed: " + err.Error())
	}
}
