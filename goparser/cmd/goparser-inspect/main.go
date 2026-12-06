package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type position struct {
	Line int `json:"line"`
	Col  int `json:"col"`
}

type span struct {
	File  string   `json:"file"`
	Start position `json:"start"`
	End   position `json:"end"`
}

type inspectSymbol struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Definition span   `json:"definition"`
}

type inspectOutput struct {
	Command   string        `json:"command"`
	Found     bool          `json:"found"`
	CompileOK bool          `json:"compile_ok"`
	Type      string        `json:"type,omitempty"`
	Span      span          `json:"span"`
	Symbol    inspectSymbol `json:"symbol"`
}

type occurrence struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type result struct {
	Occurrence occurrence    `json:"occurrence"`
	Inspect    inspectOutput `json:"inspect"`
	Err        string        `json:"error,omitempty"`
}

type summary struct {
	Lexical   int  `json:"lexical"`
	Inspected int  `json:"inspected"`
	Matched   int  `json:"matched"`
	Truncated bool `json:"truncated"`
	CompileOK bool `json:"compile_ok"`
}

type report struct {
	Mode    string      `json:"mode"`
	Symbol  string      `json:"symbol"`
	Target  string      `json:"target"`
	Summary summary     `json:"summary"`
	Results []result    `json:"results,omitempty"`
	Defs    []defResult `json:"definitions,omitempty"`
}

type defResult struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Type       string `json:"type,omitempty"`
	Definition span   `json:"definition"`
	Hits       int    `json:"hits"`
}

func bareSymbol(symbol string) string {
	if i := strings.LastIndex(symbol, "."); i >= 0 {
		return symbol[i+1:]
	}
	return symbol
}

