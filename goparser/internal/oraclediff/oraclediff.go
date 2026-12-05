// Package oraclediff formats structural differences between Go oracle syntax trees.
package oraclediff

import (
	"fmt"
	"go/ast"
	"go/scanner"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

var astOptions = cmp.Options{
	// Object-resolution compatibility is intentionally outside the goparser
	// syntax-tree experiment. Keep those graph-shaped fields out of diffs even
	// when an oracle input accidentally carries them.
	cmpopts.IgnoreTypes((*ast.Object)(nil), (*ast.Scope)(nil)),
}

// Diff returns a compact diff of want against got. Removed oracle lines are
// prefixed with '-' and gom-produced lines with '+'.
func Diff(want, got any) string {
	return cmp.Diff(want, got, astOptions)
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
