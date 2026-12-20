package rubric

import (
	"fmt"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

// Overall is one candidate's overall score from one judge.
type Overall struct {
	UID     string
	Overall float64
}

// DefaultSliceSize is how many shared candidates the kappa gate looks at.
const DefaultSliceSize = 20

// Kappa is the gate result. Kappa is nil with fewer than 2 shared candidates.
type Kappa struct {
	Kappa   *float64
	Flagged bool
	N       int
}

// CohensKappaGate measures pass/fail agreement (pass is overall >= 3.5) on the first
// sliceSize candidates both judges scored, and flags kappa below 0.6.
func (l *Log) CohensKappaGate(a, b []Overall, sliceSize int) Kappa {
	var order []string
	ma, mb := map[string]float64{}, map[string]float64{}
	for _, r := range a {
		if _, ok := ma[r.UID]; !ok {
			order = append(order, r.UID)
		}
		ma[r.UID] = r.Overall
	}
	for _, r := range b {
		mb[r.UID] = r.Overall
	}
	var n, both, neither, passA, passB int
	for _, uid := range order {
		vb, ok := mb[uid]
		if !ok || n >= sliceSize {
			continue
		}
		n++
		x, y := ma[uid] >= 3.5, vb >= 3.5
		if x {
			passA++
		}
		if y {
			passB++
		}
		if x && y {
			both++
		}
		if !x && !y {
			neither++
		}
	}
	if n < 2 {
		return Kappa{N: n}
	}
	po := float64(both+neither) / float64(n)
	pa, pb := float64(passA)/float64(n), float64(passB)/float64(n)
	pe := float64(pa*pb) + float64((1-pa)*(1-pb))
	k := 1.0
	if pe != 1 {
		k = (po - pe) / (1 - pe)
	}
	flagged := k < 0.6
	if flagged {
		l.err(fmt.Sprintf("[rubric-judge] KAPPA GATE FAIL — Cohen's kappa=%s < 0.6 on %d-candidate slice. Absolute scores LOW-CONFIDENCE. Revise few-shot anchors.", js.ToFixed(k, 3), n))
	} else {
		l.out(fmt.Sprintf("[rubric-judge] Kappa gate OK — kappa=%s (n=%d)", js.ToFixed(k, 3), n))
	}
	return Kappa{&k, flagged, n}
}

// CrossJudgeKappa is the gate between two judges' rows.
func (l *Log) CrossJudgeKappa(a, b []Overall, sliceSize int) Kappa {
	return l.CohensKappaGate(a, b, sliceSize)
}

// Overalls extracts the gate's input from scored rows. Rows without a uid are skipped.
func Overalls(rows []Row) []Overall {
	var out []Overall
	for _, r := range rows {
		if r.UID != nil {
			out = append(out, Overall{*r.UID, r.Overall})
		}
	}
	return out
}
