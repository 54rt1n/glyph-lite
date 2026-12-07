package cli

import (
	"errors"
	"flag"
	"fmt"
	"glyph-lite/internal/articles"
	"glyph-lite/internal/ontology"
	"glyph-lite/internal/store"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (a *app) ontology(args []string) error {
	fs := flag.NewFlagSet("ontology", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.BoolVar(&a.json, "json", a.json, "JSON output")
	limit := fs.Int("limit", 8, "page size 1..50")
	offset := fs.Int("offset", 0, "page offset")
	connections := fs.Int("connections", 2, "authored links 0..50")
	view := fs.String("view", "topics", "topics or concepts")
	tag := fs.String("tag", "", "exact authored tag")
	untagged := fs.Bool("untagged", false, "untagged glyphs")
	all := fs.Bool("all-tags", false, "include status/batch tags")
	body := fs.Bool("body", false, "include inventory bodies")
	after := fs.String("after", "", "inventory cursor")
	review := fs.Bool("review", false, "explicitly authorize changed reviewed wording")
	opts, pos, e := splitFlags(fs, args)
	if e != nil {
		return e
	}
	if e = fs.Parse(opts); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			if err := ontologyHelp(a.out, fs, pos); err != nil {
				return err
			}
		}
		return e
	}
	sub := "overview"
	if len(pos) > 0 {
		sub = pos[0]
		pos = pos[1:]
	}

	flags, ok := ontologyFlags[sub]
	if !ok {
		return fmt.Errorf("unknown ontology command %q", sub)
	}
	bad := ""
	tagSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "tag" {
			tagSet = true
		}
		if f.Name != "json" && !strings.Contains(" "+flags+" ", " "+f.Name+" ") {
			bad = f.Name
		}
	})
	if bad != "" {
		return fmt.Errorf("--%s is not valid for ontology %s", bad, sub)
	}
	if *limit < 1 || *limit > 50 || *offset < 0 || *connections < 0 || *connections > 50 {
		return fmt.Errorf("use --limit 1..50, nonnegative --offset, --connections 0..50")
	}
	if *view != "topics" && *view != "concepts" {
		return fmt.Errorf("view must be topics or concepts")
	}
	if tagSet && *untagged || *view == "concepts" && (tagSet || *untagged || *all) {
		return fmt.Errorf("choose a tag, untagged, or concept view")
	}
	need := func(n int) error {
		if len(pos) != n {
			return fmt.Errorf("ontology %s expects %d arguments", sub, n)
		}
		return nil
	}
	s, e := store.Find(a.dir)
	if e != nil {
		return ontologyOperationError(e)
	}
	switch sub {
	case "inventory":
		if e = need(0); e != nil {
			return e
		}
		inv, e := s.OntologyInventory(*after, *limit, *body)
		if e != nil {
			return ontologyOperationError(e)
		}
		return a.emit(inv)
	case "export":
		if e = need(0); e != nil {
			return e
		}
		p, e := s.ExportOntology()
		if e != nil {
			return ontologyOperationError(e)
		}
		return a.emit(p)
	case "apply", "validate":
		if e = need(1); e != nil {
			return e
		}
		r, close, e := a.openInput(pos[0])
		if e != nil {
			return ontologyOperationError(e)
		}
		defer close()
		result, e := s.ApplyOntology(r, *review, sub == "validate")
		if e != nil {
			return ontologyOperationError(e)
		}
		if a.json {
			return a.emit(result)
		}
		_, e = fmt.Fprintf(a.out, "ontology %s; revision %d (%d concepts, %d relations)\n", result.Status, result.Revision, result.ConceptCount, result.RelationCount)
		return e
	case "sources":
		if len(pos) == 0 {
			return fmt.Errorf("sources requires add, remove, or list")
		}
		action := pos[0]
		paths := pos[1:]
		if action != "add" && action != "remove" && action != "list" {
			return fmt.Errorf("unknown sources operation")
		}
		if action == "list" && len(paths) > 0 || action != "list" && len(paths) == 0 {
			return fmt.Errorf("add/remove require paths; list takes none")
		}
		srcs, e := s.ArticleSources(a.dir, paths, action)
		if e != nil {
			return ontologyOperationError(e)
		}
		if action != "list" {
			canonical := make([]string, 0, len(paths))
			root, _ := filepath.Abs(filepath.Dir(s.Dir))
			cwd, _ := filepath.Abs(a.dir)
			for _, path := range paths {
				key, err := articles.CanonicalPath(root, cwd, path)
				if err != nil {
					return err
				}
				canonical = append(canonical, key)
			}
			if a.json {
				return a.emit(map[string]any{"status": action, "paths": canonical})
			}
			_, e = fmt.Fprintf(a.out, "article sources: %s %d path(s)\n", action, len(canonical))
			return e
		}
		if a.json {
			return a.emit(map[string]any{"status": "registered", "sources": srcs})
		}
		fmt.Fprintf(a.out, "Registered article files (%d; not compiled here)\n", len(srcs))
		for _, src := range srcs {
			fmt.Fprintf(a.out, "%s [%s]\n", ontology.SafeText(src.Path), src.Status)
		}
		return nil
	case "articles":
		if e = need(0); e != nil {
			return e
		}
		idx, rev, e := s.EnsureArticles()
		if e != nil {
			return commandError{"compile_error", e}
		}
		r := idx.Report(rev, "articles", "", *offset, *limit)
		if a.json {
			return a.emit(r)
		}
		printArticleReport(a.out, r, true)
		return nil
	}
	term := ""
	if sub == "show" {
		if e = need(1); e != nil {
			return e
		}
		term = strings.TrimSpace(pos[0])
		if term == "" {
			return fmt.Errorf("empty concept or glyph query")
		}
	} else if e = need(0); e != nil {
		return e
	}
	if term != "" || *view == "topics" {
		q := store.TopicQuery{Tag: *tag, TagSet: tagSet, Untagged: *untagged, AllTags: *all, GlyphID: term, Offset: *offset, Limit: *limit, Connections: *connections}
		r, e := s.AuthoredTopics(q)
		if e != nil {
			return ontologyOperationError(e)
		}
		if term != "" && r.EntryCount > 0 || term == "" && (r.GlyphCount > 0 || tagSet || *untagged || *all) {
			if term != "" && *offset != 0 {
				return fmt.Errorf("glyph detail has no offset; use related")
			}
			if a.json {
				return a.emit(r)
			}
			printAuthoredTopics(a.out, r)
			return nil
		}
	}
	r, e := s.OntologyReport(term, *offset, *limit)
	if e != nil {
		return ontologyOperationError(e)
	}
	idx, rev, e := s.EnsureArticles()
	if e != nil {
		return commandError{"compile_error", e}
	}
	if term != "" && r.Status == "not_found" {
		ar := idx.Report(rev, "show", term, *offset, *limit)
		if ar.Status == "not_found" {
			return commandError{"unknown_concept", fmt.Errorf("no concept or article term matches %q", term)}
		}
		if a.json {
			return a.emit(ar)
		}
		printArticleReport(a.out, ar, true)
		return nil
	}
	if term == "" {
		ar := idx.Report(rev, "overview", "", *offset, *limit)
		if a.json {
			return a.emit(struct {
				ontology.Report
				Articles articles.Report `json:"article_ontology"`
			}{r, ar})
		}
		printOntology(a.out, r)
		if ar.Registered > 0 {
			printArticleReport(a.out, ar, true)
		}
		return nil
	}
	if a.json {
		return a.emit(r)
	}
	printOntology(a.out, r)
	return nil
}
func (a *app) openInput(name string) (io.Reader, func(), error) {
	if name == "-" {
		return a.in, func() {}, nil
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(a.dir, name)
	}
	f, e := os.Open(name)
	if e != nil {
		return nil, func() {}, e
	}
	return f, func() { f.Close() }, nil
}
