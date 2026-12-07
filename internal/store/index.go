package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const indexVersion = 6

type Entry struct {
	Metadata Glyph          `json:"metadata"`
	Stamp    FileStamp      `json:"stamp"`
	Hash     string         `json:"hash"`
	ID       string         `json:"id"`
	Revision int            `json:"revision"`
	Summary  string         `json:"summary"`
	Tags     []string       `json:"tags,omitempty"`
	Terms    map[string]int `json:"terms"`
	Length   int            `json:"length"`
}
type Index struct {
	EdgeStamps  map[string]FileStamp `json:"edge_stamps"`
	Version     int                  `json:"version"`
	Docs        map[string]Entry     `json:"docs"`
	Edges       map[string]Edge      `json:"edges"`
	EdgeHashes  map[string]string    `json:"edge_hashes"`
	Incoming    map[string][]string  `json:"incoming"`
	Outgoing    map[string][]string  `json:"outgoing"`
	DF          map[string]int       `json:"df"`
	Postings    map[string][]string  `json:"postings"`
	TagPostings map[string][]string  `json:"tag_postings"`
	TotalLength int                  `json:"total_length"`
}

func digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func emptyIndex() Index {
	return Index{Version: indexVersion, Docs: map[string]Entry{}, Edges: map[string]Edge{}, EdgeHashes: map[string]string{}, EdgeStamps: map[string]FileStamp{}}
}
func edgeID(e Edge) string {
	b, _ := json.Marshal(struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
		Rel string `json:"rel"`
	}{e.Src, e.Dst, e.Rel})
	return digest(b)
}
func publicEdgeID(e Edge) string {
	if e.ID != "" {
		return e.ID
	}
	return edgeID(e)
}
func validEdge(e Edge) bool {
	return validID(e.Src) && validID(e.Dst) && strings.TrimSpace(e.Rel) != ""
}
func (idx *Index) derive() {
	idx.DF = map[string]int{}
	idx.Postings = map[string][]string{}
	idx.TagPostings = map[string][]string{}
	idx.Incoming = map[string][]string{}
	idx.Outgoing = map[string][]string{}
	idx.TotalLength = 0
	ids := make([]string, 0, len(idx.Docs))
	for id := range idx.Docs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		d := idx.Docs[id]
		idx.TotalLength += d.Length
		for _, tag := range d.Tags {
			key := strings.Map(fold, tag)
			posting := idx.TagPostings[key]
			if len(posting) == 0 || posting[len(posting)-1] != id {
				idx.TagPostings[key] = append(posting, id)
			}
		}
		for t := range d.Terms {
			idx.DF[t]++
			idx.Postings[t] = append(idx.Postings[t], id)
		}
	}
	ids = ids[:0]
	for id := range idx.Edges {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := idx.Edges[id]
		if _, ok := idx.Docs[e.Src]; !ok {
			continue
		}
		if _, ok := idx.Docs[e.Dst]; !ok {
			continue
		}
		idx.Outgoing[e.Src] = append(idx.Outgoing[e.Src], id)
		idx.Incoming[e.Dst] = append(idx.Incoming[e.Dst], id)
	}
}
func saveIndex(path string, idx Index) error {
	b, e := json.Marshal(idx)
	if e != nil {
		return e
	}
	// RawMessage indentation changes bytes during outer MarshalIndent. Store the
	// payload compactly as a JSON string so its checksum survives serialization.
	return atomicJSON(path, struct {
		SHA256  string `json:"sha256"`
		Payload string `json:"data"`
	}{digest(b), string(b)})
}
func readIndex(path string) (Index, bool) {
	b, e := os.ReadFile(path)
	if e != nil {
		return emptyIndex(), false
	}
	var env struct {
		SHA256  string `json:"sha256"`
		Payload string `json:"data"`
	}
	if json.Unmarshal(b, &env) != nil || env.SHA256 != digest([]byte(env.Payload)) {
		return emptyIndex(), false
	}
	var idx Index
	if json.Unmarshal([]byte(env.Payload), &idx) != nil || idx.Version != indexVersion || idx.Docs == nil || idx.Edges == nil || idx.EdgeHashes == nil || idx.EdgeStamps == nil || idx.DF == nil || idx.Postings == nil || idx.TagPostings == nil || idx.Incoming == nil || idx.Outgoing == nil {
		return emptyIndex(), false
	}
	return idx, true
}
func (s *Store) Index() (Index, error) { return s.Reindex(false) }
func (s *Store) Reindex(force bool) (Index, error) {
	unlock, e := s.lock()
	if e != nil {
		return Index{}, e
	}
	defer unlock()
	return s.indexLocked(force)
}
func (s *Store) indexLocked(force bool) (Index, error) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	s.lastRefresh = RefreshStats{}
	path := filepath.Join(s.Dir, "cache", "index.json")
	idx, valid := readIndex(path)
	if force {
		idx = emptyIndex()
		valid = false
	}
	changed := !valid
	files, e := os.ReadDir(filepath.Join(s.Dir, "glyphs"))
	if e != nil {
		return idx, e
	}
	seen := map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(f.Name(), ".json")
		if !validID(id) {
			return idx, fmt.Errorf("invalid glyph filename %s", f.Name())
		}
		seen[id] = true
		info, e := f.Info()
		if e != nil {
			return idx, e
		}
		if !info.Mode().IsRegular() {
			return idx, fmt.Errorf("non-regular glyph %s", id)
		}
		stamp := fileStamp(info)
		s.lastRefresh.FilesChecked++
		entry, ok := idx.Docs[id]
		if ok && entry.Stamp == stamp {
			continue
		}
		s.lastRefresh.FilesRead++
		b, e := os.ReadFile(filepath.Join(s.Dir, "glyphs", f.Name()))
		if e != nil {
			return idx, e
		}
		hash := digest(b)
		if !ok || entry.Hash != hash {
			var g Glyph
			if e = decodeJSON(b, &g); e != nil {
				return idx, fmt.Errorf("glyph %s: %w", id, e)
			}
			if e = validateGlyph(g, id); e != nil {
				return idx, e
			}
			if g.Created.IsZero() {
				g.Created = g.Updated
			}

			meta := g
			meta.Body = preview(g.Body, 200)
			meta.Score = 0
			meta.Rel = ""
			entry = Entry{Metadata: meta, Stamp: stamp, Hash: hash, ID: id, Revision: g.Revision, Summary: g.Summary, Tags: g.Tags, Terms: map[string]int{}}
			for _, t := range tokens(g.Summary + " " + g.Body) {
				entry.Terms[t]++
				entry.Length++
			}
			idx.Docs[id] = entry
			changed = true
		}
		if entry.Stamp != stamp {
			entry.Stamp = stamp
			idx.Docs[id] = entry
			changed = true
		}
	}
	for id := range idx.Docs {
		if !seen[id] {
			delete(idx.Docs, id)
			changed = true
		}
	}
	files, e = os.ReadDir(filepath.Join(s.Dir, "links"))
	if e != nil {
		return idx, e
	}
	seen = map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(f.Name(), ".json")
		seen[id] = true
		info, e := f.Info()
		if e != nil {
			return idx, e
		}
		if !info.Mode().IsRegular() {
			return idx, fmt.Errorf("non-regular edge %s", id)
		}
		stamp := fileStamp(info)
		s.lastRefresh.FilesChecked++
		if old, ok := idx.EdgeStamps[id]; ok && old == stamp {
			continue
		}
		s.lastRefresh.FilesRead++
		b, e := os.ReadFile(filepath.Join(s.Dir, "links", f.Name()))
		if e != nil {
			return idx, e
		}
		hash := digest(b)
		if idx.EdgeHashes[id] != hash {
			var edge Edge
			if e = decodeJSON(b, &edge); e != nil {
				return idx, fmt.Errorf("edge %s: %w", id, e)
			}
			if !validEdge(edge) || edgeID(edge) != id {
				return idx, fmt.Errorf("invalid edge %s", id)
			}
			idx.Edges[id] = edge
			idx.EdgeHashes[id] = hash
			changed = true
		}
		idx.EdgeStamps[id] = stamp
		changed = true
	}
	for id := range idx.Edges {
		if !seen[id] {
			delete(idx.Edges, id)
			delete(idx.EdgeHashes, id)
			delete(idx.EdgeStamps, id)
			changed = true
		}
	}
	if changed {
		idx.derive()
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return idx, e
		}
		if e = saveIndex(path, idx); e != nil {
			return idx, e
		}
	}
	return idx, nil
}

