<p align="center">
  <img src="assets/glyph-lite-logo.svg" alt="Glyph Lite — files, links, and memory" width="800">
</p>

<h1 align="center">Glyph Lite</h1>

<p align="center">
  <strong>Dependency-free local graph memory for AI agents in secure environments.</strong><br>
  One Go binary. JSON records. Ranked retrieval. The command is <code>gl</code>.
</p>

<p align="center">
  <a href="#installation">Installation</a> •
  <a href="#quickstart">Quickstart</a> •
  <a href="#commands">Commands</a> •
  <a href="#ontology-and-articles">Ontology &amp; Articles</a> •
  <a href="#migrating-from-glyph">Migration</a> •
  <a href="#how-it-works">How It Works</a>
</p>

Glyph Lite is a dependency-free Go CLI for use in secure environments. It gives
agents a durable place to keep project knowledge: decisions,
findings, standing instructions, and the evidence connecting them. Write a
**glyph**, give it a summary, link it to other glyphs, and retrieve only the
context you need.

Each glyph is a JSON file in `.glyph-lite/`. **Tags classify, refs cite, links
connect.** Summaries make memory easy to scan; stars keep active work in focus.
Facets control how much comes back: a one-line pin, a short card, or the full body.

This is Glyph for environments where every external library needs approval.
The entire application uses Go's standard library. Builds disable module and
toolchain downloads, so an installed Go toolchain is enough—no Artifactory setup,
SQLite library, embedding model, or service to provision.

## Features

- **Addressable memory** — Store, revise, link, and retrieve knowledge by ID.
- **Progressive disclosure** — Search thinly with pins; deepen through cards,
  bodies, and graph neighborhoods.
- **Ranked search** — BM25 over summaries and bodies, plus exact tag matches and metadata filters.
- **Concurrent agents** — Revision checks reject stale edits. Interrupted graph
  batches finish recovery before the next read.
- **Inspectable storage** — JSON records and explicit edges, with rebuildable
  search and adjacency caches.
- **Evidence-backed browsing** — Authored topics, explicit concepts, reviewed
  proposals, and lexical discovery from local articles.

## Installation

Requires **Go 1.25+** to build. From the glyph-lite checkout:

```bash
make install        # build and install gl → ~/.local/bin
sudo make install   # install gl → /usr/local/bin instead
```

Go must be available on the sudo PATH for a system install. The installed binary
needs neither Go nor a package manager to run. Linux is runtime-tested; macOS is
cross-built. Windows support is not implemented.

Optional utilities are a separate install:

```bash
make utils          # gl-export-glyph, glyph-migrate, gl-completion → ~/.local/bin
sudo make utils     # same utilities → /usr/local/bin
```

Use `make build` to build all four commands into `bin/` without installing them.
`BINDIR=/custom/bin` overrides the install directory; `DESTDIR=/staging` supports
packaging. Re-run the appropriate install target after source changes.

## Shell completion

Shell completion lives in the optional `gl-completion` utility, installed with
`make utils`. Keep it on your PATH; the shell calls it to suggest commands and
flags. Enable it for the current Bash session with:

```bash
source <(gl-completion bash)
```

Add that line to `~/.bashrc` for future sessions. `gl-completion zsh`,
`gl-completion fish`, and `gl-completion powershell` print scripts for those
shells; source the output or save it in your shell's completion directory.
`gl` itself has no completion commands.

## Quickstart

`gl skill` prints agent instructions; it does not register or load them for an
agent. Add the following to the project's agent startup instructions (for
example, `AGENTS.md`), and ensure your agent reads that file:

> Before reading or writing project memory, run `gl skill` once per session
> and follow its current instructions.

Run in the project where you want memory:

```bash
gl init                         # create .glyph-lite/
gl skill                        # print a complete SKILL.md

# Record a decision. etch prints its ID.
decision_id=$(gl etch --type decision --tag storage --star \
  --summary "Storage: one file per glyph" \
  "Keep each record in a JSON file so project memory stays inspectable.")

# Find it cheaply, then read the full record.
gl ask "inspectable storage"
gl list --facet card
gl show "$decision_id" --json

# This new glyph is revision 1. Amend it without creating a duplicate.
gl amend "$decision_id" --revision 1 \
  --append "Search indices are disposable and rebuild from the records."

# Connect evidence to the decision.
evidence_id=$(gl etch --summary "Reviewable changes" \
  "A file-per-record layout makes individual changes easy to inspect.")
gl link "$evidence_id" "$decision_id" --as supports
gl related "$decision_id" --depth 2

gl context --tag storage         # standing decisions and active focus
```

