package cli

import (
	"bytes"
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
)

func invoke(t *testing.T, dir, input string, args ...string) (int, string, string) {
	t.Helper()
	var out, err bytes.Buffer
	code := Execute(args, dir, strings.NewReader(input), &out, &err)
	return code, out.String(), err.String()
}
func success(t *testing.T, dir, input string, args ...string) string {
	t.Helper()
	code, out, err := invoke(t, dir, input, args...)
	if code != 0 {
		t.Fatalf("%v: %s", args, err)
	}
	return out
}
func TestAgentLifecycle(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	raw := success(t, dir, "deployment rollback", "--json", "etch", "--summary", "Recovery", "--tag", "ops", "--tag", "runbook", "--ref", "url:https://example.test", "--type", "decision", "--star")
	var ack struct {
		ID       string `json:"id"`
		Revision int    `json:"revision"`
	}
	if e := json.Unmarshal([]byte(raw), &ack); e != nil {
		t.Fatal(e)
	}
	if ack.Revision != 1 || ack.ID == "" {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ask", "ROLLBACK", "--json", "--facet", "card")
	var hits struct {
		Hits []map[string]any `json:"hits"`
	}
	json.Unmarshal([]byte(raw), &hits)
	if len(hits.Hits) != 1 {
		t.Fatal(raw)
	}
	success(t, dir, "", "amend", ack.ID, "--revision", "1", "--tag", "-runbook", "--tag", "+production", "--unstar", "--append", "New recovery steps")
	raw = success(t, dir, "", "show", ack.ID, "--json")
	var shown struct {
		Glyph store.Glyph `json:"glyph"`
	}
	json.Unmarshal([]byte(raw), &shown)
	g := shown.Glyph
	if g.Revision != 2 || g.Starred || len(g.Tags) != 2 || !strings.Contains(g.Body, "\n\nNew recovery steps") {
		t.Fatal(raw)
	}
	code, _, err := invoke(t, dir, "", "--json", "amend", ack.ID, "stale", "--revision", "1")
	if code != 1 || !strings.Contains(err, "revision_conflict") {
		t.Fatalf("%d %s", code, err)
	}
	raw = success(t, dir, "", "context", "--tag", "ops", "--json")
	if !strings.Contains(raw, "standing") || !strings.Contains(raw, "Recovery") {
		t.Fatal(raw)
	}
	success(t, dir, "", "forget", ack.ID, "--revision", "2")
	raw = success(t, dir, "", "list", "--json")
	if !strings.Contains(raw, `"total":0`) {
		t.Fatal(raw)
	}
}
func TestFlagsAndValidation(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	for _, args := range [][]string{{"list", "--summary", "bad"}, {"etch", ""}, {"etch", "body", "--summary", "two\nlines"}, {"list", "--facet", "wat"}, {"related", "abc", "--depth", "-1"}, {"ask", ""}, {"list", "--since", "tomorrow"}, {"etch", "body", "--star", "--unstar"}} {
		if code, _, _ := invoke(t, dir, "", args...); code == 0 {
			t.Fatalf("accepted %v", args)
		}
	}
	success(t, dir, "", "etch", "--", "--literal body")
	code, _, _ := invoke(t, dir, "", "ask", "--help")
	if code != 0 {
		t.Fatal("help failed")
	}
}
func TestTraversalAndLazyFacets(t *testing.T) {
	dir := t.TempDir()
	s, e := store.Init(dir)
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.Put(store.Glyph{Body: strings.Repeat("alpha ", 80)}, 0)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Put(store.Glyph{Body: "beta"}, 0)
	if e != nil {
		t.Fatal(e)
	}
	s.Link(a.ID, b.ID, "supports")
	s.Link(b.ID, a.ID, "feedback")
	raw := success(t, dir, "", "related", a.ID, "--depth", "3", "--direction", "out", "--json")
	var walk struct {
		Nodes []any `json:"nodes"`
		Edges []any `json:"edges"`
	}
	json.Unmarshal([]byte(raw), &walk)
	if len(walk.Nodes) != 2 || len(walk.Edges) != 2 {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "list", "--facet", "body", "--json")
	if !strings.Contains(raw, strings.Repeat("alpha ", 80)) {
		t.Fatal("body truncated")
	}
	raw = success(t, dir, "", "list", "--facet", "card", "--json")
	if strings.Contains(raw, strings.Repeat("alpha ", 80)) {
		t.Fatal("card leaked full body")
	}
}

func TestRelatedDefaultDepthAndOverrides(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 6)
	for i := range ids {
		g, err := s.Put(store.Glyph{Body: "chain node"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = g.ID
	}
	for i := 1; i < len(ids); i++ {
		if err := s.Link(ids[i-1], ids[i], "supports"); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name  string
		flags []string
		want  int
	}{
		{"default", nil, 3},
		{"direct", []string{"--depth", "1"}, 2},
		{"expanded", []string{"--depth", "3"}, 4},
		{"short1", []string{"-1"}, 2},
		{"short2", []string{"-2"}, 3},
		{"short3", []string{"-3"}, 4},
		{"short4", []string{"-4"}, 5},
		{"short5", []string{"-5"}, 6},
		{"short-last", []string{"--depth", "1", "-4"}, 5},
		{"long-last", []string{"-5", "--depth", "1"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"related", ids[0], "--json"}, tc.flags...)
			raw := success(t, dir, "", args...)
			var walk struct {
				Nodes []store.Glyph `json:"nodes"`
			}
			if err := json.Unmarshal([]byte(raw), &walk); err != nil {
				t.Fatal(err)
			}
			if len(walk.Nodes) != tc.want || walk.Nodes[tc.want-1].ID != ids[tc.want-1] {
				t.Fatal(raw)
			}
		})
	}
	for _, args := range [][]string{
		{"related", ids[0], "--depth", "-3"},
		{"related", ids[0], "--limit", "-3"},
		{"related", ids[0], "-6"},
		{"related", ids[0], "--", "-3"},
		{"show", ids[0], "-3"},
	} {
		if code, _, _ := invoke(t, dir, "", args...); code == 0 {
			t.Fatalf("unexpectedly accepted %v", args)
		}
	}
}

func TestNoOpAmendAndImportCLI(t *testing.T) {
	dir := t.TempDir()
	s, e := store.Init(dir)
	if e != nil {
		t.Fatal(e)
	}
	g, e := s.Put(store.Glyph{Body: "original"}, 0)
	if e != nil {
		t.Fatal(e)
	}
	if code, _, _ := invoke(t, dir, "", "amend", g.ID, "--revision", "1", "--json"); code == 0 {
		t.Fatal("accepted empty amendment")
	}
	raw := success(t, dir, "", "export")
	dest := t.TempDir()
	success(t, dest, raw, "import", "-")
	shown := success(t, dest, "", "show", g.ID, "--json")
	if !strings.Contains(shown, "original") {
		t.Fatal(shown)
	}
	success(t, dest, "", "doctor")
	success(t, dest, "", "reindex", "--force")
}

func TestJSONFlagErrorsStayStructured(t *testing.T) {
	dir := t.TempDir()
	code, out, err := invoke(t, dir, "", "--json", "list", "--limit=bad")
	if code != 1 || out != "" {
		t.Fatalf("%d %q %q", code, out, err)
	}
	var decoded map[string]any
	if e := json.Unmarshal([]byte(err), &decoded); e != nil {
		t.Fatalf("mixed error output: %s", err)
	}
}
