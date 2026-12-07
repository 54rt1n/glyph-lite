# Ontology, articles, batches, and retained deletions

All commands run locally using JSON files and the Go standard library. No SQL,
models, embeddings, or third-party modules are involved.

## Atomic graph batches

```json
{
  "etch": [
    {"id":"plan","body":"Use file-per-glyph storage.","type":"decision","tags":["storage"]},
    {"id":"reason","body":"Records remain inspectable and independently editable."}
  ],
  "link": [{"src":"reason","dst":"plan","as":"supports"}]
}
```

Save as `graph.json`, then run `gl etch --graph graph.json --json`. The response
contains compact glyph acknowledgments (`id`, `line`, `revision`, and `alias`
when remapped), links, and the caller-alias-to-stored-ID mapping. An unused valid
`g-xxxx` ID is preserved; other aliases are local to the batch. Link endpoints
can also name existing IDs. Repeated aliases,
missing endpoints, invalid references and empty bodies fail before publication.
Refs accept `"kind:target"` strings or `{ "kind":..., "target":... }` objects.
`--graph -` reads stdin; it cannot combine with individual etch field flags.

`gl link SRC DST1 DST2 --as supports` validates all destinations and commits one
batch. Repeated identical links are deduplicated. The durable journal is the commit
point: interrupted commands after it finish on the next gl command, before readers
can see the store. This guarantee applies to cooperating gl commands, not raw file
readers. If a command fails during publication, inspect before resubmitting a graph
with new nodes, since a retry is a new batch and can create duplicates.

## Authored topics and explicit concepts

```sh
gl ontology
gl ontology --all-tags
gl ontology --tag storage --connections 4
gl ontology --untagged
gl ontology show <glyph-id>
gl etch --type concept --summary 'Retrieval pin' 'A short preview of memory.'
gl ontology --view concepts
gl ontology show 'Retrieval pin'
```

The default directory uses authored tags. It hides batch/status labels by
presentation only (`--all-tags` reveals them). Focus lists starred entries first;
connections retain authored direction/labels. `--limit` (1–50) and `--offset` page
entries; `--connections` (0–50) independently bounds displayed links.

The local compiler extracts concepts only from explicit concept glyphs or leading
`Concept: Name` / `# Concept: Name` declarations. Definitions shown for local
concepts are source excerpts, not generated claims. Repeated words do not imply a
merged meaning or hierarchy. Local output is a versioned, rebuildable JSON cache.
Imported concepts remain a separate layer and take precedence for their cited
sources. No refresh rewrites reviewed/imported claims.

## Evidence-backed proposal workflow

```sh
gl ontology inventory --body --limit 10 > inventory.json
gl ontology inventory --body --after <next_after> --limit 10
gl ontology export > draft.json
# Edit draft using inventory evidence, then:
gl ontology validate draft.json --json
gl ontology apply draft.json --json
```

Inventory pages carry the same corpus token and imported revision while sources
remain unchanged. Reconcile again if either changes. Inventory includes source
fingerprints, summary/body/type/metadata/tags/refs and incident authored links.
Focus and timestamps do not affect extraction fingerprints.

The proposal retains Glyph's version-1 contract: `version`, `base_revision`,
`corpus`, `sources`, `concepts`, `relations`, `corrections`, `rejected_merges`.
All collections must be arrays. Payloads are bounded to 16 MiB. The decoder rejects
unknown/duplicate fields, invalid graphs, cycles in hierarchy relations, missing
evidence and malformed source stamps. Sources are a subset actually examined;
the corpus token covers all inputs. Concept IDs are caller-chosen `c-...` IDs.

Concepts contain name/scope/definition/aliases and asserted/inferred provenance
with source IDs. Relations have `from`, `to`, and one of `is-a`, `part-of`,
`depends-on`, `contrasts-with`, `related-to`, plus evidence. Authored-link citations
must cite both endpoint glyphs. `--review` authorizes new/changed review wording;
protected corrections/rejected merges cannot disappear during refresh. It is not
access control or independent fact-checking.

Validation does not publish. Apply checks the revision and all current source
fingerprints under the store lock, then atomically replaces `ontology.json`.
Exact current replay is unchanged. Stale or conflicting submissions fail with
structured error codes; never fix a conflict by only replacing tokens.
Reports retain imported claims and explicitly mark changed/deleted support.
Missing and ambiguous lookups are reports, not arbitrary choices.

## Local article discovery

```sh
gl ontology sources add notes/one.md notes/two.txt
gl ontology sources list
gl ontology articles
gl ontology --view concepts
gl ontology show <a-candidate-id>
gl ontology show <m-source-mention-id>
gl ontology show <t-shared-topic-id>
gl ontology sources remove notes/one.md
```

Register up to 32 workspace-local UTF-8 `.md`/`.txt` files, each at most 1 MiB.
Arguments are relative to the invoking directory; saved paths are workspace
relative. Symlinks and out-of-root paths are rejected, including paths inside
memory stores. Registration stats paths but does not read content or compile.
Removal only unregisters; it never deletes the article.

Extraction uses bounded English-oriented lexical heuristics for salient terms,
explicit aliases, source-local mentions, qualified table rows, and uncertified
relation candidates. Shared wording does not establish shared meaning. Reports
retain paths, lines, paragraphs, byte spans and exact excerpts. Missing/unreadable/
unsupported sources are reported and excluded from processed coverage.

Warm reports hash registered contents and reuse unchanged extraction; only changed
files are extracted again. Manifest, compiler versions, registry and observed inputs
control cache publication. No source file is edited and no links are fetched.
All associations are lexical; there is no optional embedding branch.

## Retained deletions

```sh
gl deleted --json
gl restore <id> --revision <retained-revision>
gl purge <id> --revision <retained-revision>
```

Restore publishes the retained body with revision N+1, preventing an old revision
from matching the restored glyph. Surviving incident links become visible again;
previously cleaned links are not recreated. Purge replaces the retained record
with a minimal ID/revision reservation, so the body cannot be restored or its ID
reused. It does not remove copies from Git history, snapshots or backups.

Native `gl export`/`import` includes active records, live links, reviewed ontology
state and article registrations. Derived caches, deleted bodies and article file
contents are not included. After import, missing registered article files are
reported until copied separately.
