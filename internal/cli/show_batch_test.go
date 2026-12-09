package cli

import (
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
)

func TestShowSelectedGlyphs(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Put(store.Glyph{Body: strings.Repeat("complete evidence ", 100), Summary: "First", Tags: []string{"evidence"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Put(store.Glyph{Body: "Second body", Summary: "Second"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	raw := success(t, dir, "", "show", b.ID, a.ID, b.ID, "--json")
	var batch struct {
		Glyphs []store.Glyph `json:"glyphs"`
	}
	if err := json.Unmarshal([]byte(raw), &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Glyphs) != 2 || batch.Glyphs[0].ID != b.ID || batch.Glyphs[1].Body != a.Body || len(batch.Glyphs[1].Tags) != 1 {
		t.Fatal(raw)
	}
	text := success(t, dir, "", "show", b.ID, a.ID, b.ID)
	if strings.Count(text, b.Body) != 1 || !strings.Contains(text, strings.TrimSpace(a.Body)) || !strings.Contains(text, "tags: evidence") {
		t.Fatal(text)
	}
	var single map[string]json.RawMessage
	if err := json.Unmarshal([]byte(success(t, dir, "", "show", a.ID, "--json")), &single); err != nil {
		t.Fatal(err)
	}
	if single["glyph"] == nil || single["glyphs"] != nil {
		t.Fatal(single)
	}
	for _, facet := range []string{"id", "pin", "card", "body", "raw"} {
		for _, jsonFlag := range [][]string{nil, {"--json"}} {
			args := append([]string{"show", a.ID, "g-ffffffffffffffffffffffffffffffff", "--facet", facet}, jsonFlag...)
			code, out, _ := invoke(t, dir, "", args...)
			if code == 0 || out != "" {
				t.Fatalf("partial output for %v: %q", args, out)
			}
		}
	}
	if code, out, _ := invoke(t, dir, "", "show", a.ID, b.ID, "--facet", "neighborhood"); code == 0 || out != "" {
		t.Fatal("multi-root neighborhood unexpectedly accepted")
	}
}
