package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"glyph-lite/internal/ontology"
	"hash"
	"io"
	"os"
	"path/filepath"
	"sort"
)

var ErrOntologyProposal = errors.New("invalid ontology proposal")
var ErrOntologyStale = errors.New("stale ontology input")
var ErrOntologyRevision = errors.New("ontology revision conflict")
var ErrOntologyCompile = errors.New("ontology compilation failed")

type OntologyInventory struct {
	Version   int                    `json:"version"`
	Revision  int64                  `json:"revision"`
	Corpus    string                 `json:"corpus"`
	Total     int                    `json:"total"`
	Sources   []ontology.LocalSource `json:"sources"`
	NextAfter string                 `json:"next_after,omitempty"`
}
type ontologyPublication struct {
	Version  int               `json:"version"`
	Revision int64             `json:"revision"`
	Proposal ontology.Proposal `json:"proposal"`
}
type localPublication struct {
	Version  int                 `json:"version"`
	Revision int64               `json:"revision"`
	Manifest string              `json:"manifest"`
	Index    ontology.LocalIndex `json:"index"`
}

func writeField(h hash.Hash, s string) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(s)))
	h.Write(n[:])
	io.WriteString(h, s)
}
func (s *Store) readOntologyLocked() (ontologyPublication, error) {
	var p ontologyPublication
	b, e := readRegularFile(filepath.Join(s.Dir, "ontology.json"))
	if os.IsNotExist(e) {
		return p, nil
	}
	if e != nil {
		return p, e
	}
	if e = decodeJSON(b, &p); e != nil {
		return p, e
	}
	if p.Version != 1 || p.Revision < 1 {
		return p, fmt.Errorf("unsupported ontology publication")
	}
	raw, _ := json.Marshal(p.Proposal)
	if _, e = ontology.Decode(bytes.NewReader(raw)); e != nil {
		return p, e
	}
	return p, nil
}

type ontologyLink struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

func sourceLink(e Edge) ontologyLink {
	return ontologyLink{publicEdgeID(e), e.Src, e.Dst, e.Rel}
}

