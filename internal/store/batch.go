package store

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type GraphNode struct {
	ID      string    `json:"id"`
	Body    string    `json:"body"`
	Summary string    `json:"summary"`
	Type    string    `json:"type"`
	Starred bool      `json:"starred"`
	Tags    []string  `json:"tags"`
	Refs    GraphRefs `json:"refs"`
}
type GraphRefs []Ref

func (r *GraphRefs) UnmarshalJSON(b []byte) error {
	var values []string
	if json.Unmarshal(b, &values) == nil {
		for _, v := range values {
			k, t, ok := strings.Cut(v, ":")
			if !ok || k == "" || t == "" || k == "glyph" {
				return fmt.Errorf("invalid ref %q", v)
			}
			*r = append(*r, Ref{Kind: k, Target: t})
		}
		return nil
	}
	type raw []Ref
	var v raw
	if e := decodeJSON(b, &v); e != nil {
		return e
	}
	*r = GraphRefs(v)
	return nil
}

type GraphLink struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
	As  string `json:"as"`
	Rel string `json:"rel"`
}
type Graph struct {
	Etch []GraphNode `json:"etch"`
	Link []GraphLink `json:"link"`
}
type BatchResult struct {
	Glyphs  []Glyph           `json:"glyphs"`
	Links   []Edge            `json:"links"`
	Aliases map[string]string `json:"aliases"`
}
type batchJournal struct {
	RemoveEdges  []Edge   `json:"remove_edges,omitempty"`
	ClearDeleted []string `json:"clear_deleted,omitempty"`
	Version      int      `json:"version"`
	Glyphs       []Glyph  `json:"glyphs"`
	Edges        []Edge   `json:"edges"`
}

