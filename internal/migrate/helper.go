package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"glyph-lite/internal/cli"
	"glyph-lite/internal/store"
)

type Options struct{ SkipInstructions bool }
type MigrationReport struct {
	Version          int      `json:"version"`
	Status           string   `json:"status"`
	Backup           string   `json:"backup"`
	Glyphs           int      `json:"glyphs"`
	Links            int      `json:"links"`
	OntologyRevision int64    `json:"ontology_revision"`
	Articles         int      `json:"articles"`
	Instructions     []string `json:"instructions"`
	Warnings         []string `json:"warnings"`
}
type instructionEdit struct {
	path          string
	before, after []byte
	mode          os.FileMode
}

// Run migrates the exact current project, never a discovered ancestor. The old
// Glyph executable is accessed only through read; no SQL library is linked.
func Run(dir string, read ReadCLI, opts Options, out io.Writer) (MigrationReport, error) {
	report := MigrationReport{Version: 1, Status: "not_started", Instructions: []string{}, Warnings: []string{"Embeddings and derived caches are excluded. The original .glyph store remains available."}}
	dir, e := filepath.Abs(dir)
	if e != nil {
		return report, e
	}
	info, e := os.Lstat(filepath.Join(dir, ".glyph"))
	if e != nil {
		return report, fmt.Errorf("run glyph-migrate in the project directory containing .glyph: %w", e)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return report, fmt.Errorf(".glyph must be a real directory")
	}
	if _, e = os.Lstat(filepath.Join(dir, ".glyph-lite")); e == nil {
		return report, fmt.Errorf(".glyph-lite already exists; refusing to overwrite or merge it")
	} else if !os.IsNotExist(e) {
		return report, e
	}
	edits := []instructionEdit{}
	if !opts.SkipInstructions {
		var unresolved []string
		edits, unresolved, e = planInstructions(dir)
		if e != nil {
			return report, e
		}
		for _, path := range unresolved {
			report.Warnings = append(report.Warnings, fmt.Sprintf("Review remaining Glyph commands in %s", path))
		}
	}
	fmt.Fprintln(out, "Glyph writers must be paused while migration runs.")
	backup, e := os.MkdirTemp(dir, ".glyph-migration-"+time.Now().UTC().Format("20060102-150405")+"-")
	if e != nil {
		return report, e
	}
	report.Backup = backup
	saveReport := func() error { return writeJSON(filepath.Join(backup, "report.json"), report) }
	fail := func(err error) (MigrationReport, error) {
		report.Warnings = append(report.Warnings, err.Error())
		_ = saveReport()
		return report, fmt.Errorf("%w (status: %s; backup: %s)", err, report.Status, backup)
	}
	report.Status = "exporting"
	if e = saveReport(); e != nil {
		return fail(e)
	}
	fmt.Fprintln(out, "Exporting Glyph records and links...")
	var originalOntology json.RawMessage
	bundle, exportErr := export(read, &originalOntology)
	if len(originalOntology) != 0 {
		if e = replaceFile(filepath.Join(backup, "original-ontology.json"), originalOntology, 0600); e != nil {
			return fail(e)
		}
	}
	if exportErr != nil {
		return fail(exportErr)
	}
	if e = writeJSON(filepath.Join(backup, "memory.json"), bundle); e != nil {
		return fail(e)
	}
	// Detect ordinary source drift rather than silently accepting mixed reads.
	// This is not a substitute for pausing writers across the entire export.
	var verifyOntology json.RawMessage
	verify, e := export(read, &verifyOntology)
	if e != nil {
		return fail(e)
	}
	if !sameBundle(bundle, verify) || !bytes.Equal(originalOntology, verifyOntology) {
		return fail(fmt.Errorf("Glyph changed during export; pause writers and retry"))
	}
	for _, edit := range edits {
		path := filepath.Join(backup, "instructions", edit.path)
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return fail(e)
		}
		if e = replaceFile(path, edit.before, 0600); e != nil {
			return fail(e)
		}
	}
	fmt.Fprintln(out, "Importing into .glyph-lite...")
	report.Status = "importing"
	if e = saveReport(); e != nil {
		return fail(e)
	}
	st, e := store.Import(dir, bundle)
	if e != nil {
		return fail(e)
	}
	report.Status = "imported"
	report.Glyphs = len(bundle.Glyphs)
	report.Links = len(bundle.Edges)
	if bundle.Ontology != nil {
		report.OntologyRevision = bundle.Ontology.Revision
	}
	if bundle.Articles != nil {
		report.Articles = len(bundle.Articles.Paths)
	}
	if e = saveReport(); e != nil {
		return fail(e)
	}
	check, e := st.Export()
	if e != nil {
		return fail(e)
	}
	if !sameBundle(bundle, check) {
		return fail(fmt.Errorf("import verification differs from saved export; inspect before using gl"))
	}
	health, e := st.Doctor(false)
	if e != nil {
		return fail(e)
	}
	if health.Glyphs != len(bundle.Glyphs) || health.Edges != len(bundle.Edges) || len(health.Dangling) > 0 {
		return fail(fmt.Errorf("imported store failed health verification"))
	}
	if report.Articles > 0 {
		sources, err := st.ArticleSources(dir, nil, "list")
		if err != nil {
			return fail(err)
		}
		for _, src := range sources {
			if src.Status != "ready" {
				report.Warnings = append(report.Warnings, fmt.Sprintf("Registered article %q: %s", src.Path, src.Status))
			}
		}
	}
	for _, edit := range edits {
		if e = regularPath(dir, edit.path); e != nil {
			return fail(e)
		}
		path := filepath.Join(dir, edit.path)
		now, e := os.ReadFile(path)
		if e != nil {
			return fail(e)
		}
		if !bytes.Equal(now, edit.before) {
			return fail(fmt.Errorf("instruction file changed during migration: %s; retained original backup", edit.path))
		}
		if e = replaceFile(path, edit.after, edit.mode); e != nil {
			return fail(e)
		}
		report.Instructions = append(report.Instructions, edit.path)
		if e = saveReport(); e != nil {
			return fail(e)
		}
	}
	if e = replaceFile(filepath.Join(backup, "GL-INSTRUCTIONS.txt"), []byte(cli.AgentInstructions), 0600); e != nil {
		return fail(e)
	}
	report.Status = "complete"
	if e = saveReport(); e != nil {
		return fail(e)
	}
	fmt.Fprintf(out, "Migrated %d glyphs, %d links, ontology revision %d, and %d article registration(s). Updated %d instruction file(s).\nBackup and report: %s\n", report.Glyphs, report.Links, report.OntologyRevision, report.Articles, len(report.Instructions), backup)
	if code := cli.Execute([]string{"context"}, dir, strings.NewReader(""), out, out); code != 0 {
		return fail(fmt.Errorf("migration verified, but gl context failed"))
	}
	for _, warning := range report.Warnings {
		fmt.Fprintln(out, warning)
	}
	return report, nil
}
func sameBundle(a, b store.Bundle) bool {
	canonical := func(v store.Bundle) []byte {
		v.Glyphs = append([]store.Glyph{}, v.Glyphs...)
		v.Edges = append([]store.Edge{}, v.Edges...)
		sort.Slice(v.Glyphs, func(i, j int) bool { return v.Glyphs[i].ID < v.Glyphs[j].ID })
		sort.Slice(v.Edges, func(i, j int) bool {
			x, y := v.Edges[i], v.Edges[j]
			if x.Src != y.Src {
				return x.Src < y.Src
			}
			if x.Dst != y.Dst {
				return x.Dst < y.Dst
			}
			return x.Rel < y.Rel
		})
		b, _ := json.Marshal(v)
		return b
	}
	return bytes.Equal(canonical(a), canonical(b))
}
func writeJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return replaceFile(path, append(b, '\n'), 0600)
}
func replaceFile(path string, b []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".migration-tmp-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = f.Chmod(mode.Perm()); e != nil {
		return e
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func regularPath(root, rel string) error {
	parts := strings.Split(filepath.Clean(rel), string(filepath.Separator))
	for i := range parts {
		p := filepath.Join(append([]string{root}, parts[:i+1]...)...)
		st, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("instruction path is symlinked: %s", rel)
		}
		if i == len(parts)-1 && !st.Mode().IsRegular() {
			return fmt.Errorf("instruction file is not regular: %s", rel)
		}
	}
	return nil
}

