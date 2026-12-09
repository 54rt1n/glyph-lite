package store

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type TopicQuery struct {
	Tag         string
	TagSet      bool
	Untagged    bool
	AllTags     bool
	GlyphID     string
	Offset      int
	Limit       int
	Connections int
}

type AuthoredEntry struct {
	ID            string    `json:"id"`
	Summary       string    `json:"summary"`
	SummarySource string    `json:"summary_source,omitempty"`
	Type          string    `json:"type,omitempty"`
	Starred       bool      `json:"starred"`
	Tags          []string  `json:"tags,omitempty"`
	Created       time.Time `json:"created_at"`
}

type AuthoredConnection struct {
	ID   string        `json:"id"`
	From AuthoredEntry `json:"from"`
	To   AuthoredEntry `json:"to"`
	Kind string        `json:"kind"`
}

type AuthoredTopic struct {
	Tag      string `json:"tag"`
	Untagged bool   `json:"untagged,omitempty"`
	Count    int    `json:"count"`
}
type AuthoredPreview struct {
	AuthoredTopic
	Entries []AuthoredEntry `json:"entries"`
}

type TopicReport struct {
	Workspace           string               `json:"workspace"`
	View                string               `json:"view"`
	GlyphCount          int                  `json:"glyph_count"`
	LinkCount           int                  `json:"link_count"`
	UntaggedCount       int                  `json:"untagged_count"`
	HiddenTagCount      int                  `json:"hidden_tag_count"`
	AllTags             bool                 `json:"all_tags"`
	TopicCount          int                  `json:"topic_count"`
	Topics              []AuthoredTopic      `json:"topics"`
	Previews            []AuthoredPreview    `json:"previews"`
	Focus               *AuthoredTopic       `json:"focus,omitempty"`
	Entries             []AuthoredEntry      `json:"entries"`
	EntryCount          int                  `json:"entry_count"`
	Connections         []AuthoredConnection `json:"connections"`
	EligibleConnections int                  `json:"eligible_connections"`
	ConnectionLimit     int                  `json:"connection_limit"`
	Offset              int                  `json:"offset"`
	Limit               int                  `json:"limit"`
	NextOffset          *int                 `json:"next_offset,omitempty"`
}

var batchTag = regexp.MustCompile(`^[A-Z][0-9]+$`)

func hideTopicTag(tag string) bool {
	switch tag {
	case "research", "proposal", "open-question", "current", "decision":
		return true
	}
	return batchTag.MatchString(tag)
}