For later edits, read the current revision with `gl show ID --json` and pass it as
`--revision N`. If another agent has changed the record, reread and reconcile.

Bodies also accept stdin. Add `--json` to commands, or set `GL_FORMAT=json`, for
machine-readable output. `gl COMMAND --help` or `gl help COMMAND` explains usage
and flags, including nested commands such as `gl help ontology sources add`.
New glyph IDs start at `g-xxxx` and lengthen only after collisions; new edge IDs
use `e-xxxxxxxx`.

## Commands

| Command | Role |
| --- | --- |
| `gl init` | Create the project store |
| `gl etch` | Write a glyph; `--graph FILE` writes a batch of glyphs and links |
| `gl amend` | Revise body, summary, type, tags, refs, or focus using an expected revision |
| `gl ask` | Rank keyword matches; ID, title, tags, updated date and matching passage by default |
| `gl list` | Browse recent or filtered memory |
| `gl show` | Read one glyph; `--facet neighborhood` includes its neighbors |
| `gl link` | Connect one source to destinations; `--remove` retracts authored links |
| `gl related` | Traverse the graph by depth and direction |
| `gl context` | Orient with counts, starred focus, and recent or topic-specific memory |
| `gl ontology` | Browse authored topics, concepts, and registered articles |
| `gl forget` | Remove a glyph from active memory while retaining it for recovery |
| `gl deleted` / `gl restore` / `gl purge` | Inspect, restore, or purge retained deletions |
| `gl doctor` | Check the store; `--repair` cleans orphan links and temporary files |
| `gl reindex` | Refresh caches; `--force` rereads all glyph and edge content |
| `gl export` / `gl import` | Transfer active memory and workflow state as JSON |
| `gl skill [--markdown]` | Print the complete agent SKILL.md |

Read facets are `id → pin → card → body → neighborhood`; `raw` exposes the full
record as JSON. Tags describe the topic, refs point outside the graph, and links
preserve the direction and label you authored.

Remove a directed relationship with `gl link SRC DST [DST...] --remove --as REL`.
Without `--as`, removal selects the sole relationship for each pair. Multiple
labels cause an error listing edge IDs and labels; nothing in the batch is
removed. Already-absent links are successful no-ops. Glyphs and other relationships
are preserved. JSON returns `removed` and `absent` arrays.

`gl show ID [ID...]` reads selected glyphs under one store lock, in requested
order with duplicate IDs omitted. If any read fails, no records are printed.
The default retains full bodies and metadata. JSON keeps the `glyph` envelope
for one requested ID and uses `glyphs` for multiple requested IDs.
`--facet neighborhood` takes one ID.

`related` follows authored links in both directions to depth 2 by default, with
a limit of 20 glyphs including the root. Use `--depth 1` for direct neighbors
or `--depth 3` for another hop. Shortcuts `-1` through `-5` select the corresponding
depth; for example, `gl related ID -3`. The last depth option wins.

`ask` defaults to its `snippet` facet: the title is the glyph summary, the date
is its last update, and the excerpt surrounds body matches using the same token
rules as search. It selects a contiguous window with the most distinct query
terms, keeps sentence boundaries where possible, and marks omissions with `…`.
The passage contains at most 320 source runes plus omission markers. Matches
only in the summary or tags fall back to an opening passage. Use `gl show ID`
for the full note and its qualifications; an excerpt is not a complete answer.
`gl ask QUERY --facet pin` retains the previous compact listing; explicit
`card`, `body`, and other existing facets retain their formats. Default JSON
hits now contain `id`, `summary`, `updated_at`, and `excerpt`, plus `tags` when
present. Authored tags appear in brackets immediately after the ID and do not consume
the excerpt budget; untagged notes have no brackets.

`forget` retains the body on disk. `restore` publishes it with a new revision;
`purge` removes the retained body and reserves its ID. Purging does not remove
copies from Git history or backups.

