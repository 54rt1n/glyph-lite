package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

var commandFlags = map[string]string{
	"init": "", "export": "", "import": "", "etch": "summary s type t star tag ref graph", "amend": "summary s type t star unstar tag ref append revision", "show": "facet", "list": "facet tag type t star since until today limit", "ask": "facet tag type t since until today limit", "context": "tag budget verbose v", "link": "as", "related": "facet depth direction limit", "forget": "revision", "restore": "revision", "purge": "revision", "deleted": "", "reindex": "force", "skill": "markdown", "doctor": "repair",
}

const etchHelp = `Usage: gl etch [flags] [TEXT|-]
       gl etch --graph FILE|- [--json]

Write a glyph, or create a batch of glyphs and links.

Single glyph:
  Pass TEXT as one quoted argument. Omit TEXT or use - to read stdin.
  The body must not be empty. Use flags below to set metadata.

Examples:
  gl etch 'Use JSON storage.' --type decision --tag storage
  printf 'A project note.\n' | gl etch --summary 'Project note'
  gl etch --graph graph.json --json
  cat graph.json | gl etch --graph - --json

Graph batches:
  FILE contains a JSON object with etch and/or link arrays, for example:

  {
    "etch": [
      {"id": "plan", "body": "Use JSON storage.", "type": "decision"},
      {"id": "reason", "body": "Keep records inspectable.", "tags": ["storage"]}
    ],
    "link": [{"src": "reason", "dst": "plan", "as": "supports"}]
  }

  Each etch entry requires body. Optional fields: id, summary, type,
  starred, tags, refs. An unused valid g-xxxx ID is preserved; other IDs
  are local aliases remapped to generated IDs.
  Link endpoints may use these aliases or existing glyph IDs.
  Refs accept strings such as "url:https://example.com" or objects with
  kind and target fields.

  --graph accepts at most 16 MiB and cannot combine with TEXT or metadata
  flags; only --json may accompany it. Invalid entries reject the batch
  before publication. --json returns glyphs, links, and an aliases map.
  If publication is interrupted, the next gl command completes recovery;
  inspect the store before retrying to avoid creating duplicate glyphs.

Flags:
`

var commandUsage = map[string]string{
	"init": "init", "etch": "etch [TEXT|-]", "amend": "amend ID [TEXT|-] --revision N",
	"show": "show ID", "list": "list", "ask": "ask QUERY", "context": "context",
	"link": "link SRC DST [DST...]", "related": "related ID", "forget": "forget ID --revision N",
	"deleted": "deleted", "restore": "restore ID --revision N", "purge": "purge ID --revision N",
	"reindex": "reindex", "doctor": "doctor", "export": "export", "import": "import FILE|-", "skill": "skill",
}
var commandDescription = map[string]string{
	"init":    "Create .glyph-lite in the current directory.",
	"amend":   "Update an existing glyph. Read ID's current revision with gl show ID --json.\nUse --tag +TAG/-TAG and --ref +kind:target/-kind:target to add/remove metadata.\nUse --append TEXT to keep the old body and append after a blank line.",
	"show":    "Read one glyph by ID. Use --facet neighborhood for the full root and neighbor pins.",
	"list":    "List recent or filtered glyphs. Pins are the default disclosure level.",
	"ask":     "Search memory using keywords. Quote a multi-word QUERY as one argument.",
	"context": "Orient with store counts, all starred focus, and five additional recent pins.\nUse --tag TOPIC for scoped counts and standing decisions; --verbose adds inventory.",
	"link":    "Connect SRC to one or more DST glyph IDs in one batch.\nExample: gl link g-a1b2 g-c3d4 g-e5f6 --as supports",
	"related": "Traverse a rooted relationship tree, including direction and repeated nodes.\n--limit counts the root; --depth counts edges from the root.",
	"forget":  "Delete a glyph using its current revision. The body is retained for restore.",
	"deleted": "List retained deletions, their revisions, and purged ID reservations.",
	"restore": "Restore a retained glyph with a new revision. Read the revision from gl deleted.",
	"purge":   "Remove a retained body while reserving its ID. Read the revision from gl deleted.",
	"reindex": "Refresh the derived search cache. --force rereads every source record.",
	"doctor":  "Check store health. --repair removes dangling links and abandoned temporary files.",
	"export":  "Write a portable JSON bundle of active glyphs, links, ontology and article registrations.",
	"import":  "Import a JSON bundle from FILE or stdin (-). The destination store must not exist.",
	"skill":   "Print the complete agent SKILL.md. --json also includes plain instructions.",
}

