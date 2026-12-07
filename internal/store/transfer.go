package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"glyph-lite/internal/ontology"
	"io"
	"os"
	"path/filepath"
	"sort"
)

type Bundle struct {
	Ontology *ontologyPublication `json:"ontology,omitempty"`
	Articles *articleRegistry     `json:"articles,omitempty"`
	Version  int                  `json:"version"`
	Glyphs   []Glyph              `json:"glyphs"`
	Edges    []Edge               `json:"edges"`
}

func (s *Store) Export() (Bundle, error) {
	b := Bundle{Version: 1, Glyphs: []Glyph{}, Edges: []Edge{}}
	unlock, e := s.lock()
	if e != nil {
		return b, e
	}
	defer unlock()
	idx, e := s.indexLocked(true)
	if e != nil {
		return b, e
	}
	ids := []string{}
	for id := range idx.Docs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		g, e := s.getLocked(id)
		if e != nil {
			return b, e
		}
		b.Glyphs = append(b.Glyphs, g)
	}
	ids = ids[:0]
	for id := range idx.Edges {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		edge := idx.Edges[id]
		if _, ok := idx.Docs[edge.Src]; !ok {
			continue
		}
		if _, ok := idx.Docs[edge.Dst]; !ok {
			continue
		}
		edge.ID = publicEdgeID(edge)
		b.Edges = append(b.Edges, edge)
	}
	publication, e := s.readOntologyLocked()
	if e != nil {
		return b, e
	}
	if publication.Revision > 0 {
		b.Ontology = &publication
	}
	registry, e := s.registryLocked()
	if e != nil {
		return b, e
	}
	if registry.Revision > 0 {
		b.Articles = &registry
	}
	return b, nil
}
func DecodeBundle(r io.Reader) (Bundle, error) {
	var b Bundle
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if e := d.Decode(&b); e != nil {
		return b, e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return b, fmt.Errorf("extra JSON after bundle")
	}
	return b, ValidateBundle(b)
}
func ValidateBundle(b Bundle) error {
	if b.Ontology != nil {
		p := b.Ontology
		if p.Version != 1 || p.Revision < 1 {
			return fmt.Errorf("invalid ontology publication")
		}
		raw, _ := json.Marshal(p.Proposal)
		if _, e := ontology.Decode(bytes.NewReader(raw)); e != nil {
			return e
		}
	}
	if b.Articles != nil {
		if e := validateArticleRegistry(*b.Articles); e != nil {
			return e
		}
	}
	if b.Version != 1 {
		return fmt.Errorf("unsupported bundle version %d", b.Version)
	}
	ids := map[string]bool{}
	for _, g := range b.Glyphs {
		if e := validateGlyph(g, g.ID); e != nil {
			return e
		}
		if ids[g.ID] {
			return fmt.Errorf("duplicate glyph %s", g.ID)
		}
		ids[g.ID] = true
	}
	edges := map[string]bool{}
	publicIDs := map[string]bool{}
	for _, edge := range b.Edges {
		if !validEdge(edge) || !ids[edge.Src] || !ids[edge.Dst] {
			return fmt.Errorf("invalid or dangling imported edge")
		}
		id := edgeID(edge)
		if edges[id] {
			return fmt.Errorf("duplicate imported edge")
		}
		edges[id] = true
		publicID := publicEdgeID(edge)
		if publicIDs[publicID] {
			return fmt.Errorf("duplicate imported edge ID %q", publicID)
		}
		publicIDs[publicID] = true
	}
	return nil
}

// Import publishes a complete store by renaming a synced staging directory.
// Existing stores are never merged or replaced. gl init uses the same creation lock.
func Import(dir string, b Bundle) (*Store, error) {
	if e := ValidateBundle(b); e != nil {
		return nil, e
	}
	dir, e := filepath.Abs(dir)
	if e != nil {
		return nil, e
	}
	unlock, e := lockFile(filepath.Join(dir, ".glyph-lite-create.lock"))
	if e != nil {
		return nil, e
	}
	defer unlock()
	target := filepath.Join(dir, ".glyph-lite")
	if _, e = os.Lstat(target); e == nil {
		return nil, fmt.Errorf("destination store already exists")
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	stage, e := os.MkdirTemp(dir, ".glyph-lite-import-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(stage)
	s, e := Init(stage)
	if e != nil {
		return nil, e
	}
	for _, g := range b.Glyphs {
		p, _ := s.path(g.ID)
		if e = atomicJSON(p, g); e != nil {
			return nil, e
		}
	}
	for _, edge := range b.Edges {
		if e = atomicJSON(filepath.Join(s.Dir, "links", edgeID(edge)+".json"), edge); e != nil {
			return nil, e
		}
	}
	if b.Ontology != nil {
		if e = atomicJSON(filepath.Join(s.Dir, "ontology.json"), b.Ontology); e != nil {
			return nil, e
		}
	}
	if b.Articles != nil {
		if e = atomicJSON(filepath.Join(s.Dir, "articles.json"), b.Articles); e != nil {
			return nil, e
		}
	}
	if e = syncDir(s.Dir); e != nil {
		return nil, e
	}
	if e = os.Rename(s.Dir, target); e != nil {
		return nil, e
	}
	if e = syncDir(dir); e != nil {
		return nil, e
	}
	return &Store{Dir: target}, nil
}
