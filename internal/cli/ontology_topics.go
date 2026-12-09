package cli

import (
	"fmt"
	"io"
	"strings"

	"glyph-lite/internal/ontology"
	"glyph-lite/internal/store"
)

func topicName(t store.AuthoredTopic) string {
	if t.Untagged {
		return "untagged"
	}
	if t.Tag == "" {
		return "(empty tag)"
	}
	return t.Tag
}

// fullLine wraps a display record without abbreviating its source text.
func fullLine(w io.Writer, prefix, value, continuation string) {
	if value == "" {
		fmt.Fprintln(w, strings.TrimRight(prefix, " "))
		return
	}
	if ontology.Width(prefix) >= 82 {
		for _, line := range ontology.Wrap(prefix, 100) {
			fmt.Fprintln(w, line)
		}
		prefix = continuation
	}
	// Prefer the first row's width; continuing rows have no repeated metadata.
	width := 100 - max(ontology.Width(prefix), ontology.Width(continuation))
	lines := ontology.Wrap(value, width)
	if len(lines) == 0 {
		fmt.Fprintln(w, strings.TrimRight(prefix, " "))
	}
	for i, line := range lines {
		if i == 0 {
			fmt.Fprintln(w, prefix+line)
		} else {
			fmt.Fprintln(w, continuation+line)
		}
	}
}

func printAuthoredEntry(w io.Writer, e store.AuthoredEntry) {
	prefix := "  " + ontology.SafeText(e.ID)
	if !e.Created.IsZero() {
		prefix += "  " + e.Created.Format("2006-01-02")
	}
	text := e.Summary
	if e.Type != "" {
		text += " [" + e.Type + "]"
	}
	if e.Starred {
		text += " [starred]"
	}
	if len(e.Tags) > 0 {
		text += " [" + strings.Join(e.Tags, ", ") + "]"
	}
	fullLine(w, prefix+"  ", text, "    ")
}

func printAuthoredTopics(w io.Writer, r store.TopicReport) {
	fullLine(w, "o--o  ", fmt.Sprintf("%s | %d glyphs | %d authored links", r.Workspace, r.GlyphCount, r.LinkCount), "      ")
	switch r.View {
	case "glyph":
		fmt.Fprintln(w, "\nAUTHORED GLYPH")
		for _, e := range r.Entries {
			printAuthoredEntry(w, e)
		}
	case "topic":
		printSection(w, "TOPIC: "+ontology.SafeText(topicName(*r.Focus)), r.EntryCount, len(r.Entries), r.Offset)
		if r.EntryCount == 0 && !r.Focus.Untagged {
			fmt.Fprintln(w, "  No glyphs have this exact tag.")
		}
		for _, e := range r.Entries {
			printAuthoredEntry(w, e)
		}
	default:
		printSection(w, "TOPICS", r.TopicCount, len(r.Topics), r.Offset)
		for _, t := range r.Topics {
			fullLine(w, "  ", fmt.Sprintf("%-4d %s", t.Count, topicName(t)), "       ")
		}
		if r.HiddenTagCount > 0 {
			fmt.Fprintf(w, "  %d batch/status tag names hidden in this directory.\n", r.HiddenTagCount)
		}
		if r.UntaggedCount > 0 {
			fmt.Fprintf(w, "  %d untagged glyphs\n", r.UntaggedCount)
		}
		if len(r.Previews) > 0 {
			fmt.Fprintln(w, "\nTOPIC PREVIEWS (up to two glyphs each)")
		}
		for _, p := range r.Previews {
			fullLine(w, "  ", fmt.Sprintf("%s - %d of %d", topicName(p.AuthoredTopic), len(p.Entries), p.Count), "    ")
			for _, e := range p.Entries {
				printAuthoredEntry(w, e)
			}
		}
	}
	if r.EligibleConnections > 0 {
		fmt.Fprintf(w, "\nCONNECTIONS (%d of %d touching displayed glyphs)\n", len(r.Connections), r.EligibleConnections)
		for _, e := range r.Connections {
			fullLine(w, "  From "+ontology.SafeText(e.From.ID)+"  ", e.From.Summary, "    ")
			fullLine(w, "    --[", e.Kind+"]-->", "      ")
			fullLine(w, "  To   "+ontology.SafeText(e.To.ID)+"  ", e.To.Summary, "    ")
		}
	}
	fmt.Fprintln(w)
}
