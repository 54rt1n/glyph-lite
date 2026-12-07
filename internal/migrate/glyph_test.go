package migrate

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestOriginalGlyphExport(t *testing.T) {
	read := func(args ...string) ([]byte, error) {
		if args[0] == "list" {
			return []byte(`{"total":2,"glyphs":[{"id":"g-abcd","body":"original","summary":"Decision","type":"decision","meta":"preserved","starred":true,"tags":["work"],"refs":[{"kind":"url","target":"https://example.test","label":"source"}],"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-02-01T00:00:00Z"},{"id":"g-1234","body":"second"}]}`), nil
		}
		if args[0] == "ontology" {
			return emptyOntology(args...)
		}
		return []byte(`{"edges":[{"id":"e-12345678","src":"g-abcd","dst":"g-1234","rel":"supports","created_at":"2026-02-01T00:00:00Z","from":"g-abcd","to":"g-1234","repeat":false}],"truncated":false}`), nil
	}
	b, e := Export(read)
	if e != nil {
		t.Fatal(e)
	}
	if len(b.Glyphs) != 2 || len(b.Edges) != 1 || b.Edges[0].ID != "e-12345678" {
		t.Fatal(b)
	}
	g := b.Glyphs[1]
	if g.Meta != "preserved" || !g.Starred || g.Revision != 1 || g.Refs[0].Label != "source" {
		t.Fatal(g)
	}
	if _, e = json.Marshal(b); e != nil {
		t.Fatal(e)
	}
}
func TestExporterRejectsTruncationAndCommandFailure(t *testing.T) {
	for _, read := range []ReadCLI{func(...string) ([]byte, error) { return []byte(`{"total":3,"glyphs":[]}`), nil }, func(...string) ([]byte, error) { return nil, fmt.Errorf("failed") }} {
		if _, e := Export(read); e == nil {
			t.Fatal("accepted incomplete export")
		}
	}
}

func TestExportRejectsMissingAndNullEnvelopes(t *testing.T) {
	for _, tc := range []struct {
		cmd, payload string
	}{
		{"list", "{}"},
		{"list", "null"},
		{"list", `{"glyphs":[]}`},
		{"list", `{"total":0,"glyphs":null}`},
		{"related", "{}"},
		{"related", `{"edges":[]}`},
		{"related", `{"truncated":false,"edges":null}`},
		{"ontology", `{"status":"registered","sources":null}`},
	} {
		t.Run(tc.cmd+"/"+tc.payload, func(t *testing.T) {
			_, err := Export(func(args ...string) ([]byte, error) {
				if args[0] == tc.cmd && (tc.cmd != "ontology" || args[1] == "sources") {
					return []byte(tc.payload), nil
				}
				return mockSource("data")(args...)
			})
			if err == nil {
				t.Fatal("accepted incomplete source data")
			}
		})
	}
}
