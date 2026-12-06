package analyze

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func p(v float64) *float64 { return &v }

func ps(vs ...float64) []*float64 {
	out := make([]*float64, len(vs))
	for i := range vs {
		out[i] = p(vs[i])
	}
	return out
}

func near(t *testing.T, got *float64, want, tol float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > tol {
		t.Errorf("got %v want %v", got, want)
	}
}

const allFour = `{"faithfulness":4,"causal_preservation":4,"style_adherence":4,"fluency":4,"conciseness":4}`

func TestCompositeWeightsSumToOneAndRenormalize(t *testing.T) {
	near(t, Composite(Dims{"faithfulness": 5, "causal_preservation": 5, "style_adherence": 5, "fluency": 5, "conciseness": 5}), 5, 0)
	near(t, Composite(Dims{"faithfulness": 4, "causal_preservation": 4}), 4, 1e-12)
	if Composite(Dims{}) != nil {
		t.Error("empty dims must be null")
	}
}

func TestPearson(t *testing.T) {
	near(t, Pearson(ps(1, 2, 3, 4), ps(2, 4, 6, 8)), 1, 1e-12)
	near(t, Pearson(ps(1, 2, 3, 4), ps(8, 6, 4, 2)), -1, 1e-12)
	if Pearson(ps(1, 2), ps(1, 2)) != nil || Pearson(ps(1, 1, 1), ps(1, 2, 3)) != nil {
		t.Error("too few points or zero variance must be null")
	}
}

func TestPearsonAndMeanAbsDiffSkipNullPairs(t *testing.T) {
	near(t, Pearson([]*float64{p(1), nil, p(2), p(3)}, ps(1, 9, 2, 3)), 1, 1e-12)
	near(t, MeanAbsDiff([]*float64{p(1), nil, p(3)}, ps(2, 5, 3)), 0.5, 0)
}

func TestMarkParetoKeepsTies(t *testing.T) {
	rows := []*Row{{Model: "a", Q: p(4.7), Cost: p(0.0004)}, {Model: "b", Q: p(4.6), Cost: p(0.0001)}, {Model: "c", Q: p(4.5), Cost: p(0.0003)}, {Model: "d", Q: p(4.6), Cost: p(0.0001)}}
	MarkPareto(rows)
	var on []string
	for _, r := range rows {
		if r.Pareto {
			on = append(on, r.Model)
		}
	}
	sort.Strings(on)
	if strings.Join(on, "") != "abd" {
		t.Errorf("frontier %v", on)
	}
}

func writeRun(t *testing.T, cands, batches string, scores map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"candidates.jsonl": cands, "judge-batches.json": batches}
	for k, v := range scores {
		files[k] = v
	}
	for k, v := range files {
		if err := os.WriteFile(filepath.Join(dir, k), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func cand(cache, cost, text, mv string) string {
	return `{"segment_id":"s1","tier":"T2","requested_model":"m-latest","cache_requested":` + cache + `,"ok":true,"verifier_passes":true,"model_version":"` + mv + `","usage":{"inputTokens":100,"outputTokens":10,"estimatedCostUsd":` + cost + `},"rewritten_text":"` + text + `"}`
}

const tinyBatches = `{"batches":[[{"uid":"u0","segment_id":"s1","tier":"T2","requested_model":"m-latest","rewritten_text":"text-off"}]]}`

func tiny(t *testing.T, offBackend, j1, j2 string, extra ...string) *Analysis {
	t.Helper()
	c := append([]string{cand("false", "0.0001", "text-off", offBackend+":m"), cand("true", "0.0003", "text-on", "vendor-a:m")}, extra...)
	s := `{"uid":"u0","judge":"` + j1 + `","dims":` + allFour + "}\n" + `{"uid":"u0","judge":"` + j2 + `","dims":` + allFour + "}\n"
	run, err := LoadRun(writeRun(t, strings.Join(c, "\n"), tinyBatches, map[string]string{"scores-x.jsonl": s}))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Analyze(run)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func cell(t *testing.T, a *Analysis, cache string) *Row {
	t.Helper()
	for _, r := range a.Rows {
		if r.Cache == cache {
			return r
		}
	}
	t.Fatalf("no cell %s", cache)
	return nil
}

func TestCacheCellsShareQualityCostDiffers(t *testing.T) {
	a := tiny(t, "vendor-a", "j1", "j2")
	off, on := cell(t, a, "cacheOFF"), cell(t, a, "cacheON")
	if *off.Q != *on.Q || *on.Cost <= *off.Cost || on.Pareto || !off.Pareto {
		t.Errorf("off=%+v on=%+v", off, on)
	}
}

func TestSelfJudgingIsCounted(t *testing.T) {
	a := tiny(t, "vendor-b", "vendor-b-judge", "other")
	got := map[string]int{}
	for _, o := range a.Overlap {
		got[o.Judge] = o.SelfJudged
	}
	if got["vendor-b-judge"] != 1 || got["other"] != 0 {
		t.Errorf("overlap %v", got)
	}
}

func TestFailedCallsCountAgainstNNotCost(t *testing.T) {
	a := tiny(t, "vendor-a", "j1", "j2", `{"segment_id":"s9","tier":"T2","requested_model":"m-latest","cache_requested":false,"ok":false,"verifier_passes":null,"model_version":null,"usage":null,"rewritten_text":null}`)
	off := cell(t, a, "cacheOFF")
	if off.N != 2 || *off.Vpass != 0.5 {
		t.Errorf("off=%+v", off)
	}
	near(t, off.Cost, 0.0001, 1e-12)
}

func TestLoadRunFailsLoudly(t *testing.T) {
	ok := map[string]string{"scores-a.jsonl": ""}
	for name, tc := range map[string]struct {
		cands, batches string
		scores         map[string]string
		want           string
	}{
		"no score files":  {"", `{"batches":[]}`, nil, "no scores-*.jsonl"},
		"bad jsonl":       {"{not json", `{"batches":[]}`, ok, "candidates.jsonl:1"},
		"no batches":      {"", `{}`, ok, "batches"},
		"string cost":     {`{"usage":{"estimatedCostUsd":"1"}}`, `{"batches":[]}`, ok, "estimatedCostUsd"},
		"score sans dims": {"", tinyBatches, map[string]string{"scores-a.jsonl": `{"uid":"u0","judge":"j"}`}, "dims"},
	} {
		run, err := LoadRun(writeRun(t, tc.cands, tc.batches, tc.scores))
		if err == nil {
			_, err = Analyze(run)
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err=%v want %q", name, err, tc.want)
		}
	}
}

func TestReportMatchesNodeGolden(t *testing.T) {
	for dir, golden := range map[string]string{"../testdata/golden/synthetic-run": "report.md", "../testdata/odd-run": "odd-report.md"} {
		run, err := LoadRun(dir)
		if err != nil {
			t.Fatal(err)
		}
		a, err := Analyze(run)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("../testdata/golden/" + golden)
		if err != nil {
			t.Fatal(err)
		}
		if got := Render(a) + "\n"; got != string(want) {
			t.Errorf("%s differs:\n%s", golden, got)
		}
	}
}
