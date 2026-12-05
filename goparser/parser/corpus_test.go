package parser

import (
	"fmt"
	stdast "go/ast"
	"go/build"
	stdparser "go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestParserOracleUpstreamErrorCorpus(t *testing.T) {
	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Skip("GOROOT is unavailable")
	}
	names := []string{
		"commas.src",
		"issue11377.src",
		"issue23434.src",
		"issue3106.src",
		"issue34946.src",
		"issue44504.src",
		"issue64534.src",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(goroot, "src", "go", "parser", "testdata", name)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			mode := int64(DeclarationErrors | AllErrors)
			got, gomErrs, err := parseGomFileMode(src, mode)
			if err != nil {
				t.Fatal(err)
			}
			want, stdErr := parseStdFileMode(src, mode)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("file mismatch:\ngot  %#v\nwant %#v", got, want)
			}
			if gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr); !reflect.DeepEqual(gotErrs, wantErrs) {
				t.Fatalf("error mismatch:\ngot  %q\nwant %q", gotErrs, wantErrs)
			}
		})
	}
}

func TestParserOracleUpstreamGo2Corpus(t *testing.T) {
	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Skip("GOROOT is unavailable")
	}
	dir := filepath.Join(goroot, "src", "go", "parser", "testdata")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go2") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			mode := int64(DeclarationErrors | AllErrors)
			got, gomErrs, err := parseGomFileMode(src, mode)
			if err != nil {
				t.Fatal(err)
			}
			want, stdErr := parseStdFileMode(src, mode)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("file mismatch:\ngot  %#v\nwant %#v", got, want)
			}
			if gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr); !reflect.DeepEqual(gotErrs, wantErrs) {
				t.Fatalf("error mismatch:\ngot  %q\nwant %q", gotErrs, wantErrs)
			}
		})
	}
}

func upstreamShortCorpus(t *testing.T) (valids []string, invalids []string) {
	t.Helper()
	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Skip("GOROOT is unavailable")
	}
	path := filepath.Join(goroot, "src", "go", "parser", "short_test.go")
	fset := token.NewFileSet()
	file, err := stdparser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*stdast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*stdast.ValueSpec)
			if !ok || len(valueSpec.Names) != 1 || len(valueSpec.Values) != 1 {
				continue
			}
			var target *[]string
			switch valueSpec.Names[0].Name {
			case "valids":
				target = &valids
			case "invalids":
				target = &invalids
			default:
				continue
			}
			list, ok := valueSpec.Values[0].(*stdast.CompositeLit)
			if !ok {
				t.Fatalf("upstream %s value is %T, want composite literal", valueSpec.Names[0].Name, valueSpec.Values[0])
			}
			for _, elt := range list.Elts {
				lit, ok := elt.(*stdast.BasicLit)
				if !ok {
					t.Fatalf("upstream %s element is %T, want string literal", valueSpec.Names[0].Name, elt)
				}
				src, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote upstream %s element: %v", valueSpec.Names[0].Name, err)
				}
				*target = append(*target, src)
			}
		}
	}
	if len(valids) == 0 || len(invalids) == 0 {
		t.Fatalf("upstream short corpus extraction failed: %d valids, %d invalids", len(valids), len(invalids))
	}
	return valids, invalids
}

func compareUpstreamShortCorpusEntry(t *testing.T, src string) {
	t.Helper()
	mode := int64(DeclarationErrors | AllErrors)
	got, gomErrs, err := parseGomFileMode(src, mode)
	if err != nil {
		t.Fatal(err)
	}
	want, stdErr := parseStdFileMode(src, mode)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("file mismatch:\ngot  %#v\nwant %#v", got, want)
	}
	if gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr); !reflect.DeepEqual(gotErrs, wantErrs) {
		t.Fatalf("error mismatch:\ngot  %q\nwant %q", gotErrs, wantErrs)
	}
}

func TestParserOracleUpstreamShortValidCorpus(t *testing.T) {
	valids, _ := upstreamShortCorpus(t)
	for i, src := range valids {
		t.Run(fmt.Sprintf("valid%d", i), func(t *testing.T) {
			compareUpstreamShortCorpusEntry(t, src)
		})
	}
}

func TestParserOracleUpstreamShortInvalidCorpus(t *testing.T) {
	_, invalids := upstreamShortCorpus(t)
	for i, src := range invalids {
		t.Run(fmt.Sprintf("invalid%d", i), func(t *testing.T) {
			compareUpstreamShortCorpusEntry(t, src)
		})
	}
}

