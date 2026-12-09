# Storage, search, and recovery

[Back to the README](../README.md) · [Workflows](WORKFLOWS.md)

## Files and concurrency


```text
.glyph-lite-create.lock       serializes initialization/import
.glyph-lite/
  glyphs/<id>.json            live records, schema version and revision
  links/<hash>.json           directed typed edges
  deleted/<id>.json           retained records or purged ID reservations
  ontology.json              reviewed ontology publication
  articles.json              registered workspace article paths
  batch.json                 pending committed batch; recovered before reads
  cache/index.json            checksummed, versioned derived index
  .lock                      persistent OS lock file
```

A writer holds an OS lock across the read, revision check, and replacement. It
writes and syncs a temporary file, atomically renames it, then syncs its directory.
Forget moves the record into `deleted/` and syncs both directories. **Forget removes
a record from active memory but retains its body on disk for recovery.** Export
contains active records, live links, reviewed ontology state and article registrations;
deleted records, purged ID reservations, and external article contents require a separate backup.
Deleting an ID does not atomically delete all its edge files: traversal ignores
missing endpoints, and `doctor --repair` removes dangling edges.

`gl link --remove` removes selected directed links through the recovery journal
under the store lock. All destinations are resolved before committing; an
ambiguous pair aborts the batch. Missing links are harmless retries. Recovery
finishes interrupted removals before subsequent cooperating reads or writes and
refuses to delete an externally replaced edge. Glyph records are unchanged;
derived adjacency and local ontology refresh, and affected imported evidence
becomes stale. Removal does not retain a separate edge tombstone.

An error after rename can mean the mutation took effect. Inspect the current
revision before retrying. OS locks release when a process exits; never manually
remove an active lock file. `doctor` validates live glyphs, links, the curated
ontology publication, and the article registry. It reports dangling links and
abandoned temporary files, including files at the store root. `--repair` cleans
those artifacts in an otherwise valid store. Corrupt authoritative files require
manual recovery. Doctor counts retained deleted records. `gl deleted` validates and lists them.
`gl restore ID --revision N` restores the body with revision N+1, and
`gl purge ID --revision N` removes the saved body while permanently reserving the ID.
Purge does not erase copies in Git, filesystem snapshots, or backups. Restore can
reconnect surviving links; links already removed by `doctor --repair` are not recreated. Import-stage directories left by an interrupted import
are not automatically removed; an interrupted import can safely be retried if no
`.glyph-lite` destination was published.

These guarantees assume a local filesystem honoring locks, rename, and fsync.
Tests cover abrupt process exit and injected write failures, not physical power
loss. External editors/Git do not participate in locks or revision increments:
avoid running them concurrently with mutations. Git conflicts must be resolved
before using the store. Do not use symlinked source records or store subdirectories.

Commit glyphs/links (and deleted records if desired). Ignore the cache, both lock
files, `.tmp-*` files, and `.glyph-lite-import-*` staging directories. `gl init`
does not edit your repository's ignore file automatically.

## Search cache

The cache stores metadata/previews, per-document term frequencies, lengths,
corpus document frequencies, postings, and incoming/outgoing edge maps. Search uses
BM25 with k1=1.2 and b=0.75. Terms use Unicode simple case folding and letter/number
tokenization; multiple query terms use OR matching and repeated terms count once.
Text score ties sort by ID. Exact folded tags can match a query term or the full
query. Tag-only results follow text matches, newest first. Corpus statistics
remain global when filtering results.

Warm refresh stats each source file (size, inode/device, mtime and ctime); unchanged
files require **zero content reads or tokenization**. Changed files are hashed and
reindexed; derived maps/statistics are recomputed when the source set changes.
This detects ordinary external edits even if mtime/size are preserved. Restored
filesystem snapshots or adversarial metadata preservation require `gl reindex
--force`, which rereads all sources. Cache corruption/version changes trigger a
rebuild; corrupt or newer source records cause explicit errors.

Every command still reads/decodes the whole cache and performs O(files) metadata
checks. This is a small-store design, not a resident daemon or constant-time cold
start. Regex, stemming, phrase operators, Unicode normalization, full multi-rune
case folding, and semantic search are not implemented.


## Batch publication

Graph batches and restores use a durable JSON journal. All gl reads and writes
recover a committed pending journal under the store lock before accessing records.
Validation failures before journal publication make no changes. After the commit
point, an interrupted batch completes on the next command; an error does not mean
that nothing committed. External file readers do not participate in this boundary.
Recovery checks that already-present targets match their journal records and
syncs their directories before clearing the journal. A conflict leaves the
journal in place for inspection. Never delete a pending `batch.json`.