func identStart(b byte) bool {
	return b == '_' || b >= 0x80 || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

func identPart(b byte) bool {
	return identStart(b) || '0' <= b && b <= '9'
}

func scanOccurrences(path, symbol string) ([]occurrence, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if symbol == "" {
		return nil, fmt.Errorf("symbol is empty")
	}
	rel := filepath.ToSlash(path)
	var out []occurrence
	line, col := 1, 1
	inLineComment := false
	inBlockComment := false
	inString := false
	inChar := false
	escaped := false
	for i := 0; i < len(data); {
		b := data[i]
		if b == '\n' {
			line++
			col = 1
			inLineComment = false
			inString = false
			inChar = false
			escaped = false
			i++
			continue
		}
		if inLineComment {
			i++
			col++
			continue
		}
		if inBlockComment {
			if b == '*' && i+1 < len(data) && data[i+1] == '/' {
				inBlockComment = false
				i += 2
				col += 2
			} else {
				i++
				col++
			}
			continue
		}
		if inString || inChar {
			if !escaped && bytes.HasPrefix(data[i:], []byte(symbol)) {
				beforeOK := i == 0 || !identPart(data[i-1])
				after := i + len(symbol)
				afterOK := after >= len(data) || !identPart(data[after])
				if beforeOK && afterOK {
					out = append(out, occurrence{File: rel, Line: line, Col: col})
				}
			}
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if inString && b == '"' {
				inString = false
			} else if inChar && b == '\'' {
				inChar = false
			}
			i++
			col++
			continue
		}
		if b == '/' && i+1 < len(data) && data[i+1] == '/' {
			inLineComment = true
			i += 2
			col += 2
			continue
		}
		if b == '/' && i+1 < len(data) && data[i+1] == '*' {
			inBlockComment = true
			i += 2
			col += 2
			continue
		}
		if b == '"' {
			inString = true
			i++
			col++
			continue
		}
		if b == '\'' {
			inChar = true
			i++
			col++
			continue
		}
		if identStart(b) && bytes.HasPrefix(data[i:], []byte(symbol)) {
			beforeOK := i == 0 || !identPart(data[i-1])
			after := i + len(symbol)
			afterOK := after >= len(data) || !identPart(data[after])
			if beforeOK && afterOK {
				out = append(out, occurrence{File: rel, Line: line, Col: col})
			}
		}
		i++
		col++
	}
	return out, nil
}

func collectFiles(root, target string) ([]string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	absTarget := target
	if !filepath.IsAbs(absTarget) {
		absTarget = filepath.Join(absRoot, target)
	}
	info, err := os.Stat(absTarget)
	if err != nil {
		return nil, err
	}
	var files []string
	add := func(path string) error {
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	}
	if !info.IsDir() {
		if !strings.HasSuffix(absTarget, ".gom") {
			return nil, fmt.Errorf("%s is not a .gom file", target)
		}
		if err := add(absTarget); err != nil {
			return nil, err
		}
		return files, nil
	}
	err = filepath.WalkDir(absTarget, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && path != absTarget {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".gom") {
			return add(path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func inspectOne(ctx context.Context, gomBin, root string, occ occurrence) result {
	loc := fmt.Sprintf("%s:%d:%d", occ.File, occ.Line, occ.Col)
	cmd := exec.CommandContext(ctx, gomBin, "inspect", "peek-def", "--loc", loc, "--json")
	cmd.Dir = root
	stdout, err := cmd.Output()
	var stderr []byte
	if exitErr, ok := err.(*exec.ExitError); ok {
		stderr = exitErr.Stderr
	}
	res := result{Occurrence: occ}
	if len(stdout) == 0 {
		if err != nil {
			res.Err = strings.TrimSpace(string(stderr))
			if res.Err == "" {
				res.Err = err.Error()
			}
		} else {
			res.Err = "gom inspect produced no output"
		}
		return res
	}
	var output inspectOutput
	if decodeErr := json.Unmarshal(stdout, &output); decodeErr != nil {
		res.Err = fmt.Sprintf("decode gom inspect output: %v", decodeErr)
		return res
	}
	res.Inspect = output
	if err != nil && output.Found {
		res.Err = strings.TrimSpace(string(stderr))
	}
	return res
}

func inspectAll(ctx context.Context, gomBin, root string, occurrences []occurrence, jobs int) []result {
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(occurrences) {
		jobs = len(occurrences)
	}
	results := make([]result, len(occurrences))
	var index int
	var mu sync.Mutex
	var wg sync.WaitGroup
	worker := func() {
		defer wg.Done()
		for {
			mu.Lock()
			if index >= len(occurrences) {
				mu.Unlock()
				return
			}
			i := index
			index++
			mu.Unlock()
			results[i] = inspectOne(ctx, gomBin, root, occurrences[i])
		}
	}
	for i := 0; i < jobs; i++ {
		wg.Add(1)
		go worker()
	}
	wg.Wait()
	return results
}

func displayPath(root, path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return filepath.ToSlash(path)
	}
	rel, err := filepath.Rel(absRoot, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func location(s span) string {
	return fmt.Sprintf("%s:%d:%d", s.File, s.Start.Line, s.Start.Col)
}

func matchedResults(root, symbol string, results []result) ([]result, int) {
	want := bareSymbol(symbol)
	var matched []result
	compileFailures := 0
	for _, res := range results {
		if res.Err != "" || !res.Inspect.CompileOK {
			compileFailures++
			continue
		}
		if !res.Inspect.Found || res.Inspect.Symbol.Name != want {
			continue
		}
		res.Inspect.Symbol.Definition.File = displayPath(root, res.Inspect.Symbol.Definition.File)
		matched = append(matched, res)
	}
	return matched, compileFailures
}

func definitionResults(matched []result) []defResult {
	byKey := map[string]*defResult{}
	var order []string
	for _, res := range matched {
		sym := res.Inspect.Symbol
		def := sym.Definition
		key := fmt.Sprintf("%s:%d:%d:%s:%s", def.File, def.Start.Line, def.Start.Col, sym.Kind, sym.Name)
		entry, ok := byKey[key]
		if !ok {
			entry = &defResult{Name: sym.Name, Kind: sym.Kind, Type: res.Inspect.Type, Definition: def}
			byKey[key] = entry
			order = append(order, key)
		}
		entry.Hits++
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := byKey[order[i]], byKey[order[j]]
		if a.Definition.File != b.Definition.File {
			return a.Definition.File < b.Definition.File
		}
		if a.Definition.Start.Line != b.Definition.Start.Line {
			return a.Definition.Start.Line < b.Definition.Start.Line
		}
		return a.Definition.Start.Col < b.Definition.Start.Col
	})
	out := make([]defResult, 0, len(order))
	for _, key := range order {
		out = append(out, *byKey[key])
	}
	return out
}

func writeText(w io.Writer, rep report) {
	if rep.Mode == "defs" {
		for _, def := range rep.Defs {
			typePart := ""
			if def.Type != "" {
				typePart = " type=" + def.Type
			}
			fmt.Fprintf(w, "%s %s %s hits=%d%s\n", location(def.Definition), def.Kind, def.Name, def.Hits, typePart)
		}
	} else {
		for _, res := range rep.Results {
			typePart := ""
			if res.Inspect.Type != "" {
				typePart = " type=" + res.Inspect.Type
			}
			fmt.Fprintf(w, "%s:%d:%d %s %s -> %s%s\n",
				res.Occurrence.File, res.Occurrence.Line, res.Occurrence.Col,
				res.Inspect.Symbol.Kind, res.Inspect.Symbol.Name,
				location(res.Inspect.Symbol.Definition), typePart)
		}
	}
	fmt.Fprintf(w, "summary: lexical=%d inspected=%d matched=%d truncated=%t compile_ok=%t\n",
		rep.Summary.Lexical, rep.Summary.Inspected, rep.Summary.Matched, rep.Summary.Truncated, rep.Summary.CompileOK)
}

func writeJSON(w io.Writer, rep report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

func run(stdout, stderr io.Writer, args []string) int {
	fs := flag.NewFlagSet("goparser-inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Go module root used as the working directory for gom inspect")
	gomBin := fs.String("gom", "gom", "gom compiler binary")
	format := fs.String("format", "text", "output format: text or json")
	max := fs.Int("max", 32, "maximum lexical occurrences to inspect; 0 means unlimited")
	jobs := fs.Int("jobs", 4, "concurrent gom inspect invocations")
	timeout := fs.Duration("timeout", 30*time.Second, "overall inspection timeout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 3 || (fs.Arg(0) != "refs" && fs.Arg(0) != "defs") {
		fmt.Fprintln(stderr, "usage: goparser-inspect [flags] refs|defs FILE_OR_DIR SYMBOL")
		return 2
	}
	mode, target, symbol := fs.Arg(0), fs.Arg(1), fs.Arg(2)
	symbol = bareSymbol(symbol)
	files, err := collectFiles(*root, target)
	if err != nil {
		fmt.Fprintf(stderr, "collect files: %v\n", err)
		return 2
	}
	var occurrences []occurrence
	for _, file := range files {
		abs := filepath.Join(*root, filepath.FromSlash(file))
		found, err := scanOccurrences(abs, symbol)
		if err != nil {
			fmt.Fprintf(stderr, "scan %s: %v\n", file, err)
			return 2
		}
		for i := range found {
			found[i].File = file
		}
		occurrences = append(occurrences, found...)
	}
	sort.Slice(occurrences, func(i, j int) bool {
		if occurrences[i].File != occurrences[j].File {
			return occurrences[i].File < occurrences[j].File
		}
		if occurrences[i].Line != occurrences[j].Line {
			return occurrences[i].Line < occurrences[j].Line
		}
		return occurrences[i].Col < occurrences[j].Col
	})
	lexical := len(occurrences)
	truncated := false
	if *max > 0 && len(occurrences) > *max {
		occurrences = occurrences[:*max]
		truncated = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	results := inspectAll(ctx, *gomBin, *root, occurrences, *jobs)
	matched, compileFailures := matchedResults(*root, symbol, results)
	rep := report{
		Mode:   mode,
		Symbol: symbol,
		Target: target,
		Summary: summary{
			Lexical:   lexical,
			Inspected: len(results),
			Matched:   len(matched),
			Truncated: truncated,
			CompileOK: compileFailures == 0,
		},
	}
	if mode == "defs" {
		rep.Defs = definitionResults(matched)
	} else {
		rep.Results = matched
	}
	switch *format {
	case "text":
		writeText(stdout, rep)
	case "json":
		if err := writeJSON(stdout, rep); err != nil {
			fmt.Fprintf(stderr, "write json: %v\n", err)
			return 2
		}
	default:
		fmt.Fprintf(stderr, "unknown -format %q\n", *format)
		return 2
	}
	if compileFailures != 0 {
		fmt.Fprintf(stderr, "warning: %d occurrence inspections failed or did not compile\n", compileFailures)
		return 1
	}
	if len(matched) == 0 {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Stdout, os.Stderr, os.Args[1:]))
}
