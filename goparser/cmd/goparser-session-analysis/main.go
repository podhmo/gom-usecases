package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type normalizedEvent struct {
	EventID   string         `json:"event_id"`
	Session   string         `json:"session"`
	Type      string         `json:"type"`
	Category  string         `json:"category"`
	Direction string         `json:"direction"`
	CreatedAt string         `json:"created_at"`
	Content   map[string]any `json:"content"`
}

type sessionMeta struct {
	Session string `json:"session"`
	PR      string `json:"pr,omitempty"`
	Theme   string `json:"theme,omitempty"`
}

type sessionStats struct {
	Session        string  `json:"session"`
	PR             string  `json:"pr,omitempty"`
	Theme          string  `json:"theme,omitempty"`
	Events         int     `json:"events"`
	ShellCommands  int     `json:"shell_commands"`
	ShellSeconds   float64 `json:"shell_seconds"`
	FailedCommands int     `json:"failed_commands"`
	FullChecks     int     `json:"full_checks"`
	FileOpens      int     `json:"file_opens"`
	FileEdits      int     `json:"file_edits"`
	UserMessages   int     `json:"user_messages"`
	DevinMessages  int     `json:"devin_messages"`
}

type commandStats struct {
	Session      string  `json:"session"`
	Command      string  `json:"command"`
	Count        int     `json:"count"`
	TotalSeconds float64 `json:"total_seconds"`
	Failures     int     `json:"failures"`
}

type fileStats struct {
	Session string `json:"session"`
	Path    string `json:"path"`
	Opens   int    `json:"opens"`
	Edits   int    `json:"edits"`
}

type summary struct {
	Sessions         []sessionStats `json:"sessions"`
	RepeatedCommands []commandStats `json:"repeated_commands"`
	FailedCommands   []commandStats `json:"failed_command_entries"`
	FileHotspots     []fileStats    `json:"file_hotspots"`
}

var eventHeaderRE = regexp.MustCompile(`(?m)^--- (event-\S+) ---\s*$`)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "parse":
		err = runParse(os.Args[2:])
	case "summarize":
		err = runSummarize(os.Args[2:])
	default:
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "goparser-session-analysis: %v\n", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  goparser-session-analysis parse -raw RAW_DIR -out events.jsonl")
	fmt.Fprintln(w, "  goparser-session-analysis summarize -events events.jsonl [-meta sessions.json] [-format markdown|json]")
}

func runParse(args []string) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	rawDir := fs.String("raw", "", "directory containing raw devin_session_events detail exports")
	outPath := fs.String("out", "", "output events.jsonl path (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *rawDir == "" {
		return fmt.Errorf("-raw is required")
	}

	var events []normalizedEvent
	err := filepath.WalkDir(*rawDir, func(path string, d iofs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".txt") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		session := filepath.Base(filepath.Dir(path))
		parsed, err := parseRawEvents(session, string(data))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		events = append(events, parsed...)
		return nil
	})
	if err != nil {
		return err
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].Session != events[j].Session {
			return events[i].Session < events[j].Session
		}
		return events[i].CreatedAt < events[j].CreatedAt
	})

	var out io.Writer = os.Stdout
	var file *os.File
	if *outPath != "" {
		file, err = os.Create(*outPath)
		if err != nil {
			return err
		}
		defer file.Close()
		out = file
	}
	enc := json.NewEncoder(out)
	for _, event := range events {
		if err := enc.Encode(event); err != nil {
			return err
		}
	}
	return nil
}

func parseRawEvents(session, text string) ([]normalizedEvent, error) {
	matches := eventHeaderRE.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no event blocks found")
	}

	events := make([]normalizedEvent, 0, len(matches))
	for i, match := range matches {
		start := match[0]
		end := len(text)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		event, err := parseRawEventBlock(session, text[start:end])
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, nil
}