type Hit struct {
	Entry
	Score float64 `json:"score"`
}

func (s *Store) Search(query, tag string) ([]Hit, error) {
	idx, e := s.Index()
	if e != nil {
		return nil, e
	}
	return idx.Search(query, tag), nil
}
func (idx Index) Search(query, tag string) []Hit {
	avg := float64(idx.TotalLength) / math.Max(1, float64(len(idx.Docs)))
	if avg == 0 {
		avg = 1
	}
	q := map[string]bool{}
	for _, t := range tokens(query) {
		q[t] = true
	}
	terms := make([]string, 0, len(q))
	candidates := map[string]bool{}
	for t := range q {
		terms = append(terms, t)
		for _, id := range idx.Postings[t] {
			candidates[id] = true
		}
		for _, id := range idx.TagPostings[t] {
			candidates[id] = true
		}
	}
	// A compound tag can also match the entire query.
	for _, id := range idx.TagPostings[strings.Map(fold, strings.TrimSpace(query))] {
		candidates[id] = true
	}
	sort.Strings(terms)
	if query == "" {
		for id := range idx.Docs {
			candidates[id] = true
		}
	}
	out := []Hit{}
	for id := range candidates {
		d := idx.Docs[id]
		if tag != "" {
			found := false
			for _, t := range d.Tags {
				if t == tag {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		score := 0.0
		for _, t := range terms {
			tf := float64(d.Terms[t])
			if tf == 0 {
				continue
			}
			idf := math.Log(1 + (float64(len(idx.Docs)-idx.DF[t])+0.5)/(float64(idx.DF[t])+0.5))
			score += idf * tf * 2.2 / (tf + 1.2*(0.25+0.75*float64(d.Length)/avg))
		}
		out = append(out, Hit{d, score})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			if query != "" && out[i].Score == 0 && !out[i].Metadata.Created.Equal(out[j].Metadata.Created) {
				return out[i].Metadata.Created.After(out[j].Metadata.Created)
			}
			return out[i].ID < out[j].ID
		}
		return out[i].Score > out[j].Score
	})
	return out
}
func (s *Store) Related(id string) ([]Glyph, error) {
	unlock, e := s.lock()
	if e != nil {
		return nil, e
	}
	defer unlock()
	if _, e = s.getLocked(id); e != nil {
		return nil, e
	}
	idx, e := s.indexLocked(false)
	if e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	out := []Glyph{}
	edges := append(append([]string{}, idx.Incoming[id]...), idx.Outgoing[id]...)
	sort.Strings(edges)
	for _, eid := range edges {
		edge := idx.Edges[eid]
		other := edge.Src
		if other == id {
			other = edge.Dst
		}
		if seen[other] {
			continue
		}
		g, e := s.getLocked(other)
		if e != nil {
			return nil, e
		}
		seen[other] = true
		out = append(out, g)
	}
	return out, nil
}
