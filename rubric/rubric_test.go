package rubric

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

func sc(v ...float64) Scores {
	var s Scores
	for i := range v {
		x := v[i]
		s[i] = &x
	}
	return s
}

func near(t *testing.T, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("got %v want %v", got, want)
	}
}

func quiet() (*Log, *bytes.Buffer, *bytes.Buffer) {
	var o, e bytes.Buffer
	return &Log{Out: &o, Err: &e}, &o, &e
}

func TestTierWeights(t *testing.T) {
	for tier, w := range TierWeights {
		sum := 0.0
		for _, v := range w {
			sum += v
		}
		near(t, sum, 1, 1e-9)
		if tier == "T2" || tier == "revoice" {
			for _, v := range w {
				if v > w[2] {
					t.Errorf("%s: D3 is not the highest", tier)
				}
			}
		}
	}
	if TierWeights["T1"][0] != 0.30 || TierWeights["T1"][1] != 0.30 {
		t.Error("T1 D1/D2")
	}
}

func TestWeightedOverall(t *testing.T) {
	for _, tier := range []string{"T1", "T2", "T3", "revoice"} {
		near(t, WeightedOverall(sc(5, 5, 5, 5, 5), tier), 5, 1e-6)
		near(t, WeightedOverall(sc(1, 1, 1, 1, 1), tier), 1, 1e-6)
	}
	near(t, WeightedOverall(sc(5, 5, 5, 5, 1), "T1"), 4.6, 1e-6)
	near(t, WeightedOverall(sc(5, 3, 3, 3, 1), "T1"), 3.4, 1e-6)
	near(t, WeightedOverall(sc(4, 3, 2, 1, 5), "UNKNOWN"), WeightedOverall(sc(4, 3, 2, 1, 5), "T1"), 0)
	near(t, WeightedOverall(sc(4, 4, 4, 4), "T1"), 4, 1e-6)
}

func TestPassFailRules(t *testing.T) {
	for _, tc := range []struct {
		s        Scores
		pass, p0 bool
		dim      string
	}{
		{sc(4, 4, 4, 4, 4), true, false, ""},
		{sc(5, 5, 2, 5, 5), false, false, "D3"},
		{sc(2, 4, 4, 4, 4), false, true, "D1"},
		{sc(4, 1, 4, 4, 4), false, true, "D2"},
		{sc(5, 3, 3, 3, 1), false, false, "D5"},
		{sc(3, 4, 3, 4, 3), true, false, ""},
		{sc(2, 2, 4, 4, 4), false, true, "D1"},
	} {
		v := PassFailRules(tc.s, WeightedOverall(tc.s, "T1"))
		if v.Pass != tc.pass || v.P0 != tc.p0 || v.HardFailDimension != tc.dim {
			t.Errorf("%v: %+v", tc, v)
		}
	}
}

func zrows(vs ...Scores) []DimRow {
	var r []DimRow
	for i, v := range vs {
		r = append(r, DimRow{UID: fmt.Sprint("u", i), Dims: v})
	}
	return r
}

func TestZNormalize(t *testing.T) {
	if len(ZNormalize([]DimRow{})) != 0 || ZNormalize(nil) != nil {
		t.Error("empty/nil must pass through")
	}
	n := ZNormalize(zrows(sc(1, 2, 3, 4, 5), sc(3, 3, 3, 3, 3), sc(5, 4, 3, 2, 1), sc(2, 2, 2, 5, 4)))
	for d := range Dims {
		mean, v := 0.0, 0.0
		for _, r := range n {
			mean += *r.Dims[d] / 4
		}
		for _, r := range n {
			v += (*r.Dims[d] - mean) * (*r.Dims[d] - mean) / 4
		}
		near(t, mean, 0, 1e-9)
		near(t, math.Sqrt(v), 1, 1e-9)
	}
	for _, r := range ZNormalize(zrows(sc(4, 4, 4, 4, 4), sc(4, 4, 4, 4, 4))) {
		for d := range Dims {
			near(t, *r.Dims[d], 0, 0)
		}
	}
	a := ZNormalize(zrows(sc(3.15, 3.15, 3.15, 3.15, 3.15), sc(4.15, 4.15, 4.15, 4.15, 4.15), sc(5, 5, 5, 5, 5)))
	b := ZNormalize(zrows(sc(3, 3, 3, 3, 3), sc(4, 4, 4, 4, 4), sc(4.85, 4.85, 4.85, 4.85, 4.85)))
	for i := range a {
		near(t, *a[i].Dims[0], *b[i].Dims[0], 0.01)
	}
}

