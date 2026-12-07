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

func TestOntologyLifecycleFreshnessAndReview(t *testing.T) {
	s := setup(t)
	g, e := s.Put(Glyph{Body: "A retrieval pin previews memory.", Summary: "Retrieval pin", Type: "concept", Tags: []string{"memory"}}, 0)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.OntologyReport("", 0, 8)
	if e != nil || r.Concepts.Total != 1 {
		t.Fatalf("local report: %+v %v", r, e)
	}
	rev := r.Revision
	r, e = s.OntologyReport("", 0, 8)
	if e != nil || r.Revision != rev {
		t.Fatalf("cache reuse: %+v %v", r, e)
	}
	inv, e := s.OntologyInventory("", 10, true)
	if e != nil {
		t.Fatal(e)
	}
	p := ontology.Empty(inv.Corpus)
	p.Sources = []ontology.SourceStamp{inv.Sources[0].SourceStamp}
	p.Concepts = []ontology.Concept{{ID: "c-pin", Terms: ontology.Terms{Name: "Pin", Scope: "memory", Definition: "A preview of memory.", Aliases: []string{"preview"}}, Evidence: ontology.Evidence{Provenance: "asserted", Sources: []string{g.ID}}}}
	apply := func(p ontology.Proposal, review, validate bool) (OntologyResult, error) {
		b, _ := json.Marshal(p)
		return s.ApplyOntology(bytes.NewReader(b), review, validate)
	}
	result, e := apply(p, false, true)
	if e != nil || result.Status != "valid" || result.Revision != 0 {
		t.Fatalf("validate: %+v %v", result, e)
	}
	result, e = apply(p, false, false)
	if e != nil || result.Revision != 1 {
		t.Fatalf("apply: %+v %v", result, e)
	}
	result, e = apply(p, false, false)
	if e != nil || result.Status != "unchanged" {
		t.Fatalf("replay: %+v %v", result, e)
	}
	exported, e := s.ExportOntology()
	if e != nil || *exported.BaseRevision != 1 {
		t.Fatal(e)
	}
	exported.Corrections = []ontology.Correction{{ID: "c-pin", Terms: ontology.Terms{Name: "Reviewed pin", Scope: "memory", Definition: "A reviewed memory preview.", Aliases: []string{"preview"}}, Reason: "clarified wording"}}
	if _, e = apply(exported, false, false); !errors.Is(e, ErrOntologyProposal) {
		t.Fatalf("unreviewed correction accepted: %v", e)
	}
	result, e = apply(exported, true, false)
	if e != nil || result.Revision != 2 {
		t.Fatalf("review: %+v %v", result, e)
	}
	protected, e := s.ExportOntology()
	if e != nil {
		t.Fatal(e)
	}
	protected.Corrections = []ontology.Correction{}
	if _, e = apply(protected, false, false); !errors.Is(e, ErrOntologyProposal) {
		t.Fatalf("discarded review: %v", e)
	}
	g.Body = "The source changed."
	if _, e = s.Put(g, 1); e != nil {
		t.Fatal(e)
	}
	if _, e = apply(exported, true, false); !errors.Is(e, ErrOntologyStale) {
		t.Fatalf("stale replay accepted: %v", e)
	}
	r, e = s.OntologyReport("preview", 0, 8)
	if e != nil || r.ImportedFreshness != "stale" {
		t.Fatalf("staleness: %+v %v", r, e)
	}
}
func TestOntologyCorpusIgnoresFocusAndPaginates(t *testing.T) {
	s := setup(t)
	a := put(t, s, "alpha")
	put(t, s, "beta")
	first, e := s.OntologyInventory("", 1, true)
	if e != nil || first.NextAfter == "" {
		t.Fatalf("page: %+v %v", first, e)
	}
	next, e := s.OntologyInventory(first.NextAfter, 1, false)
	if e != nil || first.Corpus != next.Corpus || len(next.Sources) != 1 || next.Sources[0].Body != nil {
		t.Fatalf("page: %+v %v", next, e)
	}
	a.Starred = true
	if _, e = s.Put(a, 1); e != nil {
		t.Fatal(e)
	}
	fresh, e := s.OntologyInventory("", 10, true)
	if e != nil || fresh.Corpus != first.Corpus {
		t.Fatalf("focus changed extraction corpus: %v", e)
	}
}
func TestArticleRegistrationCachingAndSourceChange(t *testing.T) {
	root := t.TempDir()
	s, e := Init(root)
	if e != nil {
		t.Fatal(e)
	}
	a := filepath.Join(root, "a.md")
	b := filepath.Join(root, "b.txt")
	os.WriteFile(a, []byte("# Decision tree\nA decision tree chooses actions.\nA decision tree uses branches.\n"), 0600)
	os.WriteFile(b, []byte("A decision tree maps choices.\nThe decision tree organizes choices."), 0600)
	if _, e = s.ArticleSources(root, []string{"a.md", "b.txt"}, "add"); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(s.Dir, "cache", "articles.json")); !os.IsNotExist(e) {
		t.Fatal("registration compiled articles")
	}
	idx, rev, e := s.EnsureArticles()
	if e != nil || len(idx.Topics) == 0 || idx.SimilarityMode != "lexical" {
		t.Fatalf("article discovery: %+v %v", idx, e)
	}
	warm, wrev, e := s.EnsureArticles()
	if e != nil || rev != wrev || !reflect.DeepEqual(idx, warm) {
		t.Fatalf("cache mismatch: %v", e)
	}
	os.WriteFile(a, []byte("# Access token\nAn access token grants permissions.\nThe access token expires."), 0600)
	changed, newrev, e := s.EnsureArticles()
	if e != nil || newrev <= rev || reflect.DeepEqual(idx, changed) {
		t.Fatalf("missed change: %v", e)
	}
	if _, e = s.ArticleSources(root, []string{"../outside.md"}, "add"); e == nil {
		t.Fatal("accepted escaping article")
	}
	os.Symlink(a, filepath.Join(root, "symlink.md"))
	if _, e = s.ArticleSources(root, []string{"symlink.md"}, "add"); e == nil {
		t.Fatal("accepted symlink")
	}
	if _, e = s.ArticleSources(root, []string{"a.md"}, "remove"); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(a); e != nil {
		t.Fatal("unregister deleted file")
	}
	os.Remove(b)
	idx, _, e = s.EnsureArticles()
	if e != nil || idx.Articles[0].Status != "missing" {
		t.Fatalf("missing source suppressed: %+v %v", idx, e)
	}
}
func TestBatchAtomicValidationAndRecovery(t *testing.T) {
	s := setup(t)
	g := Graph{Etch: []GraphNode{{ID: "a", Body: "alpha"}, {ID: "b", Body: "beta"}}, Link: []GraphLink{{Src: "a", Dst: "missing", As: "supports"}}}
	if _, e := s.Batch(g); e == nil {
		t.Fatal("invalid graph accepted")
	}
	idx, e := s.Index()
	if e != nil || len(idx.Docs) != 0 {
		t.Fatal("invalid graph partially applied")
	}
	g.Link[0].Dst = "b"
	result, e := s.Batch(g)
	if e != nil || len(result.Glyphs) != 2 || len(result.Links) != 1 || len(result.Aliases) != 2 {
		t.Fatalf("batch: %+v %v", result, e)
	}
	fresh := setup(t)
	journal := batchJournal{Version: 1, Glyphs: result.Glyphs, Edges: result.Links}
	unlock, e := fresh.lock()
	if e != nil {
		t.Fatal(e)
	}
	e = fresh.commitBatchLocked(journal, func(i int) error {
		if i == 1 {
			return errors.New("interrupted")
		}
		return nil
	})
	unlock()
	if e == nil {
		t.Fatal("expected interruption")
	}
	if _, e = fresh.Get(result.Glyphs[0].ID); e != nil {
		t.Fatal(e)
	}
	idx, e = fresh.Index()
	if e != nil || len(idx.Docs) != 2 || len(idx.Edges) != 1 {
		t.Fatalf("recovery incomplete: %+v %v", idx, e)
	}
	if _, e = os.Stat(filepath.Join(fresh.Dir, "batch.json")); !os.IsNotExist(e) {
		t.Fatal("journal not cleared")
	}
}
func TestMultiDestinationValidation(t *testing.T) {
	s := setup(t)
	a := put(t, s, "a")
	b := put(t, s, "b")
	_, e := s.Batch(Graph{Link: []GraphLink{{Src: a.ID, Dst: b.ID}, {Src: a.ID, Dst: "g-dead"}}})
	if e == nil {
		t.Fatal("accepted missing destination")
	}
	idx, e := s.Index()
	if e != nil || len(idx.Edges) != 0 {
		t.Fatal("partial multi-link")
	}
}

