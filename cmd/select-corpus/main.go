// Command select-corpus writes a seeded, reproducible sample from a directory of JSON books.
package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/cli"
	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/corpus"
	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

const (
	name  = "select-corpus"
	usage = "go run ./cmd/select-corpus <booksDir> [seed] [nBooks] [nChapters] [nSegs] [out.json]"
)

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "" {
		return cli.Usage(stderr, name, usage, nil)
	}
	a := []string{"", "42", "15", "3", "2", "corpus-sample.json"}
	copy(a, args)
	seed, err := strconv.ParseFloat(a[1], 64)
	if err != nil || math.IsNaN(seed) || math.IsInf(seed, 0) {
		return cli.Usage(stderr, name, usage, fmt.Errorf("seed %q is not a finite number", a[1]))
	}
	var sizes [3]int
	for i, what := range []string{"nBooks", "nChapters", "nSegs"} {
		n, err := strconv.Atoi(a[2+i])
		if err != nil || n < 0 {
			return cli.Usage(stderr, name, usage, fmt.Errorf("%s %q is not a non-negative integer", what, a[2+i]))
		}
		sizes[i] = n
	}
	entries, err := os.ReadDir(a[0])
	if err != nil {
		return cli.Fail(stderr, name, err)
	}
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			files = append(files, e.Name())
		}
	}
	js.Sort(files)
	var books []any
	for _, f := range files {
		path := filepath.Join(a[0], f)
		b, err := os.ReadFile(path)
		if err != nil {
			return cli.Fail(stderr, name, err)
		}
		v, err := js.Parse(b)
		if err != nil {
			return cli.Fail(stderr, name, fmt.Errorf("%s: %w", path, err))
		}
		books = append(books, v)
	}
	sample, err := corpus.SelectCorpus(books, corpus.Options{Seed: seed, Books: sizes[0], Chapters: sizes[1], Segments: sizes[2]}, stdout)
	if err != nil {
		return cli.Fail(stderr, name, err)
	}
	if err := os.WriteFile(a[5], []byte(js.Stringify(sample, "  ")), 0o644); err != nil {
		return cli.Fail(stderr, name, err)
	}
	units := 0
	for _, b := range sample.Get("books").([]any) {
		units += len(b.(*js.Object).Get("units").([]any))
	}
	if _, err := fmt.Fprintf(stdout, "selected %s books, %d segments -> %s\n", js.String(sample.Get("n_books")), units, a[5]); err != nil {
		return cli.Fail(stderr, name, err)
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