`gl context` shows starred focus and up to nine nonstarred recent entries, with
authored tags, creation dates, and complete authored titles. Untitled entries
use up to 250 runes of body text. Section headings show the displayed count and
eligible total. Recent entries are ordered by creation date, newest first;
tag-scoped standing entries put decisions first. JSON entries include creation
and update timestamps, with shown/total/truncated fields for recent or standing.
An explicit text `--budget` can show fewer entries; it does not shorten titles.

## Ontology and articles

Ontology views wrap full names and connection labels, with provenance and tags
after the content. Authored glyph entries include creation dates after their IDs.
Empty sections and navigation commands are omitted; shown/total counts remain
visible, with pagination and evidence-expansion guidance in `gl skill`.
Source excerpts stay bounded,
and local/imported freshness remains separate.

```bash
gl ontology                          # authored tag directory
gl ontology --tag storage            # topic members and their connections
gl ontology --view concepts          # explicit and imported concepts

gl ontology sources add notes.md     # register a local .md or .txt article
gl ontology articles                 # salient terms and shared wording
gl ontology show "decision tree"     # inspect source passages and evidence
```

Local concepts come from explicit declarations. Article discovery uses lexical
heuristics and retains source passages; shared wording does not establish shared
meaning. Curated proposals support evidence validation, review decisions, and
stale-source reporting.

See [the workflow guide](docs/WORKFLOWS.md) for graph batches, ontology
inventory/validate/apply, article discovery, and retained deletions.

## Migrating from Glyph

Install the helpers with `make utils` from this checkout. Then pause Glyph writers
and run in the project containing `.glyph`:

```bash
cd /path/to/your/project
glyph-migrate
```

The helper exports, imports, verifies the new store, backs up and updates recognized
agent instructions, and prints `gl context`. The original `.glyph` remains
available. **Do not run `gl init` first:** migration refuses an existing `.glyph-lite`.

Migration preserves glyph IDs, text, metadata, references, stars, timestamps, link
IDs, curated ontology publications, and article registrations. Glyph revisions
start at 1. Embeddings and rebuildable indexes are excluded.

Use `--skip-instructions` to manage instruction edits yourself. See
[the migration guide](docs/MIGRATION.md) for backup locations, supported instruction
files, manual export/import, and recovery after a partial migration.

## How it works

```text
.glyph-lite/
  glyphs/<id>.json       knowledge records and revisions
  links/<hash>.json      directed, typed edges
  deleted/<id>.json      retained records or purged ID reservations
  ontology.json         reviewed concept publication
  articles.json         registered workspace article paths
  cache/                rebuildable search, graph, and discovery indices
```

A command loads the metadata it needs, reads full bodies when requested, then exits.
Writes hold an OS lock while checking revisions and replacing records. Graph batches
use a durable journal so subsequent commands recover interrupted publication.

BM25 uses cached term frequencies, document lengths, and corpus statistics.
Unchanged glyph files skip content reads during cache validation; warm searches
still decode the cache and check file metadata. There is no embedding path.

The store is intended for local filesystems. Git and external editors do not
participate in its locks; avoid changing source files concurrently with `gl` writes.
Commit records and links if useful, and ignore caches, locks, and temporary files.
`gl init` does not edit your `.gitignore`.

See [storage, search, and recovery](docs/STORAGE.md) for the on-disk contract,
cache behavior, and durability limits.

## Development

```bash
make test           # tests
make vet            # static checks
make verify         # tests, vet, all builds, and dependency graph check
```

The Makefile sets `GOPROXY=off`, `GOSUMDB=off`, `GOTOOLCHAIN=local`, and
`CGO_ENABLED=0`. No dependency or toolchain download is needed during a build.
Tests cover concurrent writers, stale revisions, interrupted writes and batches,
cache recovery, migration, and the CLI workflows.

For race checks with a local C compiler:

```bash
GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local CGO_ENABLED=1 go test -race ./...
```

[Validation notes and remaining gaps](docs/GAP_REVIEW.md) record the current scope
and scale measurements.

## License

Apache License 2.0 — see [LICENSE](LICENSE) and [NOTICE](NOTICE).

Copyright © 2026 Martin Bukowski ([@54rt1n](https://github.com/54rt1n))
