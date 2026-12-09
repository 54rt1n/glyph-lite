package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"glyph-lite/internal/store"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const Help = `gl — dependency-free project memory

Usage: gl [--json] COMMAND [flags] [arguments]

Commands:
  init                               create .glyph-lite here
  etch [TEXT|-|--graph FILE]         write a glyph (stdin accepted)
  amend ID [TEXT] --revision N       patch a glyph with compare-and-swap
  show ID [--facet body]             read one glyph
  list [--tag TAG] [--facet pin]     recent or filtered glyphs
  ask QUERY [--facet snippet]        BM25 search with matching passages
  context [--tag TAG]                counts, starred focus, recent/standing entries
  link SRC DST [DST...] --as REL     create a typed edge
  related ID [--depth N]             traverse incoming/outgoing links
  forget ID --revision N             delete a glyph
  deleted                            list retained deletions and revisions
  restore ID --revision N            restore with a new revision
  purge ID --revision N              remove retained body; reserve its ID
  reindex [--force]                  refresh cache; force rereads all content
  doctor [--repair]                  validate sources; clean orphan links/temp files
  export                             export a portable JSON bundle
  import FILE|-                      import into a new store (no init first)
  ontology                           topics, concepts, articles and reviewed imports
  skill [--markdown]                 print the complete agent SKILL.md

Use gl COMMAND --help for flags.
Use -- to end flag parsing and treat remaining values as arguments.
`

type array []string

func (a *array) String() string     { return strings.Join(*a, ",") }
func (a *array) Set(s string) error { *a = append(*a, s); return nil }

type app struct {
	dir             string
	in              io.Reader
	out, err        io.Writer
	json            bool
	ontologyCommand bool
}

