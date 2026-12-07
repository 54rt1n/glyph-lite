package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTransferRoundTrip(t *testing.T) {
	s := setup(t)
	a := put(t, s, "original")
	b := put(t, s, "second")
	s.Link(a.ID, b.ID, "supports")
	bundle, e := s.Export()
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(bundle)
	decoded, e := DecodeBundle(strings.NewReader(string(raw)))
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	dst, e := Import(dir, decoded)
	if e != nil {
		t.Fatal(e)
	}
	again, e := dst.Export()
	if e != nil || !reflect.DeepEqual(bundle, again) {
		t.Fatalf("roundtrip mismatch: %v", e)
	}
	if _, e = Import(dir, bundle); e == nil {
		t.Fatal("overwrote existing store")
	}
}
func TestInvalidImportNeverPublishesStore(t *testing.T) {
	dir := t.TempDir()
	b := Bundle{Version: 1, Glyphs: []Glyph{{Version: 1, ID: "g-abcd", Revision: 1, Body: "ok"}}, Edges: []Edge{{Src: "g-abcd", Dst: "g-1234", Rel: "missing"}}}
	if _, e := Import(dir, b); e == nil {
		t.Fatal("accepted dangling import")
	}
	if _, e := os.Stat(filepath.Join(dir, ".glyph-lite")); !os.IsNotExist(e) {
		t.Fatal("published invalid store")
	}
	if _, e := DecodeBundle(strings.NewReader(`{"version":1,"glyphs":[],"edges":[],"future":true}`)); e == nil {
		t.Fatal("accepted unknown fields")
	}
}

func TestImportedEdgeIdentityAndTopicFallback(t *testing.T) {
	a := Glyph{Version: 1, ID: "g-abcd", Revision: 1, Body: "\n  " + strings.Repeat("long ", 50) + "essential tail  \nnext line", Tags: []string{"topic"}}
	b := Glyph{Version: 1, ID: "g-1234", Revision: 1, Body: "second"}
	edge := Edge{ID: "e-12345678", Src: a.ID, Dst: b.ID, Rel: "supports"}
	s, err := Import(t.TempDir(), Bundle{Version: 1, Glyphs: []Glyph{a, b}, Edges: []Edge{edge}})
	if err != nil {
		t.Fatal(err)
	}
	walk, err := s.Traverse(a.ID, 1, 0, "both", false)
	if err != nil || len(walk.Edges) != 1 || walk.Edges[0].ID != edge.ID {
		t.Fatalf("unexpected traversal identity: %+v %v", walk.Edges, err)
	}
	report, err := s.AuthoredTopics(TopicQuery{Tag: "topic", TagSet: true, Limit: 1, Connections: 1})
	want := strings.Repeat("long ", 50) + "essential tail"
	if err != nil || len(report.Entries) != 1 || report.Entries[0].Summary != want || len(report.Connections) != 1 ||
		report.Connections[0].ID != edge.ID || report.Connections[0].From.Summary != want {
		t.Fatalf("unexpected topic entries or links: %+v %v", report, err)
	}
}
