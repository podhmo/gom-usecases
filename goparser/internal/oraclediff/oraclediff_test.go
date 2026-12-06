package oraclediff

import (
	"go/ast"
	stdparser "go/parser"
	"go/token"
	"strings"
	"testing"
)

func parseExpr(t *testing.T, src string) any {
	t.Helper()
	expr, err := stdparser.ParseExpr(src)
	if err != nil {
		t.Fatal(err)
	}
	return expr
}

func TestDiffShowsFieldChange(t *testing.T) {
	diff := Diff(parseExpr(t, "1"), parseExpr(t, "2"))
	if diff == "" {
		t.Fatalf("expected diff")
	}
	if !strings.Contains(diff, "Value:") || !strings.Contains(diff, `"1"`) || !strings.Contains(diff, `"2"`) {
		t.Fatalf("diff does not identify changed literal field:\n%s", diff)
	}
	if strings.Contains(diff, "0x") {
		t.Fatalf("diff contains pointer-address noise:\n%s", diff)
	}
}

func TestErrorStringsNil(t *testing.T) {
	if got := ErrorStrings(nil); got != nil {
		t.Fatalf("ErrorStrings(nil) = %#v, want nil", got)
	}
}

func deepParenExpr(depth int, value string) ast.Expr {
	var x ast.Expr = &ast.BasicLit{ValuePos: token.Pos(1), Kind: token.INT, Value: value}
	for i := 0; i < depth; i++ {
		x = &ast.ParenExpr{Lparen: token.Pos(i + 2), X: x, Rparen: token.Pos(i + 3)}
	}
	return x
}

func TestDiffDeepEqualASTIsIterative(t *testing.T) {
	deep := func() ast.Expr {
		return deepParenExpr(100000, "1")
	}
	if diff := Diff(deep(), deep()); diff != "" {
		t.Fatalf("deep equal AST produced diff:\n%s", diff)
	}
}

func TestDiffDeepMismatchUsesBoundedFallback(t *testing.T) {
	diff := Diff(deepParenExpr(100000, "1"), deepParenExpr(100000, "2"))
	if diff == "" {
		t.Fatalf("expected diff")
	}
	if !strings.Contains(diff, "diff unavailable") || !strings.Contains(diff, "exceeds safe cmp diff depth") {
		t.Fatalf("deep mismatch did not use bounded fallback:\n%s", diff)
	}
	if !strings.Contains(diff, "first mismatch at") || !strings.Contains(diff, `"1" != "2"`) {
		t.Fatalf("fallback does not identify the first mismatch:\n%s", diff)
	}
	if len(diff) > 2000 {
		t.Fatalf("fallback diff is too large: %d bytes", len(diff))
	}
}

func TestDiffDistinguishesNilAndEmptySlices(t *testing.T) {
	if diff := Diff([]int(nil), []int{}); diff == "" {
		t.Fatalf("nil and empty slices must remain distinct")
	}
}

func TestDiffIsBounded(t *testing.T) {
	left := make([]int, 2000)
	right := make([]int, 2000)
	for i := range right {
		right[i] = i + 1
	}
	diff := Diff(left, right)
	if diff == "" {
		t.Fatalf("expected diff")
	}
	if len(diff) > 9000 {
		t.Fatalf("diff is unbounded: %d bytes", len(diff))
	}
	if !strings.Contains(diff, "diff truncated") {
		t.Fatalf("large diff lacks truncation marker")
	}
}
