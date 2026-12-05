package main

import (
	"flag"
	"fmt"
	stdast "go/ast"
	stdparser "go/parser"
	"go/token"
	"io"
	"os"
	"strings"

	"github.com/podhmo/gom-usecases/goparser/adapter"
	gomast "github.com/podhmo/gom-usecases/goparser/ast"
	"github.com/podhmo/gom-usecases/goparser/internal/oraclediff"
	"github.com/podhmo/gom-usecases/goparser/parser"
)

func parseMode(spec string) (int64, error) {
	if spec == "" {
		return parser.ParseComments, nil
	}
	var mode int64
	for _, name := range strings.Split(spec, ",") {
		switch strings.TrimSpace(name) {
		case "0", "default":
		case "package-clause-only":
			mode |= parser.PackageClauseOnly
		case "imports-only":
			mode |= parser.ImportsOnly
		case "parse-comments":
			mode |= parser.ParseComments
		case "declaration-errors":
			mode |= parser.DeclarationErrors
		case "all-errors":
			mode |= parser.AllErrors
		default:
			return 0, fmt.Errorf("unknown mode %q", name)
		}
	}
	return mode, nil
}

func parseGomFile(src string, mode int64) (*stdast.File, []string, error) {
	fset := token.NewFileSet()
	file := fset.AddFile("input.go", -1, len(src))
	result := parser.ParseFile(file, src, mode)
	node, err := adapter.ToGoNode(gomast.Node_NodeFile{V0: result.File})
	if err != nil {
		return nil, nil, err
	}
	if len(result.Errors) == 0 {
		return node.(*stdast.File), nil, nil
	}
	errors := make([]string, len(result.Errors))
	for i, parseErr := range result.Errors {
		errors[i] = fmt.Sprintf("%d:%d: %s", parseErr.Pos.Line, parseErr.Pos.Column, parseErr.Message)
	}
	return node.(*stdast.File), errors, nil
}

func parseStdFile(src string, mode int64) (*stdast.File, []string, error) {
	file, err := stdparser.ParseFile(token.NewFileSet(), "input.go", src, stdparser.Mode(mode)|stdparser.SkipObjectResolution)
	if file != nil {
		file.Scope = nil
	}
	return file, oraclediff.ErrorStrings(err), nil
}

func compareSource(src string, mode int64) (astDiff, errorDiff string, err error) {
	got, gotErrors, err := parseGomFile(src, mode)
	if err != nil {
		return "", "", fmt.Errorf("convert gom AST: %w", err)
	}
	want, wantErrors, err := parseStdFile(src, mode)
	if err != nil {
		return "", "", fmt.Errorf("stdlib oracle conversion failed unexpectedly: %w", err)
	}
	return oraclediff.Diff(want, got), oraclediff.Diff(wantErrors, gotErrors), nil
}

func run(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("goparser-oracle", flag.ContinueOnError)
	fs.SetOutput(stderr)
	modeSpec := fs.String("mode", "parse-comments", "comma-separated parser modes: parse-comments,declaration-errors,all-errors,package-clause-only,imports-only")
	fileName := fs.String("file", "", "Go source file; stdin is used when empty")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}
	mode, err := parseMode(*modeSpec)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var input []byte
	if *fileName == "" {
		input, err = io.ReadAll(os.Stdin)
	} else {
		input, err = os.ReadFile(*fileName)
	}
	if err != nil {
		fmt.Fprintf(stderr, "read input: %v\n", err)
		return 2
	}
	astDiff, errorDiff, err := compareSource(string(input), mode)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}
	if astDiff == "" && errorDiff == "" {
		fmt.Fprintln(stdout, "match")
		return 0
	}
	if errorDiff != "" {
		fmt.Fprintf(stdout, "error diff (-stdlib +gom):\n%s\n", errorDiff)
	}
	if astDiff != "" {
		fmt.Fprintf(stdout, "AST diff (-stdlib +gom):\n%s\n", astDiff)
	}
	return 1
}

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:]))
}