func parseRawEventBlock(session, block string) (normalizedEvent, error) {
	header := eventHeaderRE.FindStringSubmatch(block)
	if len(header) == 0 {
		return normalizedEvent{}, fmt.Errorf("missing event header")
	}
	event := normalizedEvent{EventID: header[1], Session: session}

	for _, line := range strings.Split(block, "\n") {
		switch {
		case strings.HasPrefix(line, "  type: "):
			fields := strings.TrimPrefix(line, "  type: ")
			if open := strings.Index(fields, " ("); open >= 0 && strings.HasSuffix(fields, ")") {
				event.Type = fields[:open]
				event.Category = strings.TrimSuffix(fields[open+2:], ")")
			} else {
				event.Type = fields
			}
		case strings.HasPrefix(line, "  direction: "):
			event.Direction = strings.TrimSpace(strings.TrimPrefix(line, "  direction: "))
		case strings.HasPrefix(line, "  created_at: "):
			event.CreatedAt = strings.TrimSpace(strings.TrimPrefix(line, "  created_at: "))
		}
	}

	marker := "  contents: "
	contentsIndex := strings.Index(block, marker)
	if contentsIndex < 0 {
		return normalizedEvent{}, fmt.Errorf("%s: missing contents", event.EventID)
	}
	tail := block[contentsIndex+len(marker):]
	end := strings.Index(tail, "\n}\n")
	if end < 0 {
		if strings.HasSuffix(tail, "\n}") {
			end = len(tail) - 2
		} else {
			return normalizedEvent{}, fmt.Errorf("%s: unterminated contents", event.EventID)
		}
	}
	jsonText := strings.TrimSpace(tail[:end+2])
	if err := json.Unmarshal([]byte(jsonText), &event.Content); err != nil {
		return normalizedEvent{}, fmt.Errorf("%s: parse contents: %w", event.EventID, err)
	}
	event.Content = compactContent(event.Content)
	if event.Type == "" {
		event.Type, _ = event.Content["type"].(string)
	}
	return event, nil
}

func compactContent(content map[string]any) map[string]any {
	keys := []string{
		"type", "timestamp", "process_id", "process_uuid", "shell_id", "command", "starting_dir",
		"exit_code", "username", "user_id", "origin", "has_write", "is_major_action",
	}
	compact := map[string]any{}
	for _, key := range keys {
		if value, ok := content[key]; ok {
			compact[key] = value
		}
	}
	if updates, ok := content["file_updates"].([]any); ok {
		compactUpdates := make([]any, 0, len(updates))
		for _, raw := range updates {
			update, _ := raw.(map[string]any)
			compactUpdates = append(compactUpdates, map[string]any{
				"action_type": update["action_type"],
				"file_path":   update["file_path"],
			})
		}
		compact["file_updates"] = compactUpdates
	}
	return compact
}

func runSummarize(args []string) error {
	fs := flag.NewFlagSet("summarize", flag.ContinueOnError)
	eventsPath := fs.String("events", "", "normalized events.jsonl")
	metaPath := fs.String("meta", "", "optional session metadata JSON list")
	format := fs.String("format", "markdown", "output format: markdown or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *eventsPath == "" {
		return fmt.Errorf("-events is required")
	}

	events, err := readEvents(*eventsPath)
	if err != nil {
		return err
	}
	metas := map[string]sessionMeta{}
	if *metaPath != "" {
		data, err := os.ReadFile(*metaPath)
		if err != nil {
			return err
		}
		var list []sessionMeta
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		for _, meta := range list {
			metas[meta.Session] = meta
		}
	}

	report := summarizeEvents(events, metas)
	switch *format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	case "markdown":
		return writeSummaryMarkdown(os.Stdout, report)
	default:
		return fmt.Errorf("unknown -format %q", *format)
	}
}