func TestBatchProcessCrashRecoversBeforeShow(t *testing.T) {
	for _, phase := range []string{"durable", "renamed"} {
		t.Run(phase, func(t *testing.T) {
			s := setup(t)
			cmd, cancel := helper(t, s, "", "batch-crash", phase)
			defer cancel()
			e := cmd.Run()
			if e == nil || cmd.ProcessState.ExitCode() != 23 {
				t.Fatalf("expected injected process exit: %v", e)
			}
			if _, e = s.Get("g-aaaa"); e != nil {
				t.Fatal(e)
			}
			if _, e = s.Get("g-bbbb"); e != nil {
				t.Fatal("show failed to finish journal", e)
			}
			idx, e := s.Index()
			if e != nil || len(idx.Edges) != 1 {
				t.Fatalf("incomplete recovered graph: %v", e)
			}
		})
	}
}
func TestWorkflowStateRoundTrip(t *testing.T) {
	root := t.TempDir()
	s, e := Init(root)
	if e != nil {
		t.Fatal(e)
	}
	put(t, s, "source")
	p, e := s.ExportOntology()
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(p)
	if _, e = s.ApplyOntology(bytes.NewReader(raw), false, false); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(root, "note.md"), []byte("# Notes"), 0600)
	if _, e = s.ArticleSources(root, []string{"note.md"}, "add"); e != nil {
		t.Fatal(e)
	}
	b, e := s.Export()
	if e != nil || b.Ontology == nil || b.Articles == nil {
		t.Fatalf("state omitted: %+v %v", b, e)
	}
	dst, e := Import(t.TempDir(), b)
	if e != nil {
		t.Fatal(e)
	}
	again, e := dst.Export()
	if e != nil || !reflect.DeepEqual(b, again) {
		t.Fatalf("workflow state changed: %v", e)
	}
	sources, e := dst.ArticleSources(filepath.Dir(dst.Dir), nil, "list")
	if e != nil || sources[0].Status != "missing" {
		t.Fatalf("article content incorrectly copied: %+v %v", sources, e)
	}
}

