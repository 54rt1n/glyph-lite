package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"glyph-lite/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func emptyOntology(args ...string) ([]byte, error) {
	if len(args) >= 2 && args[0] == "ontology" {
		switch args[1] {
		case "export":
			return []byte(`{"version":1,"base_revision":0,"corpus":"f45e85e8a87880c64b2b65f390e50bb52d598767b28305ac9e277b65b9ec8324","sources":[],"concepts":[],"relations":[],"corrections":[],"rejected_merges":[]}`), nil
		case "sources":
			return []byte(`{"status":"registered","sources":[]}`), nil
		}
	}
	return nil, fmt.Errorf("unsupported")
}

func mockSource(body string) ReadCLI {
	return func(args ...string) ([]byte, error) {
		if args[0] == "list" {
			b, _ := json.Marshal(map[string]any{"total": 1, "glyphs": []map[string]any{{"id": "g-abcd", "body": body, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}}})
			return b, nil
		}
		if args[0] == "related" {
			return []byte(`{"edges":[],"truncated":false}`), nil
		}
		return emptyOntology(args...)
	}
}
func migrationRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, ".glyph"), 0700); e != nil {
		t.Fatal(e)
	}
	return root
}
func TestHelperMigratesBacksUpAndUpdatesInstructions(t *testing.T) {
	root := migrationRoot(t)
	original := []byte("# Project\nUse `.glyph` for memory.\nRun `glyph --json context`, then `glyph --json amend g-abcd new`, then `glyph forget g-abcd --json`.\nDo not change glyph-lite or /bin/glyph or glyphs. See `/bin/glyph context` and `glyph model list`.\n")
	os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0640)
	os.WriteFile(filepath.Join(root, ".glyph", "keep"), []byte("old store"), 0600)
	var out bytes.Buffer
	report, e := Run(root, mockSource("original memory"), Options{}, &out)
	if e != nil {
		t.Fatalf("%v\n%s", e, out.String())
	}
	if report.Status != "complete" || report.Glyphs != 1 || len(report.Instructions) != 1 || !strings.Contains(strings.Join(report.Warnings, "\n"), "Review remaining Glyph commands in AGENTS.md") {
		t.Fatalf("report: %+v", report)
	}
	s, e := store.Find(root)
	if e != nil {
		t.Fatal(e)
	}
	g, e := s.Get("g-abcd")
	if e != nil || g.Body != "original memory" {
		t.Fatalf("glyph: %+v %v", g, e)
	}
	backup, e := os.ReadFile(filepath.Join(report.Backup, "instructions", "AGENTS.md"))
	if e != nil || !bytes.Equal(backup, original) {
		t.Fatal("instruction backup changed", e)
	}
	updated, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	for _, want := range []string{"gl --json context", "gl --json amend --revision N", "gl forget --revision N g-abcd --json", "`.glyph-lite`", "/bin/glyph", "glyph-lite:migration"} {
		if !strings.Contains(string(updated), want) {
			t.Fatalf("missing %q in %s", want, updated)
		}
	}
	st, _ := os.Stat(filepath.Join(root, "AGENTS.md"))
	if st.Mode().Perm() != 0640 {
		t.Fatal("mode changed")
	}
	old, _ := os.ReadFile(filepath.Join(root, ".glyph", "keep"))
	if string(old) != "old store" {
		t.Fatal("old store modified")
	}
	if _, e = Run(root, mockSource("other"), Options{}, &out); e == nil {
		t.Fatal("overwrote existing destination")
	}
}
func TestHelperStopsOnSourceChange(t *testing.T) {
	root := migrationRoot(t)
	os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("glyph context"), 0600)
	lists := 0
	read := func(args ...string) ([]byte, error) {
		body := "old"
		if args[0] == "list" {
			lists++
		}
		if lists > 1 {
			body = "changed"
		}
		return mockSource(body)(args...)
	}
	report, e := Run(root, read, Options{}, &bytes.Buffer{})
	if e == nil || !strings.Contains(e.Error(), "changed during export") {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(root, ".glyph-lite")); !os.IsNotExist(e) {
		t.Fatal("imported changing source")
	}
	raw, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(raw) != "glyph context" {
		t.Fatal("edited instructions on failed export")
	}
	if _, e = os.Stat(filepath.Join(report.Backup, "memory.json")); e != nil {
		t.Fatal("missing saved export")
	}
}
func TestHelperRequiresExactRootAndRejectsSymlinkInstructions(t *testing.T) {
	root := migrationRoot(t)
	child := filepath.Join(root, "child")
	os.Mkdir(child, 0700)
	if _, e := Run(child, mockSource("x"), Options{}, &bytes.Buffer{}); e == nil {
		t.Fatal("discovered ancestor")
	}
	other := filepath.Join(t.TempDir(), "external.md")
	os.WriteFile(other, []byte("glyph context"), 0600)
	os.Symlink(other, filepath.Join(root, "AGENTS.md"))
	if _, e := Run(root, mockSource("x"), Options{}, &bytes.Buffer{}); e == nil {
		t.Fatal("edited symlink")
	}
	if _, e := Run(root, mockSource("x"), Options{SkipInstructions: true}, &bytes.Buffer{}); e != nil {
		t.Fatal(e)
	}
}
func TestHelperLeavesUnrelatedInstructions(t *testing.T) {
	root := migrationRoot(t)
	original := []byte("# Build\nRun go test ./...\n")
	os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0600)
	report, e := Run(root, mockSource("x"), Options{}, &bytes.Buffer{})
	if e != nil || len(report.Instructions) != 0 {
		t.Fatalf("unexpected change: %+v %v", report, e)
	}
}

