package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	stdparser "go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/podhmo/gom-usecases/goparser/internal/upstreamcorpus"
)

type Report struct {
	GoVersion  string     `json:"go_version"`
	GOROOT     string     `json:"goroot"`
	Categories []Category `json:"categories"`
	Totals     Totals     `json:"totals"`
}

type Totals struct {
	Upstream int `json:"upstream"`
	Exact    int `json:"exact"`
	Skipped  int `json:"skipped"`
}

type Category struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Upstream string   `json:"upstream"`
	Rule     string   `json:"rule"`
	Total    int      `json:"total"`
	Exact    int      `json:"exact"`
	Skipped  int      `json:"skipped,omitempty"`
	Missing  []string `json:"missing,omitempty"`
	Extra    []string `json:"extra,omitempty"`
	Excluded []string `json:"excluded,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
	Notes    []string `json:"notes,omitempty"`
}

type depthCase struct {
	Name   string
	Format string
}

func main() {
	root := flag.String("root", ".", "goparser module root")
	goroot := flag.String("goroot", build.Default.GOROOT, "Go root containing the upstream corpus")
	format := flag.String("format", "markdown", "output format: markdown or json")
	flag.Parse()

	report, err := buildReport(*root, *goroot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "goparser-coverage: %v\n", err)
		os.Exit(1)
	}

	switch *format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "goparser-coverage: encode json: %v\n", err)
			os.Exit(1)
		}
	case "markdown":
		if err := writeMarkdown(os.Stdout, report); err != nil {
			fmt.Fprintf(os.Stderr, "goparser-coverage: write markdown: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "goparser-coverage: unknown -format %q\n", *format)
		os.Exit(2)
	}
}

func buildReport(root, goroot string) (Report, error) {
	if goroot == "" {
		return Report{}, fmt.Errorf("GOROOT is unavailable")
	}
	corpusTest := filepath.Join(root, "parser", "corpus_test.go")
	oracleTest := filepath.Join(root, "parser", "oracle_test.go")
	parserDir := filepath.Join(goroot, "src", "go", "parser")
	testdataDir := filepath.Join(parserDir, "testdata")

	var categories []Category

	shortValid, shortInvalid, err := extractUpstreamShortCorpus(filepath.Join(parserDir, "short_test.go"))
	if err != nil {
		return Report{}, err
	}
	shortEvidence, shortMissingEvidence := evidence(corpusTest, []string{
		"func upstreamShortCorpus",
		"compareUpstreamShortCorpusEntry",
		`requireOracleMatch(t, want, got, "file")`,
		`requireOracleMatch(t, wantErrs, gotErrs, "error")`,
	})
	shortTotal := len(shortValid) + len(shortInvalid)
	shortExact := 0
	if len(shortMissingEvidence) == 0 {
		shortExact = shortTotal
	}
	shortCategory := Category{
		ID:       "short-test",
		Title:    "short_test.go valids/invalids",
		Upstream: "go/parser/short_test.go",
		Rule:     "exact only when the upstream arrays are extracted mechanically at test time and each entry compares complete AST plus exact errors",
		Total:    shortTotal,
		Exact:    shortExact,
		Evidence: shortEvidence,
		Notes: []string{
			fmt.Sprintf("valids=%d invalids=%d", len(shortValid), len(shortInvalid)),
		},
	}
	if len(shortMissingEvidence) != 0 {
		shortCategory.Notes = append(shortCategory.Notes, "missing harness evidence: "+strings.Join(shortMissingEvidence, ", "))
		shortCategory.Missing = []string{"dynamic upstreamShortCorpus oracle harness"}
	}
	categories = append(categories, shortCategory)

	go2Names, err := listFilesWithSuffix(testdataDir, ".go2")
	if err != nil {
		return Report{}, err
	}
	go2Evidence, go2MissingEvidence := evidence(corpusTest, []string{
		"func TestParserOracleUpstreamGo2Corpus",
		`strings.HasSuffix(name, ".go2")`,
		"os.ReadDir",
		`requireOracleMatch(t, want, got, "file")`,
		`requireOracleMatch(t, wantErrs, gotErrs, "error")`,
	})
	go2Exact := 0
	if len(go2MissingEvidence) == 0 {
		go2Exact = len(go2Names)
	}
	go2Category := Category{
		ID:       "go2-corpus",
		Title:    "testdata/*.go2",
		Upstream: "go/parser/testdata/*.go2",
		Rule:     "exact only when the test dynamically enumerates upstream .go2 files and compares complete AST plus exact errors",
		Total:    len(go2Names),
		Exact:    go2Exact,
		Evidence: go2Evidence,
	}
	if len(go2MissingEvidence) != 0 {
		go2Category.Notes = append(go2Category.Notes, "missing harness evidence: "+strings.Join(go2MissingEvidence, ", "))
		go2Category.Missing = go2Names
	}
	categories = append(categories, go2Category)

	srcNames, err := listFilesWithSuffix(testdataDir, ".src")
	if err != nil {
		return Report{}, err
	}
	coveredSrcNames, err := extractErrorCorpusNames(corpusTest)
	if err != nil {
		return Report{}, err
	}
	srcMissing, srcExtra := multisetDiff(srcNames, coveredSrcNames)
	srcEvidence, srcMissingEvidence := evidence(corpusTest, []string{
		"func TestParserOracleUpstreamErrorCorpus",
		`requireOracleMatch(t, want, got, "file")`,
		`requireOracleMatch(t, wantErrs, gotErrs, "error")`,
	})
	srcExact := len(srcNames) - len(srcMissing)
	if len(srcMissingEvidence) != 0 {
		srcExact = 0
	}
	srcCategory := Category{
		ID:       "src-error-corpus",
		Title:    "testdata/*.src error corpus",
		Upstream: "go/parser/testdata/*.src",
		Rule:     "exact only for upstream .src files named by the repo corpus test and compared by complete recovered AST plus exact errors",
		Total:    len(srcNames),
		Exact:    srcExact,
		Missing:  srcMissing,
		Extra:    srcExtra,
		Evidence: srcEvidence,
	}
	if len(srcMissingEvidence) != 0 {
		srcCategory.Notes = append(srcCategory.Notes, "missing harness evidence: "+strings.Join(srcMissingEvidence, ", "))
	}
	categories = append(categories, srcCategory)

	depthCases, err := extractParseDepthCases(filepath.Join(parserDir, "parser_test.go"))
	if err != nil {
		return Report{}, err
	}
	upstreamDepthFormats := make([]string, 0, len(depthCases))
	for _, tc := range depthCases {
		upstreamDepthFormats = append(upstreamDepthFormats, tc.Format)
	}
	repoDepthFormats, err := extractRunParserDepthFormats(oracleTest)
	if err != nil {
		return Report{}, err
	}
	depthMissing, depthExtra := multisetDiff(upstreamDepthFormats, repoDepthFormats)
	depthEvidence, depthMissingEvidence := evidence(oracleTest, []string{
		"func runParserDepthOracle",
		`{"small", smallN}`,
		`{"big", bigN}`,
		`requireOracleMatch(t, want, got, "depth file")`,
		`requireOracleMatch(t, wantErrs, gotErrs, "depth error")`,
	})
	depthExact := len(upstreamDepthFormats) - len(depthMissing)
	if len(depthMissingEvidence) != 0 {
		depthExact = 0
	}
	depthCategory := Category{
		ID:       "parse-depth",
		Title:    "parser_test.go parseDepthTests",
		Upstream: "go/parser/parser_test.go parseDepthTests",
		Rule:     "exact only for byte-identical upstream format strings whose generated small and big inputs compare complete AST plus exact errors; resolver scope depth remains out of scope",
		Total:    len(upstreamDepthFormats),
		Exact:    depthExact,
		Missing:  depthMissing,
		Extra:    depthExtra,
		Evidence: depthEvidence,
	}
	if len(depthMissingEvidence) != 0 {
		depthCategory.Notes = append(depthCategory.Notes, "missing harness evidence: "+strings.Join(depthMissingEvidence, ", "))
	}
	categories = append(categories, depthCategory)

	regressionTestNames := []string{
		"TestIncompleteSelection",
		"TestIssue9979",
		"TestRangePos",
		"TestIssue59180",
		"TestEmptyFileHasValidStartEnd",
	}
	regressionTotal := 0
	regressionNotes := make([]string, 0, len(regressionTestNames))
	regressionNeedles := []string{
		"func TestParserOracleUpstreamRegressionCases",
		"upstreamcorpus.RegressionInputs",
		"compareParserMode(t, tc.src, tc.mode)",
	}
	for _, testName := range regressionTestNames {
		inputs, err := upstreamcorpus.RegressionInputs(filepath.Join(parserDir, "parser_test.go"), testName)
		if err != nil {
			return Report{}, err
		}
		regressionTotal += len(inputs)
		regressionNotes = append(regressionNotes, fmt.Sprintf("%s=%d", testName, len(inputs)))
		regressionNeedles = append(regressionNeedles, testName)
	}
	regressionEvidence, regressionMissingEvidence := evidence(corpusTest, regressionNeedles)
	compareEvidence, compareMissingEvidence := evidence(oracleTest, []string{
		"func compareParserMode",
		"requireOracleMatch(t, want, got",
		"requireOracleMatch(t, wantErrs, gotErrs",
	})
	regressionEvidence = append(regressionEvidence, compareEvidence...)
	regressionMissingEvidence = append(regressionMissingEvidence, compareMissingEvidence...)
	regressionExact := 0
	if len(regressionMissingEvidence) == 0 {
		regressionExact = regressionTotal
	}
	regressionCategory := Category{
		ID:       "regression-tables",
		Title:    "parser_test.go regression input tables",
		Upstream: "go/parser/parser_test.go selected regression tests",
		Rule:     "exact only when the upstream regression table inputs are mechanically extracted at test time and each entry compares complete AST plus exact errors; manually embedded regression cases remain outside this category",
		Total:    regressionTotal,
		Exact:    regressionExact,
		Evidence: regressionEvidence,
		Notes:    regressionNotes,
	}
	if len(regressionMissingEvidence) != 0 {
		regressionCategory.Notes = append(regressionCategory.Notes, "missing harness evidence: "+strings.Join(regressionMissingEvidence, ", "))
		regressionCategory.Missing = []string{"dynamic regression table oracle harness"}
	}
	categories = append(categories, regressionCategory)

	realTotal, realValid, realInvalid, err := inventoryRealCorpus(goroot, []string{"go/ast", "go/parser", "go/scanner", "go/token"})
	if err != nil {
		return Report{}, err
	}
	realEvidence, realMissingEvidence := evidence(corpusTest, []string{
		"func TestParserOracleRealGoCorpus",
		"filepath.WalkDir",
		"100*1024",
		`requireOracleMatch(t, want, got, "file")`,
	})
	realExact := 0
	if len(realMissingEvidence) == 0 {
		realExact = realValid
	}
	realCategory := Category{
		ID:       "real-go-files",
		Title:    "real files in go/ast, go/parser, go/scanner, go/token",
		Upstream: "non-test .go files up to 100KiB in the four upstream packages",
		Rule:     "exact only for valid files dynamically enumerated by the same walk and compared by complete AST with no parser errors; intentionally invalid files are excluded",
		Total:    realTotal,
		Exact:    realExact,
		Skipped:  len(realInvalid),
		Excluded: realInvalid,
		Evidence: realEvidence,
		Notes:    []string{fmt.Sprintf("valid=%d invalid-or-unparseable=%d", realValid, len(realInvalid))},
	}
	if len(realMissingEvidence) != 0 {
		realCategory.Notes = append(realCategory.Notes, "missing harness evidence: "+strings.Join(realMissingEvidence, ", "))
		realCategory.Missing = []string{"dynamic real-file corpus oracle"}
	}
	categories = append(categories, realCategory)

	report := Report{
		GoVersion:  runtime.Version(),
		GOROOT:     goroot,
		Categories: categories,
	}
	for _, category := range categories {
		report.Totals.Upstream += category.Total
		report.Totals.Exact += category.Exact
		report.Totals.Skipped += category.Skipped
	}
	return report, nil
}

func evidence(path string, needles []string) (present, missing []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		for _, needle := range needles {
			missing = append(missing, needle)
		}
		return nil, missing
	}
	text := string(data)
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			present = append(present, needle)
		} else {
			missing = append(missing, needle)
		}
	}
	return present, missing
}

func parseGoFile(path string) (*ast.File, error) {
	fset := token.NewFileSet()
	file, err := stdparser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return file, nil
}

func literalString(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

func extractStringSliceVar(path, variable string) ([]string, error) {
	file, err := parseGoFile(path)
	if err != nil {
		return nil, err
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || len(valueSpec.Names) != 1 || len(valueSpec.Values) != 1 || valueSpec.Names[0].Name != variable {
				continue
			}
			list, ok := valueSpec.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil, fmt.Errorf("%s: %s is not a composite literal", path, variable)
			}
			var values []string
			for _, elt := range list.Elts {
				value, ok := literalString(elt)
				if !ok {
					return nil, fmt.Errorf("%s: %s contains a non-string element", path, variable)
				}
				values = append(values, value)
			}
			return values, nil
		}
	}
	return nil, fmt.Errorf("%s: variable %s not found", path, variable)
}

func extractUpstreamShortCorpus(path string) (valids, invalids []string, err error) {
	valids, err = extractStringSliceVar(path, "valids")
	if err != nil {
		return nil, nil, err
	}
	invalids, err = extractStringSliceVar(path, "invalids")
	if err != nil {
		return nil, nil, err
	}
	return valids, invalids, nil
}

func extractParseDepthCases(path string) ([]depthCase, error) {
	file, err := parseGoFile(path)
	if err != nil {
		return nil, err
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok || len(valueSpec.Names) != 1 || len(valueSpec.Values) != 1 || valueSpec.Names[0].Name != "parseDepthTests" {
				continue
			}
			list, ok := valueSpec.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil, fmt.Errorf("%s: parseDepthTests is not a composite literal", path)
			}
			var cases []depthCase
			for _, elt := range list.Elts {
				entry, ok := elt.(*ast.CompositeLit)
				if !ok {
					return nil, fmt.Errorf("%s: parseDepthTests element is %T, want composite literal", path, elt)
				}
				var tc depthCase
				for _, field := range entry.Elts {
					kv, ok := field.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					switch key.Name {
					case "name":
						tc.Name, _ = literalString(kv.Value)
					case "format":
						tc.Format, _ = literalString(kv.Value)
					}
				}
				if tc.Format == "" {
					return nil, fmt.Errorf("%s: parseDepthTests entry %q has no string format", path, tc.Name)
				}
				cases = append(cases, tc)
			}
			return cases, nil
		}
	}
	return nil, fmt.Errorf("%s: parseDepthTests not found", path)
}

func extractRunParserDepthFormats(path string) ([]string, error) {
	file, err := parseGoFile(path)
	if err != nil {
		return nil, err
	}
	var formats []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || name.Name != "runParserDepthOracle" {
			return true
		}
		format, ok := literalString(call.Args[1])
		if !ok {
			return true
		}
		formats = append(formats, format)
		return true
	})
	if len(formats) == 0 {
		return nil, fmt.Errorf("%s: no runParserDepthOracle format literals found", path)
	}
	return formats, nil
}

func extractErrorCorpusNames(path string) ([]string, error) {
	file, err := parseGoFile(path)
	if err != nil {
		return nil, err
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "TestParserOracleUpstreamErrorCorpus" || fn.Body == nil {
			continue
		}
		var names []string
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			assign, ok := node.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			lhs, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || lhs.Name != "names" {
				return true
			}
			list, ok := assign.Rhs[0].(*ast.CompositeLit)
			if !ok {
				return true
			}
			for _, elt := range list.Elts {
				if value, ok := literalString(elt); ok {
					names = append(names, value)
				}
			}
			return false
		})
		if len(names) == 0 {
			return nil, fmt.Errorf("%s: names list in TestParserOracleUpstreamErrorCorpus is empty", path)
		}
		return names, nil
	}
	return nil, fmt.Errorf("%s: TestParserOracleUpstreamErrorCorpus not found", path)
}

func listFilesWithSuffix(dir, suffix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), suffix) {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func inventoryRealCorpus(goroot string, packages []string) (total, valid int, invalid []string, err error) {
	for _, pkg := range packages {
		dir := filepath.Join(goroot, "src", filepath.FromSlash(pkg))
		walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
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
			total++
			rel := filepath.ToSlash(strings.TrimPrefix(path, goroot+string(filepath.Separator)))
			fset := token.NewFileSet()
			_, parseErr := stdparser.ParseFile(fset, "input.go", string(data), stdparser.SkipObjectResolution|stdparser.ParseComments)
			if parseErr != nil {
				invalid = append(invalid, rel)
			} else {
				valid++
			}
			return nil
		})
		if walkErr != nil {
			return 0, 0, nil, fmt.Errorf("walk %s: %w", dir, walkErr)
		}
	}
	sort.Strings(invalid)
	return total, valid, invalid, nil
}

func multisetDiff(want, got []string) (missing, extra []string) {
	remaining := map[string]int{}
	for _, value := range got {
		remaining[value]++
	}
	for _, value := range want {
		if remaining[value] > 0 {
			remaining[value]--
		} else {
			missing = append(missing, value)
		}
	}
	for value, count := range remaining {
		for i := 0; i < count; i++ {
			extra = append(extra, value)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return missing, extra
}

func writeMarkdown(w io.Writer, report Report) error {
	if _, err := fmt.Fprintf(w, "# goparser upstream corpus coverage\n\nGo version: `%s`\nGOROOT: `%s`\n\n", report.GoVersion, report.GOROOT); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "Exact coverage means that the upstream item is mechanically enumerated or byte-identically represented in the repo oracle, and that the oracle compares the complete `go/ast` plus exact error positions/messages when errors are part of the corpus. This prototype inventories only the machine-enumerable corpora listed below; regression inputs are counted only when they are extracted mechanically at test time, while manually embedded regression cases remain outside exact coverage. This audit checks coverage structure; it does not replace running the tests."); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "\n| corpus | upstream | exact | skipped | missing | extra | rule |\n| --- | ---: | ---: | ---: | ---: | ---: | --- |"); err != nil {
		return err
	}
	for _, category := range report.Categories {
		if _, err := fmt.Fprintf(w, "| %s | %d | %d | %d | %d | %d | %s |\n",
			md(category.Title), category.Total, category.Exact, category.Skipped, len(category.Missing), len(category.Extra), md(category.Rule)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "| **total** | **%d** | **%d** | **%d** |  |  |  |\n", report.Totals.Upstream, report.Totals.Exact, report.Totals.Skipped); err != nil {
		return err
	}
	for _, category := range report.Categories {
		if len(category.Notes) == 0 && len(category.Missing) == 0 && len(category.Extra) == 0 && len(category.Excluded) == 0 {
			continue
		}
		if _, err := fmt.Fprintf(w, "\n## %s\n\n", category.Title); err != nil {
			return err
		}
		writeList(w, "notes", category.Notes)
		writeList(w, "missing", category.Missing)
		writeList(w, "extra", category.Extra)
		writeList(w, "excluded", category.Excluded)
	}
	return nil
}

func writeList(w io.Writer, label string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(w, "- %s:\n", label)
	for _, value := range values {
		fmt.Fprintf(w, "  - `%s`\n", strings.ReplaceAll(value, "`", "\\`"))
	}
}

func md(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}
