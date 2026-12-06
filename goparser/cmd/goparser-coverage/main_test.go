package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractUpstreamShortCorpus(t *testing.T) {
	path := writeTestFile(t, "short_test.go", "package parser\n\nvar valids = []string{\n\t\"package p\\n\",\n\t`package q\n`,\n}\n\nvar invalids = []string{\n\t\"package\\n\",\n}\n")
	valids, invalids, err := extractUpstreamShortCorpus(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(valids, []string{"package p\n", "package q\n"}) {
		t.Fatalf("valids = %#v", valids)
	}
	if !reflect.DeepEqual(invalids, []string{"package\n"}) {
		t.Fatalf("invalids = %#v", invalids)
	}
}

func TestExtractParseDepthCases(t *testing.T) {
	path := writeTestFile(t, "parser_test.go", `package parser

var parseDepthTests = []struct {
	name string
	format string
}{
	{name: "array", format: "package main; var x «[1]»int"},
	{name: "block", format: "package main; func main() { «{«»}» }"},
}
`)
	cases, err := extractParseDepthCases(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []depthCase{
		{Name: "array", Format: "package main; var x «[1]»int"},
		{Name: "block", Format: "package main; func main() { «{«»}» }"},
	}
	if !reflect.DeepEqual(cases, want) {
		t.Fatalf("cases = %#v, want %#v", cases, want)
	}
}

func TestExtractRunParserDepthFormatsUsesFormatArgument(t *testing.T) {
	path := writeTestFile(t, "oracle_test.go", `package parser

import "testing"

func TestDepth(t *testing.T) {
	runParserDepthOracle(t, "package main; var x «[1]»int", 1, 2)
}
`)
	formats, err := extractRunParserDepthFormats(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"package main; var x «[1]»int"}
	if !reflect.DeepEqual(formats, want) {
		t.Fatalf("formats = %#v, want %#v", formats, want)
	}
}

func TestExtractErrorCorpusNames(t *testing.T) {
	path := writeTestFile(t, "corpus_test.go", `package parser

import "testing"

func TestParserOracleUpstreamErrorCorpus(t *testing.T) {
	names := []string{
		"commas.src",
		"issue11377.src",
	}
	_ = names
}
`)
	names, err := extractErrorCorpusNames(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"commas.src", "issue11377.src"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %#v, want %#v", names, want)
	}
}

func TestMultisetDiff(t *testing.T) {
	missing, extra := multisetDiff(
		[]string{"a", "b", "b", "c"},
		[]string{"b", "c", "d"},
	)
	if !reflect.DeepEqual(missing, []string{"a", "b"}) {
		t.Fatalf("missing = %#v", missing)
	}
	if !reflect.DeepEqual(extra, []string{"d"}) {
		t.Fatalf("extra = %#v", extra)
	}
}

func TestWriteMarkdownIncludesTotal(t *testing.T) {
	report := Report{
		GoVersion: "go-test",
		GOROOT:    "/goroot",
		Categories: []Category{{
			Title: "corpus",
			Rule:  "rule",
			Total: 2,
			Exact: 1,
		}},
		Totals: Totals{Upstream: 2, Exact: 1},
	}
	var out strings.Builder
	if err := writeMarkdown(&out, report); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "| corpus | 2 | 1 | 0 | 0 | 0 | rule |") {
		t.Fatalf("markdown missing category row:\n%s", text)
	}
	if !strings.Contains(text, "| **total** | **2** | **1** | **0** |") {
		t.Fatalf("markdown missing total row:\n%s", text)
	}
}