func overall(n int, f func(i int) float64) []Overall {
	var r []Overall
	for i := 0; i < n; i++ {
		r = append(r, Overall{UID: fmt.Sprint("u", i), Overall: f(i)})
	}
	return r
}

func pf(pass bool) float64 {
	if pass {
		return 4
	}
	return 2
}

func TestKappaGate(t *testing.T) {
	l, _, errw := quiet()
	half := overall(20, func(i int) float64 { return pf(i < 10) })
	k := l.CohensKappaGate(half, half, 20)
	near(t, *k.Kappa, 1, 1e-6)
	if k.Flagged {
		t.Error("flagged")
	}
	if k = l.CohensKappaGate(half, overall(20, func(i int) float64 { return pf(i >= 10) }), 20); *k.Kappa >= 0 || !k.Flagged {
		t.Errorf("disagreement %+v", k)
	}
	a := overall(20, func(i int) float64 { return pf(i < 12) })
	if k = l.CohensKappaGate(a, overall(20, func(i int) float64 { return pf(i < 8 || (i >= 12 && i < 16)) }), 20); *k.Kappa >= 0.6 || !k.Flagged {
		t.Errorf("low agreement %+v", k)
	}
	if !strings.Contains(errw.String(), "KAPPA GATE FAIL") {
		t.Error("gate failure was silent")
	}
	k = l.CohensKappaGate(half, overall(20, func(i int) float64 { return pf(i < 9 || i == 19) }), 20)
	near(t, *k.Kappa, 0.8, 1e-9)
	if k.Flagged {
		t.Error("flagged")
	}
	k = l.CohensKappaGate([]Overall{{"u0", 4}}, []Overall{{"u1", 2}}, 20)
	if k.Kappa != nil || k.Flagged || k.N != 0 {
		t.Errorf("no overlap %+v", k)
	}
	all := overall(30, func(int) float64 { return 4 })
	if k = l.CohensKappaGate(all, all, 20); k.N != 20 {
		t.Errorf("slice %d", k.N)
	}
}

func str(s string) *string { return &s }

var one = []Unit{{UID: "a", Tier: str("T2"), EdgeSet: json.RawMessage(`[]`), OriginalText: str("o"), RewrittenText: str("r")}}

func stub(calls *int, flagged string) CallJudge {
	return func(_ context.Context, system, _ string) (json.RawMessage, error) {
		*calls++
		switch system {
		case PrimaryJudgePrompt:
			return json.RawMessage(`{"candidates":[{"uid":"a","scores":{"D1":5,"D2":5,"D3":5,"D4":5,"D5":5},"reasoning":{}}]}`), nil
		case AdversarialFlaggerPrompt:
			return json.RawMessage(`{"candidates":[{"uid":"a","flagged_claims":` + flagged + `}]}`), nil
		}
		return nil, errors.New("unexpected prompt")
	}
}

func TestJudgeBatch(t *testing.T) {
	l, _, _ := quiet()
	n := 0
	rows, err := l.JudgeBatch(context.Background(), one, "j", stub(&n, `[]`))
	if err != nil || !rows[0].Pass || rows[0].Overall != 5 || n != 2 {
		t.Errorf("clean: %v %+v calls %d", err, rows, n)
	}
	rows, err = l.JudgeBatch(context.Background(), one, "j", stub(&n, `["an invented claim"]`))
	if err != nil || *rows[0].Scores[0] != 2 || rows[0].Pass || !rows[0].P0 || string(rows[0].FlaggedClaims[0]) != `"an invented claim"` {
		t.Errorf("flagged: %v %+v", err, rows)
	}
}

