package store

import "sort"

// Match the unique tag and reference memberships of the original store.
func normalizeMetadata(g *Glyph) {
	tags := make([]string, 0, len(g.Tags))
	seenTags := map[string]bool{}
	for _, tag := range g.Tags {
		if !seenTags[tag] {
			tags = append(tags, tag)
			seenTags[tag] = true
		}
	}
	sort.Strings(tags)
	g.Tags = tags
	refs := make([]Ref, 0, len(g.Refs))
	seenRefs := map[[2]string]bool{}
	for _, ref := range g.Refs {
		key := [2]string{ref.Kind, ref.Target}
		if !seenRefs[key] {
			refs = append(refs, ref)
			seenRefs[key] = true
		}
	}
	g.Refs = refs
}
