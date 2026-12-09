package store

import (
	"strings"
	"unicode"
)

// SearchExcerpt selects a contiguous body passage using the same tokens and
// Unicode folding as Search. It does not affect ranking or stored content.
// The limit counts source runes; omission markers may add two more runes.
func SearchExcerpt(body, query string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(body))
	if len(r) <= limit {
		return string(r)
	}
	wanted := map[string]bool{}
	for _, token := range tokens(query) {
		wanted[token] = true
	}
	type match struct {
		start, end int
		term       string
	}
	matches := []match{}
	for i := 0; i < len(r); {
		if !unicode.IsLetter(r[i]) && !unicode.IsNumber(r[i]) {
			i++
			continue
		}
		start := i
		for i < len(r) && (unicode.IsLetter(r[i]) || unicode.IsNumber(r[i])) {
			i++
		}
		term := strings.Map(fold, string(r[start:i]))
		if wanted[term] {
			matches = append(matches, match{start, i, term})
		}
	}
	start, end, first, last := 0, limit, 0, 0
	// Windows move monotonically, so counting distinct matched terms is linear
	// in the number of matches, even for large repetitive notes.
	left, right, best := 0, 0, 0
	counts := map[string]int{}
	for _, anchor := range matches {
		lo := min(max(0, anchor.start-limit/2), len(r)-limit)
		hi := lo + limit
		for right < len(matches) && matches[right].end <= hi {
			counts[matches[right].term]++
			right++
		}
		for left < right && matches[left].start < lo {
			term := matches[left].term
			counts[term]--
			if counts[term] == 0 {
				delete(counts, term)
			}
			left++
		}
		if len(counts) > best {
			best = len(counts)
			start, end = lo, hi
			first, last = matches[left].start, matches[right-1].end
		}
	}
	// Keep complete sentences where the window permits, without trimming away
	// a selected match. Otherwise use word boundaries and mark the omission.
	boundary := func(i int) bool {
		return r[i] == '\n' || strings.ContainsRune(".!?。！？", r[i]) && (i+1 == len(r) || unicode.IsSpace(r[i+1]))
	}
	if start > 0 {
		for i := start; i < first; i++ {
			if boundary(i - 1) {
				start = i
				break
			}
		}
		for start < first && !unicode.IsSpace(r[start-1]) {
			start++
		}
	}
	if end < len(r) {
		aligned := false
		for i := end - 1; i >= last; i-- {
			if boundary(i) {
				end, aligned = i+1, true
				break
			}
		}
		if !aligned {
			for end > max(last, start) && !unicode.IsSpace(r[end]) {
				end--
			}
			if end == start { // A single token can exceed the window.
				end = min(start+limit, len(r))
			}
		}
	}
	text := strings.TrimSpace(string(r[start:end]))
	if start > 0 {
		text = "…" + text
	}
	if end < len(r) {
		text += "…"
	}
	return text
}
