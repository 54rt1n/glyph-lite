package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"glyph-lite/internal/ontology"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRemoveLinksExactAtomicAndFreshness(t *testing.T) {
	s := setup(t)
	a, b, c := put(t, s, "alpha"), put(t, s, "beta"), put(t, s, "gamma")
	before, err := s.GetMany([]string{a.ID, b.ID, c.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []Edge{{Src: a.ID, Dst: b.ID, Rel: "supports"}, {Src: a.ID, Dst: c.ID, Rel: "supports"}, {Src: a.ID, Dst: b.ID, Rel: "related"}, {Src: b.ID, Dst: a.ID, Rel: "supports"}} {
		if err := s.Link(edge.Src, edge.Dst, edge.Rel); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := s.OntologyInventory("", 10, true)
	if err != nil {
		t.Fatal(err)
	}
	p := ontology.Empty(inv.Corpus)
	for _, source := range inv.Sources {
		p.Sources = append(p.Sources, source.SourceStamp)
	}
	p.Concepts = []ontology.Concept{{ID: "c-alpha", Terms: ontology.Terms{Name: "Alpha", Scope: "test", Definition: "Alpha evidence", Aliases: []string{}}, Evidence: ontology.Evidence{Provenance: "asserted", Sources: []string{a.ID}}}}
	data, _ := json.Marshal(p)
	if _, err := s.ApplyOntology(bytes.NewReader(data), false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveLinks(a.ID, []string{b.ID, "invalid"}, "supports"); err == nil {
		t.Fatal("invalid request accepted")
	}
	idx, err := s.Index()
	if err != nil || len(idx.Edges) != 4 {
		t.Fatalf("partial removal: %v %v", idx.Edges, err)
	}
	// The first pair is unambiguous, but the second is not: remove neither.
	if _, err := s.RemoveLinks(a.ID, []string{c.ID, b.ID}, ""); err == nil {
		t.Fatal("ambiguous batch accepted")
	}
	idx, err = s.Index()
	if err != nil || len(idx.Edges) != 4 {
		t.Fatal("ambiguous batch partially applied", err)
	}
	out, err := s.RemoveLinks(a.ID, []string{b.ID, c.ID, b.ID}, "supports")
	if err != nil || len(out.Removed) != 2 || len(out.Absent) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	idx, err = s.Index()
	if err != nil || len(idx.Edges) != 2 {
		t.Fatalf("%+v %v", idx.Edges, err)
	}
	for _, edge := range idx.Edges {
		if edge.Src == a.ID && edge.Rel == "supports" {
			t.Fatal("target survived")
		}
	}
	for _, want := range before {
		got, err := s.Get(want.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("glyph changed", err)
		}
	}
	out, err = s.RemoveLinks(a.ID, []string{b.ID, c.ID}, "supports")
	if err != nil || len(out.Removed) != 0 || len(out.Absent) != 2 {
		t.Fatalf("retry: %+v %v", out, err)
	}
	fresh, err := s.OntologyInventory("", 10, true)
	if err != nil || fresh.Corpus == inv.Corpus {
		t.Fatal("corpus did not change", err)
	}
	r, err := s.OntologyReport("", 0, 8)
	if err != nil || r.ImportedFreshness != "stale" {
		t.Fatalf("freshness: %+v %v", r, err)
	}
}

func TestRemoveLinksRecovery(t *testing.T) {
	s := setup(t)
	a, b, c := put(t, s, "a"), put(t, s, "b"), put(t, s, "c")
	result, err := s.Batch(Graph{Link: []GraphLink{{Src: a.ID, Dst: b.ID, As: "supports"}, {Src: a.ID, Dst: c.ID, As: "supports"}}})
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := s.lock()
	if err != nil {
		t.Fatal(err)
	}
	err = s.commitBatchLocked(batchJournal{Version: 1, RemoveEdges: result.Links}, func(int) error { return errors.New("interrupted") })
	unlock()
	if err == nil {
		t.Fatal("expected interruption")
	}
	idx, err := s.Index()
	if err != nil || len(idx.Edges) != 0 {
		t.Fatalf("recovery: %+v %v", idx.Edges, err)
	}
	if _, err = os.Stat(filepath.Join(s.Dir, "batch.json")); !os.IsNotExist(err) {
		t.Fatal("journal remains", err)
	}
}

func TestRemovalRecoveryRejectsReplacement(t *testing.T) {
	s := setup(t)
	a, b := put(t, s, "a"), put(t, s, "b")
	r, err := s.Batch(Graph{Link: []GraphLink{{Src: a.ID, Dst: b.ID, As: "supports"}}})
	if err != nil {
		t.Fatal(err)
	}
	edge := r.Links[0]
	if err := atomicJSON(filepath.Join(s.Dir, "batch.json"), batchJournal{Version: 1, RemoveEdges: []Edge{edge}}); err != nil {
		t.Fatal(err)
	}
	edge.ID = "e-12345678"
	path := filepath.Join(s.Dir, "links", edgeID(edge)+".json")
	if err := atomicJSON(path, edge); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Index(); err == nil {
		t.Fatal("replaced edge deleted")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