func (s *Store) Batch(g Graph) (BatchResult, error) {
	out := BatchResult{Glyphs: []Glyph{}, Links: []Edge{}, Aliases: map[string]string{}}
	if len(g.Etch)+len(g.Link) == 0 {
		return out, fmt.Errorf("empty graph")
	}
	unlock, e := s.lock()
	if e != nil {
		return out, e
	}
	defer unlock()
	now := time.Now().UTC()
	reserved := map[string]bool{}
	for _, n := range g.Etch {
		reserved[strings.TrimSpace(n.ID)] = true
	}
	for _, n := range g.Etch {
		n.ID = strings.TrimSpace(n.ID)
		if n.ID != "" {
			if _, ok := out.Aliases[n.ID]; ok {
				return out, fmt.Errorf("duplicate alias %q", n.ID)
			}
			if validID(n.ID) {
				if _, e := s.getLocked(n.ID); e == nil {
					return out, fmt.Errorf("alias shadows existing glyph %s", n.ID)
				} else if !os.IsNotExist(e) {
					return out, e
				}
			}
		}
		id := n.ID
		if !validID(id) {
			id, e = s.newGlyphIDLocked(rand.Reader, reserved)
			if e != nil {
				return out, e
			}
		} else if _, err := os.Lstat(filepath.Join(s.Dir, "deleted", id+".json")); err == nil {
			return out, fmt.Errorf("glyph %s was deleted; create a new ID", id)
		} else if !os.IsNotExist(err) {
			return out, err
		}
		reserved[id] = true
		node := Glyph{Version: 1, ID: id, Revision: 1, Body: strings.TrimSpace(n.Body), Summary: strings.TrimSpace(n.Summary), Type: n.Type, Starred: n.Starred, Tags: n.Tags, Refs: []Ref(n.Refs), Created: now, Updated: now}
		normalizeMetadata(&node)
		if e = validateGlyph(node, id); e != nil {
			return out, e
		}
		out.Glyphs = append(out.Glyphs, node)
		if n.ID != "" {
			out.Aliases[n.ID] = id
		}
	}
	added := map[string]bool{}
	for _, n := range out.Glyphs {
		added[n.ID] = true
	}
	edges := map[string]bool{}
	publicIDs := map[string]bool{}
	if len(g.Link) > 0 {
		files, err := os.ReadDir(filepath.Join(s.Dir, "links"))
		if err != nil {
			return out, err
		}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			data, err := readRegularFile(filepath.Join(s.Dir, "links", file.Name()))
			if err != nil {
				return out, err
			}
			var edge Edge
			if err = decodeJSON(data, &edge); err != nil {
				return out, err
			}
			if !validEdge(edge) || edgeID(edge)+".json" != file.Name() {
				return out, fmt.Errorf("invalid edge %s", file.Name())
			}
			publicIDs[publicEdgeID(edge)] = true
		}
	}
	resolve := func(id string) (string, error) {
		if v, ok := out.Aliases[id]; ok {
			return v, nil
		}
		if added[id] {
			return id, nil
		}
		_, e := s.getLocked(id)
		return id, e
	}
	for _, l := range g.Link {
		src, e := resolve(l.Src)
		if e != nil {
			return out, e
		}
		dst, e := resolve(l.Dst)
		if e != nil {
			return out, e
		}
		rel := l.As
		if rel == "" {
			rel = l.Rel
		}
		if rel == "" {
			rel = "related"
		}
		if l.As != "" && l.Rel != "" && l.As != l.Rel {
			return out, fmt.Errorf("conflicting as/rel")
		}
		edge := Edge{Src: src, Dst: dst, Rel: rel, Created: now}
		if !validEdge(edge) {
			return out, fmt.Errorf("invalid edge")
		}
		id := edgeID(edge)
		if edges[id] {
			continue
		}
		edges[id] = true
		path := filepath.Join(s.Dir, "links", id+".json")
		if b, e := readRegularFile(path); e == nil {
			var existing Edge
			if e = decodeJSON(b, &existing); e != nil {
				return out, e
			}
			if !validEdge(existing) || edgeID(existing) != id {
				return out, fmt.Errorf("invalid existing edge")
			}
			edge = existing
		} else if !os.IsNotExist(e) {
			return out, e
		} else {
			edge.ID, e = newEdgeID(rand.Reader, publicIDs)
			if e != nil {
				return out, e
			}
			publicIDs[edge.ID] = true
		}
		out.Links = append(out.Links, edge)
	}
	if e := s.commitBatchLocked(batchJournal{Version: 1, Glyphs: out.Glyphs, Edges: out.Links}, nil); e != nil {
		return out, e
	}
	for i, edge := range out.Links {
		out.Links[i].ID = publicEdgeID(edge)
	}
	return out, nil
}
func (s *Store) commitBatchLocked(j batchJournal, hook func(int) error) error {
	if e := atomicJSON(filepath.Join(s.Dir, "batch.json"), j); e != nil {
		return e
	}
	return s.replayBatchLocked(j, hook)
}
func (s *Store) recoverBatchLocked() error {
	b, e := readRegularFile(filepath.Join(s.Dir, "batch.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var j batchJournal
	if e = decodeJSON(b, &j); e != nil {
		return fmt.Errorf("batch recovery: %w", e)
	}
	// The previous process may have stopped immediately after renaming the journal.
	if e = syncDir(s.Dir); e != nil {
		return e
	}
	return s.replayBatchLocked(j, nil)
}
func (s *Store) replayBatchLocked(j batchJournal, hook func(int) error) error {
	if j.Version != 1 {
		return fmt.Errorf("unsupported batch journal")
	}
	for _, g := range j.Glyphs {
		if e := validateGlyph(g, g.ID); e != nil {
			return e
		}
	}
	for _, e := range j.Edges {
		if !validEdge(e) {
			return fmt.Errorf("invalid journal edge")
		}
	}
	// Validate every removal before replay changes any files. A missing file is
	// already applied; a replaced file must not be deleted during recovery.
	for _, edge := range j.RemoveEdges {
		if !validEdge(edge) {
			return fmt.Errorf("invalid removal journal edge")
		}
		path := filepath.Join(s.Dir, "links", edgeID(edge)+".json")
		b, err := readRegularFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var current Edge
		if err := decodeJSON(b, &current); err != nil {
			return err
		}
		if !reflect.DeepEqual(current, edge) {
			return fmt.Errorf("batch recovery conflicts with %s", path)
		}
	}
	for _, id := range j.ClearDeleted {
		if !validID(id) {
			return fmt.Errorf("invalid restore journal")
		}
		matched := false
		for _, g := range j.Glyphs {
			if g.ID == id {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("restore journal missing record")
		}
	}
	// A durable journal is the commit point. Replay is idempotent and runs before
	// every subsequent gl read/write; externally changed targets stop recovery.
	i := 0
	matchedDirs := map[string]bool{}
	write := func(path string, v any) error {
		if b, e := readRegularFile(path); e == nil {
			expected, _ := json.Marshal(v)
			var a, c any
			if decodeExact(b, &a) != nil || decodeExact(expected, &c) != nil || !reflect.DeepEqual(a, c) {
				return fmt.Errorf("batch recovery conflicts with %s", path)
			}
			matchedDirs[filepath.Dir(path)] = true
		} else if !os.IsNotExist(e) {
			return e
		} else if e = atomicJSON(path, v); e != nil {
			return e
		}
		i++
		if hook != nil {
			return hook(i)
		}
		return nil
	}
	for _, g := range j.Glyphs {
		path, e := s.path(g.ID)
		if e != nil {
			return e
		}
		if e = write(path, g); e != nil {
			return e
		}
	}
	for _, edge := range j.Edges {
		if e := write(filepath.Join(s.Dir, "links", edgeID(edge)+".json"), edge); e != nil {
			return e
		}
	}
	for _, edge := range j.RemoveEdges {
		if err := os.Remove(filepath.Join(s.Dir, "links", edgeID(edge)+".json")); err != nil && !os.IsNotExist(err) {
			return err
		}
		matchedDirs[filepath.Join(s.Dir, "links")] = true
		i++
		if hook != nil {
			if err := hook(i); err != nil {
				return err
			}
		}
	}
	// Matching files may have been renamed just before a crash. Make their
	// directory entries durable before removing a tombstone or the journal.
	for _, sub := range []string{"glyphs", "links"} {
		dir := filepath.Join(s.Dir, sub)
		if matchedDirs[dir] {
			if e := syncDir(dir); e != nil {
				return e
			}
		}
	}
	for _, id := range j.ClearDeleted {
		if e := os.Remove(filepath.Join(s.Dir, "deleted", id+".json")); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	if len(j.ClearDeleted) > 0 {
		if e := syncDir(filepath.Join(s.Dir, "deleted")); e != nil {
			return e
		}
	}
	if e := os.Remove(filepath.Join(s.Dir, "batch.json")); e != nil {
		return e
	}
	return syncDir(s.Dir)
}

func decodeExact(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return fmt.Errorf("extra JSON content")
	}
	return nil
}
