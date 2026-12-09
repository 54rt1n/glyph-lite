package cli

import (
	"encoding/json"
	"glyph-lite/internal/store"
	"strings"
	"testing"
)

func TestAskSnippetAndFullDisclosure(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	evidence := "IT-644 cacheability is disabled until privacy approval."
	body := strings.Repeat("Background information. ", 30) + evidence + " Do not enable caching yet. " + strings.Repeat("Other details. ", 30)
	g, err := s.Put(store.Glyph{Summary: "Cache readiness", Body: body, Tags: []string{"tag-only"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	query := "IT-644 cacheability"
	text := success(t, dir, "", "ask", query)
	for _, want := range []string{g.ID + "  [tag-only]  " + g.Summary, "Updated " + g.Updated.Format("2006-01-02"), evidence, "Do not enable caching yet."} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	if strings.Contains(text, "tags:") || strings.Contains(text, "ref:") || strings.Contains(text, "[note]") {
		t.Fatalf("unexpected metadata in snippet: %s", text)
	}
	var result struct {
		Facet     string
		Hits      []searchSnippet
		Total     int
		Truncated bool
	}
	if err := json.Unmarshal([]byte(success(t, dir, "", "ask", query, "--json")), &result); err != nil {
		t.Fatal(err)
	}
	if result.Facet != "snippet" || result.Total != 1 || result.Truncated || len(result.Hits) != 1 || !strings.Contains(result.Hits[0].Excerpt, evidence) {
		t.Fatalf("bad snippet response: %+v", result)
	}
	if len(result.Hits[0].Tags) != 1 || result.Hits[0].Tags[0] != "tag-only" {
		t.Fatalf("missing authored tags: %+v", result.Hits[0])
	}
	full := success(t, dir, "", "show", result.Hits[0].ID)
	if !strings.Contains(full, strings.TrimSpace(body)) {
		t.Fatal("show lost full source")
	}
	// Explicit old facets retain their formats, including the prefix card.
	for _, facet := range []string{"pin", "card", "body", "raw", "id", "neighborhood"} {
		got := success(t, dir, "", "ask", query, "--facet", facet, "--json")
		if strings.Contains(got, `"excerpt"`) {
			t.Fatalf("changed explicit %s facet: %s", facet, got)
		}
	}
	card := success(t, dir, "", "ask", query, "--facet", "card")
	if strings.Contains(card, evidence) {
		t.Fatal("control card unexpectedly contains late evidence")
	}
	for _, q := range []string{"readiness", "tag-only"} {
		fallback := success(t, dir, "", "ask", q, "--facet", "snippet")
		if !strings.Contains(fallback, "Background information.") {
			t.Fatalf("missing opening fallback: %s", fallback)
		}
	}
	if code, _, _ := invoke(t, dir, "", "list", "--facet", "snippet"); code == 0 {
		t.Fatal("query-only facet accepted by list")
	}
}