func TestJudgeBatchFailures(t *testing.T) {
	l, _, errw := quiet()
	for _, resp := range []string{"", "null", "{", `{"candidates":1}`} {
		rows, err := l.JudgeBatch(context.Background(), one, "j", func(context.Context, string, string) (json.RawMessage, error) { return json.RawMessage(resp), nil })
		if err != nil || len(rows) != 0 {
			t.Errorf("%q: %v %v", resp, rows, err)
		}
	}
	if !strings.Contains(errw.String(), "primary judge null/invalid response") {
		t.Error("silent primary failure")
	}
	errw.Reset()
	rows, err := l.JudgeBatch(context.Background(), one, "j", func(_ context.Context, s, _ string) (json.RawMessage, error) {
		if s == PrimaryJudgePrompt {
			return json.RawMessage(`{"candidates":[{"uid":"a","scores":{"D1":5,"D2":5,"D3":5,"D4":5,"D5":5}}]}`), nil
		}
		return nil, nil
	})
	if err != nil || *rows[0].Scores[0] != 5 || !strings.Contains(errw.String(), "flagger null/invalid") {
		t.Errorf("flagger failure: %v %+v %q", err, rows, errw.String())
	}
	errw.Reset()
	if _, err := l.JudgeBatch(context.Background(), one, "j", func(_ context.Context, s, _ string) (json.RawMessage, error) {
		if s == PrimaryJudgePrompt {
			return json.RawMessage(`{"candidates":[{"uid":"a","scores":{"D1":5,"D2":5,"D3":5,"D4":5,"D5":5}}]}`), nil
		}
		return json.RawMessage(`{"candidates":[{"uid":"a","flagged_claims":"oops"}]}`), nil
	}); err != nil || !strings.Contains(errw.String(), "no flagged_claims array") {
		t.Errorf("malformed flagger entry was silent: %v %q", err, errw.String())
	}
	boom := errors.New("boom")
	if _, err := l.JudgeBatch(context.Background(), one, "j", func(context.Context, string, string) (json.RawMessage, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("call error lost: %v", err)
	}
	if _, err := l.JudgeBatch(context.Background(), one, "j", func(context.Context, string, string) (json.RawMessage, error) {
		return json.RawMessage(`{"candidates":[{"uid":"a","scores":{"D1":"5"}}]}`), nil
	}); err == nil {
		t.Error("string score accepted")
	}
	if _, err := l.RunPanel(context.Background(), Panel{BatchesDir: t.TempDir(), OutDir: t.TempDir(), JudgeID: "j"}); err == nil || !strings.Contains(err.Error(), "No batch-*.json") {
		t.Errorf("empty dir: %v", err)
	}
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../testdata/golden/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPanelMatchesNodeGolden(t *testing.T) {
	if PrimaryJudgePrompt != golden(t, "primary-prompt.txt") || AdversarialFlaggerPrompt != golden(t, "flagger-prompt.txt") {
		t.Fatal("prompts differ")
	}
	tv, err := js.Parse([]byte(golden(t, "panel-transcript.json")))
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string]string{}
	for _, e := range tv.([]any) {
		o := e.(*js.Object)
		answers[strconv.FormatBool(o.Get("primary").(bool))+o.Get("user").(string)] = js.Stringify(o.Get("response"), "")
	}
	for _, concurrency := range []int{1, 4} {
		var lines []string
		l := &Log{Out: writer(func(s string) { lines = append(lines, "out:"+s) }), Err: writer(func(s string) { lines = append(lines, "err:"+s) })}
		out := t.TempDir()
		rows, err := l.RunPanel(context.Background(), Panel{BatchesDir: "../testdata/batches", OutDir: out, JudgeID: "j1", Concurrency: concurrency,
			Call: func(_ context.Context, system, user string) (json.RawMessage, error) {
				a, ok := answers[strconv.FormatBool(system == PrimaryJudgePrompt)+user]
				if !ok {
					return nil, fmt.Errorf("user content differs from node: %q", user)
				}
				return json.RawMessage(a), nil
			}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(out, "scores-rubric-j1.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != golden(t, "scores-rubric-j1.jsonl") {
			t.Errorf("rows differ:\n%s", got)
		}
		var other []Overall
		for i, r := range rows {
			v := 4.2
			if i%3 == 0 {
				v = 2.5
			}
			other = append(other, Overall{UID: *r.UID, Overall: v})
		}
		var ks []any
		for _, k := range []Kappa{l.CrossJudgeKappa(Overalls(rows), other, 20), l.CrossJudgeKappa(Overalls(rows), Overalls(rows), 20), l.CrossJudgeKappa(Overalls(rows), nil, 20)} {
			o := js.NewObject()
			if k.Kappa == nil {
				o.Set("kappa", nil)
			} else {
				o.Set("kappa", *k.Kappa)
			}
			o.Set("flagged", k.Flagged)
			o.Set("n", float64(k.N))
			ks = append(ks, o)
		}
		wv, err := js.Parse([]byte(golden(t, "panel-log.json")))
		if err != nil {
			t.Fatal(err)
		}
		w := wv.(*js.Object)
		if g, want := js.Stringify(ks, ""), js.Stringify(w.Get("kappa"), ""); g != want {
			t.Errorf("kappa %s want %s", g, want)
		}
		if concurrency != 1 {
			continue
		}
		var want []string
		for _, e := range w.Get("log").([]any) {
			p := e.([]any)
			want = append(want, p[0].(string)+":"+p[1].(string)+"\n")
		}
		if g := strings.Join(lines, ""); g != strings.Join(want, "") {
			t.Errorf("log:\n%s\nwant:\n%s", g, strings.Join(want, ""))
		}
	}
}

type writer func(string)

func (w writer) Write(p []byte) (int, error) { w(string(p)); return len(p), nil }