func TestRestoreAndPurgePreserveRevisionSafety(t *testing.T) {
	s := setup(t)
	g := put(t, s, "sensitive retained body")
	if e := s.Delete(g.ID, 1); e != nil {
		t.Fatal(e)
	}
	records, e := s.Deleted()
	if e != nil || len(records) != 1 || records[0].Purged {
		t.Fatalf("retained list: %+v %v", records, e)
	}
	if _, e = s.Restore(g.ID, 2); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale restore: %v", e)
	}
	restored, e := s.Restore(g.ID, 1)
	if e != nil || restored.Revision != 2 || restored.Body != g.Body {
		t.Fatalf("restore: %+v %v", restored, e)
	}
	if _, e = s.Put(g, 1); !errors.Is(e, ErrConflict) {
		t.Fatalf("ABA write accepted: %v", e)
	}
	if e = s.Delete(g.ID, 2); e != nil {
		t.Fatal(e)
	}
	if e = s.Purge(g.ID, 1); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale purge: %v", e)
	}
	if e = s.Purge(g.ID, 2); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(s.Dir, "deleted", g.ID+".json"))
	if e != nil || bytes.Contains(raw, []byte("sensitive")) {
		t.Fatalf("purge retained body: %s %v", raw, e)
	}
	if _, e = s.Restore(g.ID, 2); e == nil {
		t.Fatal("restored purged body")
	}
	if _, e = s.Put(g, 0); e == nil {
		t.Fatal("reused purged ID")
	}
}
