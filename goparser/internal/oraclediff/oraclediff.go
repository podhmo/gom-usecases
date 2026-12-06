// Package oraclediff formats structural differences between Go oracle syntax trees.
package oraclediff

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"reflect"
	"strings"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

var astOptions = cmp.Options{
	// Object-resolution compatibility is intentionally outside the goparser
	// syntax-tree experiment. Keep those graph-shaped fields out of diffs even
	// when an oracle input accidentally carries them.
	cmpopts.IgnoreTypes((*ast.Object)(nil), (*ast.Scope)(nil)),
}

const (
	maxDiffBytes = 8192
	maxDiffLines = 120
)

// Diff returns a compact diff of want against got. Removed oracle lines are
// prefixed with '-' and gom-produced lines with '+'. The output is bounded so
// a large recovery mismatch does not flood test logs or an agent's context.
func Diff(want, got any) string {
	// cmp.Diff is expensive on deeply nested equal ASTs even when it reports no diff.
	if reflect.DeepEqual(want, got) {
		return ""
	}
	return clampDiff(cmp.Diff(want, got, astOptions))
}

func clampDiff(diff string) string {
	if diff == "" {
		return ""
	}
	lines := strings.Split(diff, "\n")
	if len(diff) <= maxDiffBytes && len(lines) <= maxDiffLines {
		return diff
	}
	kept := make([]string, 0, maxDiffLines)
	size := 0
	for _, line := range lines {
		lineSize := len(line) + 1
		if len(kept) == maxDiffLines || size+lineSize > maxDiffBytes {
			break
		}
		kept = append(kept, line)
		size += lineSize
	}
	trailer := fmt.Sprintf("... diff truncated: showing %d/%d lines, %d/%d bytes ...", len(kept), len(lines), size, len(diff))
	return strings.Join(append(kept, trailer), "\n")
}

// ErrorStrings flattens a go/parser error into the same line-oriented shape
// used by goparser oracle tests.
func ErrorStrings(err error) []string {
	if err == nil {
		return nil
	}
	list, ok := err.(scanner.ErrorList)
	if !ok {
		return []string{err.Error()}
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = fmt.Sprintf("%d:%d: %s", item.Pos.Line, item.Pos.Column, item.Msg)
	}
	return out
}
