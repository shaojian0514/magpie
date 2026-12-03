package sessions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Cowork keeps Claude Code's lines under a local-agent-mode session, as
// TestCallsCowork does. These are constructed inputs, not a captured store.
func coworkTranscript(t *testing.T) Session {
	t.Helper()
	d := setupCalls(t)
	home := filepath.Join(d.desktop, "local-agent-mode-sessions", "acct", "org", "local_test", ".claude", "projects", "-sessions-x")
	writeLines(t, filepath.Join(home, "sess1.jsonl"),
		claudeUser(1, `"Plan the orchard"`),
		swap(claudeMsg("cw1", "claude-sonnet-5-5", 5, 6, 7, 8, 2), `"entrypoint":"cli"`, `"entrypoint":"local-agent"`),
		claudeBlocks("cw2", 3, `{"type":"tool_use","id":"read1","name":"Read","input":{"file_path":"orchard.txt"}}`),
		claudeUser(4, `[{"type":"tool_result","tool_use_id":"read1","content":"Apple trees"}]`),
		`{"type":"user","isMeta":true,"message":{"role":"user","content":"hiddenmetadata"}}`,
	)
	writeLines(t, filepath.Join(home, "sess1", "subagents", "agent-garden.jsonl"),
		claudeUser(5, `"Inspect the pear trees"`),
		swap(claudeMsg("cw3", "claude-haiku-4-5-20251001", 1, 1, 0, 0, 6), `"isSidechain":false`, `"isSidechain":true`),
	)
	return find(t, List(All), "claude-desktop", "sess1")
}

func TestCoworkTranscript(t *testing.T) {
	s := coworkTranscript(t)
	if !s.Transcript {
		t.Error("Cowork's listed session is not marked readable")
	}
	before, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := TranscriptOf(s)
	if err != nil {
		t.Fatal(err)
	}
	text := transcriptText(t, tr)
	for _, want := range []string{"Plan the orchard", "Apple trees", "orchard.txt"} {
		if !strings.Contains(text, want) {
			t.Errorf("transcript lacks %q: %q", want, text)
		}
	}
	if strings.Contains(text, "hiddenmetadata") || strings.Contains(text, "pear trees") {
		t.Fatalf("metadata or a subagent leaked into the main conversation: %q", text)
	}
	if after, err := os.ReadFile(s.Path); err != nil || string(after) != string(before) {
		t.Fatalf("reading changed the session file: %v", err)
	}
}

func TestCoworkTranscriptSearch(t *testing.T) {
	s := coworkTranscript(t)
	ctx := context.Background()
	if h, ok, err := SearchSession(ctx, s, NeedleOf("orchard")); err != nil || !ok || h.Role != "user" {
		t.Fatalf("Cowork's words not found: %+v, %v, %v", h, ok, err)
	}
	if _, ok, err := SearchSession(ctx, s, NeedleOf("hiddenmetadata")); err != nil || ok {
		t.Fatalf("metadata matched: %v, %v", ok, err)
	}
	x := saidTestIndex(t, saidSessions)
	f, err := x.search(ctx, NeedleOf("orchard"), "claude-desktop", 10)
	if err != nil || len(f.Hits) != 1 || f.Hits[0].Session.ID != s.ID {
		t.Fatalf("Cowork missing from cross-session search: %+v, %v", f, err)
	}
	if !saidGrows(s) {
		t.Error("Cowork's JSONL file is not indexed incrementally")
	}
}

func TestCoworkSubagentTranscript(t *testing.T) {
	s := coworkTranscript(t)
	if len(s.Subagents) != 1 || s.Subagents[0].ID != "garden" {
		t.Fatalf("Cowork's subagent not listed: %+v", s.Subagents)
	}
	tr, err := SubagentTranscript(s, "garden")
	if err != nil || !strings.Contains(transcriptText(t, tr), "Inspect the pear trees") {
		t.Fatalf("Cowork's subagent not readable: %+v, %v", tr, err)
	}
}

func TestCoworkTranscriptConsent(t *testing.T) {
	s := coworkTranscript(t)
	if err := SetReads(nil, map[string]bool{"claude-desktop": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := TranscriptOf(s); !errors.Is(err, ErrNotRead) {
		t.Fatalf("cached session readable after consent revoked: %v", err)
	}
	if _, _, err := SearchSession(context.Background(), s, NeedleOf("orchard")); !errors.Is(err, ErrNotRead) {
		t.Fatalf("cached session searchable after consent revoked: %v", err)
	}
	for _, ss := range saidSessions() {
		if ss.s.Agent == "claude-desktop" {
			t.Fatal("Cowork still listed for indexing after consent revoked")
		}
	}
}