func pageSlice[T any](all []T, offset, limit int) []T {
	start := min(offset, len(all))
	return append([]T{}, all[start:start+min(limit, len(all)-start)]...)
}
func topicNext(total, offset, limit int) *int {
	if total > offset && total-offset > limit {
		n := offset + limit
		return &n
	}
	return nil
}
func (s *Store) AuthoredTopics(q TopicQuery) (TopicReport, error) {
	r := TopicReport{Workspace: filepath.Base(filepath.Dir(s.Dir)), View: "topics", Offset: q.Offset, Limit: q.Limit, AllTags: q.AllTags, Topics: []AuthoredTopic{}, Previews: []AuthoredPreview{}, Entries: []AuthoredEntry{}, Connections: []AuthoredConnection{}, ConnectionLimit: q.Connections}
	if q.Offset < 0 || q.Limit < 1 || q.Limit > 50 || q.Connections < 0 || q.Connections > 50 {
		return r, fmt.Errorf("invalid topic bounds")
	}
	unlock, e := s.lock()
	if e != nil {
		return r, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return r, e
	}
	entries := map[string]AuthoredEntry{}
	counts := map[string]int{}
	for id, d := range idx.Docs {
		g := d.Metadata
		summary, origin := g.Summary, "summary"
		if strings.TrimSpace(summary) == "" {
			summary = ""
			origin = "first_body_line"
		}
		entries[id] = AuthoredEntry{ID: id, Summary: summary, SummarySource: origin, Type: g.Type, Starred: g.Starred, Tags: g.Tags, Created: g.Created}
		r.GlyphCount++
		if len(g.Tags) == 0 {
			r.UntaggedCount++
		}
		seen := map[string]bool{}
		for _, t := range g.Tags {
			if !seen[t] {
				counts[t]++
				seen[t] = true
			}
		}
	}
	all := []AuthoredTopic{}
	for tag, n := range counts {
		if !q.AllTags && hideTopicTag(tag) {
			r.HiddenTagCount++
			continue
		}
		all = append(all, AuthoredTopic{Tag: tag, Count: n})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Count == all[j].Count {
			return all[i].Tag < all[j].Tag
		}
		return all[i].Count > all[j].Count
	})
	r.TopicCount = len(all)
	selectEntries := func(tag string, untagged bool) []AuthoredEntry {
		out := []AuthoredEntry{}
		for _, entry := range entries {
			matches := untagged && len(entry.Tags) == 0
			if !untagged {
				for _, t := range entry.Tags {
					if t == tag {
						matches = true
					}
				}
			}
			if matches {
				out = append(out, entry)
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Starred != out[j].Starred {
				return out[i].Starred
			}
			return out[i].ID < out[j].ID
		})
		return out
	}
	displayed := map[string]bool{}
	switch {
	case q.GlyphID != "":
		r.View = "glyph"
		if entry, ok := entries[q.GlyphID]; ok {
			r.Entries = append(r.Entries, entry)
		}
		r.EntryCount = len(r.Entries)
	case q.TagSet || q.Untagged:
		r.View = "topic"
		selected := selectEntries(q.Tag, q.Untagged)
		r.Focus = &AuthoredTopic{Tag: q.Tag, Untagged: q.Untagged, Count: len(selected)}
		r.EntryCount = len(selected)
		r.Entries = pageSlice(selected, q.Offset, q.Limit)
		r.NextOffset = topicNext(r.EntryCount, q.Offset, q.Limit)
	default:
		r.Topics = pageSlice(all, q.Offset, q.Limit)
		r.NextOffset = topicNext(r.TopicCount, q.Offset, q.Limit)
		preview := r.Topics[:min(4, len(r.Topics))]
		if len(all) == 0 && r.UntaggedCount > 0 && q.Offset == 0 {
			preview = []AuthoredTopic{{Untagged: true, Count: r.UntaggedCount}}
		}
		for _, t := range preview {
			es := pageSlice(selectEntries(t.Tag, t.Untagged), 0, 2)
			r.Previews = append(r.Previews, AuthoredPreview{t, es})
			for _, e := range es {
				displayed[e.ID] = true
			}
		}
	}
	for _, entry := range r.Entries {
		displayed[entry.ID] = true
	}
	connections := []AuthoredConnection{}
	for _, edge := range idx.Edges {
		from, a := entries[edge.Src]
		to, b := entries[edge.Dst]
		if !a || !b {
			continue
		}
		r.LinkCount++
		if displayed[edge.Src] || displayed[edge.Dst] {
			connections = append(connections, AuthoredConnection{publicEdgeID(edge), from, to, edge.Rel})
		}
	}
	sort.Slice(connections, func(i, j int) bool {
		a, b := connections[i], connections[j]
		bothA, bothB := displayed[a.From.ID] && displayed[a.To.ID], displayed[b.From.ID] && displayed[b.To.ID]
		if bothA != bothB {
			return bothA
		}
		return a.ID < b.ID
	})
	r.EligibleConnections = len(connections)
	r.Connections = pageSlice(connections, 0, q.Connections)
	// Read bodies only for entries that survived pagination and need a label.
	fill := func(entry *AuthoredEntry) error {
		if entry.SummarySource != "first_body_line" {
			return nil
		}
		cached := entries[entry.ID]
		if cached.Summary == "" {
			g, e := s.getLocked(entry.ID)
			if e != nil {
				return e
			}
			line, _, _ := strings.Cut(strings.TrimSpace(g.Body), "\n")
			cached.Summary = strings.TrimSpace(line)
			entries[entry.ID] = cached
		}
		entry.Summary = cached.Summary
		return nil
	}
	for i := range r.Entries {
		if e := fill(&r.Entries[i]); e != nil {
			return r, e
		}
	}
	for _, p := range r.Previews {
		for i := range p.Entries {
			if e := fill(&p.Entries[i]); e != nil {
				return r, e
			}
		}
	}
	for i := range r.Connections {
		if e := fill(&r.Connections[i].From); e != nil {
			return r, e
		}
		if e := fill(&r.Connections[i].To); e != nil {
			return r, e
		}
	}
	return r, nil
}
