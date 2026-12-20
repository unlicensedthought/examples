// Package corpus makes a seeded, reproducible sample of books, chapters and segments.
//
// A book is { metadata: { title }, segments: [{ id, text, parent_chapter }],
// causal_edges: [{ setup_segment_id, payoff_segment_id, ... }] }.
package corpus

import (
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

// Mulberry32 is the seeded generator selection and the synthetic fixture share.
func Mulberry32(a uint32) func() float64 {
	return func() float64 {
		a += 0x6d2b79f5
		t := (a ^ (a >> 15)) * (1 | a)
		t = (t + (t^(t>>7))*(61|t)) ^ t
		return float64(t^(t>>14)) / 4294967296
	}
}

// ToSeed folds a number into the generator's 32-bit state (ECMAScript ToInt32).
func ToSeed(x float64) uint32 {
	return uint32(int64(math.Mod(math.Trunc(x), 4294967296)))
}

func shuffle[T any](a []T, rnd func() float64) []T {
	out := slices.Clone(a)
	for i := len(out) - 1; i > 0; i-- {
		j := int(math.Floor(rnd() * float64(i+1)))
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func objects(v any, what string) ([]*js.Object, error) {
	if !js.Truthy(v) {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an array", what)
	}
	out := make([]*js.Object, len(list))
	for i, e := range list {
		if out[i], ok = e.(*js.Object); !ok {
			return nil, fmt.Errorf("%s[%d] is not an object", what, i)
		}
	}
	return out, nil
}

func prop(v any, k string) any {
	o, _ := v.(*js.Object)
	return o.Get(k)
}

type chapter struct {
	id       any
	segments []*js.Object
}

// PickChaptersAndSegments samples up to nChapters chapters and nSegs segments in each,
// preferring segments that anchor causal edges. Dropped non-prose segments are reported on log.
func PickChaptersAndSegments(book any, rnd func() float64, nChapters, nSegs int, log io.Writer) ([]*js.Object, error) {
	segs, err := objects(prop(book, "segments"), "segments")
	if err != nil {
		return nil, err
	}
	edges, err := objects(prop(book, "causal_edges"), "causal_edges")
	if err != nil {
		return nil, err
	}
	bearing := map[string]bool{}
	for _, e := range edges {
		for _, k := range []string{"setup_segment_id", "payoff_segment_id"} {
			if v := e.Get(k); js.Truthy(v) {
				bearing[js.Key(v)] = true
			}
		}
	}
	var order []*chapter
	byChapter := map[string]*chapter{}
	for _, s := range segs {
		id := js.Coalesce(s.Get("parent_chapter"), s.Get("chapter"), "c?")
		c := byChapter[js.Key(id)]
		if c == nil {
			c = &chapter{id: id}
			byChapter[js.Key(id)] = c
			order = append(order, c)
		}
		text := s.Get("text")
		if !js.Truthy(text) {
			continue
		}
		str, ok := text.(string)
		if !ok {
			return nil, fmt.Errorf("segment %s: text is not a string", js.String(s.Get("id")))
		}
		if n := js.Len(str); n >= 180 && n <= 900 {
			c.segments = append(c.segments, s)
		}
	}
	var eligible []*chapter
	for _, c := range order {
		if len(c.segments) >= nSegs {
			eligible = append(eligible, c)
		}
	}
	chosen := shuffle(eligible, rnd)
	chosen = chosen[:min(nChapters, len(chosen))]
	out := []*js.Object{}
	dropped := 0
	for _, c := range chosen {
		var prose, anchored []*js.Object
		for _, s := range c.segments {
			if IsNonProse(s.Get("text").(string)) {
				dropped++
				continue
			}
			prose = append(prose, s)
			if bearing[js.Key(s.Get("id"))] {
				anchored = append(anchored, s)
			}
		}
		pool := prose
		if len(anchored) >= nSegs {
			pool = anchored
		}
		picks := shuffle(pool, rnd)
		for _, s := range picks[:min(nSegs, len(picks))] {
			id, text := s.Get("id"), s.Get("text").(string)
			set := []any{}
			for _, e := range edges {
				setup, payoff := e.Get("setup_segment_id"), e.Get("payoff_segment_id")
				if !js.StrictEqual(setup, id) && !js.StrictEqual(payoff, id) {
					continue
				}
				anchor := js.NewObject()
				va := e.Get("verbatim_anchor")
				anchor.Set("setup_quote", js.Coalesce(prop(va, "setup_quote"), e.Get("setup_quote"), ""))
				anchor.Set("payoff_quote", js.Coalesce(prop(va, "payoff_quote"), e.Get("payoff_quote"), ""))
				edge := js.NewObject()
				edge.Set("setup_segment_id", setup)
				edge.Set("payoff_segment_id", payoff)
				edge.Set("kind", js.Coalesce(e.Get("kind"), "setup_payoff"))
				edge.Set("confidence", js.Coalesce(e.Get("confidence"), 0.5))
				edge.Set("verbatim_anchor", anchor)
				set = append(set, edge)
			}
			u := js.NewObject()
			u.Set("chapter", js.String(c.id))
			u.Set("segment_id", id)
			u.Set("text", text)
			u.Set("char_len", float64(js.Len(text)))
			u.Set("edge_set", set)
			out = append(out, u)
		}
	}
	if dropped > 0 {
		if _, err := fmt.Fprintf(log, "  [filter] dropped %d non-prose segment(s) (TOC/front-matter)\n", dropped); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Options sizes a selection.
type Options struct {
	Seed                      float64
	Books, Chapters, Segments int
}

// SelectCorpus de-duplicates books by title, picks Books of them with the seeded generator,
// and samples each. The result marshals with js.Stringify.
func SelectCorpus(books []any, o Options, log io.Writer) (*js.Object, error) {
	if o.Books < 0 || o.Chapters < 0 || o.Segments < 0 {
		return nil, fmt.Errorf("selection sizes must not be negative: %+v", o)
	}
	rnd := Mulberry32(ToSeed(o.Seed))
	seen := map[string]bool{}
	var unique []*js.Object
	for i, b := range books {
		book, ok := b.(*js.Object)
		if !ok {
			return nil, fmt.Errorf("book %d is not an object", i)
		}
		segs, err := objects(book.Get("segments"), "segments")
		if err != nil {
			return nil, fmt.Errorf("book %d: %w", i, err)
		}
		if len(segs) < 30 {
			continue
		}
		k := js.Key(js.Coalesce(prop(book.Get("metadata"), "title"), book.Get("id")))
		if !seen[k] {
			seen[k] = true
			unique = append(unique, book)
		}
	}
	picked := shuffle(unique, rnd)
	picked = picked[:min(o.Books, len(picked))]
	list := []any{}
	for _, book := range picked {
		meta := book.Get("metadata")
		segs, _ := book.Get("segments").([]any)
		edges, err := objects(book.Get("causal_edges"), "causal_edges")
		if err != nil {
			return nil, err
		}
		units, err := PickChaptersAndSegments(book, rnd, o.Chapters, o.Segments, log)
		if err != nil {
			return nil, err
		}
		us := []any{}
		for _, u := range units {
			us = append(us, u)
		}
		e := js.NewObject()
		e.Set("book_id", js.Coalesce(prop(meta, "book_id"), book.Get("id")))
		e.Set("title", js.Coalesce(prop(meta, "title"), book.Get("id")))
		e.Set("total_segments", float64(len(segs)))
		e.Set("total_edges", float64(len(edges)))
		e.Set("units", us)
		list = append(list, e)
	}
	s := js.NewObject()
	s.Set("seed", o.Seed)
	s.Set("n_books", float64(len(picked)))
	s.Set("n_chapters", float64(o.Chapters))
	s.Set("n_segs_per_chapter", float64(o.Segments))
	s.Set("books", list)
	return s, nil
}
