package main

import "testing"

func TestCompareSourceMatch(t *testing.T) {
	astDiff, errorDiff, err := compareSource("package p\nvar x = 1\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if astDiff != "" || errorDiff != "" {
		t.Fatalf("unexpected diffs:\nAST:\n%s\nerrors:\n%s", astDiff, errorDiff)
	}
}

func TestCompareSourceRecoveredErrorMatch(t *testing.T) {
	astDiff, errorDiff, err := compareSource("package p\nvar x = \n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if astDiff != "" || errorDiff != "" {
		t.Fatalf("unexpected diffs:\nAST:\n%s\nerrors:\n%s", astDiff, errorDiff)
	}
}

func TestParseMode(t *testing.T) {
	got, err := parseMode("parse-comments,declaration-errors,all-errors")
	if err != nil {
		t.Fatal(err)
	}
	if got != 4|16|32 {
		t.Fatalf("mode = %d, want %d", got, 4|16|32)
	}
	if _, err := parseMode("unknown"); err == nil {
		t.Fatalf("expected unknown mode error")
	}
}
