package cli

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
  starred, tags, refs. The id is a local alias, not the stored glyph ID.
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
