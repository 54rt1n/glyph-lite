# Follow-up gap review — 2026-12-04

This review covers the six gaps identified after the first prototype. It is not a
claim of complete parity with original Glyph or a production certification.

| Original gap | Work completed | Remaining boundary |
|---|---|---|
| Cached adjacency/corpus statistics | Incoming/outgoing edge maps, DF, lengths and postings persisted with checksum/version | Whole cache decoded per command; derived aggregates rebuilt after changes |
| Efficient validation | Stat fingerprints skip unchanged source contents; ctime catches normal preserved-mtime edits; forced rebuild available | O(files) stat checks; unusual filesystem restores require force |
| Core CLI/agent contract | Facets, metadata patches, repeated tags/refs, filters, focus/context, bounded traversal, JSON envelopes/errors, agent instructions | Ontology/articles, atomic graph batches and multi-link are now implemented; the migration guide documents the CLI output differences |
| Durability/recovery | Synced atomic writes, CAS, retained deletions, no ID reuse, process locks, diagnostics/repair, atomic staged import | Local-filesystem assumption; actual disk/power-loss faults not simulated; restore/purge now available; purge does not erase backups |
| Concurrency/crash/scale testing | Multiple competing processes, goroutine queries, race detector, abrupt exit at five write checkpoints, failure injection, 1,000-record correctness fixture, 1,000/10,000-record benchmarks | Linux runtime only; no Windows; macOS only cross-built; no million-record target |
| Existing-store export | Separate standard-library exporter calls existing Glyph CLI, native export/import, real installed-Glyph migration smoke | Pause original writers; migration excludes embeddings and derived caches; import requires an absent destination |

## Review findings fixed in this pass

- Full-file warm hashing replaced with metadata fingerprints and explicit forced validation.
- Cached data includes checksums, schema/tokenizer version, postings and graph adjacency.
- Empty metadata-only amendments now fail rather than incrementing a revision.
- Command-specific flags reject irrelevant options instead of silently accepting them.
- Symlink source records/subdirectories and lock files are rejected by normal paths.
- Source unknown fields and incompatible versions fail explicitly.
- Deleted IDs cannot be recreated through Put, preventing a stale revision from matching a new record.
- Cache refresh diagnostics are synchronized for concurrent readers.
- Native import validates all records/edges before publication and refuses an existing store.

## Evidence

Tests exercise stale writes/deletes; document replacement/removal; cache deletion
and corruption; preserved-mtime external changes; Unicode folding; length-normalized
BM25 ranking and stable query term deduplication; edge deduplication/dangling edges;
query filters/context scope; traversal cycles/direction/limits; lazy facets; stdin
and flag validation; original-CLI export; and native transfer round trips.

Abrupt-exit tests stop a child after temp creation, write, fsync, rename, and directory
sync. The parent reacquires the abandoned lock, repairs orphan temps and checks that
source/search show a complete old or new record. These model process crashes, not
hardware power loss. The competing-process test permits exactly one successful
commit against a shared revision.

No external modules are present. Build/test verification disables GOPROXY,
GOSUMDB and automatic toolchain downloads. Release builds disable CGO. The optional
race-check build uses the installed local C compiler for Go's race runtime.

Benchmark timings are measurements on this development machine, not promised
latency. They include whole-cache decode and file-stat overhead but not process
startup. On Linux/amd64 (Intel Xeon W-11855M, Go 1.27.4), ten measured iterations
per fixture gave approximately 16.2 ms/query and 6.7 MB allocated at 1,000 records,
and 159.7 ms/query and 66.9 MB allocated at 10,000 records. Fixtures use roughly
100 repeated words plus a unique term per record; real vocabularies may cost more.
These figures demonstrate the whole-cache allocation cost; they do not justify
claiming constant-time or large-corpus performance.

## Next decisions

1. Confirm whether the actual work environment is Linux/macOS or requires Windows.
2. Profile larger real stores before introducing a sharded cache or persistent process.

No SQL or third-party runtime library is proposed for any of these decisions.

## Workflow completion pass

Implemented authored topic browsing and paged connections; explicit local concepts;
source inventory, proposal export/validate/apply, stale evidence checks, revision
conflicts, aliases and protected review records; registered local article extraction,
lexical grouping, scoped aliases, qualified table evidence and relation candidates.
Original Glyph's own pure compilation/validation code and tests are reused with its
license/notice retained. Embedding support and the terminal-width dependency were
removed. Go 1.25 is now required for standard-library rooted filesystem access.

Graph etch/link batches use a durable JSON journal and roll-forward recovery before
all gl reads/writes. Tests reject invalid batches without partial writes and recover
an abruptly exited child after its first record. Restore uses the same journal and
increments revision; purge keeps a minimal ID reservation. Native export/import now
round-trips reviewed ontology state and article registrations (not article contents).

New regression tests cover inventory pagination, focus-independent fingerprints,
review protection, stale replay, source changes, lexical-only discovery, source path
rejection, warm extraction caches, batch recovery, CLI command validation, and
restore/purge revision safety. Full race checks and offline builds are rerun.

Remaining boundaries: Linux runtime verification, macOS cross-build only, no Windows;
article heuristics are English-oriented and not semantic entailment; warm article
reports hash registered contents; imported review facts are caller claims, not truth
validation. Article hashing and extraction currently run under the store lock.
Native transfer covers active state. Keep a separate backup for deleted records,
purged ID reservations, and article contents.

## Independent review repairs

- Batch replay rejects incomplete or conflicting targets and syncs matching
  directory entries before clearing the journal.
- Migration validates original CLI envelopes before publication. It preserves
  curated reviews, article registrations, and stable link IDs. The source
  inventory is checked before translating current evidence fingerprints.
- Doctor checks authoritative metadata and detects abandoned root temp files.
  Journal, publication and registry reads reject symlinks and special files.
- Tag-only matches follow BM25 text results. Topics read the full fallback label
  only for displayed entries and links.
- Migration handles leading JSON flags and reports detected legacy commands left
  for review. The [migration guide](MIGRATION.md#updating-scripts-and-skills)
  documents the remaining CLI differences.
