package js

import (
	"os"
	"testing"
)

func load(t *testing.T, name string) []any {
	t.Helper()
	b, err := os.ReadFile("../../testdata/golden/" + name)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return v.([]any)
}

func TestNumberFormattingMatchesNodeGolden(t *testing.T) {
	bad := 0
	for _, row := range load(t, "numbers.json") {
		r := row.([]any)
		x := r[0].(float64)
		got := []string{ToFixed(x, 0), ToFixed(x, 2), ToFixed(x, 5), NumberString(Round(x)), Stringify(x, "")}
		for i, g := range got {
			if g != r[i+1].(string) && bad < 10 {
				bad++
				t.Errorf("x=%v column %d: got %q want %q", x, i, g, r[i+1])
			}
		}
	}
}

func TestLocaleCompareMatchesNodeGolden(t *testing.T) {
	bad := 0
	for _, row := range load(t, "collation.json") {
		r := row.([]any)
		a, b := r[0].(string), r[1].(string)
		got := LocaleCompare(a, b)
		if float64(got) != r[2].(float64) && bad < 15 {
			bad++
			t.Errorf("LocaleCompare(%q, %q) = %d want %v", a, b, got, r[2])
		}
	}
}

func TestStringifyMatchesJSONStringify(t *testing.T) {
	v, err := Parse([]byte(`{"b":"<&> \t\b\u0001","2":1e21,"1":1e-7,"a":[],"o":{},"z":-0,"b2":[null,true,1.5],"a":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"1\":1e-7,\"2\":1e+21,\"b\":\"<&> \\t\\b\\u0001\",\"a\":[],\"o\":{},\"z\":0,\"b2\":[null,true,1.5]}"
	if got := Stringify(v, ""); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	w, _ := Parse([]byte(`{"a":[1,{"b":[]}],"c":{}}`))
	want = "{\n  \"a\": [\n    1,\n    {\n      \"b\": []\n    }\n  ],\n  \"c\": {}\n}"
	if got := Stringify(w, "  "); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	for _, in := range []string{``, `{"a":1,}`, `{} {}`, `"\ud800"`, "\"\xff\"", `1e400`} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%q) succeeded", in)
		}
	}
}