const migratedCommands = `context|ask|list|show|etch|amend|forget|related|link|ontology|skill|init|help`
const jsonFlags = `(?:--json(?:=(?i:true|false|t|f|1|0))?[ \t]+)*`

var commandPattern = regexp.MustCompile(`(^|[^a-zA-Z0-9_./-])glyph[ \t]+` + jsonFlags + `(` + migratedCommands + `)\b`)
var unresolvedCommand = regexp.MustCompile(`(?m)(^|[ \t` + "`" + `;&|])(?:[^ \t` + "`" + `;&|]*/)?glyph[ \t]+(?:--[^ \t` + "`" + `;&|]+[ \t]+)*(?:` + migratedCommands + `|model|completion)\b`)
var revisionFlag = regexp.MustCompile(`(?:^|[ \t])--revision(?:[ \t=]|$)`)

func rewriteCommands(line string) string {
	matches := commandPattern.FindAllStringSubmatchIndex(line, -1)
	if len(matches) == 0 {
		return line
	}
	var out strings.Builder
	last := 0
	for i, m := range matches {
		glyph, commandStart, commandEnd := m[3], m[4], m[5]
		out.WriteString(line[last:glyph])
		out.WriteString("gl")
		out.WriteString(line[glyph+len("glyph") : commandEnd])
		command := line[commandStart:commandEnd]
		if command == "amend" || command == "forget" {
			end := len(line)
			if i+1 < len(matches) {
				end = matches[i+1][0]
			}
			tail := line[commandEnd:end]
			if n := strings.IndexAny(tail, "`;&|"); n >= 0 {
				tail = tail[:n]
			}
			if !revisionFlag.MatchString(tail) {
				out.WriteString(" --revision N")
			}
		}
		last = commandEnd
	}
	out.WriteString(line[last:])
	return out.String()
}

