# Migrating project memory

[Back to the README](../README.md)


Install the helpers with `make utils` from the glyph-lite checkout. For an original
Glyph 1.3.0 project, pause its writers and run from the directory
containing `.glyph`:

```sh
glyph-migrate
```

The helper exports twice to detect source drift, saves a private
`.glyph-migration-<timestamp>-<suffix>/` backup/report, imports into `.glyph-lite`,
checks exported state against the new store and verifies store health, and prints `gl context`. It refuses
an existing `.glyph-lite` and never discovers a source in a parent directory.
The original `.glyph` remains available; the old Glyph executable may perform its
normal schema/ignore-file maintenance while reading it. Keep writers paused: two
matching exports are a drift check, not a source-wide transaction.

Recognized agent files containing old memory instructions are backed up before
editing: root `AGENTS.md`/`CLAUDE.md`, `.github/copilot-instructions.md`,
`.codex/AGENTS.md`, `.agents/AGENTS.md`, `.claude/CLAUDE.md`, and the `glyph/SKILL.md`
skill under `.codex/skills`, `.agents/skills`, or `.claude/skills`. Command references
switch to `gl`, including commands with a leading `--json`. Store references switch
to `.glyph-lite`. Amend and forget examples get a revision placeholder that
requires the current revision. The report flags detected old commands that need
manual review. Dedicated Glyph skills receive the current lite instructions. Unrelated
files are left alone, and symlinked instruction paths are rejected. Use
`glyph-migrate --skip-instructions` to manage these edits yourself, or
`--glyph /path/to/glyph` to select the old executable.

The report records partial progress if a later step fails. An already imported
store is retained rather than rolled back; do not delete it or rerun blindly.
Original instruction files are under the backup's `instructions/` directory;
`memory.json` contains the converted bundle and `GL-INSTRUCTIONS.txt` contains
current agent guidance. If an original curated publication exists, its raw export
is saved as `original-ontology.json`. The report includes the imported ontology
revision and the number of registered article paths. Missing articles stay
registered and appear in the report and in `gl ontology sources list`.

Migration compares the original ontology inventory with the exported glyphs and
links before translating current evidence fingerprints. Stale evidence stays
stale. If the inventories disagree or the source CLI returns incomplete data, the
helper stops before publishing the new store or updating instructions.

`make build` builds `bin/glyph-migrate` alongside `gl`; place it on PATH (or run it
by its full path) to invoke it from any project directory.


Native transfer (destination must not already have a `.glyph-lite` store):

```sh
gl export > /tmp/memory.json
cd /path/to/new-project
gl import /tmp/memory.json
```

Import validates the entire bundle, builds and syncs a staging store, then publishes
it with a directory rename. It refuses to replace or merge an existing store.
Unknown fields/versions are rejected rather than silently discarded. Native bundles
include reviewed ontology publications and article registrations. Registered article
contents must be copied separately; missing files remain explicit source issues.

For an original Glyph store, pause its writers, then run the separately built
migration utility:

```sh
/path/to/gl-export-glyph --source /path/to/original-project \
  --glyph /path/to/existing/glyph > /tmp/memory.json
cd /path/to/new-project
/path/to/gl import /tmp/memory.json
```

The optional migration utilities invoke the existing `glyph` executable. It reads its
JSON CLI output, not the SQLite file. The old executable retains its original
dependencies; neither lite binary imports them. Migration preserves glyph IDs,
text, summaries, tags, references/labels, types, metadata, stars, timestamps, and
edge IDs, relationships, and timestamps, along with curated ontology publications
and registered article paths. Glyph revisions start at 1. Embeddings and rebuildable
caches are excluded. Reads span multiple old CLI invocations, so migration requires
a quiescent source store.


## Updating scripts and skills

Automation written for original Glyph should account for these output differences.

| Workflow | Original Glyph | Glyph Lite |
|---|---|---|
| Etch or amend acknowledgment | `line` and, for amend, change indicators | A card with `preview`, `revision`, and timestamps |
| Missing `ontology show` target | Exit 1 with `unknown_concept` | Exit 0 with `status: "not_found"` in the JSON report |
| Article supplement on the concepts overview | `article_ontology` | `articles` |
| `skill` in a terminal | Complete SKILL.md | Plain instructions by default. Use `gl skill --markdown` for a complete SKILL.md. |
| `skill --json` | `skill` | `skill` contains the complete SKILL.md and `instructions` contains the plain text. |

Read the current glyph revision before amend or forget and supply it with
`--revision N`. An ontology validation or apply result includes `version`,
`base_revision`, and the published `revision`.
