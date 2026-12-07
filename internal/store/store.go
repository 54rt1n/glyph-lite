// Package store implements JSON records and a disposable lexical search index.
package store

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Ref struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Label  string `json:"label,omitempty"`
}
type Glyph struct {
	Type     string    `json:"type,omitempty"`
	Meta     string    `json:"meta,omitempty"`
	Starred  bool      `json:"starred,omitempty"`
	Refs     []Ref     `json:"refs,omitempty"`
	Created  time.Time `json:"created_at"`
	Score    float64   `json:"score,omitempty"`
	Rel      string    `json:"rel,omitempty"`
	Version  int       `json:"version"`
	ID       string    `json:"id"`
	Revision int       `json:"revision"`
	Summary  string    `json:"summary,omitempty"`
	Body     string    `json:"body"`
	Tags     []string  `json:"tags,omitempty"`
	Updated  time.Time `json:"updated_at"`
}
type Edge struct {
	ID      string    `json:"id,omitempty"`
	Created time.Time `json:"created_at,omitempty"`
	Src     string    `json:"src"`
	Dst     string    `json:"dst"`
	Rel     string    `json:"rel"`
}
type Store struct {
	Dir         string
	statsMu     sync.RWMutex
	lastRefresh RefreshStats
}

func (s *Store) RefreshStats() RefreshStats {
	s.statsMu.RLock()
	defer s.statsMu.RUnlock()
	return s.lastRefresh
}

type RefreshStats struct {
	FilesChecked int
	FilesRead    int
}

var ErrConflict = errors.New("revision conflict")

func Init(dir string) (*Store, error) {
	unlock, e := lockFile(filepath.Join(dir, ".glyph-lite-create.lock"))
	if e != nil {
		return nil, e
	}
	defer unlock()
	s := &Store{Dir: filepath.Join(dir, ".glyph-lite")}
	if st, e := os.Lstat(s.Dir); e == nil {
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("store must be a real directory")
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	for _, sub := range []string{"glyphs", "links", "cache", "deleted"} {
		if st, e := os.Lstat(filepath.Join(s.Dir, sub)); e == nil {
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("store %s must be a real directory", sub)
			}
		} else if !os.IsNotExist(e) {
			return nil, e
		}
		if err := os.MkdirAll(filepath.Join(s.Dir, sub), 0700); err != nil {
			return nil, err
		}
	}
	if e := syncDir(s.Dir); e != nil {
		return nil, e
	}
	if e := syncDir(filepath.Dir(s.Dir)); e != nil {
		return nil, e
	}
	return s, nil
}
func Find(dir string) (*Store, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for {
		p := filepath.Join(dir, ".glyph-lite")
		if st, e := os.Lstat(p); e == nil {
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("store must be a real directory: %s", p)
			}
			return &Store{Dir: p}, nil
		} else if !os.IsNotExist(e) {
			return nil, e
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, errors.New("no .glyph-lite store; run gl init")
		}
		dir = parent
	}
}
func validID(id string) bool {
	if strings.HasPrefix(id, "g-") {
		tail := strings.TrimPrefix(id, "g-")
		if len(tail) < 4 || len(tail) > 32 {
			return false
		}
		for _, r := range tail {
			if !strings.ContainsRune("0123456789abcdef", r) {
				return false
			}
		}
		return true
	}
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == 16 && strings.ToLower(id) == id
}
func (s *Store) path(id string) (string, error) {
	if !validID(id) {
		return "", errors.New("invalid glyph ID")
	}
	if st, e := os.Lstat(filepath.Join(s.Dir, "glyphs")); e != nil {
		return "", e
	} else if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("glyphs must be a real directory")
	}
	return filepath.Join(s.Dir, "glyphs", id+".json"), nil
}
func (s *Store) Get(id string) (Glyph, error) {
	unlock, e := s.lock()
	if e != nil {
		return Glyph{}, e
	}
	defer unlock()
	return s.getLocked(id)
}
func (s *Store) getLocked(id string) (Glyph, error) {
	var g Glyph
	p, e := s.path(id)
	if e != nil {
		return g, e
	}
	info, e := os.Lstat(p)
	if e != nil {
		return g, e
	}
	if !info.Mode().IsRegular() {
		return g, fmt.Errorf("non-regular glyph %s", id)
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return g, e
	}
	if e = decodeJSON(b, &g); e != nil {
		return g, fmt.Errorf("%s: %w", p, e)
	}
	if e = validateGlyph(g, id); e != nil {
		return g, e
	}
	if g.Created.IsZero() {
		g.Created = g.Updated
	}

	return g, nil
}
func atomicJSON(path string, v any) error { return atomicJSONHook(path, v, nil) }
func atomicJSONHook(path string, v any, hook func(string) error) error {
	checkpoint := func(stage string) error {
		if hook != nil {
			return hook(stage)
		}
		return nil
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = checkpoint("created"); e != nil {
		return e
	}
	if _, e = f.Write(append(b, '\n')); e != nil {
		return e
	}
	if e = checkpoint("written"); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = checkpoint("synced"); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	if e = checkpoint("renamed"); e != nil {
		return e
	}
	if e = syncDir(filepath.Dir(path)); e != nil {
		return e
	}
	return checkpoint("durable")
}
func syncDir(path string) error {
	d, e := os.Open(path)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func decodeJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return fmt.Errorf("extra JSON content")
	}
	return nil
}
func validateGlyph(g Glyph, id string) error {
	if g.Version != 1 || g.ID != id || !validID(id) || g.Revision < 1 {
		return fmt.Errorf("invalid or unsupported glyph %s", id)
	}
	if strings.TrimSpace(g.Body) == "" || strings.ContainsAny(g.Summary, "\r\n") {
		return fmt.Errorf("invalid body/summary in glyph %s", id)
	}
	for _, r := range g.Refs {
		if r.Kind == "" || r.Target == "" || r.Kind == "glyph" {
			return fmt.Errorf("invalid reference in glyph %s", id)
		}
	}
	for _, tag := range g.Tags {
		if strings.TrimSpace(tag) == "" {
			return fmt.Errorf("empty tag in glyph %s", id)
		}
	}
	return nil
}

