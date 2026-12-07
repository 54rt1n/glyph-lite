package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpAndInvocationCompatibility(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-h"}, "Commands:"}, {[]string{"-v"}, "0.1.2"},
		{[]string{"help", "etch"}, "gl etch"}, {[]string{"help", "amend"}, "--revision N"},
		{[]string{"help", "ontology", "sources", "add"}, "sources add PATH"},
		{[]string{"ontology", "show", "--help"}, "show TERM"},
		{[]string{"ontology", "inventory", "--help"}, "--after"},
	} {
		code, out, err := invoke(t, dir, "", tc.args...)
		if code != 0 || err != "" || !strings.Contains(out, tc.want) {
			t.Fatalf("%v: %d %s %s", tc.args, code, out, err)
		}
	}
	out := success(t, dir, "", "ontology", "show", "--help")
	for _, wrong := range []string{"--review", "--body", "--tag"} {
		if strings.Contains(out, wrong) {
			t.Fatalf("irrelevant flag %s: %s", wrong, out)
		}
	}
	success(t, dir, "", "init")
	success(t, dir, "", "etch", "-scompact", "-tdecision", "body")
	raw := success(t, dir, "", "list", "--json")
	if !strings.Contains(raw, `"summary":"compact"`) || !strings.Contains(raw, `"type":"decision"`) {
		t.Fatal(raw)
	}
	success(t, dir, "", "context", "-v")
	t.Setenv("GLYPH_FORMAT", "JSON")
	raw = success(t, dir, "", "etch", "another")
	if !json.Valid([]byte(raw)) {
		t.Fatal(raw)
	}
}
func TestAcknowledgmentsAndBatchFeedback(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	raw := success(t, dir, `{"etch":[{"id":"g-abcd","body":"original"},{"id":"alias","body":"second"}],"link":[{"src":"g-abcd","dst":"alias"}]}`, "etch", "--graph", "-", "--json")
	var ack struct {
		Glyphs  []map[string]any  `json:"glyphs"`
		Aliases map[string]string `json:"aliases"`
	}
	if err := json.Unmarshal([]byte(raw), &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Glyphs[0]["id"] != "g-abcd" || ack.Glyphs[0]["line"] != "original" || ack.Glyphs[1]["alias"] != "alias" || ack.Glyphs[1]["body"] != nil {
		t.Fatal(raw)
	}
	graph := `{"link":[{"src":"g-abcd","dst":"` + ack.Aliases["alias"] + `","as":"supports"}]}`
	if got := success(t, dir, graph, "etch", "--graph", "-"); !strings.Contains(got, "-supports->") {
		t.Fatal(got)
	}
	raw = success(t, dir, "", "amend", "g-abcd", "extra", "--append", "--summary", "Label", "--revision", "1", "--json")
	var change map[string]any
	json.Unmarshal([]byte(raw), &change)
	for _, key := range []string{"body_changed", "summary_changed", "appended"} {
		if change[key] != true {
			t.Fatalf("missing %s: %s", key, raw)
		}
	}
	if change["line"] != "Label" || change["revision"] != float64(2) {
		t.Fatal(raw)
	}
	out := success(t, dir, "", "amend", "g-abcd", "--star", "--revision", "2")
	if !strings.Contains(out, "amended g-abcd") {
		t.Fatal(out)
	}
}
func TestRenderingAndEmptyFeedbackCompatibility(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	success(t, dir, `{"etch":[{"id":"g-aaaa","body":"root body","tags":["topic","shared"],"refs":[{"kind":"url","target":"https://example.test","label":"Example"}]},{"id":"g-bbbb","body":"neighbor first line\nNEIGHBOR SECRET"}],"link":[{"src":"g-aaaa","dst":"g-bbbb","as":"supports"},{"src":"g-bbbb","dst":"g-aaaa","as":"returns"}]}`, "etch", "--graph", "-")
	out := success(t, dir, "", "show", "g-aaaa")
	if !strings.Contains(out, "etched ") || !strings.Contains(out, "(Example)") || strings.Count(out, "root body") != 1 {
		t.Fatal(out)
	}
	out = success(t, dir, "", "list", "--facet", "pin")
	if !strings.Contains(out, "↗1") {
		t.Fatal(out)
	}
	out = success(t, dir, "", "show", "g-aaaa", "--facet", "neighborhood")
	if strings.Contains(out, "NEIGHBOR SECRET") || !strings.Contains(out, "neighbors:") || !strings.Contains(out, "supports →") {
		t.Fatal(out)
	}
	out = success(t, dir, "", "related", "g-aaaa", "--depth", "2", "--direction", "out")
	if !strings.Contains(out, "└─") || !strings.Contains(out, "↩") {
		t.Fatal(out)
	}
	for _, args := range [][]string{{"list", "--facet", "neighborhood", "--json"}, {"ask", "neighbor", "--facet", "neighborhood", "--json"}} {
		out = success(t, dir, "", args...)
		if !strings.Contains(out, "NEIGHBOR SECRET") {
			t.Fatal(out)
		}
	}
	out = success(t, dir, "", "context", "--tag", "topic", "--verbose", "--budget", "1")
	for _, want := range []string{"[tag topic]", "last etch", "today", "this week", "co-tags:", "shared", "g-aaaa"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s: %s", want, out)
		}
	}
	for _, args := range [][]string{{"ask", "nomatch"}, {"list", "--tag", "nomatch"}} {
		code, out, err := invoke(t, dir, "", args...)
		if code != 0 || out != "" || err == "" {
			t.Fatalf("%v: %d %s %s", args, code, out, err)
		}
	}
}
func TestOntologyJSONContracts(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# Article\nSome text."), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"add", "list", "remove"} {
		args := []string{"ontology", "sources", action, "--json"}
		if action != "list" {
			args = append(args, "a.md")
		}
		raw := success(t, dir, "", args...)
		var ack map[string]any
		json.Unmarshal([]byte(raw), &ack)
		if action == "list" {
			if ack["status"] != "registered" || ack["sources"] == nil {
				t.Fatal(raw)
			}
		} else if ack["paths"] == nil || ack["status"] != action {
			t.Fatal(raw)
		}
	}
	for _, tc := range []struct {
		args        []string
		input, code string
	}{
		{[]string{"ontology", "inventory", "--limit", "0", "--json"}, "", "invalid_arguments"},
		{[]string{"ontology", "show", "missing", "--json"}, "", "unknown_concept"},
		{[]string{"ontology", "apply", "-", "--json"}, "{", "invalid_payload"},
		{[]string{"ontology", "apply", "missing.json", "--json"}, "", "io_error"},
		{[]string{"ontology", "--wrong", "--json"}, "", "invalid_arguments"},
		{[]string{"ontology", "sources", "add", "../escape.md", "--json"}, "", "invalid_arguments"},
	} {
		code, out, err := invoke(t, dir, tc.input, tc.args...)
		var failure struct {
			Status string `json:"status"`
			Error  struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		json.Unmarshal([]byte(out), &failure)
		if code != 1 || err != "" || failure.Status != "error" || failure.Error.Code != tc.code {
			t.Fatalf("%v: %d %s %s", tc.args, code, out, err)
		}
	}
	raw := success(t, dir, "", "ontology", "--view", "concepts", "--json")
	if !strings.Contains(raw, `"article_ontology"`) {
		t.Fatal(raw)
	}
	if !strings.HasPrefix(success(t, dir, "", "skill"), "---\n") {
		t.Fatal("skill must be SKILL.md")
	}
}
func TestOntologyConflictAndStaleErrorContracts(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	proposal := success(t, dir, "", "ontology", "export")
	success(t, dir, proposal, "ontology", "apply", "-", "--json")
	if replay := success(t, dir, proposal, "ontology", "apply", "-", "--json"); !strings.Contains(replay, `"status":"unchanged"`) {
		t.Fatal(replay)
	}
	var future map[string]any
	if err := json.Unmarshal([]byte(proposal), &future); err != nil {
		t.Fatal(err)
	}
	future["base_revision"] = 2
	futureJSON, err := json.Marshal(future)
	if err != nil {
		t.Fatal(err)
	}
	code, out, errout := invoke(t, dir, string(futureJSON), "ontology", "apply", "-", "--json")
	if code != 1 || errout != "" || !strings.Contains(out, `"code":"revision_conflict"`) {
		t.Fatalf("%d %s %s", code, out, errout)
	}
	proposal = success(t, dir, "", "ontology", "export")
	success(t, dir, "", "etch", "new evidence")
	code, out, errout = invoke(t, dir, proposal, "ontology", "apply", "-", "--json")
	if code != 1 || errout != "" || !strings.Contains(out, `"code":"stale_input"`) {
		t.Fatalf("%d %s %s", code, out, errout)
	}
}

func TestCompletionCandidatesAndScripts(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"et"}, "etch"}, {[]string{"ontology", "sources", "r"}, "remove"},
		{[]string{"ontology", "show", "--con"}, "--connections"}, {[]string{"list", "--facet", "ne"}, "neighborhood"},
	} {
		got := completionCandidates(tc.args)
		if len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%v: %v", tc.args, got)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		out := success(t, t.TempDir(), "", "completion", shell)
		if !strings.Contains(out, "gl __complete") {
			t.Fatal(out)
		}
	}
}
