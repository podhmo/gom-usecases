package upstreamcorpus

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeParserTest(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parser_test.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRegressionInputsDirectRangeStringSlice(t *testing.T) {
	path := writeParserTest(t, `package parser

func TestIncompleteSelection(t *testing.T) {
	for _, src := range []string{
		"package p; var _ = fmt.",
		"package p; var _ = fmt.\ntype X int",
	} {
		_ = src
	}
}
`)
	got, err := RegressionInputs(path, "TestIncompleteSelection")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"package p; var _ = fmt.", "package p; var _ = fmt.\ntype X int"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestRegressionInputsAssignedStringSlice(t *testing.T) {
	path := writeParserTest(t, `package parser

func TestRangePos(t *testing.T) {
	testcases := []string{
		"package p; func _() { for range x {} }",
	}
	for _, src := range testcases {
		_ = src
	}
}
`)
	got, err := RegressionInputs(path, "TestRangePos")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"package p; func _() { for range x {} }"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestRegressionInputsEmptyStringKeyedField(t *testing.T) {
	path := writeParserTest(t, `package parser

func TestEmptyFileHasValidStartEnd(t *testing.T) {
	for _, test := range []struct {
		src string
		want string
	}{
		{src: "", want: "0 1 1"},
		{src: "package ", want: "0 1 9"},
	} {
		_ = test
	}
}
`)
	got, err := RegressionInputs(path, "TestEmptyFileHasValidStartEnd")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "package "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestRegressionInputsMissingTest(t *testing.T) {
	path := writeParserTest(t, "package parser\n")
	if _, err := RegressionInputs(path, "TestMissing"); err == nil {
		t.Fatal("expected an error")
	}
}
