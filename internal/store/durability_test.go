package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeletedIDsCannotBeReused(t *testing.T) {
	s := setup(t)
	g := put(t, s, "keep history")
	if e := s.Delete(g.ID, 1); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Put(g, 0); e == nil {
		t.Fatal("deleted ID resurrected")
	}
	b, e := os.ReadFile(filepath.Join(s.Dir, "deleted", g.ID+".json"))
	if e != nil {
		t.Fatal(e)
	}
	var old Glyph
	if e = json.Unmarshal(b, &old); e != nil || old.Body != g.Body {
		t.Fatalf("deleted record lost: %v", e)
	}
}
func TestAtomicFailuresLeaveValidRecord(t *testing.T) {
	for _, phase := range []string{"created", "written", "synced", "renamed", "durable"} {
		t.Run(phase, func(t *testing.T) {
			s := setup(t)
			g := put(t, s, "old")
			p, _ := s.path(g.ID)
			next := g
			next.Body = "new"
			next.Revision++
			e := atomicJSONHook(p, next, func(stage string) error {
				if phase == stage {
					return errors.New("injected I/O failure")
				}
				return nil
			})
			if e == nil {
				t.Fatal("expected failure")
			}
			got, e := s.Get(g.ID)
			if e != nil {
				t.Fatal(e)
			}
			want := "old"
			if phase == "renamed" || phase == "durable" {
				want = "new"
			}
			if got.Body != want {
				t.Fatal(got.Body)
			}
		})
	}
}
func TestProcessHelper(t *testing.T) {
	mode := os.Getenv("GL_TEST_MODE")
	if mode == "" {
		return
	}
	s := &Store{Dir: os.Getenv("GL_TEST_DIR")}
	id := os.Getenv("GL_TEST_ID")
	switch mode {
	case "cas":
		g, e := s.Get(id)
		if e != nil {
			os.Exit(10)
		}
		g.Body = "process winner"
		_, e = s.Put(g, 1)
		if errors.Is(e, ErrConflict) {
			os.Exit(3)
		}
		if e != nil {
			os.Exit(11)
		}
		os.Exit(0)
	case "batch-crash":
		unlock, e := s.lock()
		if e != nil {
			os.Exit(12)
		}
		defer unlock()
		nodes := []Glyph{{Version: 1, ID: "g-aaaa", Revision: 1, Body: "batch first"}, {Version: 1, ID: "g-bbbb", Revision: 1, Body: "batch second"}}
		j := batchJournal{Version: 1, Glyphs: nodes, Edges: []Edge{{Src: "g-aaaa", Dst: "g-bbbb", Rel: "supports"}}}
		if os.Getenv("GL_TEST_PHASE") == "renamed" {
			if e := atomicJSON(filepath.Join(s.Dir, "batch.json"), j); e != nil {
				os.Exit(14)
			}
			path, _ := s.path(nodes[0].ID)
			_ = atomicJSONHook(path, nodes[0], func(stage string) error {
				if stage == "renamed" {
					os.Exit(23)
				}
				return nil
			})
			os.Exit(14)
		}
		_ = s.commitBatchLocked(j, func(i int) error {
			if i == 1 {
				os.Exit(23)
			}
			return nil
		})
		os.Exit(14)
	case "crash":
		unlock, e := s.lock()
		if e != nil {
			os.Exit(12)
		}
		defer unlock()
		g, e := s.getLocked(id)
		if e != nil {
			os.Exit(13)
		}
		g.Body = "new"
		g.Revision++
		p, _ := s.path(id)
		_ = atomicJSONHook(p, g, func(stage string) error {
			if stage == os.Getenv("GL_TEST_PHASE") {
				os.Exit(23)
			}
			return nil
		})
		os.Exit(14)
	}
	os.Exit(15)
}
func helper(t *testing.T, s *Store, id, mode, phase string) (*exec.Cmd, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProcessHelper$")
	cmd.Env = append(os.Environ(), "GL_TEST_MODE="+mode, "GL_TEST_DIR="+s.Dir, "GL_TEST_ID="+id, "GL_TEST_PHASE="+phase)
	return cmd, cancel
}
func TestProcessCAS(t *testing.T) {
	s := setup(t)
	g := put(t, s, "initial")
	cmds := []*exec.Cmd{}
	for i := 0; i < 8; i++ {
		cmd, cancel := helper(t, s, g.ID, "cas", "")
		defer cancel()
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		cmds = append(cmds, cmd)
	}
	wins := 0
	for _, cmd := range cmds {
		e := cmd.Wait()
		if e == nil {
			wins++
			continue
		}
		var exit *exec.ExitError
		if !errors.As(e, &exit) || exit.ExitCode() != 3 {
			t.Fatalf("process failed: %v", e)
		}
	}
	if wins != 1 {
		t.Fatalf("winners: %d", wins)
	}
}
func TestCrashRecoveryAndLockRelease(t *testing.T) {
	for _, phase := range []string{"created", "written", "synced", "renamed", "durable"} {
		t.Run(phase, func(t *testing.T) {
			s := setup(t)
			g := put(t, s, "old")
			if _, e := s.Index(); e != nil {
				t.Fatal(e)
			}
			cmd, cancel := helper(t, s, g.ID, "crash", phase)
			defer cancel()
			e := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(e, &exit) || exit.ExitCode() != 23 {
				t.Fatalf("helper did not crash: %v", e)
			}
			// This reacquires the abandoned process lock, validates sources, and removes
			// temporary files left because os.Exit bypassed deferred cleanup.
			report, e := s.Doctor(true)
			if e != nil {
				t.Fatal(e)
			}
			if phase == "created" || phase == "written" || phase == "synced" {
				if report.Repaired != 1 {
					t.Fatalf("cleanup: %+v", report)
				}
			}
			got, e := s.Get(g.ID)
			if e != nil {
				t.Fatal(e)
			}
			want := "old"
			if phase == "renamed" || phase == "durable" {
				want = "new"
			}
			if got.Body != want {
				t.Fatal(got.Body)
			}
			hits, e := s.Search(want, "")
			if e != nil || len(hits) != 1 {
				t.Fatalf("cache recovery: %v %v", hits, e)
			}
		})
	}
}
func TestDoctorCleansDanglingEdges(t *testing.T) {
	s := setup(t)
	a := put(t, s, "a")
	b := put(t, s, "b")
	s.Link(a.ID, b.ID, "supports")
	s.Delete(b.ID, 1)
	report, e := s.Doctor(false)
	if e != nil || len(report.Dangling) != 1 {
		t.Fatalf("%+v %v", report, e)
	}
	report, e = s.Doctor(true)
	if e != nil || report.Repaired != 1 {
		t.Fatalf("%+v %v", report, e)
	}
	report, e = s.Doctor(false)
	if e != nil || len(report.Dangling) != 0 {
		t.Fatalf("%+v %v", report, e)
	}
}
func TestScaleCorrectness(t *testing.T) {
	if testing.Short() {
		t.Skip("scale fixture")
	}
	s := setup(t)
	const count = 1000
	for i := 0; i < count; i++ {
		g := Glyph{Version: 1, ID: fmt.Sprintf("%032x", i+1), Revision: 1, Body: fmt.Sprintf("project deployment unique%d %s", i, strings.Repeat("ordinary ", 100))}
		b, _ := json.Marshal(g)
		if e := os.WriteFile(filepath.Join(s.Dir, "glyphs", g.ID+".json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	idx, e := s.Index()
	if e != nil {
		t.Fatal(e)
	}
	if len(idx.Docs) != count || idx.DF["deployment"] != count {
		t.Fatal("incorrect corpus statistics")
	}
	hits, e := s.Search("unique723", "")
	if e != nil || len(hits) != 1 {
		t.Fatalf("%d hits: %v", len(hits), e)
	}
	if s.RefreshStats().FilesRead != 0 {
		t.Fatal("warm search read source content")
	}
}
func BenchmarkWarmSearch1000(b *testing.B)  { benchmarkWarmSearch(b, 1000) }
func BenchmarkWarmSearch10000(b *testing.B) { benchmarkWarmSearch(b, 10000) }
func benchmarkWarmSearch(b *testing.B, count int) {
	s, e := Init(b.TempDir())
	if e != nil {
		b.Fatal(e)
	}
	for i := 0; i < count; i++ {
		g := Glyph{Version: 1, ID: fmt.Sprintf("%032x", i+1), Revision: 1, Body: fmt.Sprintf("deployment unique%d %s", i, strings.Repeat("ordinary ", 100))}
		raw, _ := json.Marshal(g)
		if e = os.WriteFile(filepath.Join(s.Dir, "glyphs", g.ID+".json"), raw, 0600); e != nil {
			b.Fatal(e)
		}
	}
	if _, e = s.Index(); e != nil {
		b.Fatal(e)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e = s.Search("unique723", ""); e != nil {
			b.Fatal(e)
		}
	}
}

func TestConcurrentQueries(t *testing.T) {
	s := setup(t)
	put(t, s, "shared query")
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() { _, _, e := s.Query("shared", Filter{}, true); errs <- e }()
	}
	for i := 0; i < 8; i++ {
		if e := <-errs; e != nil {
			t.Fatal(e)
		}
	}
}
func TestSymlinkSourcesRejected(t *testing.T) {
	s := setup(t)
	g := put(t, s, "original")
	p, _ := s.path(g.ID)
	if e := os.Remove(p); e != nil {
		t.Fatal(e)
	}
	external := filepath.Join(t.TempDir(), "outside.json")
	raw, _ := json.Marshal(g)
	os.WriteFile(external, raw, 0600)
	if e := os.Symlink(external, p); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Get(g.ID); e == nil {
		t.Fatal("show followed symlink")
	}
	if _, e := s.Index(); e == nil {
		t.Fatal("index followed symlink")
	}
}

func TestBatchRecoveryKeepsJournalOnInvalidTarget(t *testing.T) {
	s := setup(t)
	g := put(t, s, "expected")
	journal := filepath.Join(s.Dir, "batch.json")
	if err := atomicJSON(journal, batchJournal{Version: 1, Glyphs: []Glyph{g}}); err != nil {
		t.Fatal(err)
	}
	path, _ := s.path(g.ID)
	raw, _ := json.Marshal(g)
	if err := os.WriteFile(path, append(raw, []byte("\n{}")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(g.ID); err == nil || !strings.Contains(err.Error(), "batch recovery conflicts") {
		t.Fatalf("expected recovery conflict: %v", err)
	}
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("recovery removed journal: %v", err)
	}
}

func TestDoctorValidatesMetadataAndRepairsRootTemporaryFiles(t *testing.T) {
	s := setup(t)
	temp := filepath.Join(s.Dir, ".tmp-stranded")
	if err := os.WriteFile(temp, []byte("abandoned"), 0600); err != nil {
		t.Fatal(err)
	}
	report, err := s.Doctor(true)
	if err != nil || len(report.Temporary) != 1 || report.Repaired != 1 {
		t.Fatalf("expected root file cleanup: %+v %v", report, err)
	}
	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatalf("temporary file wasn't removed: %v", err)
	}
	for _, name := range []string{"ontology.json", "articles.json"} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte("{"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, err = s.Doctor(true)
	if err == nil || !strings.Contains(err.Error(), "ontology.json") || !strings.Contains(err.Error(), "articles.json") {
		t.Fatalf("expected both authoritative files to be diagnosed: %v", err)
	}
}

func TestRootMetadataSymlinksRejected(t *testing.T) {
	for _, name := range []string{"batch.json", "ontology.json", "articles.json"} {
		t.Run(name, func(t *testing.T) {
			s := setup(t)
			outside := filepath.Join(t.TempDir(), "absent.json")
			if err := os.Symlink(outside, filepath.Join(s.Dir, name)); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Doctor(false); err == nil {
				t.Fatal("doctor treated a symlink as absent")
			}
		})
	}
}
