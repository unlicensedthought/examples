package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSamplesMatchNodeGoldenByteForByte(t *testing.T) {
	for _, c := range []string{"42_15_3_2", "7_2_2_3", "-3_3_4_1", "3.5_1_1_2", "4294967299_4_9_2"} {
		out := filepath.Join(t.TempDir(), "s.json")
		args := append(append([]string{"../../testdata/books"}, strings.Split(c, "_")...), out)
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%s: exit %d: %s", c, code, stderr.String())
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("../../testdata/golden/sample-" + c + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: sample differs from golden", c)
		}
		so, err := os.ReadFile("../../testdata/golden/sample-" + c + ".stdout")
		if err != nil {
			t.Fatal(err)
		}
		if g := strings.Replace(stdout.String(), out, "$OUT", 1); g != string(so) {
			t.Errorf("%s: stdout %q want %q", c, g, so)
		}
	}
}

func TestBadInputFailsLoudly(t *testing.T) {
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "b.json"), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "s.json")
	for _, tc := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"../../testdata/books", "abc"}, 2},
		{[]string{"../../testdata/books", "1", "-1"}, 2},
		{[]string{bad, "1", "1", "1", "1", out}, 1},
		{[]string{filepath.Join(bad, "missing")}, 1},
	} {
		var o, e bytes.Buffer
		if code := run(tc.args, &o, &e); code != tc.code || e.Len() == 0 {
			t.Errorf("%v: code %d want %d, stderr %q", tc.args, code, tc.code, e.String())
		}
	}
}
