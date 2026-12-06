// Package cli is the shared error shape of the commands.
package cli

import (
	"fmt"
	"io"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

// Fail writes one structured error line and returns the exit code.
func Fail(w io.Writer, cmd string, err error) int {
	o := js.NewObject()
	o.Set("level", "error")
	o.Set("cmd", cmd)
	o.Set("error", err.Error())
	fmt.Fprintln(w, js.Stringify(o, ""))
	return 1
}

// Usage writes the usage line, with the reason when there is one, and returns exit code 2.
func Usage(w io.Writer, cmd, usage string, err error) int {
	if err != nil {
		Fail(w, cmd, err)
	}
	fmt.Fprintln(w, "usage: "+usage)
	return 2
}
