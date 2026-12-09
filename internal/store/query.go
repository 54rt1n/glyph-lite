package store

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func preview(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}

type Filter struct {
	Tag, Type    string
	Starred      bool
	Since, Until time.Time
	Limit        int
}

func (f Filter) matches(g Glyph) bool {
	if f.Type != "" && g.Type != f.Type || f.Starred && !g.Starred || !f.Since.IsZero() && g.Created.Before(f.Since) || !f.Until.IsZero() && !g.Created.Before(f.Until) {
		return false
	}
	if f.Tag != "" {
		for _, t := range g.Tags {
			if t == f.Tag {
				return true
			}
		}
		return false
	}
	return true
}
func (s *Store) Query(query string, f Filter, full bool) ([]Glyph, int, error) {
	unlock, e := s.lock()
	if e != nil {
		return nil, 0, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return nil, 0, e
	}
	gs := []Glyph{}
	for _, h := range idx.Search(query, f.Tag) {
		g := h.Metadata
		if !f.matches(g) {
			continue
		}
		g.Score = h.Score
		gs = append(gs, g)
	}
	if query == "" {
		sort.Slice(gs, func(i, j int) bool {
			if gs[i].Created.Equal(gs[j].Created) {
				return gs[i].ID < gs[j].ID
			}
			return gs[i].Created.After(gs[j].Created)
		})
	}
	total := len(gs)
	if f.Limit > 0 && len(gs) > f.Limit {
		gs = gs[:f.Limit]
	}
	if full {
		for i, g := range gs {
			full, e := s.getLocked(g.ID)
			if e != nil {
				return nil, 0, e
			}
			full.Score = g.Score
			gs[i] = full
		}
	}
	return gs, total, nil
}

type WalkEdge struct {
	Edge
	From      string `json:"from"`
	To        string `json:"to"`
	Direction string `json:"direction"`
	Depth     int    `json:"depth"`
	Repeat    bool   `json:"repeat"`
}
type Traversal struct {
	Nodes     []Glyph
	Edges     []WalkEdge
	Truncated bool
}

func (s *Store) Traverse(id string, depth, limit int, direction string, full bool) (Traversal, error) {
	t := Traversal{Nodes: []Glyph{}, Edges: []WalkEdge{}}
	if depth < 0 || limit < 0 {
		return t, fmt.Errorf("negative traversal bound")
	}
	if direction != "both" && direction != "in" && direction != "out" {
		return t, fmt.Errorf("direction must be both, in, or out")
	}
	unlock, e := s.lock()
	if e != nil {
		return t, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return t, e
	}
	entry, ok := idx.Docs[id]
	if !ok {
		return t, fmt.Errorf("glyph %s not found", id)
	}
	t.Nodes = append(t.Nodes, entry.Metadata)
	type node struct {
		id    string
		depth int
	}
	queue := []node{{id, 0}}
	seen := map[string]bool{id: true}
	visitedEdges := map[string]bool{}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n.depth >= depth {
			continue
		}
		edges := []string{}
		if direction != "in" {
			edges = append(edges, idx.Outgoing[n.id]...)
		}
		if direction != "out" {
			edges = append(edges, idx.Incoming[n.id]...)
		}
		sort.Slice(edges, func(i, j int) bool {
			a, b := idx.Edges[edges[i]], idx.Edges[edges[j]]
			if !a.Created.Equal(b.Created) {
				return a.Created.Before(b.Created)
			}
			if (a.Src == n.id) != (b.Src == n.id) {
				return a.Src == n.id
			}
			if a.Src != b.Src {
				return a.Src < b.Src
			}
			if a.Dst != b.Dst {
				return a.Dst < b.Dst
			}
			if a.Rel != b.Rel {
				return a.Rel < b.Rel
			}
			return publicEdgeID(a) < publicEdgeID(b)
		})
		for _, eid := range edges {
			if visitedEdges[eid] {
				continue
			}
			visitedEdges[eid] = true
			edge := idx.Edges[eid]
			other, dir := edge.Dst, "out"
			if edge.Src != n.id {
				other, dir = edge.Src, "in"
			}
			repeat := seen[other]
			if !repeat && limit > 0 && len(t.Nodes) >= limit {
				t.Truncated = true
				continue
			}
			edge.ID = publicEdgeID(edge)
			t.Edges = append(t.Edges, WalkEdge{edge, n.id, other, dir, n.depth + 1, repeat})
			if !repeat {
				seen[other] = true
				g := idx.Docs[other].Metadata
				g.Rel = edge.Rel
				t.Nodes = append(t.Nodes, g)
				queue = append(queue, node{other, n.depth + 1})
			}
		}
	}
	if full {
		for i, g := range t.Nodes {
			v, e := s.getLocked(g.ID)
			if e != nil {
				return t, e
			}
			v.Rel = g.Rel
			t.Nodes[i] = v
		}
	}
	return t, nil
}

