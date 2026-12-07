package store

import (
	"bytes"
	"strings"
	"testing"
)

func TestGraphPreservesIDsAndNormalizesMetadata(t *testing.T) {
	s := setup(t)
	result, err := s.Batch(Graph{Etch: []GraphNode{
		{ID: " g-abcd ", Body: "  explicit \n", Summary: "\n label \n", Tags: []string{"x", "x"}, Refs: GraphRefs{{Kind: "url", Target: "https://example.test", Label: "Example"}, {Kind: "url", Target: "https://example.test"}}},
		{ID: " alias ", Body: "other"},
	}, Link: []GraphLink{{Src: "g-abcd", Dst: "alias", As: "supports"}}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.Get("g-abcd")
	if err != nil || g.Body != "explicit" || g.Summary != "label" || len(g.Tags) != 1 || len(g.Refs) != 1 || g.Refs[0].Label != "Example" {
		t.Fatalf("%+v %v", g, err)
	}
	if result.Aliases["g-abcd"] != "g-abcd" || result.Aliases["alias"] == "" || result.Links[0].Src != "g-abcd" {
		t.Fatalf("%+v", result)
	}
	stats, _, _, err := s.Context("")
	if err != nil || stats.Refs != 1 || stats.TopTags[0].Count != 1 {
		t.Fatalf("%+v %v", stats, err)
	}
	if _, err = s.Batch(Graph{Etch: []GraphNode{{ID: "g-abcd", Body: "overwrite"}}}); err == nil {
		t.Fatal("overwrote an existing ID")
	}
	if err = s.Delete("g-abcd", 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Batch(Graph{Etch: []GraphNode{{ID: "g-abcd", Body: "reuse"}}}); err == nil {
		t.Fatal("reused a deleted ID")
	}
	if _, err = s.Batch(Graph{Etch: []GraphNode{{ID: "dup", Body: "a"}, {ID: " dup ", Body: "b"}}}); err == nil {
		t.Fatal("accepted duplicate normalized aliases")
	}
}
func TestShortEdgeIDsAreStableAndCollisionChecked(t *testing.T) {
	s := setup(t)
	a := put(t, s, "a")
	b := put(t, s, "b")
	graph := Graph{Link: []GraphLink{{Src: a.ID, Dst: b.ID, As: "supports"}}}
	first, err := s.Batch(graph)
	if err != nil {
		t.Fatal(err)
	}
	id := first.Links[0].ID
	if !strings.HasPrefix(id, "e-") || len(id) != 10 {
		t.Fatal(id)
	}
	second, err := s.Batch(graph)
	if err != nil || second.Links[0].ID != id {
		t.Fatalf("id changed: %+v %v", second, err)
	}
	walk, err := s.Traverse(a.ID, 1, 10, "both", false)
	if err != nil || walk.Edges[0].ID != id {
		t.Fatalf("%+v %v", walk, err)
	}
	bundle, err := s.Export()
	if err != nil || bundle.Edges[0].ID != id {
		t.Fatalf("%+v %v", bundle, err)
	}
	allocated, err := newEdgeID(bytes.NewReader([]byte{0, 0, 0, 1, 0, 0, 0, 2}), map[string]bool{"e-00000001": true})
	if err != nil || allocated != "e-00000002" {
		t.Fatalf("%s %v", allocated, err)
	}
}