func TestHelperPreservesReviewedOntologyAndRegistrations(t *testing.T) {
	const oldStamp = "fbe7aea5840d1a9af4cdf961b62ccbc2b14137c02d88ef65bb841a039ae5bf83"
	const oldCorpus = "1e8a35c658a7e5a4fdfa20105b485d879f4271fa4e5bcaad68e8f4a3298e4ab7"
	root := migrationRoot(t)
	read := func(args ...string) ([]byte, error) {
		switch {
		case args[0] == "list":
			return []byte(`{"total":1,"glyphs":[{"id":"g-abcd","body":"original memory","refs":[{"kind":"url","target":"https://example.test/?a=1&b=2"}]}]}`), nil
		case args[0] == "related":
			return []byte(`{"edges":[],"truncated":false}`), nil
		case args[1] == "export":
			return fmt.Appendf(nil, `{"version":1,"base_revision":2,"corpus":%q,"sources":[{"id":"g-abcd","fingerprint":%q}],"concepts":[{"id":"c-pin","name":"Pin","scope":"memory","definition":"A memory preview.","aliases":[],"provenance":"asserted","sources":["g-abcd"]}],"relations":[],"corrections":[{"id":"c-pin","name":"Reviewed pin","scope":"memory","definition":"A reviewed preview.","aliases":[],"reason":"clarified wording"}],"rejected_merges":[]}`, oldCorpus, oldStamp), nil
		case args[1] == "inventory":
			return fmt.Appendf(nil, `{"version":1,"revision":2,"corpus":%q,"total":1,"sources":[{"id":"g-abcd","fingerprint":%q,"body":"original memory","tags":[],"refs":[{"kind":"url","target":"https://example.test/?a=1&b=2","label":""}],"links":[]}]}`, oldCorpus, oldStamp), nil
		case args[1] == "sources":
			return []byte(`{"status":"registered","sources":[{"path":"missing.md","status":"missing"}]}`), nil
		}
		return nil, fmt.Errorf("unexpected Glyph command %v", args)
	}
	report, err := Run(root, read, Options{}, &bytes.Buffer{})
	if err != nil || report.OntologyRevision != 2 || report.Articles != 1 {
		t.Fatalf("migration: %+v %v", report, err)
	}
	if _, err := os.Stat(filepath.Join(report.Backup, "original-ontology.json")); err != nil {
		t.Fatal(err)
	}
	s, err := store.Find(root)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ExportOntology()
	if err != nil || *p.BaseRevision != 2 || p.Corpus == oldCorpus || len(p.Sources) != 1 || p.Sources[0].Fingerprint == oldStamp ||
		len(p.Corrections) != 1 || p.Corrections[0].Name != "Reviewed pin" {
		t.Fatalf("unexpected migrated publication: %+v %v", p, err)
	}
	raw, _ := json.Marshal(p)
	if _, err := s.ApplyOntology(bytes.NewReader(raw), false, true); err != nil {
		t.Fatalf("rebased publication does not validate: %v", err)
	}
	sources, err := s.ArticleSources(root, nil, "list")
	if err != nil || len(sources) != 1 || sources[0].Path != "missing.md" || sources[0].Status != "missing" {
		t.Fatalf("missing registration lost: %+v %v", sources, err)
	}
}