func ontologySource(g Glyph, links []ontologyLink) ontology.LocalSource {
	tags := append([]string{}, g.Tags...)
	sort.Strings(tags)
	refs := append([]Ref{}, g.Refs...)
	sort.Slice(refs, func(i, j int) bool {
		a, b := refs[i], refs[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Label < b.Label
	})
	sort.Slice(links, func(i, j int) bool {
		a, b := links[i], links[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.To != b.To {
			return a.To < b.To
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.ID < b.ID
	})
	tb, _ := json.Marshal(tags)
	rb, _ := json.Marshal(refs)
	lb, _ := json.Marshal(links)
	h := sha256.New()
	for _, field := range []string{"glyph-ontology-source/v1", g.Summary, g.Body, g.Type, g.Meta, string(tb), string(rb), string(lb)} {
		writeField(h, field)
	}
	stamp := hex.EncodeToString(h.Sum(nil))
	body := g.Body
	return ontology.LocalSource{SourceStamp: ontology.SourceStamp{ID: g.ID, Fingerprint: stamp}, Summary: g.Summary, Body: &body, Type: g.Type, Meta: g.Meta, Tags: tb, Refs: rb, Links: lb}
}

func (s *Store) inventoryLocked(idx Index) (OntologyInventory, map[string]string, error) {
	inv := OntologyInventory{Version: 1, Sources: []ontology.LocalSource{}}
	live := map[string]string{}
	ids := []string{}
	for id := range idx.Docs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	corpus := sha256.New()
	writeField(corpus, "glyph-ontology-corpus/v1")
	for _, id := range ids {
		g, e := s.getLocked(id)
		if e != nil {
			return inv, nil, e
		}
		links := []ontologyLink{}
		seen := map[string]bool{}
		for _, eid := range append(append([]string{}, idx.Incoming[id]...), idx.Outgoing[id]...) {
			if seen[eid] {
				continue
			}
			seen[eid] = true
			links = append(links, sourceLink(idx.Edges[eid]))
		}
		src := ontologySource(g, links)
		inv.Sources = append(inv.Sources, src)
		live[id] = src.Fingerprint
		writeField(corpus, id)
		writeField(corpus, src.Fingerprint)
	}
	inv.Total = len(ids)
	inv.Corpus = hex.EncodeToString(corpus.Sum(nil))
	p, e := s.readOntologyLocked()
	inv.Revision = p.Revision
	return inv, live, e
}
func (s *Store) OntologyInventory(after string, limit int, bodies bool) (OntologyInventory, error) {
	unlock, e := s.lock()
	if e != nil {
		return OntologyInventory{}, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return OntologyInventory{}, e
	}
	inv, _, e := s.inventoryLocked(idx)
	if e != nil {
		return inv, e
	}
	all := inv.Sources
	inv.Sources = []ontology.LocalSource{}
	for _, src := range all {
		if src.ID <= after {
			continue
		}
		if limit > 0 && len(inv.Sources) == limit {
			inv.NextAfter = inv.Sources[len(inv.Sources)-1].ID
			break
		}
		if !bodies {
			src.Body = nil
		}
		inv.Sources = append(inv.Sources, src)
	}
	return inv, nil
}
func (s *Store) ExportOntology() (ontology.Proposal, error) {
	unlock, e := s.lock()
	if e != nil {
		return ontology.Proposal{}, e
	}
	defer unlock()
	p, e := s.readOntologyLocked()
	if e != nil {
		return ontology.Proposal{}, e
	}
	if p.Revision > 0 {
		p.Proposal.BaseRevision = &p.Revision
		return p.Proposal, nil
	}
	idx, e := s.indexLocked(false)
	if e != nil {
		return ontology.Proposal{}, e
	}
	inv, _, e := s.inventoryLocked(idx)
	return ontology.Empty(inv.Corpus), e
}

type OntologyResult struct {
	Version        int    `json:"version"`
	BaseRevision   int64  `json:"base_revision"`
	Status         string `json:"status"`
	Revision       int64  `json:"revision"`
	ChangesApplied bool   `json:"changes_applied"`
	ConceptCount   int    `json:"concept_count"`
	RelationCount  int    `json:"relation_count"`
}

func (s *Store) ApplyOntology(r io.Reader, review, validate bool) (OntologyResult, error) {
	out := OntologyResult{Version: ontology.Version}
	next, e := ontology.Decode(r)
	if e != nil {
		return out, fmt.Errorf("%w: %v", ErrOntologyProposal, e)
	}
	out.BaseRevision = *next.BaseRevision
	raw, _ := json.Marshal(next)
	if len(raw) > ontology.MaxPayload {
		return out, ErrOntologyProposal
	}
	unlock, e := s.lock()
	if e != nil {
		return out, e
	}
	defer unlock()
	old, e := s.readOntologyLocked()
	if e != nil {
		return out, e
	}
	out.Revision = old.Revision
	out.ConceptCount = len(next.Concepts)
	out.RelationCount = len(next.Relations)
	prior, _ := json.Marshal(old.Proposal)
	replay := old.Revision > 0 && *next.BaseRevision == old.Revision-1 && bytes.Equal(prior, raw)
	if *next.BaseRevision != old.Revision && !replay {
		return out, ErrOntologyRevision
	}
	idx, e := s.indexLocked(false)
	if e != nil {
		return out, e
	}
	inv, live, e := s.inventoryLocked(idx)
	if e != nil {
		return out, e
	}
	if inv.Corpus != next.Corpus {
		return out, ErrOntologyStale
	}
	for _, src := range next.Sources {
		if live[src.ID] != src.Fingerprint {
			return out, ErrOntologyStale
		}
	}
	ends := map[string][2]string{}
	for _, edge := range idx.Edges {
		if _, ok := idx.Docs[edge.Src]; !ok {
			continue
		}
		if _, ok := idx.Docs[edge.Dst]; !ok {
			continue
		}
		ends[publicEdgeID(edge)] = [2]string{edge.Src, edge.Dst}
	}
	for _, c := range next.Concepts {
		if e = c.Evidence.CheckAuthoredLinks(ends); e != nil {
			return out, fmt.Errorf("%w: %v", ErrOntologyProposal, e)
		}
	}
	for _, r := range next.Relations {
		if e = r.Evidence.CheckAuthoredLinks(ends); e != nil {
			return out, fmt.Errorf("%w: %v", ErrOntologyProposal, e)
		}
	}
	if !replay {
		if e = ontology.CheckReviews(old.Proposal, next, live, review); e != nil {
			return out, fmt.Errorf("%w: %v", ErrOntologyProposal, e)
		}
	}
	if validate {
		out.Status = "valid"
		return out, nil
	}
	if replay {
		out.Status = "unchanged"
		return out, nil
	}
	if old.Revision > 0 {
		normalized := next
		base := old.Revision - 1
		normalized.BaseRevision = &base
		b, _ := json.Marshal(normalized)
		if bytes.Equal(b, prior) {
			out.Status = "unchanged"
			return out, nil
		}
	}
	p := ontologyPublication{Version: 1, Revision: old.Revision + 1, Proposal: next}
	if e = atomicJSON(filepath.Join(s.Dir, "ontology.json"), p); e != nil {
		return out, e
	}
	out.Revision = p.Revision
	out.Status = "applied"
	out.ChangesApplied = true
	return out, nil
}
func (s *Store) OntologyReport(term string, offset, limit int) (ontology.Report, error) {
	if offset < 0 || limit < 1 || limit > 50 {
		return ontology.Report{}, fmt.Errorf("invalid report window")
	}
	unlock, e := s.lock()
	if e != nil {
		return ontology.Report{}, e
	}
	defer unlock()
	idx, e := s.indexLocked(false)
	if e != nil {
		return ontology.Report{}, e
	}
	stamps := map[string]string{}
	for id, d := range idx.Docs {
		stamps[id] = d.Hash
	}
	key, _ := json.Marshal(struct {
		Docs  map[string]string
		Edges map[string]string
	}{stamps, idx.EdgeHashes})
	manifest := digest(key)
	path := filepath.Join(s.Dir, "cache", "ontology.json")
	var cached localPublication
	if !readDerived(path, &cached) {
		cached = localPublication{}
	}
	if cached.Version != ontology.LocalCompilerVersion || cached.Manifest != manifest {
		inv, _, e := s.inventoryLocked(idx)
		if e != nil {
			return ontology.Report{}, e
		}
		if cached.Version != ontology.LocalCompilerVersion || cached.Index.Corpus != inv.Corpus {
			local, e := ontology.CompileLocal(context.Background(), inv.Corpus, inv.Sources)
			if e != nil {
				return ontology.Report{}, fmt.Errorf("%w: %v", ErrOntologyCompile, e)
			}
			cached.Index = local
			cached.Revision++
		}
		cached.Version = ontology.LocalCompilerVersion
		cached.Manifest = manifest
		if e = writeDerived(path, cached); e != nil {
			return ontology.Report{}, e
		}
	}
	p, e := s.readOntologyLocked()
	if e != nil {
		return ontology.Report{}, e
	}
	report := ontology.BuildLocalReport(cached.Index, cached.Revision, cached.Version, p.Proposal, p.Revision, term, offset, limit)
	if report.Detail != nil {
		for i, src := range report.Detail.Sources.Items {
			if d, ok := idx.Docs[src.ID]; ok {
				summary := d.Metadata.Summary
				if summary == "" {
					summary = d.Metadata.Body
				}
				report.Detail.Sources.Items[i].CurrentSummary = summary
			}
		}
	}
	return report, nil
}
func readDerived(path string, v any) bool {
	b, e := os.ReadFile(path)
	if e != nil {
		return false
	}
	var env struct {
		Hash string `json:"hash"`
		Data string `json:"data"`
	}
	if json.Unmarshal(b, &env) != nil || digest([]byte(env.Data)) != env.Hash {
		return false
	}
	return json.Unmarshal([]byte(env.Data), v) == nil
}
func writeDerived(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	return atomicJSON(path, struct {
		Hash string `json:"hash"`
		Data string `json:"data"`
	}{digest(b), string(b)})
}