func (s *Store) Put(g Glyph, expected int) (Glyph, error) {
	unlock, e := s.lock()
	if e != nil {
		return g, e
	}
	defer unlock()
	if g.ID == "" {
		if expected != 0 {
			return g, ErrConflict
		}
		var b [16]byte
		if _, e = rand.Read(b[:]); e != nil {
			return g, e
		}
		g.ID = hex.EncodeToString(b[:])
	}
	p, e := s.path(g.ID)
	if e != nil {
		return g, e
	}
	if _, err := os.Lstat(filepath.Join(s.Dir, "deleted", g.ID+".json")); err == nil {
		return g, fmt.Errorf("glyph %s was deleted; create a new ID", g.ID)
	} else if !os.IsNotExist(err) {
		return g, err
	}
	old, e := s.getLocked(g.ID)
	if e == nil {
		if old.Revision != expected {
			return g, ErrConflict
		}
	} else if !os.IsNotExist(e) {
		return g, e
	} else if expected != 0 {
		return g, ErrConflict
	}
	if strings.TrimSpace(g.Body) == "" {
		return g, errors.New("empty body")
	}
	g.Summary = strings.TrimSpace(g.Summary)
	if strings.ContainsAny(g.Summary, "\r\n") {
		return g, errors.New("summary must be one line")
	}
	if e == nil {
		g.Created = old.Created
	}
	if g.Created.IsZero() {
		g.Created = time.Now().UTC()
	}
	g.Score = 0
	g.Rel = ""
	g.Version = 1
	g.Revision = expected + 1
	g.Updated = time.Now().UTC()
	if e = validateGlyph(g, g.ID); e != nil {
		return g, e
	}
	return g, atomicJSON(p, g)
}
func (s *Store) Delete(id string, expected int) error {
	unlock, e := s.lock()
	if e != nil {
		return e
	}
	defer unlock()
	g, e := s.getLocked(id)
	if e != nil {
		return e
	}
	if g.Revision != expected {
		return ErrConflict
	}
	p, _ := s.path(id)
	if e = os.MkdirAll(filepath.Join(s.Dir, "deleted"), 0700); e != nil {
		return e
	}
	if e = os.Rename(p, filepath.Join(s.Dir, "deleted", id+".json")); e != nil {
		return e
	}
	if e = syncDir(filepath.Join(s.Dir, "deleted")); e != nil {
		return e
	}
	if e = syncDir(s.Dir); e != nil {
		return e
	}
	return syncDir(filepath.Dir(p))
}
func (s *Store) Link(src, dst, rel string) error {
	if strings.TrimSpace(rel) == "" {
		return errors.New("empty relation")
	}
	unlock, e := s.lock()
	if e != nil {
		return e
	}
	defer unlock()
	if _, e = s.getLocked(src); e != nil {
		return e
	}
	if _, e = s.getLocked(dst); e != nil {
		return e
	}
	edge := Edge{Src: src, Dst: dst, Rel: rel}
	path := filepath.Join(s.Dir, "links", edgeID(edge)+".json")
	if b, err := os.ReadFile(path); err == nil {
		var existing Edge
		if err = decodeJSON(b, &existing); err != nil {
			return err
		}
		if !validEdge(existing) || edgeID(existing) != edgeID(edge) {
			return fmt.Errorf("invalid existing edge")
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	edge.Created = time.Now().UTC()
	return atomicJSON(path, edge)
}

// Fold all Unicode simple-fold equivalents to the same representative.
func fold(r rune) rune {
	m := r
	for n := unicode.SimpleFold(r); n != r; n = unicode.SimpleFold(n) {
		if n < m {
			m = n
		}
	}
	return unicode.ToLower(m)
}
func tokens(s string) []string {
	return strings.FieldsFunc(strings.Map(fold, s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}
