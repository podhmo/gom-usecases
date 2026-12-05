package oraclediff

import (
	stdparser "go/parser"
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
