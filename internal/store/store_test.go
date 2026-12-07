package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func setup(t *testing.T) *Store {
	t.Helper()
	s, e := Init(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func put(t *testing.T, s *Store, body string) Glyph {
	t.Helper()
	g, e := s.Put(Glyph{Body: body}, 0)
	if e != nil {
		t.Fatal(e)
	}
	return g
}
func TestConcurrentCAS(t *testing.T) {
	s := setup(t)
	g := put(t, s, "original")
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.Put(g, g.Revision); results <- e }()
	}
	wg.Wait()
	close(results)
	wins := 0
	for e := range results {
		if e == nil {
			wins++
		} else if !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
	}
	if wins != 1 {
		t.Fatalf("successful writers: %d", wins)
	}
	if e := s.Delete(g.ID, 1); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale delete: %v", e)
	}
}
func TestSearchRefreshAndRecovery(t *testing.T) {
	s := setup(t)
	a := put(t, s, "rollback deployment deployment")
	put(t, s, "gardening flowers")
	hits, e := s.Search("DEPLOYMENT", "")
	if e != nil || len(hits) != 1 || hits[0].ID != a.ID {
		t.Fatalf("search: %v %v", hits, e)
	}
	a.Body = "recovery"
	if _, e = s.Put(a, a.Revision); e != nil {
		t.Fatal(e)
	}
	hits, e = s.Search("deployment", "")
	if e != nil || len(hits) != 0 {
		t.Fatalf("stale terms: %v %v", hits, e)
	}
	if e = os.WriteFile(filepath.Join(s.Dir, "cache", "index.json"), []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	hits, e = s.Search("recovery", "")
	if e != nil || len(hits) != 1 {
		t.Fatalf("cache rebuild: %v %v", hits, e)
	}
	if e = s.Delete(a.ID, 2); e != nil {
		t.Fatal(e)
	}
	hits, e = s.Search("recovery", "")
	if e != nil || len(hits) != 0 {
		t.Fatalf("deletion: %v %v", hits, e)
	}
}
func TestExternalEditAndCorruption(t *testing.T) {
	s := setup(t)
	g := put(t, s, "before")
	if _, e := s.Index(); e != nil {
		t.Fatal(e)
	}
	p, _ := s.path(g.ID)
	st, e := os.Stat(p)
	if e != nil {
		t.Fatal(e)
	}
	g.Body = "after!"
	if e = atomicJSON(p, g); e != nil {
		t.Fatal(e)
	}
	if e = os.Chtimes(p, st.ModTime(), st.ModTime()); e != nil {
		t.Fatal(e)
	}
	hits, e := s.Search("after", "")
	if e != nil || len(hits) != 1 {
		t.Fatalf("external edit: %v %v", hits, e)
	}
	if e = os.WriteFile(p, []byte("bad json"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Search("after", ""); e == nil {
		t.Fatal("corrupt source silently ignored")
	}
}
func TestLinksDeduplicateAndTolerateDeletedEndpoint(t *testing.T) {
	s := setup(t)
	a := put(t, s, "a")
	b := put(t, s, "b")
	for i := 0; i < 2; i++ {
		if e := s.Link(a.ID, b.ID, "supports"); e != nil {
			t.Fatal(e)
		}
	}
	files, e := os.ReadDir(filepath.Join(s.Dir, "links"))
	if e != nil || len(files) != 1 {
		t.Fatalf("edges: %v %v", files, e)
	}
	related, e := s.Related(a.ID)
	if e != nil || len(related) != 1 {
		t.Fatalf("related: %v %v", related, e)
	}
	if e = s.Delete(b.ID, 1); e != nil {
		t.Fatal(e)
	}
	related, e = s.Related(a.ID)
	if e != nil || len(related) != 0 {
		t.Fatalf("dangling: %v %v", related, e)
	}
}
func TestSimpleCaseFold(t *testing.T) {
	s := setup(t)
	put(t, s, "Σ σ ς Kelvin K")
	hits, e := s.Search("Σ kelvin k", "")
	if e != nil || len(hits) != 1 {
		t.Fatalf("fold: %v %v", hits, e)
	}
	if fold('Σ') != fold('ς') {
		t.Fatal("sigma variants differ")
	}
}
func TestPathTraversalRejected(t *testing.T) {
	s := setup(t)
	if _, e := s.Get("../../outside"); e == nil {
		t.Fatal("accepted traversal")
	}
}
