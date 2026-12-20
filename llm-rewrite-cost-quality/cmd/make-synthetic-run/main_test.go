package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/analyze"
)

func TestFixtureMatchesNodeGoldenByteForByte(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run([]string{out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	golden := "../../testdata/golden/"
	for _, f := range []string{"candidates.jsonl", "judge-batches.json", "scores-vendor-b.jsonl", "scores-vendor-c.jsonl"} {
		got, err := os.ReadFile(filepath.Join(out, f))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(golden + "synthetic-run/" + f)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from golden", f)
		}
	}
	want, err := os.ReadFile(golden + "fixture.stdout")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Replace(stdout.String(), out, "$OUT", 1); got != string(want) {
		t.Errorf("stdout %q want %q", got, want)
	}
}

func TestCacheOnCostsMoreAndSharesQuality(t *testing.T) {
	out := t.TempDir()
	var sink bytes.Buffer
	if code := run([]string{out}, &sink, &sink); code != 0 {
		t.Fatal(sink.String())
	}
	r, err := analyze.LoadRun(out)
	if err != nil {
		t.Fatal(err)
	}
	a, err := analyze.Analyze(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range a.Rows {
		for _, off := range a.Rows {
			if on.Cache == "cacheON" && off.Cache == "cacheOFF" && on.Tier == off.Tier && on.Model == off.Model && (*on.Cost <= *off.Cost || *on.Q != *off.Q) {
				t.Errorf("%s %s: on=%v/%v off=%v/%v", on.Tier, on.Model, *on.Cost, *on.Q, *off.Cost, *off.Q)
			}
		}
	}
}

func TestUsageExitsTwo(t *testing.T) {
	var o, e bytes.Buffer
	if code := run(nil, &o, &e); code != 2 || !strings.Contains(e.String(), "usage:") {
		t.Errorf("code %d stderr %q", code, e.String())
	}
}
