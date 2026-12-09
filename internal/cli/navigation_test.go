package cli

import (
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
)

func TestTruncatedTraversalOffersExecutableContinuation(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	root, err := s.Put(store.Glyph{Body: "root"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 12 {
		neighbor, err := s.Put(store.Glyph{Body: "supporting evidence"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Link(root.ID, neighbor.ID, "supports"); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"show", root.ID, "--facet", "neighborhood"},
		{"related", root.ID, "--depth", "2", "--direction", "out", "--facet", "card", "--limit", "2"},
	} {
		t.Run(args[0], func(t *testing.T) {
			code, _, warning := invoke(t, dir, "", args...)
			if code != 0 {
				t.Fatal(warning)
			}
			_, command, ok := strings.Cut(warning, "`")
			if !ok {
				t.Fatalf("no executable continuation in %q", warning)
			}
			command, _, ok = strings.Cut(command, "`")
			if !ok || !strings.HasPrefix(command, "gl ") {
				t.Fatalf("invalid continuation in %q", warning)
			}
			decode := func(args []string) struct {
				Nodes            []store.Glyph
				Facet, Direction string
				Depth            int
			} {
				t.Helper()
				var result struct {
					Nodes            []store.Glyph
					Facet, Direction string
					Depth            int
				}
				raw := success(t, dir, "", append(args, "--json")...)
				if err := json.Unmarshal([]byte(raw), &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			before := decode(append([]string{}, args...))
			after := decode(strings.Fields(command)[1:])
			if after.Facet != before.Facet || after.Direction != before.Direction || after.Depth != before.Depth {
				t.Fatalf("continuation changed traversal: before=%+v after=%+v", before, after)
			}
			if len(after.Nodes) <= len(before.Nodes) {
				t.Fatalf("continuation failed to expose more evidence: %d -> %d", len(before.Nodes), len(after.Nodes))
			}
			seen := map[string]bool{}
			for _, node := range after.Nodes {
				seen[node.ID] = true
			}
			for _, node := range before.Nodes {
				if !seen[node.ID] {
					t.Fatalf("continuation lost node %s", node.ID)
				}
			}
		})
	}
}
