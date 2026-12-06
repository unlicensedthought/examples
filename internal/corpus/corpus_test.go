package corpus

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

const (
	toc = "Chapter I. The Harbour Chapter II. The Salt Road " +
		"Chapter III. The Lamp Keeper Chapter IV. Who Kept the Light " +
		"Chapter V. The Toil of Net and Line Chapter VI. For the Love of a Boat " +
		"Chapter VII. The Sounding of the Bell"
	proseA = "I am sorry, exceedingly sorry, said the keeper, in a tone of surprise " +
		"and sudden feeling, that you were ever told of what may, in a poor light, " +
		"have given you some uneasiness."
	proseB = "The lamp-keeper (for so it will be convenient to speak of him) " +
		"was mending a net for us. His pale grey eyes shone and twinkled, " +
		"and his weathered face was flushed and animated."
)

func TestIsNonProse(t *testing.T) {
	for text, want := range map[string]bool{toc: true, proseA: false, proseB: false, "The Lantern at Low Tide By Anna Marsh": true, "": true} {
		if IsNonProse(text) != want {
			t.Errorf("IsNonProse(%.40q) != %v", text, want)
		}
	}
}

func TestIsNonProseMatchesNodeGolden(t *testing.T) {
	b, err := os.ReadFile("../../testdata/golden/nonprose.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := js.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, row := range v.([]any) {
		r := row.([]any)
		if IsNonProse(r[0].(string)) != r[1].(bool) && bad < 10 {
			bad++
			t.Errorf("IsNonProse(%q) != %v", r[0], r[1])
		}
	}
}

func mustParse(t *testing.T, s string) any {
	t.Helper()
	v, err := js.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func edgeBook(t *testing.T, chapter string, edged int) any {
	var segs, edges []string
	for i := 0; i < 4; i++ {
		segs = append(segs, fmt.Sprintf(`{"id":"%s-%d","parent_chapter":"%s","text":"The old keeper warned the traveller about segment %d with grave urgency. Within the tower walls the lamp lies cold, waiting for a careless hand to light it again. Do not let curiosity lead you up the stair after dark."}`, chapter, i, chapter, i))
	}
	for i := 0; i < edged; i++ {
		edges = append(edges, fmt.Sprintf(`{"setup_segment_id":"%s-%d","payoff_segment_id":"ch9-%d","kind":"setup_payoff","confidence":0.9}`, chapter, i, i))
	}
	return mustParse(t, `{"metadata":{"title":"T","book_id":"t"},"segments":[`+strings.Join(segs, ",")+`],"causal_edges":[`+strings.Join(edges, ",")+`]}`)
}

func pick(t *testing.T, book any, seed uint32) []*js.Object {
	t.Helper()
	units, err := PickChaptersAndSegments(book, Mulberry32(seed), 1, 2, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestEdgeBearingSegmentsPreferred(t *testing.T) {
	for _, seed := range []uint32{42, 123, 7} {
		units := pick(t, edgeBook(t, "ch1", 2), seed)
		if len(units) != 2 {
			t.Fatalf("units %d", len(units))
		}
		for _, u := range units {
			id, edges := u.Get("segment_id").(string), u.Get("edge_set").([]any)
			if (id != "ch1-0" && id != "ch1-1") || len(edges) != 1 {
				t.Errorf("seed %d: picked %s with %d edges", seed, id, len(edges))
			}
		}
	}
}

func TestFallbackWhenTooFewEdges(t *testing.T) {
	if n := len(pick(t, edgeBook(t, "ch2", 1), 42)); n != 2 {
		t.Errorf("units %d", n)
	}
}

func books(t *testing.T, titles ...string) []any {
	var out []any
	for _, title := range titles {
		chapters := 6
		if title == "Tiny" {
			chapters = 1
		}
		var segs []string
		for c := 0; c < chapters; c++ {
			for i := 0; i < 6; i++ {
				segs = append(segs, fmt.Sprintf(`{"id":"%s-c%d-%d","parent_chapter":"c%d","text":"In chapter %d of %s, the keeper walked the cliff path at dusk, counted the boats coming in, and wrote each one into the log by lamplight. Segment %d ended when the wind turned and the tide began to run against the harbour wall."}`, title, c, i, c, c, title, i))
			}
		}
		out = append(out, mustParse(t, `{"metadata":{"title":"`+title+`","book_id":"`+title+`"},"segments":[`+strings.Join(segs, ",")+`],"causal_edges":[]}`))
	}
	return out
}

func sel(t *testing.T, b []any, o Options) *js.Object {
	t.Helper()
	var log bytes.Buffer
	s, err := SelectCorpus(b, o, &log)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSelectionIsSeeded(t *testing.T) {
	b := books(t, "A", "B", "C", "D")
	o := Options{Seed: 42, Books: 3, Chapters: 2, Segments: 2}
	a := js.Stringify(sel(t, b, o), "")
	if a != js.Stringify(sel(t, b, o), "") {
		t.Error("same seed differs")
	}
	o.Seed = 43
	if a == js.Stringify(sel(t, b, o), "") {
		t.Error("other seed is identical")
	}
}

func TestDedupAndTinyBooksSkipped(t *testing.T) {
	s := sel(t, books(t, "A", "B", "C", "D", "A", "Tiny"), Options{Seed: 1, Books: 10, Chapters: 2, Segments: 2})
	if s.Get("n_books").(float64) != 4 {
		t.Errorf("n_books %v", s.Get("n_books"))
	}
}

func TestUnitsPerBook(t *testing.T) {
	s := sel(t, books(t, "A", "B", "C", "D"), Options{Seed: 5, Books: 2, Chapters: 3, Segments: 2})
	for _, b := range s.Get("books").([]any) {
		if n := len(b.(*js.Object).Get("units").([]any)); n != 6 {
			t.Errorf("units %d", n)
		}
	}
}
