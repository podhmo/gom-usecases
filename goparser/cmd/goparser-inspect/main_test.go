package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanOccurrences(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.gom")
	source := `package main

type ParserState = { x: Int }
// ParserState in a comment is not a candidate
fn use (p: ParserState) -> Unit = {
  let text = "ParserState in a string is scanned as a lexical candidate"
  ignore text
  ignore ParserState
  ()
}
/* ParserState in a block comment is not a candidate */
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := scanOccurrences(path, "ParserState")
	if err != nil {
		t.Fatal(err)
	}
	want := []occurrence{
		{File: filepath.ToSlash(path), Line: 3, Col: 6},
		{File: filepath.ToSlash(path), Line: 5, Col: 12},
		{File: filepath.ToSlash(path), Line: 6, Col: 15},
		{File: filepath.ToSlash(path), Line: 8, Col: 10},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("occurrences = %#v, want %#v", got, want)
	}
}

func TestScanOccurrencesCountsColumnsAsUnicodeCodePoints(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.gom")
	source := "package main\nlet あ = ParserState\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := scanOccurrences(path, "ParserState")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Line != 2 || got[0].Col != 9 {
		t.Fatalf("occurrences = %#v, want line 2 col 9", got)
	}
}

func TestScanOccurrencesRequiresIdentifierBoundary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.gom")
	source := "package main\nlet NotParserState = 1\nlet ParserState = 2\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := scanOccurrences(path, "ParserState")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Line != 3 || got[0].Col != 5 {
		t.Fatalf("occurrences = %#v", got)
	}
}

func TestMatchedResultsFiltersSemanticSymbol(t *testing.T) {
	root := t.TempDir()
	def := span{
		File:  filepath.Join(root, "parser", "parser.gom"),
		Start: position{Line: 50, Col: 1},
		End:   position{Line: 70, Col: 2},
	}
	results := []result{
		{Inspect: inspectOutput{Found: true, CompileOK: true, Symbol: inspectSymbol{Name: "ParserState", Kind: "type", Definition: def}}},
		{Inspect: inspectOutput{Found: true, CompileOK: true, Symbol: inspectSymbol{Name: "Other", Kind: "type", Definition: def}}},
		{Inspect: inspectOutput{Found: false, CompileOK: true}},
	}
	got, failures := matchedResults(root, "ParserState", results)
	if failures != 0 {
		t.Fatalf("failures = %d", failures)
	}
	if len(got) != 1 {
		t.Fatalf("matched len = %d", len(got))
	}
	if got[0].Inspect.Symbol.Definition.File != "parser/parser.gom" {
		t.Fatalf("definition file = %q", got[0].Inspect.Symbol.Definition.File)
	}
}

func TestDefinitionResultsDedupesAndCountsHits(t *testing.T) {
	def := span{File: "parser/parser.gom", Start: position{Line: 50, Col: 1}, End: position{Line: 70, Col: 2}}
	matched := []result{
		{Inspect: inspectOutput{Type: "ParserState", Symbol: inspectSymbol{Name: "ParserState", Kind: "type", Definition: def}}},
		{Inspect: inspectOutput{Type: "ParserState", Symbol: inspectSymbol{Name: "ParserState", Kind: "type", Definition: def}}},
	}
	got := definitionResults(matched)
	if len(got) != 1 {
		t.Fatalf("definitions len = %d", len(got))
	}
	if got[0].Hits != 2 || got[0].Name != "ParserState" || got[0].Kind != "type" {
		t.Fatalf("definition = %#v", got[0])
	}
}

func TestInspectAllBatchesByPackageUnitAndPreservesOrder(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "invocations")
	fake := filepath.Join(dir, "fake-gom")
	script := `#!/usr/bin/env python3
import json
import os
import sys

with open(os.environ["INSPECT_FAKE_LOG"], "a") as log:
    log.write("batch\n")
locs = []
for i, arg in enumerate(sys.argv):
    if arg == "--loc" and i + 1 < len(sys.argv):
        locs.append(sys.argv[i + 1])
for loc in locs:
    file = loc.rsplit(":", 2)[0]
    print(json.dumps({
        "command": "peek-def",
        "found": True,
        "compile_ok": True,
        "type": file,
        "span": {"file": file, "start": {"line": 1, "col": 1}, "end": {"line": 1, "col": 2}},
        "symbol": {"name": "X", "kind": "func", "definition": {"file": file, "start": {"line": 1, "col": 1}, "end": {"line": 1, "col": 2}}},
    }))
`
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("INSPECT_FAKE_LOG", log)
	occurrences := []occurrence{
		{File: "a/one.gom", Line: 1, Col: 1},
		{File: "b/two.gom", Line: 2, Col: 1},
		{File: "a/helper.gom", Line: 3, Col: 1},
	}
	got := inspectAll(context.Background(), fake, dir, occurrences, 2)
	if len(got) != len(occurrences) {
		t.Fatalf("results len = %d", len(got))
	}
	for i, res := range got {
		if res.Err != "" || res.Inspect.Type != occurrences[i].File {
			t.Fatalf("result %d = %#v, want type %q", i, res, occurrences[i].File)
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "batch\nbatch\n" {
		t.Fatalf("batch invocations = %q", data)
	}
}
