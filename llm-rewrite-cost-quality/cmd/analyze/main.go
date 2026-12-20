// Command analyze prints the cost-vs-quality report for a run directory.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/analyze"
	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/cli"
)

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "" {
		return cli.Usage(stderr, "analyze", "go run ./cmd/analyze <runDir>", nil)
	}
	r, err := analyze.LoadRun(args[0])
	if err != nil {
		return cli.Fail(stderr, "analyze", err)
	}
	a, err := analyze.Analyze(r)
	if err != nil {
		return cli.Fail(stderr, "analyze", err)
	}
	if _, err := fmt.Fprintln(stdout, analyze.Render(a)); err != nil {
		return cli.Fail(stderr, "analyze", err)
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
