// Package migrate converts original Glyph CLI JSON to a portable lite bundle.
// It has no SQL dependency. The supplied reader must run against a quiescent store.
package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"glyph-lite/internal/ontology"
	"glyph-lite/internal/store"
)

type ReadCLI func(args ...string) ([]byte, error)

func Export(read ReadCLI) (store.Bundle, error) {
	return export(read, nil)
}

func export(read ReadCLI, originalOntology *json.RawMessage) (store.Bundle, error) {
	out := store.Bundle{Version: 1, Glyphs: []store.Glyph{}, Edges: []store.Edge{}}
	raw, e := read("list", "--facet", "raw", "--limit", "2147483647", "--json")
	if e != nil {
		return out, e
	}
	var list struct {
		Glyphs []store.Glyph `json:"glyphs"`
		Total  *int          `json:"total"`
	}
	if e = json.Unmarshal(raw, &list); e != nil {
		return out, e
	}
	if list.Total == nil || list.Glyphs == nil {
		return out, fmt.Errorf("source list missing total or glyphs array")
	}
	if len(list.Glyphs) != *list.Total {
		return out, fmt.Errorf("source list truncated: got %d of %d", len(list.Glyphs), *list.Total)
	}
	edges := map[string]store.Edge{}
	for _, g := range list.Glyphs {
		g.Version = 1
		g.Revision = 1
		g.Score = 0
		g.Rel = ""
		out.Glyphs = append(out.Glyphs, g)
		raw, e = read("related", g.ID, "--depth", "1", "--limit", "2147483647", "--json")
		if e != nil {
			return out, e
		}
		var walk struct {
			Edges     []store.Edge `json:"edges"`
			Truncated *bool        `json:"truncated"`
		}
		if e = json.Unmarshal(raw, &walk); e != nil {
			return out, e
		}
		if walk.Truncated == nil || walk.Edges == nil {
			return out, fmt.Errorf("source related %s missing truncated or edges array", g.ID)
		}
		if *walk.Truncated {
			return out, fmt.Errorf("source traversal truncated")
		}
		for _, edge := range walk.Edges {
			key, _ := json.Marshal([]string{edge.Src, edge.Dst, edge.Rel})
			if prior, ok := edges[string(key)]; ok && (prior.ID != edge.ID || !prior.Created.Equal(edge.Created)) {
				return out, fmt.Errorf("source traversal disagrees about edge %s -> %s", edge.Src, edge.Dst)
			}
			edges[string(key)] = edge
		}
	}
	keys := []string{}
	for k := range edges {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out.Edges = append(out.Edges, edges[k])
	}
	sort.Slice(out.Glyphs, func(i, j int) bool { return out.Glyphs[i].ID < out.Glyphs[j].ID })
	if e := store.ValidateBundle(out); e != nil {
		return out, e
	}
	if e := exportOntology(read, &out, originalOntology); e != nil {
		return out, e
	}
	return out, exportArticles(read, &out)
}

func exportOntology(read ReadCLI, b *store.Bundle, original *json.RawMessage) error {
	raw, err := read("ontology", "export", "--json")
	if err != nil {
		return err
	}
	p, err := ontology.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("source ontology export: %w", err)
	}
	revision := *p.BaseRevision
	if revision == 0 {
		if len(p.Sources)+len(p.Concepts)+len(p.Relations)+len(p.Corrections)+len(p.RejectedMerges) != 0 {
			return fmt.Errorf("source ontology reports authored state at revision zero")
		}
		return nil
	}
	if original != nil {
		*original = raw
	}
	var sources []ontology.LocalSource
	var after, corpus string
	for {
		args := []string{"ontology", "inventory", "--body", "--limit", "50", "--json"}
		if after != "" {
			args = append(args, "--after", after)
		}
		raw, err := read(args...)
		if err != nil {
			return err
		}
		var page struct {
			Version   int                     `json:"version"`
			Revision  int64                   `json:"revision"`
			Corpus    string                  `json:"corpus"`
			Total     *int                    `json:"total"`
			Sources   *[]ontology.LocalSource `json:"sources"`
			NextAfter string                  `json:"next_after"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return fmt.Errorf("source ontology inventory: %w", err)
		}
		if page.Version != ontology.Version || page.Revision != revision || page.Total == nil ||
			*page.Total != len(b.Glyphs) || page.Sources == nil || page.Corpus == "" ||
			(after != "" && page.Corpus != corpus) {
			return fmt.Errorf("inconsistent source ontology inventory")
		}
		corpus = page.Corpus
		for _, src := range *page.Sources {
			if src.ID <= after {
				return fmt.Errorf("source ontology inventory is out of order")
			}
			after = src.ID
			sources = append(sources, src)
		}
		if page.NextAfter == "" {
			break
		}
		if len(*page.Sources) == 0 || page.NextAfter != after || len(sources) >= *page.Total {
			return fmt.Errorf("invalid source ontology inventory cursor")
		}
	}
	return b.SetMigratedOntology(p, revision, corpus, sources)
}

func exportArticles(read ReadCLI, b *store.Bundle) error {
	raw, err := read("ontology", "sources", "list", "--json")
	if err != nil {
		return err
	}
	var registry struct {
		Status  string `json:"status"`
		Sources []struct {
			Path string `json:"path"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(raw, &registry); err != nil {
		return fmt.Errorf("source article registry: %w", err)
	}
	if registry.Status != "registered" || registry.Sources == nil {
		return fmt.Errorf("invalid source article registry response")
	}
	paths := make([]string, 0, len(registry.Sources))
	for _, src := range registry.Sources {
		paths = append(paths, src.Path)
	}
	return b.SetMigratedArticlePaths(paths)
}
