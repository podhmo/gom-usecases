package main

import (
	"strings"
	"testing"
)

const sampleRaw = `Event details (5 events):

--- event-a ---
  type: shell_process_started (shell)
  direction: outgoing
  created_at: 2026-12-06 03:43:24 UTC
  contents: {
  "type": "shell_process_started",
  "timestamp": "2026-12-06T03:43:24.000000Z",
  "process_id": "p1",
  "shell_id": "s1",
  "command": "sh scripts/check-goparser.sh",
  "starting_dir": "/repo"
}

--- event-b ---
  type: shell_process_completed (shell)
  direction: outgoing
  created_at: 2026-12-06 03:43:26 UTC
  contents: {
  "type": "shell_process_completed",
  "timestamp": "2026-12-06T03:43:26.000000Z",
  "process_id": "p1",
  "exit_code": "1",
  "output_trunc": "large output"
}
  truncated_fields: output_trunc

--- event-c ---
  type: multi_read_result (file)
  direction: outgoing
  created_at: 2026-12-06 03:43:27 UTC
  contents: {
  "type": "multi_read_result",
  "timestamp": "2026-12-06T03:43:27.000000Z",
  "file_updates": [{"action_type":"open","file_path":"/repo/parser/parser.gom","contents_key":"large"}]
}

--- event-d ---
  type: multi_edit_result (file)
  direction: outgoing
  created_at: 2026-12-06 03:43:28 UTC
  contents: {
  "type": "multi_edit_result",
  "timestamp": "2026-12-06T03:43:28.000000Z",
  "file_updates": [{"action_type":"edit","file_path":"/repo/parser/parser.gom","contents_key":"large"}]
}

--- event-e ---
  type: initial_user_message (message)
  direction: incoming
  created_at: 2026-12-06 03:43:29 UTC
  contents: {
  "type": "initial_user_message",
  "timestamp": "2026-12-06T03:43:29.000000Z",
  "message": "long user text",
  "username": "user"
}
`

func TestParseRawEvents(t *testing.T) {
	events, err := parseRawEvents("session-a", sampleRaw)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 5 {
		t.Fatalf("len(events)=%d, want 5", len(events))
	}
	if events[0].Content["command"] != "sh scripts/check-goparser.sh" {
		t.Fatalf("command=%v", events[0].Content["command"])
	}
	if _, ok := events[4].Content["message"]; ok {
		t.Fatalf("message content should be compacted away: %#v", events[4].Content)
	}
	updates, ok := events[2].Content["file_updates"].([]any)
	if !ok || len(updates) != 1 {
		t.Fatalf("file_updates=%v", events[2].Content["file_updates"])
	}
	update := updates[0].(map[string]any)
	if update["file_path"] != "/repo/parser/parser.gom" {
		t.Fatalf("file_path=%v", update["file_path"])
	}
	if _, ok := update["contents_key"]; ok {
		t.Fatalf("contents_key should be compacted away: %#v", update)
	}
}

func TestSummarizeEvents(t *testing.T) {
	events, err := parseRawEvents("session-a", sampleRaw)
	if err != nil {
		t.Fatal(err)
	}
	report := summarizeEvents(events, map[string]sessionMeta{
		"session-a": {Session: "session-a", PR: "#1", Theme: "sample"},
	})
	if len(report.Sessions) != 1 {
		t.Fatalf("len(report.Sessions)=%d", len(report.Sessions))
	}
	stats := report.Sessions[0]
	if stats.ShellCommands != 1 || stats.ShellSeconds != 2 || stats.FailedCommands != 1 || stats.FullChecks != 1 {
		t.Fatalf("unexpected shell stats: %#v", stats)
	}
	if stats.FileOpens != 1 || stats.FileEdits != 1 {
		t.Fatalf("unexpected file stats: %#v", stats)
	}
	if stats.UserMessages != 1 || stats.DevinMessages != 0 {
		t.Fatalf("unexpected message stats: %#v", stats)
	}
	if len(report.FailedCommands) != 1 {
		t.Fatalf("len(report.FailedCommands)=%d", len(report.FailedCommands))
	}
	if len(report.FileHotspots) != 1 || report.FileHotspots[0].Opens != 1 || report.FileHotspots[0].Edits != 1 {
		t.Fatalf("unexpected hotspots: %#v", report.FileHotspots)
	}
}

func TestWriteSummaryMarkdown(t *testing.T) {
	events, err := parseRawEvents("session-a", sampleRaw)
	if err != nil {
		t.Fatal(err)
	}
	report := summarizeEvents(events, nil)
	var out strings.Builder
	if err := writeSummaryMarkdown(&out, report); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"## Sessions", "sh scripts/check-goparser.sh", "/repo/parser/parser.gom"} {
		if !strings.Contains(text, want) {
			t.Fatalf("markdown does not contain %q:\n%s", want, text)
		}
	}
}
