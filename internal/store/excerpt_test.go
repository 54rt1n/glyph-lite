package store

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSearchExcerptFindsLateQualifiedMatch(t *testing.T) {
	evidence := "IT-644 cacheability is disabled until the privacy review passes."
	body := strings.Repeat("Background information. ", 30) + evidence + " Do not enable caching before approval. " + strings.Repeat("Other details. ", 30)
	got := SearchExcerpt(body, "IT-644 cacheability", 320)
	for _, want := range []string{evidence, "Do not enable caching before approval."} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing evidence %q: %q", want, got)
		}
	}
	if !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("omissions unmarked: %q", got)
	}
	if !strings.Contains(body, strings.Trim(got, "…")) {
		t.Fatalf("excerpt is not a contiguous source passage: %q", got)
	}
}

func TestSearchExcerptTokenRulesAndFallback(t *testing.T) {
	for _, tt := range []struct{ name, body, query, want string }{
		{"simple fold", strings.Repeat("Before. ", 80) + "Kelvin σ value must remain private.", "kelvin ς", "Kelvin σ value must remain private."},
		{"whole tokens", "Precache is unrelated. " + strings.Repeat("Before. ", 80) + "Cache is disabled.", "cache", "Cache is disabled."},
		{"distinct terms", "Cache cache cache. " + strings.Repeat("Before. ", 80) + "Cache requires privacy approval.", "cache privacy approval", "Cache requires privacy approval."},
		{"summary or tag only", "Opening context. " + strings.Repeat("Other background. ", 80), "absent", "Opening context."},
		{"short", "No caching without approval.", "caching", "No caching without approval."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := SearchExcerpt(tt.body, tt.query, 320)
			if !strings.Contains(got, tt.want) || !utf8.ValidString(got) || utf8.RuneCountInString(got) > 322 {
				t.Fatalf("bad excerpt: %q", got)
			}
		})
	}
}

func TestSearchExcerptBounds(t *testing.T) {
	for _, body := range []string{"", " ", strings.Repeat("界", 1000), strings.Repeat("longtoken ", 1000), strings.Repeat("x.\n", 1000)} {
		for _, limit := range []int{0, 1, 2, 3, 10, 320} {
			got := SearchExcerpt(body, "longtoken x 界", limit)
			if !utf8.ValidString(got) || utf8.RuneCountInString(got) > limit+2 {
				t.Fatalf("invalid or oversized excerpt with limit %d: %q", limit, got)
			}
			if limit > 0 && strings.TrimSpace(body) != "" && strings.Trim(got, "…") == "" {
				t.Fatalf("empty excerpt with limit %d", limit)
			}
		}
	}
}