func Execute(args []string, dir string, in io.Reader, out, errout io.Writer) int {
	a := app{dir: dir, in: in, out: out, err: errout, json: strings.EqualFold(os.Getenv("GL_FORMAT"), "json") || strings.EqualFold(os.Getenv("GLYPH_FORMAT"), "json")}
	if e := a.run(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return 0
		}
		if a.ontologyCommand {
			if a.json || requestedJSON(args) {
				_ = a.emit(map[string]any{"status": "error", "error": map[string]string{"code": ontologyErrorCode(e), "message": e.Error()}})
			} else {
				fmt.Fprintln(errout, "gl:", e)
			}
			return 1
		}
		if a.json {
			code := "invalid_request"
			if errors.Is(e, store.ErrOntologyRevision) {
				code = "ontology_revision_conflict"
			}
			if errors.Is(e, store.ErrOntologyStale) {
				code = "stale_ontology_input"
			}
			if errors.Is(e, store.ErrOntologyProposal) {
				code = "invalid_ontology_proposal"
			}
			if errors.Is(e, store.ErrConflict) {
				code = "revision_conflict"
			}
			_ = json.NewEncoder(errout).Encode(map[string]any{"error": map[string]string{"code": code, "message": e.Error()}})
		} else {
			fmt.Fprintln(errout, "gl:", e)
		}
		return 1
	}
	return 0
}
func (a *app) emit(v any) error { return json.NewEncoder(a.out).Encode(v) }
func (a *app) run(args []string) error {
	for len(args) > 0 {
		name, val, explicit := strings.Cut(args[0], "=")
		if name != "--json" {
			break
		}
		if explicit {
			parsed, e := strconv.ParseBool(val)
			if e != nil {
				return fmt.Errorf("invalid value for --json: %q", val)
			}
			a.json = parsed
		} else {
			a.json = true
		}
		args = args[1:]
	}
	if len(args) > 1 && args[0] == "help" {
		return a.run(append(append([]string{}, args[1:]...), "--help"))
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, e := fmt.Fprint(a.out, Help)
		return e
	}
	if args[0] == "--version" || args[0] == "-v" {
		_, e := fmt.Fprintln(a.out, "gl 0.2.1")
		return e
	}
	cmd := args[0]
	if cmd == "ontology" {
		a.ontologyCommand = true
		return a.ontology(args[1:])
	}

	names, ok := commandFlags[cmd]
	if !ok {
		return fmt.Errorf("unknown command %q", cmd)
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.BoolVar(&a.json, "json", a.json, "machine-readable JSON")
	var tags, refs array
	var summary, typ, facet, rel, direction, since, until, graph string
	var revision, limit, depth, budget int
	var star, unstar, appendBody, today, force, verbose, repair, markdown, remove bool
	flags := map[string]bool{}
	for _, n := range strings.Fields(names) {
		flags[n] = true
	}
	str := func(n string, p *string, v, usage string) {
		if flags[n] {
			fs.StringVar(p, n, v, usage)
		}
	}
	integer := func(n string, p *int, v int, usage string) {
		if flags[n] {
			fs.IntVar(p, n, v, usage)
		}
	}
	boolean := func(n string, p *bool, usage string) {
		if flags[n] {
			fs.BoolVar(p, n, false, usage)
		}
	}
	str("graph", &graph, "", "batch JSON file or - for stdin")
	str("summary", &summary, "", "one-line summary (empty clears)")
	str("s", &summary, "", "summary alias")
	str("type", &typ, "", "glyph kind")
	str("t", &typ, "", "type alias")
	str("facet", &facet, "", "id, pin, card, body, raw, neighborhood; snippet for ask")
	str("as", &rel, "related", "edge relation")
	str("direction", &direction, "both", "both, in, out")
	str("since", &since, "", "inclusive creation date")
	str("until", &until, "", "exclusive creation date")
	integer("revision", &revision, 0, "expected revision (required)")
	defaultLimit := 20
	if cmd == "ask" {
		defaultLimit = 10
	}
	integer("limit", &limit, defaultLimit, "maximum results; 0 unlimited")
	integer("depth", &depth, 2, "traversal edge depth")
	integer("budget", &budget, 0, "text context word budget; 0 unlimited")
	boolean("star", &star, "star glyph/filter starred")
	boolean("unstar", &unstar, "remove star")
	boolean("append", &appendBody, "append body")
	boolean("today", &today, "created today")
	boolean("remove", &remove, "remove matching directed links")
	boolean("repair", &repair, "remove dangling links and abandoned temporary files")
	boolean("force", &force, "rebuild every cache entry")
	boolean("verbose", &verbose, "include context inventory")
	boolean("v", &verbose, "verbose alias")
	boolean("markdown", &markdown, "emit a complete SKILL.md")
	if flags["tag"] {
		fs.Var(&tags, "tag", "tag (repeatable for etch; +/- for amend)")
	}
	if flags["ref"] {
		fs.Var(&refs, "ref", "kind:target (repeatable; +/- for amend)")
	}
	if cmd == "etch" {
		fs.Lookup("summary").Usage = "one-line summary"
		fs.Lookup("star").Usage = "star the new glyph"
		fs.Lookup("tag").Usage = "tag (repeatable)"
		fs.Lookup("ref").Usage = "kind:target (repeatable)"
	}
	opts, pos, e := splitFlags(fs, args[1:])
	if e != nil {
		return e
	}
	if e = fs.Parse(opts); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			if cmd == "etch" {
				fmt.Fprint(a.out, etchHelp)
			} else {
				fmt.Fprint(a.out, coreHelp(cmd))
			}
			printFlags(a.out, fs, "")
		}
		return e
	}
	if limit < 0 || depth < 0 || budget < 0 {
		return errors.New("limits, depth and budget must be nonnegative")
	}
	if star && unstar {
		return errors.New("--star and --unstar are mutually exclusive")
	}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	need := func(min, max int) error {
		if len(pos) < min || len(pos) > max {
			return fmt.Errorf("%s expects %d..%d arguments", cmd, min, max)
		}
		return nil
	}
	if cmd == "skill" {
		if e = need(0, 0); e != nil {
			return e
		}
		if a.json {
			return a.emit(map[string]string{"instructions": AgentInstructions, "skill": AgentSkill})
		}
		instructions := AgentSkill
		_, e = fmt.Fprint(a.out, instructions)
		return e
	}
	if cmd == "init" {
		if e = need(0, 0); e != nil {
			return e
		}
		s, e := store.Init(a.dir)
		if e != nil {
			return e
		}
		if a.json {
			return a.emit(map[string]string{"store": s.Dir})
		}
		_, e = fmt.Fprintln(a.out, "initialized", s.Dir)
		return e
	}
	if cmd == "import" {
		if e = need(1, 1); e != nil {
			return e
		}
		reader := a.in
		if pos[0] != "-" {
			path := pos[0]
			if !filepath.IsAbs(path) {
				path = filepath.Join(a.dir, path)
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			defer f.Close()
			reader = f
		}
		b, e := store.DecodeBundle(reader)
		if e != nil {
			return e
		}
		s, e := store.Import(a.dir, b)
		if e != nil {
			return e
		}
		return a.emit(map[string]any{"store": s.Dir, "glyphs": len(b.Glyphs), "edges": len(b.Edges)})
	}
	s, e := store.Find(a.dir)
	if e != nil {
		return e
	}
	switch cmd {
	case "etch", "amend":
		if cmd == "etch" && seen["graph"] {
			if graph == "" {
				return fmt.Errorf("empty graph path")
			}
			if e = need(0, 0); e != nil {
				return e
			}
			for name := range seen {
				if name != "graph" && name != "json" {
					return fmt.Errorf("--graph cannot combine with --%s", name)
				}
			}
			r, close, e := a.openInput(graph)
			if e != nil {
				return e
			}
			defer close()
			raw, e := io.ReadAll(io.LimitReader(r, 16<<20+1))
			if e != nil {
				return e
			}
			if len(raw) > 16<<20 {
				return fmt.Errorf("graph exceeds 16 MiB")
			}
			var g store.Graph
			d := json.NewDecoder(strings.NewReader(string(raw)))
			d.DisallowUnknownFields()
			if e = d.Decode(&g); e != nil {
				return e
			}
			var extra any
			if e = d.Decode(&extra); e != io.EOF {
				return fmt.Errorf("extra graph content")
			}
			result, e := s.Batch(g)
			if e != nil {
				return e
			}
			if a.json {
				return a.emit(graphAck(result))
			}
			if e = a.render("pin", result.Glyphs); e != nil {
				return e
			}
			for _, edge := range result.Links {
				if _, e = fmt.Fprintf(a.out, "%s -%s-> %s\n", edge.Src, safe(edge.Rel), edge.Dst); e != nil {
					return e
				}
			}
			return nil
		}
		var g store.Glyph
		expected := 0
		bodyArgs := pos
		if cmd == "amend" {
			if e = need(1, 2); e != nil {
				return e
			}
			if revision < 1 {
				return errors.New("amend requires --revision N from show/list")
			}
			g, e = s.Get(pos[0])
			if e != nil {
				return e
			}
			if g.Revision != revision {
				return store.ErrConflict
			}
			expected = revision
			bodyArgs = pos[1:]
			if len(bodyArgs) == 0 && !seen["summary"] && !seen["s"] && !seen["type"] && !seen["t"] && !star && !unstar && len(tags) == 0 && len(refs) == 0 {
				return errors.New("nothing to amend")
			}
		} else if e = need(0, 1); e != nil {
			return e
		}
		oldBody, oldSummary := g.Body, g.Summary
		if cmd == "etch" || len(bodyArgs) > 0 {
			body, e := a.body(bodyArgs)
			if e != nil {
				return e
			}
			if appendBody {
				g.Body = strings.TrimRight(g.Body, "\n") + "\n\n" + strings.TrimSpace(body)
			} else {
				g.Body = body
			}
		} else if appendBody {
			return errors.New("--append requires a body")
		}
		if cmd == "etch" || seen["summary"] || seen["s"] {
			g.Summary = summary
		}
		if cmd == "etch" || seen["type"] || seen["t"] {
			g.Type = typ
		}
		if star {
			g.Starred = true
		}
		if unstar {
			g.Starred = false
		}
		if cmd == "etch" {
			g.Tags = unique(tags)
			for _, r := range refs {
				ref, e := parseRef(r)
				if e != nil {
					return e
				}
				g.Refs = addRef(g.Refs, ref)
			}
		} else {
			for _, t := range tags {
				add, value, e := signed(t)
				if e != nil {
					return e
				}
				g.Tags = patchStrings(g.Tags, value, add)
			}
			for _, r := range refs {
				add, value, e := signed(r)
				if e != nil {
					return e
				}
				ref, e := parseRef(value)
				if e != nil {
					return e
				}
				if add {
					g.Refs = addRef(g.Refs, ref)
				} else {
					out := []store.Ref{}
					for _, v := range g.Refs {
						if v.Kind != ref.Kind || v.Target != ref.Target {
							out = append(out, v)
						}
					}
					g.Refs = out
				}
			}
		}
		g, e = s.Put(g, expected)
		if e != nil {
			return e
		}
		if a.json {
			ack := writeAck(g)
			if cmd == "amend" {
				ack["body_changed"] = oldBody != g.Body
				ack["summary_changed"] = oldSummary != g.Summary
				if appendBody {
					ack["appended"] = true
				}
			}
			return a.emit(ack)
		}
		if cmd == "amend" {
			_, e = fmt.Fprintln(a.out, "amended", g.ID)
		} else {
			_, e = fmt.Fprintln(a.out, g.ID)
		}
		return e
	case "show":
		if e = need(1, len(pos)); e != nil {
			return e
		}
		facet, e = validFacet(facet, "body")
		if e != nil {
			return e
		}
		if facet == "neighborhood" {
			if e = need(1, 1); e != nil {
				return fmt.Errorf("show --facet neighborhood requires one ID")
			}
			return a.traverse(s, pos[0], 1, 11, "both", facet)
		}
		gs, e := s.GetMany(pos)
		if e != nil {
			return e
		}
		if a.json {
			if len(pos) == 1 {
				return a.emit(map[string]any{"facet": facet, "glyph": shape(facet, gs[0])})
			}
			return a.emit(map[string]any{"facet": facet, "glyphs": shapes(facet, gs)})
		}
		return a.render(facet, gs)
	case "deleted":
		if e = need(0, 0); e != nil {
			return e
		}
		records, e := s.Deleted()
		if e != nil {
			return e
		}
		if a.json {
			return a.emit(map[string]any{"deleted": records})
		}
		for _, r := range records {
			status := "retained"
			if r.Purged {
				status = "purged"
			}
			fmt.Fprintf(a.out, "%s r%d [%s] %s\n", r.ID, r.Revision, status, safe(r.Summary))
		}
		return nil
	case "restore", "purge":
		if e = need(1, 1); e != nil {
			return e
		}
		if revision < 1 {
			return fmt.Errorf("%s requires --revision N from deleted", cmd)
		}
		if cmd == "purge" {
			if e = s.Purge(pos[0], revision); e != nil {
				return e
			}
			return a.emit(map[string]string{"purged": pos[0]})
		}
		g, e := s.Restore(pos[0], revision)
		if e != nil {
			return e
		}
		if a.json {
			return a.emit(shape("card", g))
		}
		return a.render("pin", []store.Glyph{g})
	case "forget":
		if e = need(1, 1); e != nil {
			return e
		}
		if revision < 1 {
			return errors.New("forget requires --revision N")
		}
		if e = s.Delete(pos[0], revision); e != nil {
			return e
		}
		if a.json {
			return a.emit(map[string]string{"forgotten": pos[0]})
		}
		_, e = fmt.Fprintln(a.out, "forgot", pos[0])
		return e
	case "link":
		if e = need(2, len(pos)); e != nil {
			return e
		}
		if remove {
			if !seen["as"] {
				rel = ""
			} else if strings.TrimSpace(rel) == "" {
				return fmt.Errorf("empty relation")
			}
			result, err := s.RemoveLinks(pos[0], pos[1:], rel)
			if err != nil {
				return err
			}
			if a.json {
				return a.emit(result)
			}
			for _, edge := range result.Removed {
				if _, err := fmt.Fprintf(a.out, "removed %s -%s-> %s\n", edge.Src, safe(edge.Rel), edge.Dst); err != nil {
					return err
				}
			}
			for _, edge := range result.Absent {
				if _, err := fmt.Fprintf(a.out, "not present: %s -%s-> %s\n", edge.Src, safe(edge.Rel), edge.Dst); err != nil {
					return err
				}
			}
			return nil
		}
		links := []store.GraphLink{}
		for _, dst := range pos[1:] {
			links = append(links, store.GraphLink{Src: pos[0], Dst: dst, As: rel})
		}
		result, e := s.Batch(store.Graph{Link: links})
		if e != nil {
			return e
		}
		if a.json {
			if len(result.Links) == 1 {
				return a.emit(result.Links[0])
			}
			return a.emit(map[string]any{"edges": result.Links})
		}
		for _, edge := range result.Links {
			if _, e = fmt.Fprintf(a.out, "%s -%s-> %s\n", edge.Src, safe(edge.Rel), edge.Dst); e != nil {
				return e
			}
		}
		return nil
	case "related":
		if e = need(1, 1); e != nil {
			return e
		}
		facet, e = validFacet(facet, "pin")
		if e != nil {
			return e
		}
		return a.traverse(s, pos[0], depth, limit, direction, facet)
	case "export":
		if e = need(0, 0); e != nil {
			return e
		}
		b, e := s.Export()
		if e != nil {
			return e
		}
		return a.emit(b)
	case "doctor":
		if e = need(0, 0); e != nil {
			return e
		}
		report, e := s.Doctor(repair)
		if e != nil {
			return e
		}
		return a.emit(report)
	case "reindex":
		if e = need(0, 0); e != nil {
			return e
		}
		idx, e := s.Reindex(force)
		if e != nil {
			return e
		}
		return a.emit(map[string]any{"glyphs": len(idx.Docs), "edges": len(idx.Edges), "files_read": s.RefreshStats().FilesRead, "files_checked": s.RefreshStats().FilesChecked})
	case "context":
		if e = need(0, 0); e != nil {
			return e
		}
		tag, e := singleTag(tags)
		if e != nil {
			return e
		}
		return a.context(s, tag, budget, verbose)
	case "ask", "list":
		query := ""
		if cmd == "ask" {
			if e = need(1, 1); e != nil {
				return e
			}
			query = pos[0]
			if strings.TrimSpace(query) == "" {
				return errors.New("empty query")
			}
		} else if e = need(0, 0); e != nil {
			return e
		}
		if cmd == "ask" && facet == "" {
			facet = "snippet"
		}
		if cmd != "ask" || facet != "snippet" {
			facet, e = validFacet(facet, "pin")
		}
		if e != nil {
			return e
		}
		tag, e := singleTag(tags)
		if e != nil {
			return e
		}
		f := store.Filter{Tag: tag, Type: typ, Starred: star, Limit: limit}
		if today {
			n := time.Now()
			f.Since = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location())
		}
		if since != "" {
			f.Since, e = parseDate(since)
			if e != nil {
				return e
			}
		}
		if until != "" {
			f.Until, e = parseDate(until)
			if e != nil {
				return e
			}
		}
		if !f.Until.IsZero() && !f.Since.IsZero() && !f.Since.Before(f.Until) {
			return errors.New("since must be before until")
		}
		gs, total, e := s.Query(query, f, facet == "body" || facet == "raw" || facet == "neighborhood" || facet == "snippet")
		if e != nil {
			return e
		}
		if a.json {
			out := map[string]any{"facet": facet, "total": total, "truncated": len(gs) < total}
			key := "glyphs"
			if cmd == "ask" {
				key = "hits"
			}
			if facet == "snippet" {
				out[key] = searchSnippets(gs, query)
			} else {
				out[key] = shapes(facet, gs)
			}
			return a.emit(out)
		}
		if len(gs) == 0 {
			if cmd == "ask" {
				fmt.Fprintln(a.err, "no matches — try broader terms, or `gl list` for recent glyphs")
			} else {
				fmt.Fprintln(a.err, "no glyphs match — `gl etch \"…\"` to write the first one")
			}
		}
		if len(gs) < total {
			fmt.Fprintf(a.err, "showing %d of %d; raise --limit\n", len(gs), total)
		}
		if facet == "snippet" {
			for _, hit := range searchSnippets(gs, query) {
				title := hit.Summary
				if title == "" {
					title = "(untitled)"
				}
				header := hit.ID
				if len(hit.Tags) > 0 {
					header += "  [" + strings.Join(hit.Tags, ", ") + "]"
				}
				if _, e := fmt.Fprintf(a.out, "%s  %s  Updated %s\n    %s\n", safe(header), safe(title), hit.Updated.Format("2006-01-02"), safe(strings.ReplaceAll(hit.Excerpt, "\n", "\n    "))); e != nil {
					return e
				}
			}
			return nil
		}
		return a.render(facet, gs)
	}
	return nil
}
func splitFlags(fs *flag.FlagSet, args []string) (opts, pos []string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if a == "-" || !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		if fs.Name() == "related" && len(a) == 2 && a[1] >= '1' && a[1] <= '5' {
			opts = append(opts, "--depth="+a[1:])
			continue
		}
		name := strings.TrimLeft(strings.SplitN(a, "=", 2)[0], "-")
		if name == "h" || name == "help" {
			return []string{"-h"}, pos, nil
		}
		f := fs.Lookup(name)
		if f == nil && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 2 {
			short := a[1:2]
			if short == "s" || short == "t" {
				if candidate := fs.Lookup(short); candidate != nil {
					f, name, a = candidate, short, "-"+short+"="+a[2:]
				}
			}
		}
		if f == nil {
			return nil, nil, fmt.Errorf("unknown flag --%s", name)
		}
		opts = append(opts, a)
		isBool := false
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok {
			isBool = b.IsBoolFlag()
		}
		if !isBool && !strings.Contains(a, "=") {
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("missing value for --%s", name)
			}
			i++
			opts = append(opts, args[i])
		}
	}
	return
}
func (a *app) body(args []string) (string, error) {
	var b string
	if len(args) == 1 && args[0] != "-" {
		b = args[0]
	} else {
		if f, ok := a.in.(*os.File); ok {
			st, e := f.Stat()
			if e == nil && st.Mode()&os.ModeCharDevice != 0 {
				return "", errors.New("pass a body or pipe stdin")
			}
		}
		raw, e := io.ReadAll(a.in)
		if e != nil {
			return "", e
		}
		b = string(raw)
	}
	if strings.TrimSpace(b) == "" {
		return "", errors.New("empty body")
	}
	return b, nil
}
func signed(s string) (bool, string, error) {
	if len(s) < 2 || (s[0] != '+' && s[0] != '-') {
		return false, "", fmt.Errorf("amend tag/ref requires +value or -value: %q", s)
	}
	return s[0] == '+', s[1:], nil
}
func unique(ss []string) []string {
	out := []string{}
	for _, s := range ss {
		out = patchStrings(out, s, true)
	}
	return out
}
func patchStrings(ss []string, value string, add bool) []string {
	out := []string{}
	for _, s := range ss {
		if s != value {
			out = append(out, s)
		}
	}
	if add {
		out = append(out, value)
	}
	return out
}
func parseRef(s string) (store.Ref, error) {
	kind, target, ok := strings.Cut(s, ":")
	if !ok || kind == "" || target == "" || kind == "glyph" {
		return store.Ref{}, fmt.Errorf("invalid external reference %q", s)
	}
	return store.Ref{Kind: kind, Target: target}, nil
}
func addRef(rs []store.Ref, r store.Ref) []store.Ref {
	for _, v := range rs {
		if v.Kind == r.Kind && v.Target == r.Target {
			return rs
		}
	}
	return append(rs, r)
}
func singleTag(tags []string) (string, error) {
	if len(tags) > 1 {
		return "", errors.New("filter accepts one --tag")
	}
	if len(tags) == 1 {
		return tags[0], nil
	}
	return "", nil
}
func parseDate(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, e := time.ParseInLocation(layout, s, time.Local); e == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", s)
}
