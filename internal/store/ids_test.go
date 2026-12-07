package store

import (
	"bytes"
	"strings"
	"testing"
)

func TestShortGlyphIDs(t *testing.T) {
	s := setup(t)
	a := put(t, s, "single")
	result, err := s.Batch(Graph{Etch: []GraphNode{{ID: "first", Body: "first"}, {ID: "second", Body: "second"}}, Link: []GraphLink{{Src: "first", Dst: "second", As: "supports"}}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, g := range append(result.Glyphs, a) {
		if len(g.ID) != 10 || !strings.HasPrefix(g.ID, "g-") || !validID(g.ID) || seen[g.ID] {
			t.Fatalf("invalid or duplicate short ID: %q", g.ID)
		}
		seen[g.ID] = true
		if _, err := s.Get(g.ID); err != nil {
			t.Fatal(err)
		}
	}
	if result.Links[0].Src != result.Aliases["first"] || result.Links[0].Dst != result.Aliases["second"] {
		t.Fatal("batch links lost their alias mapping")
	}
}

func TestShortIDCollisionRetry(t *testing.T) {
	s := setup(t)
	for _, id := range []string{"g-00000001", "g-00000002"} {
		if _, err := s.Put(Glyph{ID: id, Body: "existing"}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete("g-00000002", 1); err != nil {
		t.Fatal(err)
	}
	unlock, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	id, err := s.newGlyphIDLocked(bytes.NewReader([]byte{0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4}), map[string]bool{"g-00000003": true})
	if err != nil || id != "g-00000004" {
		t.Fatalf("got %q, %v; expected retries past live, deleted, and reserved IDs", id, err)
	}
}