func coreHelp(cmd string) string {
	return fmt.Sprintf("Usage: gl %s [flags]\n\n%s\n\nFlags:\n", commandUsage[cmd], commandDescription[cmd])
}
func printFlags(w io.Writer, fs *flag.FlagSet, allowed string) {
	fs.VisitAll(func(f *flag.Flag) {
		if allowed != "" && !strings.Contains(" "+allowed+" ", " "+f.Name+" ") {
			return
		}
		prefix := "--"
		if len(f.Name) == 1 {
			prefix = "-"
		}
		value, usage := flag.UnquoteUsage(f)
		label := prefix + f.Name
		if value != "" {
			label += " " + value
		}
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" {
			usage += " (default " + f.DefValue + ")"
		}
		fmt.Fprintf(w, "  %-23s %s\n", label, usage)
	})
	fmt.Fprintf(w, "  %-23s %s\n", "-h, --help", "show help for this command")
}

var ontologyFlags = map[string]string{
	"overview": "limit offset connections view tag untagged all-tags", "show": "limit offset connections",
	"inventory": "limit after body", "export": "", "validate": "review", "apply": "review", "sources": "", "articles": "limit offset",
}

func ontologyHelp(w io.Writer, fs *flag.FlagSet, pos []string) error {
	sub := "overview"
	if len(pos) > 0 {
		sub = pos[0]
	}
	flags, ok := ontologyFlags[sub]
	if !ok {
		return fmt.Errorf("unknown ontology command %q", sub)
	}
	usage := map[string]string{"overview": "ontology", "show": "ontology show TERM", "inventory": "ontology inventory", "export": "ontology export", "validate": "ontology validate FILE|-", "apply": "ontology apply FILE|-", "sources": "ontology sources", "articles": "ontology articles"}[sub]
	description := map[string]string{
		"overview":  "Browse authored topics; use --view concepts for explicit and imported concepts.\nCommands: show, inventory, export, validate, apply, sources, articles.",
		"show":      "Inspect a glyph ID, concept name, or alias and its evidence.",
		"inventory": "Export a deterministic JSON page of sources. Continue with --after NEXT_AFTER.",
		"export":    "Export the current ontology proposal or an empty JSON template.",
		"validate":  "Check a JSON proposal without publishing changes. Use - to read stdin.",
		"apply":     "Validate and replace the ontology snapshot. Use - to read stdin.\nRe-inventory and reconcile stale inputs before retrying.",
		"sources":   "Register local .md/.txt articles. Commands: add PATH..., remove PATH..., list.",
		"articles":  "Show evidence-backed topic memberships per registered article.",
	}[sub]
	if sub == "sources" && len(pos) > 1 {
		switch pos[1] {
		case "add":
			usage = "ontology sources add PATH [PATH...]"
			description = "Register workspace-local .md/.txt files for lazy discovery."
		case "remove":
			usage = "ontology sources remove PATH [PATH...]"
			description = "Unregister articles without deleting the files."
		case "list":
			usage = "ontology sources list"
			description = "List registered article paths and their availability."
		default:
			return fmt.Errorf("unknown sources operation %q", pos[1])
		}
	}
	fmt.Fprintf(w, "Usage: gl %s [flags]\n\n%s\n\nFlags:\n", usage, description)
	printFlags(w, fs, flags+" json")
	return nil
}
