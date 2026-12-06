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
	// cmp.Diff is expensive and reflect.DeepEqual is recursive on deeply nested
	// equal ASTs even when they report no diff.
	if deepEqual(want, got) {
		return ""
	}
	return clampDiff(cmp.Diff(want, got, astOptions))
}

type valuePair struct {
	a, b reflect.Value
}

var objectType = reflect.TypeOf((*ast.Object)(nil))
var scopeType = reflect.TypeOf((*ast.Scope)(nil))

func unwrapInterfaces(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Interface && !v.IsNil() {
		v = v.Elem()
	}
	return v
}

func deepEqual(want, got any) bool {
	stack := []valuePair{{reflect.ValueOf(want), reflect.ValueOf(got)}}
	for len(stack) > 0 {
		pair := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		a, b := pair.a, pair.b
		if !a.IsValid() || !b.IsValid() {
			if a.IsValid() != b.IsValid() {
				return false
			}
			continue
		}
		a = unwrapInterfaces(a)
		b = unwrapInterfaces(b)
		if a.Kind() == reflect.Interface || b.Kind() == reflect.Interface {
			if a.Kind() != b.Kind() || a.IsNil() != b.IsNil() {
				return false
			}
			continue
		}
		if a.Type() != b.Type() {
			return false
		}
		if a.Type() == objectType || a.Type() == scopeType {
			continue
		}
		switch a.Kind() {
		case reflect.Pointer:
			if a.IsNil() != b.IsNil() {
				return false
			}
			if !a.IsNil() {
				stack = append(stack, valuePair{a.Elem(), b.Elem()})
			}
		case reflect.Struct:
			for i := 0; i < a.NumField(); i++ {
				fieldType := a.Type().Field(i).Type
				if fieldType == objectType || fieldType == scopeType {
					continue
				}
				stack = append(stack, valuePair{a.Field(i), b.Field(i)})
			}
		case reflect.Slice:
			if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
				return false
			}
			for i := 0; i < a.Len(); i++ {
				stack = append(stack, valuePair{a.Index(i), b.Index(i)})
			}
		case reflect.Array:
			for i := 0; i < a.Len(); i++ {
				stack = append(stack, valuePair{a.Index(i), b.Index(i)})
			}
		case reflect.String:
			if a.String() != b.String() {
				return false
			}
		case reflect.Bool:
			if a.Bool() != b.Bool() {
				return false
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if a.Int() != b.Int() {
				return false
			}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			if a.Uint() != b.Uint() {
				return false
			}
		default:
			if !reflect.DeepEqual(a.Interface(), b.Interface()) {
				return false
			}
		}
	}
	return true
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