func TestParserOracleUpstreamRegressionCases(t *testing.T) {
	commentGroupsSrc := `
package p /* 1a */ /* 1b */      /* 1c */ // 1d
/* 2a
*/
// 2b
const pi = 3.1415
/* 3a */ // 3b
/* 3c */ const e = 2.7182

// Example from go.dev/issue/3139
func ExampleCount() {
	fmt.Println(strings.Count("cheese", "e"))
	fmt.Println(strings.Count("five", "")) // before & after each rune
	// Output:
	// 3
	// 5
}
`
	leadLineFieldsSrc := `
package p
type T struct {
	/* F1 lead comment */
	//
	F1 int  /* F1 */ // line comment
	// F2 lead
	// comment
	F2 int  // F2 line comment
	// f3 lead comment
	f3 int  // f3 line comment

	f4 int   /* not a line comment */ ;
        f5 int ; // f5 line comment
	f6 int ; /* f6 line comment */
	f7 int ; /*f7a*/ /*f7b*/ //f7c
}
`
	fileStartEndSrc := `// Copyright

//+build tag

// Package p doc comment.
package p

var lastDecl int

/* end of file */
`
	lineDirectiveCommentSrc := `package main
func test() {
//line a:15:1
	//
}
`
	bothLineLeadSrc := `package test

var _ int; /* line comment */
// Doc comment
func _() {}

var _ int; /* line comment */
// Some comment

func _() {}
`
	stringlit := "`abc\r\n`"
	basicLitEndSrc := `package p

import ` + stringlit + ` ;

type _ struct{ x int ` + stringlit + ` }

const _ = ` + stringlit + ` ;
`
	cases := []struct {
		name string
		src  string
		mode int64
	}{
		{"incomplete selection at eof", "package p; var _ = fmt.", 0},
		{"incomplete selection before decl", "package p; var _ = fmt.\ntype X int", 0},
		{"empty statement compact", "package p; func f() {;}", 0},
		{"empty labeled statement", "package p; func f() {L:}", 0},
		{"empty labeled semicolon", "package p; func f() {L:;}", 0},
		{"empty labeled newline", "package p; func f() {L:\n}", 0},
		{"empty labeled newline semicolon", "package p; func f() {L:\n;}", 0},
		{"empty statement spaced", "package p; func f() { ; }", 0},
		{"empty labeled spaced", "package p; func f() { L: }", 0},
		{"empty labeled spaced semicolon", "package p; func f() { L: ; }", 0},
		{"empty labeled spaced newline", "package p; func f() { L: \n}", 0},
		{"empty labeled spaced newline semicolon", "package p; func f() { L: \n; }", 0},
		{"comment groups", commentGroupsSrc, ParseComments},
		{"lead and line field comments", leadLineFieldsSrc, ParseComments},
		{"file start end positions", fileStartEndSrc, 0},
		{"last line comment", "package main\ntype x int // comment\n", ParseComments},
		{"range position bare", "package p; func _() { for range x {} }", 0},
		{"range position assign", "package p; func _() { for i = range x {} }", 0},
		{"range position define", "package p; func _() { for i := range x {} }", 0},
		{"range position pair assign", "package p; func _() { for k, v = range x {} }", 0},
		{"range position pair define", "package p; func _() { for k, v := range x {} }", 0},
		{"line overflow line only", "package p\n//line :9223372036854775806\n\n//", ParseComments},
		{"line overflow column", "package p\n//line :1:9223372036854775806\n\n//", ParseComments},
		{"line overflow file", "package p\n//line file:9223372036854775806\n\n//", ParseComments},
		{"unterminated struct end", "package p; func f() { var x struct", 0},
		{"type parameter paren constraint", "package p; type X[A (B),] struct{}", ParseComments},
		{"empty file", "", 0},
		{"package keyword only", "package ", 0},
		{"package clause no newline", "package p", 0},
		{"missing package clause", "type T int", 0},
		{"comment group with line directive", lineDirectiveCommentSrc, ParseComments},
		{"both line and lead comments", bothLineLeadSrc, ParseComments},
		{"basic literal end with carriage return", basicLitEndSrc, ParseComments},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compareParserMode(t, tc.src, tc.mode)
		})
	}
}

func TestParserOracleRealGoCorpus(t *testing.T) {
	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Skip("GOROOT is unavailable")
	}
	for _, pkg := range []string{"go/ast", "go/parser", "go/scanner", "go/token"} {
		dir := filepath.Join(goroot, "src", filepath.FromSlash(pkg))
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			info, err := entry.Info()
			if err != nil || info.Size() > 100*1024 {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := string(data)
			t.Run(filepath.ToSlash(strings.TrimPrefix(path, goroot+string(filepath.Separator))), func(t *testing.T) {
				fset := token.NewFileSet()
				want, stdErr := stdparser.ParseFile(fset, "input.go", src, stdparser.SkipObjectResolution|stdparser.ParseComments)
				if stdErr != nil {
					t.Skipf("intentionally invalid corpus fixture: %v", stdErr)
				}
				got, nerr, err := parseGomFileWithErrors(src)
				if err != nil {
					t.Fatal(err)
				}
				if len(nerr) != 0 {
					t.Fatalf("gom parser reported %d errors", len(nerr))
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("file mismatch:\ngot  %#v\nwant %#v", got, want)
				}
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
