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
		if len(g.ID) < 6 || len(g.ID) > 14 || !strings.HasPrefix(g.ID, "g-") || !validID(g.ID) || seen[g.ID] {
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
	for _, id := range []string{"g-0001", "g-0002"} {
		if _, err := s.Put(Glyph{ID: id, Body: "existing"}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete("g-0002", 1); err != nil {
		t.Fatal(err)
	}
	unlock, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	id, err := s.newGlyphIDLocked(bytes.NewReader([]byte{0, 1, 0, 2, 0, 3, 0, 0, 4}), map[string]bool{"g-0003": true})
	if err != nil || id != "g-000004" {
		t.Fatalf("got %q, %v; expected retries past live, deleted, and reserved IDs", id, err)
	}
}

func TestShortIDStartsAtFourHexCharacters(t *testing.T) {
	s := setup(t)
	unlock, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	id, err := s.newGlyphIDLocked(bytes.NewReader([]byte{0xa1, 0xb2}), nil)
	if err != nil || id != "g-a1b2" {
		t.Fatalf("got %q, %v; expected original Glyph format g-a1b2", id, err)
	}
}
