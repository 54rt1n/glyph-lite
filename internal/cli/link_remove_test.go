package cli

import (
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
)

func TestLinkRemoveCLI(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Put(store.Glyph{Body: "a"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Put(store.Glyph{Body: "b"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	success(t, dir, "", "link", a.ID, b.ID)
	success(t, dir, "", "link", a.ID, b.ID, "--as", "supports")
	code, out, diagnostic := invoke(t, dir, "", "link", a.ID, b.ID, "--remove")
	if code == 0 || out != "" || !strings.Contains(diagnostic, "supports") || !strings.Contains(diagnostic, "related") || !strings.Contains(diagnostic, "e-") {
		t.Fatal(code, out, diagnostic)
	}
	raw := success(t, dir, "", "link", a.ID, b.ID, "--as", "related", "--remove", "--json")
	var result store.RemoveLinksResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil || len(result.Removed) != 1 || result.Removed[0].Rel != "related" {
		t.Fatal(raw, err)
	}
	raw = success(t, dir, "", "link", a.ID, b.ID, "--as", "related", "--remove", "--json")
	if err := json.Unmarshal([]byte(raw), &result); err != nil || len(result.Absent) != 1 || len(result.Removed) != 0 {
		t.Fatal(raw, err)
	}
	walk, err := s.Traverse(a.ID, 1, 20, "both", false)
	if err != nil || len(walk.Edges) != 1 || walk.Edges[0].Rel != "supports" {
		t.Fatal(walk, err)
	}
	success(t, dir, "", "link", a.ID, b.ID, "--remove")
}
