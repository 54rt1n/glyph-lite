package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Retained struct {
	Version  int    `json:"version"`
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Purged   bool   `json:"purged"`
	Summary  string `json:"summary,omitempty"`
}

func (s *Store) retainedLocked(id string) (Glyph, Retained, error) {
	var g Glyph
	var r Retained
	if !validID(id) {
		return g, r, fmt.Errorf("invalid glyph ID")
	}
	path := filepath.Join(s.Dir, "deleted", id+".json")
	info, e := os.Lstat(path)
	if e != nil {
		return g, r, e
	}
	if !info.Mode().IsRegular() {
		return g, r, fmt.Errorf("non-regular deleted record")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return g, r, e
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return g, r, e
	}
	if r.Version != 1 || r.ID != id || r.Revision < 1 {
		return g, r, fmt.Errorf("invalid deleted record")
	}
	if r.Purged {
		e = decodeJSON(b, &r)
		return g, r, e
	}
	if e = decodeJSON(b, &g); e != nil {
		return g, r, e
	}
	if e = validateGlyph(g, id); e != nil {
		return g, r, e
	}
	if r.Summary == "" {
		r.Summary = preview(strings.SplitN(g.Body, "\n", 2)[0], 72)
	}
	return g, r, nil
}
func (s *Store) Deleted() ([]Retained, error) {
	unlock, e := s.lock()
	if e != nil {
		return nil, e
	}
	defer unlock()
	out := []Retained{}
	files, e := os.ReadDir(filepath.Join(s.Dir, "deleted"))
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		_, r, e := s.retainedLocked(strings.TrimSuffix(f.Name(), ".json"))
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (s *Store) Restore(id string, revision int) (Glyph, error) {
	unlock, e := s.lock()
	if e != nil {
		return Glyph{}, e
	}
	defer unlock()
	g, r, e := s.retainedLocked(id)
	if e != nil {
		return g, e
	}
	if r.Revision != revision {
		return g, ErrConflict
	}
	if r.Purged {
		return g, fmt.Errorf("glyph body was purged")
	}
	if _, e = s.getLocked(id); !os.IsNotExist(e) {
		return g, fmt.Errorf("restore destination exists or is unreadable")
	}
	g.Revision++
	g.Updated = time.Now().UTC()
	if e = validateGlyph(g, id); e != nil {
		return g, e
	}
	return g, s.commitBatchLocked(batchJournal{Version: 1, Glyphs: []Glyph{g}, ClearDeleted: []string{id}}, nil)
}
func (s *Store) Purge(id string, revision int) error {
	unlock, e := s.lock()
	if e != nil {
		return e
	}
	defer unlock()
	_, r, e := s.retainedLocked(id)
	if e != nil {
		return e
	}
	if r.Revision != revision {
		return ErrConflict
	}
	if r.Purged {
		return nil
	}
	r.Purged = true
	r.Summary = ""
	return atomicJSON(filepath.Join(s.Dir, "deleted", id+".json"), r)
}
