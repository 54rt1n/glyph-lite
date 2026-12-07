package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOntologyAndGraphCLI(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	graph := `{"etch":[{"id":"pin","type":"concept","summary":"Retrieval pin","body":"A memory preview.","tags":["memory"],"refs":["url:https://example.test"]},{"id":"card","type":"concept","summary":"Retrieval card","body":"A larger preview.","tags":["memory"]}],"link":[{"src":"pin","dst":"card","as":"supports"}]}`
	raw := success(t, dir, graph, "etch", "--graph", "-", "--json")
	var ack struct {
		Aliases map[string]string `json:"aliases"`
	}
	if e := json.Unmarshal([]byte(raw), &ack); e != nil {
		t.Fatal(e)
	}
	if len(ack.Aliases) != 2 {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "--json")
	if !strings.Contains(raw, `"topic_count":1`) {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "--tag", "memory", "--json")
	if !strings.Contains(raw, `"entry_count":2`) {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "show", ack.Aliases["pin"], "--json")
	if !strings.Contains(raw, `"view":"glyph"`) {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "--view", "concepts", "--json")
	if !strings.Contains(raw, "local_authored_link") || !strings.Contains(raw, "Retrieval pin") {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "show", "Retrieval pin", "--json")
	if !strings.Contains(raw, "source_excerpt") {
		t.Fatal(raw)
	}
	proposal := success(t, dir, "", "ontology", "export")
	success(t, dir, proposal, "ontology", "validate", "-", "--json")
	success(t, dir, proposal, "ontology", "apply", "-", "--json")
	success(t, dir, "", "link", ack.Aliases["pin"], ack.Aliases["card"], ack.Aliases["pin"], "--as", "related", "--json")
	for _, args := range [][]string{{"ontology", "--limit", "0"}, {"ontology", "--view", "concepts", "--tag", "memory"}, {"ontology", "sources", "add", "../escape.md"}, {"ontology", "apply", "--limit", "2", "-"}, {"etch", "--graph", "-", "--star"}} {
		if code, _, _ := invoke(t, dir, graph, args...); code == 0 {
			t.Fatalf("accepted %v", args)
		}
	}
}
func TestArticlesCLI(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("# Decision tree\nA decision tree chooses actions.\nA decision tree uses branches."), 0600)
	success(t, dir, "", "ontology", "sources", "add", "a.md", "--json")
	raw := success(t, dir, "", "ontology", "articles", "--json")
	if !strings.Contains(strings.ToLower(raw), "decision tree") || !strings.Contains(raw, `"similarity_mode":"lexical"`) {
		t.Fatal(raw)
	}
	raw = success(t, dir, "", "ontology", "show", "decision tree", "--json")
	if !strings.Contains(raw, `"status":"candidate"`) || !strings.Contains(raw, "line_start") {
		t.Fatal(raw)
	}
	success(t, dir, "", "ontology", "sources", "remove", "a.md")
	if _, e := os.Stat(filepath.Join(dir, "a.md")); e != nil {
		t.Fatal(e)
	}
	success(t, dir, "", "ontology", "--help")
}

func TestRestorePurgeCLI(t *testing.T) {
	dir := t.TempDir()
	success(t, dir, "", "init")
	raw := success(t, dir, "", "etch", "retained body", "--json")
	var g struct {
		ID string `json:"id"`
	}
	json.Unmarshal([]byte(raw), &g)
	success(t, dir, "", "forget", g.ID, "--revision", "1")
	raw = success(t, dir, "", "deleted", "--json")
	if !strings.Contains(raw, g.ID) {
		t.Fatal(raw)
	}
	success(t, dir, "", "restore", g.ID, "--revision", "1", "--json")
	success(t, dir, "", "forget", g.ID, "--revision", "2")
	success(t, dir, "", "purge", g.ID, "--revision", "2")
	if code, _, _ := invoke(t, dir, "", "restore", g.ID, "--revision", "2"); code != 1 {
		t.Fatal("restored purged body")
	}
}
