package cli

import (
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
	"time"
)

func TestContextNineDatedEntriesAndFullTitles(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	title := strings.Repeat("Useful title words ", 8) + "important qualification"
	var oldest, latest store.Glyph
	for i := range 12 {
		g := store.Glyph{Summary: title, Body: "Full evidence", Tags: []string{"topic"}, Created: time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC)}
		if i == 0 {
			g.Type = "decision"
		}
		if i == 11 {
			g.Summary, g.Body = "", strings.Repeat("界", 400)
		}
		saved, err := s.Put(g, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			oldest = saved
		}
		latest = saved
	}
	if _, err := s.Put(store.Glyph{Summary: title, Body: "Standing constraint", Starred: true, Tags: []string{"topic"}}, 0); err != nil {
		t.Fatal(err)
	}
	// An amendment must not make the oldest record the newest created record.
	oldest.Body = "Updated evidence"
	if _, err := s.Put(oldest, oldest.Revision); err != nil {
		t.Fatal(err)
	}
	text := success(t, dir, "", "context")
	for _, want := range []string{"recent: 9 of 12", "focus: 1 of 1", "newest created first", title + "  [topic]", latest.ID + "  2026-01-12  " + strings.Repeat("界", 249) + "…  [topic]"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in context: %s", want, text)
		}
	}
	if strings.Contains(text, oldest.ID) {
		t.Fatal("amendment changed creation-time selection")
	}
	decode := func(args ...string) map[string]json.RawMessage {
		t.Helper()
		var out map[string]json.RawMessage
		if err := json.Unmarshal([]byte(success(t, dir, "", args...)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, scoped := range []bool{false, true} {
		args, key := []string{"context", "--json"}, "recent"
		if scoped {
			args, key = append(args, "--tag", "topic"), "standing"
		}
		out := decode(args...)
		if string(out[key+"_total"]) != "12" || string(out[key+"_shown"]) != "9" || string(out[key+"_truncated"]) != "true" {
			t.Fatalf("bad counts: %s", out)
		}
		var entries []struct {
			ID, Line, Summary string
			Tags              []string
			Created           time.Time `json:"created_at"`
			Updated           time.Time `json:"updated_at"`
		}
		if err := json.Unmarshal(out[key], &entries); err != nil {
			t.Fatal(err)
		}
		if len(entries) != 9 || entries[0].Created.IsZero() || entries[0].Updated.IsZero() || len(entries[0].Tags) != 1 {
			t.Fatalf("bad context entries: %+v", entries)
		}
		if scoped && (entries[0].ID != oldest.ID || entries[0].Line != title) {
			t.Fatal("standing must preserve decision priority and full title")
		}
		if !scoped && (entries[0].ID != latest.ID || len([]rune(entries[0].Line)) != 250) {
			t.Fatal("recent must expose 250-rune fallback beyond cached 200")
		}
	}
	code, text, warning := invoke(t, dir, "", "context", "--budget", "1")
	if code != 0 || !strings.Contains(text, "recent: 1 of 12") || !strings.Contains(warning, "8 recent glyphs omitted") {
		t.Fatalf("budget counts wrong: %s / %s", text, warning)
	}
	empty := decode("context", "--tag", "absent", "--json")
	if string(empty["standing_total"]) != "0" || string(empty["standing_shown"]) != "0" || string(empty["standing_truncated"]) != "false" {
		t.Fatalf("bad empty counts: %s", empty)
	}
}
