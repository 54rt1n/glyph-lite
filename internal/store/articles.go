package store

import (
	"context"
	"errors"
	"fmt"
	"glyph-lite/internal/articles"
	"os"
	"path/filepath"
	"sort"
)

var ErrArticleSource = errors.New("invalid article source")

type articleRegistry struct {
	Version  int      `json:"version"`
	Revision int64    `json:"revision"`
	Paths    []string `json:"paths"`
}
type articleCache struct {
	Version  int                            `json:"version"`
	Revision int64                          `json:"revision"`
	Manifest string                         `json:"manifest"`
	Extracts map[string]articles.Extraction `json:"extracts"`
	Hashes   map[string]string              `json:"hashes"`
	Index    articles.Index                 `json:"index"`
}

func (s *Store) registryLocked() (articleRegistry, error) {
	r := articleRegistry{Version: 1, Paths: []string{}}
	b, e := readRegularFile(filepath.Join(s.Dir, "articles.json"))
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	if e = decodeJSON(b, &r); e != nil {
		return r, e
	}
	return r, validateArticleRegistry(r)
}

func validateArticleRegistry(r articleRegistry) error {
	if r.Version != 1 || r.Revision < 0 || len(r.Paths) > articles.MaxSources {
		return fmt.Errorf("invalid article registry")
	}
	seen := map[string]bool{}
	for _, p := range r.Paths {
		key, e := articles.CanonicalPath("/workspace", "/workspace", p)
		if e != nil || key != p || seen[p] {
			return fmt.Errorf("invalid article registry path %q", p)
		}
		seen[p] = true
	}
	return nil
}
func (s *Store) ArticleSources(cwd string, paths []string, action string) ([]articles.Source, error) {
	unlock, e := s.lock()
	if e != nil {
		return nil, e
	}
	defer unlock()
	reg, e := s.registryLocked()
	if e != nil {
		return nil, e
	}
	rootPath, e := filepath.Abs(filepath.Dir(s.Dir))
	if e != nil {
		return nil, e
	}
	cwd, e = filepath.Abs(cwd)
	if e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(rootPath)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	set := map[string]bool{}
	for _, p := range reg.Paths {
		set[p] = true
	}
	for _, p := range paths {
		key, e := articles.CanonicalPath(rootPath, cwd, p)
		if e != nil {
			return nil, fmt.Errorf("%w: %v", ErrArticleSource, e)
		}
		if action == "add" {
			src := articles.Inspect(root, key)
			if src.Status != "ready" {
				return nil, fmt.Errorf("%w: article %s: %s", ErrArticleSource, key, src.Status)
			}
			set[key] = true
		} else if action == "remove" {
			delete(set, key)
		} else {
			return nil, fmt.Errorf("unknown source operation")
		}
	}
	if len(set) > articles.MaxSources {
		return nil, fmt.Errorf("%w: at most %d article sources", ErrArticleSource, articles.MaxSources)
	}
	next := []string{}
	for p := range set {
		next = append(next, p)
	}
	sort.Strings(next)
	if action != "list" {
		reg.Paths = next
		reg.Revision++
		if e = atomicJSON(filepath.Join(s.Dir, "articles.json"), reg); e != nil {
			return nil, e
		}
	}
	out := []articles.Source{}
	for _, p := range next {
		out = append(out, articles.Inspect(root, p))
	}
	return out, nil
}
func (s *Store) EnsureArticles() (articles.Index, int64, error) {
	unlock, e := s.lock()
	if e != nil {
		return articles.Index{}, 0, e
	}
	defer unlock()
	reg, e := s.registryLocked()
	if e != nil {
		return articles.Index{}, 0, e
	}
	root, e := os.OpenRoot(filepath.Dir(s.Dir))
	if e != nil {
		return articles.Index{}, 0, e
	}
	defer root.Close()
	ctx := context.Background()
	inputs, e := articles.Observe(ctx, root, reg.Paths)
	if e != nil {
		return articles.Index{}, 0, e
	}
	manifest := articles.Manifest(inputs)
	path := filepath.Join(s.Dir, "cache", "articles.json")
	var cached articleCache
	valid := readDerived(path, &cached) && cached.Version == articles.ExtractionVersion && cached.Extracts != nil && cached.Hashes != nil
	if valid && cached.Manifest == manifest {
		return cached.Index, cached.Revision, nil
	}
	extracts := map[string]articles.Extraction{}
	hashes := map[string]string{}
	for _, in := range inputs {
		if in.Status != "ready" {
			continue
		}
		hashes[in.Path] = in.Fingerprint
		if valid && cached.Hashes[in.Path] == in.Fingerprint {
			extracts[in.Path] = cached.Extracts[in.Path]
		} else {
			extracts[in.Path] = articles.Extract(in)
		}
	}
	idx, e := articles.Reconcile(ctx, inputs, extracts)
	if e != nil {
		return idx, 0, e
	}
	confirm, e := articles.Observe(ctx, root, reg.Paths)
	if e != nil {
		return idx, 0, e
	}
	if articles.Manifest(confirm) != manifest || !articles.StillObserved(root, confirm) {
		return idx, 0, articles.ErrChanged
	}
	cached = articleCache{Version: articles.ExtractionVersion, Revision: cached.Revision + 1, Manifest: manifest, Extracts: extracts, Hashes: hashes, Index: idx}
	if e = writeDerived(path, cached); e != nil {
		return idx, 0, e
	}
	return idx, cached.Revision, nil
}