func readEvents(path string) ([]normalizedEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var events []normalizedEvent
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	for scanner.Scan() {
		var event normalizedEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, scanner.Err()
}

type shellStart struct {
	Command   string
	StartedAt time.Time
}

func summarizeEvents(events []normalizedEvent, metas map[string]sessionMeta) summary {
	statsBySession := map[string]*sessionStats{}
	starts := map[string]shellStart{}
	commandByKey := map[string]*commandStats{}
	fileByKey := map[string]*fileStats{}

	getSession := func(session string) *sessionStats {
		stats := statsBySession[session]
		if stats == nil {
			stats = &sessionStats{Session: session}
			if meta, ok := metas[session]; ok {
				stats.PR = meta.PR
				stats.Theme = meta.Theme
			}
			statsBySession[session] = stats
		}
		return stats
	}

	for _, event := range events {
		stats := getSession(event.Session)
		stats.Events++

		if event.Category == "message" {
			if event.Direction == "incoming" {
				stats.UserMessages++
			} else if event.Direction == "outgoing" {
				stats.DevinMessages++
			}
		}

		switch event.Type {
		case "shell_process_started":
			processID := contentString(event.Content, "process_id")
			startedAt := contentTime(event.Content, event.CreatedAt)
			starts[processID] = shellStart{
				Command:   contentString(event.Content, "command"),
				StartedAt: startedAt,
			}
		case "shell_process_completed":
			processID := contentString(event.Content, "process_id")
			start := starts[processID]
			delete(starts, processID)
			endedAt := contentTime(event.Content, event.CreatedAt)
			seconds := 0.0
			if !start.StartedAt.IsZero() && !endedAt.IsZero() {
				seconds = endedAt.Sub(start.StartedAt).Seconds()
			}
			exitCode := contentString(event.Content, "exit_code")
			failed := exitCode != "" && exitCode != "0"

			stats.ShellCommands++
			stats.ShellSeconds += seconds
			if failed {
				stats.FailedCommands++
			}
			if strings.Contains(start.Command, "check-goparser.sh") {
				stats.FullChecks++
			}

			key := event.Session + "\x00" + start.Command
			command := commandByKey[key]
			if command == nil {
				command = &commandStats{Session: event.Session, Command: start.Command}
				commandByKey[key] = command
			}
			command.Count++
			command.TotalSeconds += seconds
			if failed {
				command.Failures++
			}
		case "multi_read_result", "multi_edit_result":
			opens, edits, paths := fileUpdateCounts(event.Content)
			stats.FileOpens += opens
			stats.FileEdits += edits
			for path, counts := range paths {
				key := event.Session + "\x00" + path
				file := fileByKey[key]
				if file == nil {
					file = &fileStats{Session: event.Session, Path: path}
					fileByKey[key] = file
				}
				file.Opens += counts[0]
				file.Edits += counts[1]
			}
		}
	}

	report := summary{}
	for _, stats := range statsBySession {
		stats.ShellSeconds = roundSeconds(stats.ShellSeconds)
		report.Sessions = append(report.Sessions, *stats)
	}
	sort.Slice(report.Sessions, func(i, j int) bool { return report.Sessions[i].Session < report.Sessions[j].Session })

	for _, command := range commandByKey {
		command.TotalSeconds = roundSeconds(command.TotalSeconds)
		if command.Count > 1 {
			report.RepeatedCommands = append(report.RepeatedCommands, *command)
		}
		if command.Failures > 0 {
			report.FailedCommands = append(report.FailedCommands, *command)
		}
	}
	sort.Slice(report.RepeatedCommands, func(i, j int) bool {
		if report.RepeatedCommands[i].Count != report.RepeatedCommands[j].Count {
			return report.RepeatedCommands[i].Count > report.RepeatedCommands[j].Count
		}
		return report.RepeatedCommands[i].Command < report.RepeatedCommands[j].Command
	})
	sort.Slice(report.FailedCommands, func(i, j int) bool {
		if report.FailedCommands[i].Failures != report.FailedCommands[j].Failures {
			return report.FailedCommands[i].Failures > report.FailedCommands[j].Failures
		}
		return report.FailedCommands[i].Command < report.FailedCommands[j].Command
	})

	for _, file := range fileByKey {
		report.FileHotspots = append(report.FileHotspots, *file)
	}
	sort.Slice(report.FileHotspots, func(i, j int) bool {
		left := report.FileHotspots[i].Opens + report.FileHotspots[i].Edits
		right := report.FileHotspots[j].Opens + report.FileHotspots[j].Edits
		if left != right {
			return left > right
		}
		return report.FileHotspots[i].Path < report.FileHotspots[j].Path
	})
	return report
}

func fileUpdateCounts(content map[string]any) (int, int, map[string][2]int) {
	opens := 0
	edits := 0
	paths := map[string][2]int{}
	updates, _ := content["file_updates"].([]any)
	for _, raw := range updates {
		update, _ := raw.(map[string]any)
		action := contentString(update, "action_type")
		path := contentString(update, "file_path")
		if path == "" {
			continue
		}
		counts := paths[path]
		switch action {
		case "open":
			opens++
			counts[0]++
		default:
			edits++
			counts[1]++
		}
		paths[path] = counts
	}
	return opens, edits, paths
}

func contentString(content map[string]any, key string) string {
	value, ok := content[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64:
		return fmt.Sprintf("%.0f", typed)
	default:
		return fmt.Sprint(typed)
	}
}

func contentTime(content map[string]any, fallback string) time.Time {
	if timestamp := contentString(content, "timestamp"); timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, timestamp); err == nil {
			return parsed
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05 MST", time.RFC3339Nano} {
		if parsed, err := time.Parse(layout, fallback); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func roundSeconds(seconds float64) float64 {
	return float64(int(seconds*100+0.5)) / 100
}

func writeSummaryMarkdown(w io.Writer, report summary) error {
	out := bufio.NewWriter(w)
	defer out.Flush()

	fmt.Fprintln(out, "# Devin session analysis summary")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "## Sessions")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "| session | PR | theme | events | shell | shell sec | failed cmd | full check | file open/edit | messages user/devin |")
	fmt.Fprintln(out, "| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	for _, stats := range report.Sessions {
		fmt.Fprintf(out, "| %s | %s | %s | %d | %d | %.2f | %d | %d | %d/%d | %d/%d |\n",
			mdCell(stats.Session), mdCell(stats.PR), mdCell(stats.Theme), stats.Events, stats.ShellCommands,
			stats.ShellSeconds, stats.FailedCommands, stats.FullChecks, stats.FileOpens, stats.FileEdits,
			stats.UserMessages, stats.DevinMessages)
	}

	writeCommandTable := func(title string, commands []commandStats) {
		fmt.Fprintln(out)
		fmt.Fprintf(out, "## %s\n\n", title)
		if len(commands) == 0 {
			fmt.Fprintln(out, "none")
			return
		}
		fmt.Fprintln(out, "| session | count | total sec | failures | command |")
		fmt.Fprintln(out, "| --- | ---: | ---: | ---: | --- |")
		for _, command := range commands {
			fmt.Fprintf(out, "| %s | %d | %.2f | %d | `%s` |\n",
				mdCell(command.Session), command.Count, command.TotalSeconds, command.Failures, mdCell(shortCommand(command.Command)))
		}
	}
	writeCommandTable("Repeated commands", report.RepeatedCommands)
	writeCommandTable("Failed commands", report.FailedCommands)

	fmt.Fprintln(out)
	fmt.Fprintln(out, "## File hotspots")
	fmt.Fprintln(out)
	if len(report.FileHotspots) == 0 {
		fmt.Fprintln(out, "none")
	} else {
		fmt.Fprintln(out, "| session | open | edit | path |")
		fmt.Fprintln(out, "| --- | ---: | ---: | --- |")
		for _, file := range report.FileHotspots {
			fmt.Fprintf(out, "| %s | %d | %d | `%s` |\n", mdCell(file.Session), file.Opens, file.Edits, mdCell(file.Path))
		}
	}
	return nil
}

func shortCommand(command string) string {
	command = strings.Join(strings.Fields(command), " ")
	if len(command) <= 120 {
		return command
	}
	return command[:117] + "..."
}

func mdCell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "|", "\\|"), "\n", " ")
}
