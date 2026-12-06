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
	// cmp's report formatter is recursive. Keep a conservative reflection-depth
	// limit so a deep mismatch cannot overflow the goroutine stack before clampDiff runs.
	maxCmpDiffDepth = 8192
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
	if depth := maxReflectDepth(want, got); depth > maxCmpDiffDepth {
		location := findFirstMismatch(want, got)
		if location.reason == "" {
			return fmt.Sprintf("diff unavailable: nested value depth %d exceeds safe cmp diff depth %d", depth, maxCmpDiffDepth)
		}
		return fmt.Sprintf("diff unavailable: nested value depth %d exceeds safe cmp diff depth %d; first mismatch at %s: %s", depth, maxCmpDiffDepth, location.path, location.reason)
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

type depthValue struct {
	value reflect.Value
	depth int
}

func maxReflectDepth(values ...any) int {
	stack := make([]depthValue, 0, len(values))
	for _, value := range values {
		stack = append(stack, depthValue{reflect.ValueOf(value), 0})
	}
	maxDepth := 0
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if item.depth > maxDepth {
			maxDepth = item.depth
		}
		v := unwrapInterfaces(item.value)
		if !v.IsValid() || v.Type() == objectType || v.Type() == scopeType {
			continue
		}
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				stack = append(stack, depthValue{v.Elem(), item.depth + 1})
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				fieldType := v.Type().Field(i).Type
				if fieldType == objectType || fieldType == scopeType {
					continue
				}
				stack = append(stack, depthValue{v.Field(i), item.depth + 1})
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				stack = append(stack, depthValue{v.Index(i), item.depth + 1})
			}
		}
	}
	return maxDepth
}

type diffPathNode struct {
	parent *diffPathNode
	label  string
}

type mismatchLocation struct {
	path   string
	reason string
}

type mismatchStep struct {
	a, b reflect.Value
	path *diffPathNode
}

func renderDiffPath(node *diffPathNode) string {
	const maxParts = 16
	var reversed []string
	for current := node; current != nil; current = current.parent {
		reversed = append(reversed, current.label)
	}
	parts := make([]string, 0, len(reversed))
	for i := len(reversed) - 1; i >= 0; i-- {
		parts = append(parts, reversed[i])
	}
	if len(parts) > maxParts {
		kept := append([]string{"$", "…"}, parts[len(parts)-(maxParts-2):]...)
		parts = kept
	}
	return strings.Join(parts, "")
}

func findFirstMismatch(want, got any) mismatchLocation {
	root := &diffPathNode{label: "$"}
	stack := []mismatchStep{{reflect.ValueOf(want), reflect.ValueOf(got), root}}
	for len(stack) > 0 {
		step := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		a, b := step.a, step.b

		mismatch := func(reason string) mismatchLocation {
			return mismatchLocation{path: renderDiffPath(step.path), reason: reason}
		}
		push := func(childA, childB reflect.Value, label string) {
			path := step.path
			if label != "" {
				path = &diffPathNode{parent: step.path, label: label}
			}
			stack = append(stack, mismatchStep{childA, childB, path})
		}

		if !a.IsValid() || !b.IsValid() {
			if a.IsValid() != b.IsValid() {
				return mismatch("one side is invalid")
			}
			continue
		}
		a = unwrapInterfaces(a)
		b = unwrapInterfaces(b)
		if a.Kind() == reflect.Interface || b.Kind() == reflect.Interface {
			if a.Kind() != b.Kind() || a.IsNil() != b.IsNil() {
				return mismatch("interface nilness differs")
			}
			continue
		}
		if a.Type() != b.Type() {
			return mismatch(fmt.Sprintf("type %s != %s", a.Type(), b.Type()))
		}
		if a.Type() == objectType || a.Type() == scopeType {
			continue
		}

		switch a.Kind() {
		case reflect.Pointer:
			if a.IsNil() != b.IsNil() {
				return mismatch(fmt.Sprintf("pointer nilness %t != %t", a.IsNil(), b.IsNil()))
			}
			if !a.IsNil() {
				push(a.Elem(), b.Elem(), "")
			}
		case reflect.Struct:
			for i := a.NumField() - 1; i >= 0; i-- {
				field := a.Type().Field(i)
				if field.Type == objectType || field.Type == scopeType {
					continue
				}
				push(a.Field(i), b.Field(i), "."+field.Name)
			}
		case reflect.Slice:
			if a.IsNil() != b.IsNil() {
				return mismatch(fmt.Sprintf("slice nilness %t != %t", a.IsNil(), b.IsNil()))
			}
			if a.Len() != b.Len() {
				return mismatch(fmt.Sprintf("slice length %d != %d", a.Len(), b.Len()))
			}
			for i := a.Len() - 1; i >= 0; i-- {
				push(a.Index(i), b.Index(i), fmt.Sprintf("[%d]", i))
			}
		case reflect.Array:
			for i := a.Len() - 1; i >= 0; i-- {
				push(a.Index(i), b.Index(i), fmt.Sprintf("[%d]", i))
			}
		case reflect.String:
			if a.String() != b.String() {
				return mismatch(fmt.Sprintf("string %s != %s", shortValue(a.String()), shortValue(b.String())))
			}
		case reflect.Bool:
			if a.Bool() != b.Bool() {
				return mismatch(fmt.Sprintf("bool %t != %t", a.Bool(), b.Bool()))
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if a.Int() != b.Int() {
				return mismatch(fmt.Sprintf("int %d != %d", a.Int(), b.Int()))
			}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			if a.Uint() != b.Uint() {
				return mismatch(fmt.Sprintf("uint %d != %d", a.Uint(), b.Uint()))
			}
		default:
			if !reflect.DeepEqual(a.Interface(), b.Interface()) {
				return mismatch("value differs")
			}
		}
	}
	return mismatchLocation{}
}

func shortValue(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= 80 {
		return fmt.Sprintf("%q", value)
	}
	return fmt.Sprintf("%q...", value[:77])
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
