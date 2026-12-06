package parser

import (
	stdast "go/ast"
	"go/build"
	stdparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/podhmo/gom-usecases/goparser/adapter"
	gomast "github.com/podhmo/gom-usecases/goparser/ast"
)

type parserBenchInput struct {
	name      string
	src       string
	expectErr bool
}

var parserBenchStdFileSink *stdast.File
var parserBenchGomResultSink ParseResult

func parserBenchInputs(tb testing.TB) []parserBenchInput {
	tb.Helper()
	goroot := build.Default.GOROOT
	if goroot == "" {
		tb.Skip("GOROOT is unavailable")
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			tb.Fatal(err)
		}
		return string(data)
	}
	realFile := func(parts ...string) string {
		return read(filepath.Join(append([]string{goroot, "src"}, parts...)...))
	}
	deepParen := "package main; var x = " + strings.Repeat("(", 2048) + "1" + strings.Repeat(")", 2048) + "\n"
	deepChan := "package main; var x " + strings.Repeat("chan ", 2048) + "int\n"
	return []parserBenchInput{
		{name: "real-go-token", src: realFile("go", "token", "token.go")},
		{name: "real-go-scanner", src: realFile("go", "scanner", "scanner.go")},
		{name: "real-go-parser", src: realFile("go", "parser", "parser.go")},
		{name: "invalid-issue3106", src: realFile("go", "parser", "testdata", "issue3106.src"), expectErr: true},
		{name: "invalid-commas", src: realFile("go", "parser", "testdata", "commas.src"), expectErr: true},
		{name: "deep-paren-2048", src: deepParen},
		{name: "deep-chan-2048", src: deepChan},
	}
}

func BenchmarkParserResourceComparison(b *testing.B) {
	for _, input := range parserBenchInputs(b) {
		input := input
		b.Run(input.name+"/stdlib", func(b *testing.B) {
			parse := func() *stdast.File {
				fset := token.NewFileSet()
				file, err := stdparser.ParseFile(fset, "input.go", input.src, stdparser.SkipObjectResolution|stdparser.ParseComments)
				if file != nil {
					file.Scope = nil
				}
				if (err != nil) != input.expectErr {
					b.Fatalf("stdlib error expectation mismatch: %v", err)
				}
				return file
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				parserBenchStdFileSink = parse()
			}
		})
		b.Run(input.name+"/gom-core", func(b *testing.B) {
			parse := func() ParseResult {
				fset := token.NewFileSet()
				file := fset.AddFile("input.go", -1, len(input.src))
				result := ParseFile(file, input.src, ParseComments)
				if (len(result.Errors) != 0) != input.expectErr {
					b.Fatalf("gom error expectation mismatch: %d errors", len(result.Errors))
				}
				return result
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				parserBenchGomResultSink = parse()
			}
		})
		b.Run(input.name+"/gom-core-adapter", func(b *testing.B) {
			parse := func() *stdast.File {
				fset := token.NewFileSet()
				file := fset.AddFile("input.go", -1, len(input.src))
				result := ParseFile(file, input.src, ParseComments)
				if (len(result.Errors) != 0) != input.expectErr {
					b.Fatalf("gom error expectation mismatch: %d errors", len(result.Errors))
				}
				node, err := adapter.ToGoNode(gomast.Node_NodeFile{V0: result.File})
				if err != nil {
					b.Fatal(err)
				}
				return node.(*stdast.File)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				parserBenchStdFileSink = parse()
			}
		})
	}
}
