package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCachedStatisticsAndAdjacency(t *testing.T) {
	s := setup(t)
	a := put(t, s, "alpha alpha beta")
	b := put(t, s, "beta gamma")
	if e := s.Link(a.ID, b.ID, "supports"); e != nil {
		t.Fatal(e)
	}
	idx, e := s.Index()
	if e != nil {
		t.Fatal(e)
	}
	if idx.TotalLength != 5 || idx.DF["beta"] != 2 || len(idx.Outgoing[a.ID]) != 1 || len(idx.Incoming[b.ID]) != 1 {
		t.Fatalf("bad derived index: %+v", idx)
	}
	cached, ok := readIndex(filepath.Join(s.Dir, "cache", "index.json"))
	if !ok || !reflect.DeepEqual(cached, idx) {
		t.Fatal("cache roundtrip mismatch")
	}
	a.Body = "delta"
	if _, e = s.Put(a, 1); e != nil {
		t.Fatal(e)
	}
	if e = s.Delete(b.ID, 1); e != nil {
		t.Fatal(e)
	}
	idx, e = s.Index()
	if e != nil {
		t.Fatal(e)
	}
	if idx.TotalLength != 1 || idx.DF["beta"] != 0 || idx.DF["delta"] != 1 || len(idx.Outgoing[a.ID]) != 0 {
		t.Fatalf("stale derived data: %+v", idx)
	}
	if e = os.RemoveAll(filepath.Join(s.Dir, "cache")); e != nil {
		t.Fatal(e)
	}
	rebuilt, e := s.Index()
	if e != nil || !reflect.DeepEqual(rebuilt, idx) {
		t.Fatalf("rebuild mismatch: %v", e)
	}
}

func TestWarmIndexDoesNotReadSources(t *testing.T) {
	s := setup(t)
	a := put(t, s, "alpha")
	b := put(t, s, "beta")
	if e := s.Link(a.ID, b.ID, "related"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Index(); e != nil {
		t.Fatal(e)
	}
	if s.RefreshStats().FilesRead != 3 {
		t.Fatal(s.RefreshStats())
	}
	if _, e := s.Index(); e != nil {
		t.Fatal(e)
	}
	if s.RefreshStats().FilesRead != 0 || s.RefreshStats().FilesChecked != 3 {
		t.Fatal(s.RefreshStats())
	}
	a.Body = "gamma"
	if _, e := s.Put(a, 1); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Index(); e != nil {
		t.Fatal(e)
	}
	if s.RefreshStats().FilesRead != 1 {
		t.Fatal(s.RefreshStats())
	}
	if _, e := s.Reindex(true); e != nil {
		t.Fatal(e)
	}
	if s.RefreshStats().FilesRead != 3 {
		t.Fatal(s.RefreshStats())
	}
}

func TestQueryFiltersAndContext(t *testing.T) {
	s := setup(t)
	a, e := s.Put(Glyph{Body: "deploy safely", Type: "decision", Tags: []string{"ops"}, Starred: true}, 0)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Put(Glyph{Body: "deploy quickly", Type: "note", Tags: []string{"other"}}, 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Link(a.ID, b.ID, "supports"); e != nil {
		t.Fatal(e)
	}
	gs, total, e := s.Query("deploy", Filter{Type: "decision", Tag: "ops", Starred: true}, false)
	if e != nil || total != 1 || len(gs) != 1 || gs[0].ID != a.ID {
		t.Fatalf("filter: %+v %d %v", gs, total, e)
	}
	stats, focus, recent, e := s.Context("ops")
	if e != nil || stats.Glyphs != 1 || stats.Edges != 1 || len(focus) != 1 || len(recent) != 0 {
		t.Fatalf("context: %+v %v", stats, e)
	}
	walk, e := s.Traverse(a.ID, 2, 1, "out", false)
	if e != nil || !walk.Truncated || len(walk.Nodes) != 1 {
		t.Fatalf("limit: %+v %v", walk, e)
	}
	walk, e = s.Traverse(a.ID, 2, 0, "in", false)
	if e != nil || len(walk.Nodes) != 1 {
		t.Fatalf("direction: %+v %v", walk, e)
	}
}

func TestBM25LengthNormalizationAndStableRanking(t *testing.T) {
	s := setup(t)
	a := put(t, s, "needle needle")
	put(t, s, "needle "+strings.Repeat("filler ", 100))
	put(t, s, "unrelated")
	hits, e := s.Search("needle", "")
	if e != nil || len(hits) != 2 || hits[0].ID != a.ID || hits[0].Score <= hits[1].Score {
		t.Fatalf("ranking: %+v %v", hits, e)
	}
	before := hits[0].Score
	if _, e = s.Reindex(true); e != nil {
		t.Fatal(e)
	}
	hits, e = s.Search("NEEDLE needle", "")
	if e != nil || hits[0].Score != before {
		t.Fatalf("query dedup or cache changed score: %+v %v", hits, e)
	}
}

func TestQueryFindsTagOnlyMatchesOnWarmCache(t *testing.T) {
	s := setup(t)
	tagged, err := s.Put(Glyph{Body: "a different body", Type: "note", Tags: []string{"Révision", "storage", "batch-write"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	text := put(t, s, "Révision")
	if _, err := s.Index(); err != nil {
		t.Fatal(err)
	}
	hits, total, err := s.Query("RÉVISION", Filter{}, false)
	if err != nil || total != 2 || hits[0].ID != text.ID || hits[1].ID != tagged.ID || hits[1].Score != 0 {
		t.Fatalf("expected text then tag match: %+v %v", hits, err)
	}
	hits, total, err = s.Query("BATCH-WRITE", Filter{Tag: "storage", Type: "note"}, false)
	if err != nil || total != 1 || hits[0].ID != tagged.ID || s.RefreshStats().FilesRead != 0 {
		t.Fatalf("expected filtered compound tag match without source reads: %+v %v", hits, err)
	}
}
