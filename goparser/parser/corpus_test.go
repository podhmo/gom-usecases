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
	"strconv"
	"strings"
	"testing"

	"github.com/podhmo/gom-usecases/goparser/internal/upstreamcorpus"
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
			requireOracleMatch(t, want, got, "file")
			gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr)
			requireOracleMatch(t, wantErrs, gotErrs, "error")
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
			requireOracleMatch(t, want, got, "file")
			gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr)
			requireOracleMatch(t, wantErrs, gotErrs, "error")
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
	requireOracleMatch(t, want, got, "file")
	gotErrs, wantErrs := gomErrorStrings(gomErrs), stdErrorStringsOrNil(stdErr)
	requireOracleMatch(t, wantErrs, gotErrs, "error")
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
	type regressionCase struct {
		name string
		src  string
		mode int64
	}
	var cases []regressionCase

	goroot := build.Default.GOROOT
	if goroot == "" {
		t.Skip("GOROOT is unavailable")
	}
	parserTestPath := filepath.Join(goroot, "src", "go", "parser", "parser_test.go")
	for _, group := range []struct {
		name     string
		testName string
		mode     int64
	}{
		{"incomplete selection", "TestIncompleteSelection", 0},
		{"empty statement", "TestIssue9979", 0},
		{"range position", "TestRangePos", 0},
		{"line overflow", "TestIssue59180", ParseComments},
		{"empty file start end", "TestEmptyFileHasValidStartEnd", 0},
	} {
		inputs, err := upstreamcorpus.RegressionInputs(parserTestPath, group.testName)
		if err != nil {
			t.Fatal(err)
		}
		for i, src := range inputs {
			cases = append(cases, regressionCase{
				name: fmt.Sprintf("%s input %d", group.name, i),
				src:  src,
				mode: group.mode,
			})
		}
	}

	cases = append(cases,
		regressionCase{"comment groups", commentGroupsSrc, ParseComments},
		regressionCase{"lead and line field comments", leadLineFieldsSrc, ParseComments},
		regressionCase{"file start end positions", fileStartEndSrc, 0},
		regressionCase{"last line comment", "package main\ntype x int // comment\n", ParseComments},
		regressionCase{"unterminated struct end", "package p; func f() { var x struct", 0},
		regressionCase{"type parameter paren constraint", "package p; type X[A (B),] struct{}", ParseComments},
		regressionCase{"comment group with line directive", lineDirectiveCommentSrc, ParseComments},
		regressionCase{"both line and lead comments", bothLineLeadSrc, ParseComments},
		regressionCase{"basic literal end with carriage return", basicLitEndSrc, ParseComments},
	)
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
				requireOracleMatch(t, want, got, "file")
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
