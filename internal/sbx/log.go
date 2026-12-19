package sbx

import (
	"context"
	"io"
	"strings"
)

type logKey struct{}

// WithLog returns a context whose sbx commands that change or build something (`create`, `rm`,
// and `kit inspect`, which may build a local kit) copy their output to w as they run, after a
// line with the command itself ("$ sbx create ..."). Their stderr is copied, and their stdout
// too unless it is --json. The queries (`ls`, `inspect`, `template ls`) are not logged. w must
// be safe for two streams writing at once.
func WithLog(ctx context.Context, w io.Writer) context.Context {
	return context.WithValue(ctx, logKey{}, w)
}

// LogOf is the writer WithLog set on ctx, or nil.
func LogOf(ctx context.Context) io.Writer {
	w, _ := ctx.Value(logKey{}).(io.Writer)
	return w
}

// commandLine is the "$ sbx ..." line a logged command starts with.
func commandLine(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		q[i] = a
	}
	return "$ sbx " + strings.Join(q, " ") + "\n"
}
