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