var storePattern = regexp.MustCompile("\\.glyph([/`\"' \\t\\r\\n]|$)")

const migrationNote = "\n\n<!-- glyph-lite:migration -->\nUse `gl` and `.glyph-lite` for project memory. The original `.glyph` is retained for rollback.\nBefore amend/forget, read `gl show ID --json` and pass the current `--revision N`;\nreplace N in examples with the actual revision. On conflict, reread and reconcile.\nSearch uses BM25 and exact tag matches; do not run model/embedding commands. `gl skill` prints the current contract.\n<!-- /glyph-lite:migration -->\n"

func rewriteInstructions(rel string, b []byte) []byte {
	s := string(b)
	if strings.Contains(s, "<!-- glyph-lite:migration -->") {
		return b
	}
	if filepath.Base(rel) == "SKILL.md" && filepath.Base(filepath.Dir(rel)) == "glyph" {
		return []byte(cli.AgentSkill)
	}
	lines := strings.Split(s, "\n")
	changed := false
	for i, line := range lines {
		next := storePattern.ReplaceAllString(rewriteCommands(line), ".glyph-lite${1}")
		changed = changed || next != line
		lines[i] = next
	}
	if !changed {
		return b
	}
	s = strings.Join(lines, "\n")
	if !strings.Contains(s, "<!-- glyph-lite:migration -->") {
		s += migrationNote
	}
	return []byte(s)
}
func planInstructions(root string) ([]instructionEdit, []string, error) {
	candidates := map[string]bool{}
	for _, p := range []string{"AGENTS.md", "CLAUDE.md", ".github/copilot-instructions.md", ".codex/AGENTS.md", ".agents/AGENTS.md", ".claude/CLAUDE.md"} {
		if _, e := os.Lstat(filepath.Join(root, p)); e == nil {
			candidates[p] = true
		} else if !os.IsNotExist(e) {
			return nil, nil, e
		}
	}
	for _, base := range []string{".codex/skills/glyph", ".agents/skills/glyph", ".claude/skills/glyph"} {
		p := filepath.Join(base, "SKILL.md")
		if _, e := os.Lstat(filepath.Join(root, p)); e == nil {
			candidates[p] = true
		} else if !os.IsNotExist(e) {
			return nil, nil, e
		}
	}
	paths := []string{}
	for p := range candidates {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	edits := []instructionEdit{}
	var unresolved []string
	for _, p := range paths {
		if e := regularPath(root, p); e != nil {
			return nil, nil, e
		}
		b, e := os.ReadFile(filepath.Join(root, p))
		if e != nil {
			return nil, nil, e
		}
		next := rewriteInstructions(p, b)
		if unresolvedCommand.Match(next) {
			unresolved = append(unresolved, p)
		}
		if bytes.Equal(b, next) {
			continue
		}
		st, e := os.Stat(filepath.Join(root, p))
		if e != nil {
			return nil, nil, e
		}
		edits = append(edits, instructionEdit{p, b, next, st.Mode()})
	}
	return edits, unresolved, nil
}
