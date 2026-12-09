package cli

import (
	"glyph-lite/internal/store"
	"strings"
	"testing"
	"time"
)

func TestOntologyNamesAndConnectionsSurviveLayout(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{
		"Evidence backed publication requires explicit review of qualifications and conflicting source material",
		"Starring a record preserves extraction fingerprints but editing its evidence invalidates reviewed claims",
	}
	var glyphs []store.Glyph
	for _, name := range names {
		g, err := s.Put(store.Glyph{Type: "concept", Summary: name, Body: "A source description with a required qualification.", Tags: []string{"topic"}, Created: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		glyphs = append(glyphs, g)
	}
	rel := "requires-reviewed-evidence-before-publication"
	if err := s.Link(glyphs[0].ID, glyphs[1].ID, rel); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"ontology"},
		{"ontology", "--tag", "topic"},
		{"ontology", "--view", "concepts"},
		{"ontology", "show", "c-local-" + glyphs[0].ID},
	} {
		text := success(t, dir, "", args...)
		normalized := strings.Join(strings.Fields(text), " ")
		for _, name := range names {
			if !strings.Contains(normalized, name) {
				t.Fatalf("lost full name %q: %s", name, text)
			}
		}
		if !strings.Contains(text, rel) || !strings.Contains(text, "-->") {
			t.Fatalf("lost directed connection: %s", text)
		}
		for _, hint := range []string{"Read:", "Open:", "Next:", "Other views:", "Explore links:", "More:", "More connections:", "(none)"} {
			if strings.Contains(text, hint) {
				t.Fatalf("unexpected tutorial/empty section %q: %s", hint, text)
			}
		}
	}
	topic := success(t, dir, "", "ontology", "--tag", "topic")
	if !strings.Contains(topic, glyphs[0].ID+"  2026-12-08") {
		t.Fatalf("missing date after ID: %s", topic)
	}
	// Counts expose omitted data; navigation is taught by the skill.
	page := success(t, dir, "", "ontology", "--view", "concepts", "--limit", "1")
	if !strings.Contains(page, "CONCEPTS (1-1 of 2)") || strings.Contains(page, "More:") {
		t.Fatalf("missing counts or unexpected command: %s", page)
	}
	if next := success(t, dir, "", "ontology", "--view", "concepts", "--limit", "1", "--offset", "1"); !strings.Contains(strings.Join(strings.Fields(next), " "), names[1]) {
		t.Fatalf("continuation did not expose second concept: %s", next)
	}
	page = success(t, dir, "", "ontology", "--tag", "topic", "--connections", "0")
	if !strings.Contains(page, "CONNECTIONS (0 of 1") || strings.Contains(page, "More connections:") {
		t.Fatalf("missing connection count or unexpected command: %s", page)
	}
	if next := success(t, dir, "", "ontology", "--tag", "topic", "--connections", "1"); !strings.Contains(next, rel) || !strings.Contains(next, "TOPIC: topic") {
		t.Fatalf("connection continuation lost scope or evidence: %s", next)
	}
}