type Count struct {
	Type  string `json:"type,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Count int    `json:"count"`
}
type Stats struct {
	Glyphs     int       `json:"glyphs"`
	Edges      int       `json:"edges"`
	Refs       int       `json:"refs"`
	Vectors    int       `json:"vectors"`
	FocusTotal int       `json:"focus_total"`
	Tag        string    `json:"tag,omitempty"`
	ByType     []Count   `json:"by_type"`
	TopTags    []Count   `json:"top_tags"`
	Today      int       `json:"today"`
	ThisWeek   int       `json:"this_week"`
	LastEtch   time.Time `json:"last_etch"`
}

func (s *Store) Context(tag string) (Stats, []Glyph, []Glyph, error) {
	stats := Stats{Tag: tag, ByType: []Count{}, TopTags: []Count{}}
	focus, recent := []Glyph{}, []Glyph{}
	unlock, e := s.lock()
	if e != nil {
		return stats, focus, recent, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return stats, focus, recent, e
	}
	matched := map[string]bool{}
	types, tags := map[string]int{}, map[string]int{}
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for id, d := range idx.Docs {
		g := d.Metadata
		if !(Filter{Tag: tag}).matches(g) {
			continue
		}
		matched[id] = true
		stats.Glyphs++
		stats.Refs += len(g.Refs)
		typ := g.Type
		if typ == "" {
			typ = "(untyped)"
		}
		types[typ]++
		for _, t := range g.Tags {
			if t != tag {
				tags[t]++
			}
		}
		if !g.Created.Before(midnight) {
			stats.Today++
		}
		if !g.Created.Before(now.AddDate(0, 0, -7)) {
			stats.ThisWeek++
		}
		if g.Created.After(stats.LastEtch) {
			stats.LastEtch = g.Created
		}
		if g.Starred {
			focus = append(focus, g)
		} else {
			recent = append(recent, g)
		}
	}
	for _, edge := range idx.Edges {
		if _, ok := idx.Docs[edge.Src]; !ok {
			continue
		}
		if _, ok := idx.Docs[edge.Dst]; !ok {
			continue
		}
		if matched[edge.Src] || matched[edge.Dst] {
			stats.Edges++
		}
	}
	for typ, n := range types {
		stats.ByType = append(stats.ByType, Count{Type: typ, Count: n})
	}
	for t, n := range tags {
		stats.TopTags = append(stats.TopTags, Count{Tag: t, Count: n})
	}
	sort.Slice(stats.ByType, func(i, j int) bool {
		a, b := stats.ByType[i], stats.ByType[j]
		if a.Count == b.Count {
			return a.Type < b.Type
		}
		return a.Count > b.Count
	})
	sort.Slice(stats.TopTags, func(i, j int) bool {
		a, b := stats.TopTags[i], stats.TopTags[j]
		if a.Count == b.Count {
			return a.Tag < b.Tag
		}
		return a.Count > b.Count
	})
	if len(stats.TopTags) > 8 {
		stats.TopTags = stats.TopTags[:8]
	}
	order := func(gs []Glyph, standing bool) {
		sort.Slice(gs, func(i, j int) bool {
			a, b := gs[i], gs[j]
			if standing && (a.Type == "decision") != (b.Type == "decision") {
				return a.Type == "decision"
			}
			if a.Created.Equal(b.Created) {
				return a.ID < b.ID
			}
			return a.Created.After(b.Created)
		})
	}
	order(focus, false)
	order(recent, tag != "")
	stats.FocusTotal = len(focus)
	if len(recent) > 9 {
		recent = recent[:9]
	}
	// Cached metadata carries only a 200-rune body preview. Untitled context
	// entries need a longer fallback; load only the selected untitled records.
	for _, entries := range [][]Glyph{focus, recent} {
		for i, g := range entries {
			if g.Summary == "" {
				full, err := s.getLocked(g.ID)
				if err != nil {
					return stats, nil, nil, err
				}
				entries[i].Body = preview(full.Body, 250)
			}
		}
	}
	return stats, focus, recent, nil
}
