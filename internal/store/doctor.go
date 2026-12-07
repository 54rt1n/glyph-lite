package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Report struct {
	Glyphs    int      `json:"glyphs"`
	Edges     int      `json:"edges"`
	Dangling  []string `json:"dangling_edges"`
	Temporary []string `json:"temporary_files"`
	Deleted   int      `json:"deleted"`
	Repaired  int      `json:"repaired"`
}

func (s *Store) Doctor(repair bool) (Report, error) {
	r := Report{Dangling: []string{}, Temporary: []string{}}
	unlock, e := s.lock()
	if e != nil {
		return r, e
	}
	defer unlock()
	var problems []error
	if _, e := s.readOntologyLocked(); e != nil {
		problems = append(problems, fmt.Errorf("ontology.json: %w", e))
	}
	if _, e := s.registryLocked(); e != nil {
		problems = append(problems, fmt.Errorf("articles.json: %w", e))
	}
	if len(problems) != 0 {
		return r, errors.Join(problems...)
	}
	idx, e := s.indexLocked(true)
	if e != nil {
		return r, e
	}
	r.Glyphs = len(idx.Docs)
	r.Edges = len(idx.Edges)
	for id, edge := range idx.Edges {
		_, src := idx.Docs[edge.Src]
		_, dst := idx.Docs[edge.Dst]
		if !src || !dst {
			r.Dangling = append(r.Dangling, id)
		}
	}
	sort.Strings(r.Dangling)
	for _, sub := range []string{"", "glyphs", "links", "cache", "deleted"} {
		files, e := os.ReadDir(filepath.Join(s.Dir, sub))
		if os.IsNotExist(e) && sub == "deleted" {
			continue
		}
		if e != nil {
			return r, e
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), ".tmp-") {
				if f.IsDir() {
					return r, fmt.Errorf("unexpected temporary directory %s", f.Name())
				}
				r.Temporary = append(r.Temporary, filepath.Join(sub, f.Name()))
			}
			if sub == "deleted" && strings.HasSuffix(f.Name(), ".json") {
				r.Deleted++
			}
		}
	}
	if repair {
		for _, id := range r.Dangling {
			if e = os.Remove(filepath.Join(s.Dir, "links", id+".json")); e != nil {
				return r, e
			}
			r.Repaired++
		}
		for _, p := range r.Temporary {
			if e = os.Remove(filepath.Join(s.Dir, p)); e != nil {
				return r, e
			}
			r.Repaired++
		}
		for _, sub := range []string{"", "glyphs", "links", "cache", "deleted"} {
			if e = syncDir(filepath.Join(s.Dir, sub)); e != nil && !os.IsNotExist(e) {
				return r, e
			}
		}
		if _, e = s.indexLocked(false); e != nil {
			return r, e
		}
	}
	return r, nil
}
