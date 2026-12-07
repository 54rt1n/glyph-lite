package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"

	"glyph-lite/internal/ontology"
)

// SetMigratedOntology maps an original Glyph publication to this bundle. The
// source inventory verifies the actual evidence, independent of how the two
// stores serialize metadata into a fingerprint.
func (b *Bundle) SetMigratedOntology(p ontology.Proposal, revision int64, originalCorpus string, sources []ontology.LocalSource) error {
	if revision < 1 || p.BaseRevision == nil || *p.BaseRevision != revision || len(sources) != len(b.Glyphs) {
		return fmt.Errorf("source ontology publication and inventory disagree")
	}
	byID := make(map[string]ontology.LocalSource, len(sources))
	for _, src := range sources {
		if _, exists := byID[src.ID]; exists {
			return fmt.Errorf("duplicate ontology source %q", src.ID)
		}
		byID[src.ID] = src
	}
	links := make(map[string][]ontologyLink)
	ends := make(map[string][2]string)
	for _, edge := range b.Edges {
		link := sourceLink(edge)
		links[edge.Src] = append(links[edge.Src], link)
		if edge.Src != edge.Dst {
			links[edge.Dst] = append(links[edge.Dst], link)
		}
		ends[link.ID] = [2]string{edge.Src, edge.Dst}
	}
	glyphs := slices.Clone(b.Glyphs)
	sort.Slice(glyphs, func(i, j int) bool { return glyphs[i].ID < glyphs[j].ID })
	oldHash, newHash := sha256.New(), sha256.New()
	writeField(oldHash, "glyph-ontology-corpus/v1")
	writeField(newHash, "glyph-ontology-corpus/v1")
	current := make(map[string]string, len(glyphs))
	for _, g := range glyphs {
		original, ok := byID[g.ID]
		incident := append([]ontologyLink{}, links[g.ID]...)
		local := ontologySource(g, incident)
		if !ok || !sameEvidence(original, local) {
			return fmt.Errorf("source ontology evidence differs from exported glyph %s", g.ID)
		}
		stamp, err := hex.DecodeString(original.Fingerprint)
		if err != nil || len(stamp) != sha256.Size {
			return fmt.Errorf("invalid source ontology fingerprint for %s", g.ID)
		}
		current[g.ID] = local.Fingerprint
		writeField(oldHash, g.ID)
		writeField(oldHash, original.Fingerprint)
		writeField(newHash, g.ID)
		writeField(newHash, local.Fingerprint)
	}
	if hex.EncodeToString(oldHash.Sum(nil)) != originalCorpus {
		return fmt.Errorf("source ontology inventory does not match its corpus")
	}
	p.Sources = slices.Clone(p.Sources)
	// Translate only current evidence. A historically stale stamp must stay stale.
	for i, src := range p.Sources {
		if original, ok := byID[src.ID]; ok && src.Fingerprint == original.Fingerprint {
			p.Sources[i].Fingerprint = current[src.ID]
		} else if p.Corpus == originalCorpus {
			return fmt.Errorf("source ontology has invalid current evidence for %s", src.ID)
		}
	}
	if p.Corpus == originalCorpus {
		for _, c := range p.Concepts {
			if err := c.Evidence.CheckAuthoredLinks(ends); err != nil {
				return err
			}
		}
		for _, r := range p.Relations {
			if err := r.Evidence.CheckAuthoredLinks(ends); err != nil {
				return err
			}
		}
		p.Corpus = hex.EncodeToString(newHash.Sum(nil))
	}
	base := revision - 1
	p.BaseRevision = &base
	b.Ontology = &ontologyPublication{Version: 1, Revision: revision, Proposal: p}
	return nil
}

func sameEvidence(a, b ontology.LocalSource) bool {
	return a.Body != nil && b.Body != nil && *a.Body == *b.Body &&
		a.Summary == b.Summary && a.Type == b.Type && a.Meta == b.Meta &&
		sameSourceList[string](a.Tags, b.Tags) &&
		sameSourceList[Ref](a.Refs, b.Refs) &&
		sameSourceList[ontologyLink](a.Links, b.Links)
}

func sameSourceList[T comparable](a, b json.RawMessage) bool {
	var x, y []T
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil &&
		x != nil && y != nil && slices.Equal(x, y)
}

// SetMigratedArticlePaths preserves registrations even for unavailable files.
// ArticleSources reports their availability against the destination workspace.
func (b *Bundle) SetMigratedArticlePaths(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	paths = slices.Clone(paths)
	sort.Strings(paths)
	reg := articleRegistry{Version: 1, Revision: 1, Paths: paths}
	if err := validateArticleRegistry(reg); err != nil {
		return err
	}
	b.Articles = &reg
	return nil
}
