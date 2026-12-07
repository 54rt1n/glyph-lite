package cli

import (
	"fmt"
	"glyph-lite/internal/ontology"
	"io"
	"strings"
)

func printOntology(w io.Writer, r ontology.Report) {
	if r.Status == "not_generated" {
		fmt.Fprintf(w, "o--o  ONTOLOGY | not generated\n%d source glyphs\nStart: gl ontology inventory --body\nWorkflow: gl skill --markdown\n", r.Coverage.Current)
		return
	}
	if r.Freshness == "stale" {
		fmt.Fprintln(w, "WARNING: ontology sources changed; report reflects the last compilation.")
	}
	if r.ImportedFreshness == "stale" {
		fmt.Fprintln(w, "WARNING: imported evidence changed; imported claims are retained, not revalidated.")
	}
	var next, read, query string
	more := "gl ontology"
	switch r.Status {
	case "ambiguous":
		fmt.Fprintf(w, "AMBIGUOUS: %s\n", ontology.Clip(r.Query, 85))
		printPins(w, "Choices", r.Concepts, r.Offset)
		if len(r.Concepts.Items) > 0 {
			next = "gl ontology show " + r.Concepts.Items[0].ID
		}
		more += " show"
		query = " -- " + shellQuote(ontology.Key(r.Query))
	case "concept":
		d := r.Detail
		label := d.Provenance
		if d.Origin == ontology.LocalAuthoredConcept {
			label = "authored concept"
		}
		head := fmt.Sprintf("%s  %s [%s]", ontology.SafeText(d.Name), d.ID, label)
		if ontology.Width(head) <= 100 {
			fmt.Fprintln(w, head)
		} else {
			fullLine(w, "", d.Name, "  ")
			fmt.Fprintf(w, "  %s [%s]\n", d.ID, label)
		}
		description := d.Definition
		if d.Origin == ontology.LocalAuthoredConcept {
			description = "Source excerpt: " + d.SourceExcerpt
			if d.SourceExcerpt == "" {
				description = "No description in source."
			}
		}
		for _, line := range ontology.Wrap(description, 94) {
			fmt.Fprintln(w, "  "+line)
		}
		fullLine(w, "  Scope: ", d.Scope, "    ")
		if len(d.Aliases) > 0 {
			fullLine(w, "  Aliases: ", strings.Join(d.Aliases, ", "), "    ")
		}
		printSection(w, "CONNECTIONS", d.Relations.Total, len(d.Relations.Items), r.Offset)
		for _, rel := range d.Relations.Items {
			kind := ontology.SafeText(rel.Kind)
			label := relationLabel(rel.RelationPin)
			dir, arrow := "OUT", "--"+kind+"-->"
			if rel.To == d.ID {
				dir, arrow = "IN ", "<--"+kind+"--"
			}
			prefix := fmt.Sprintf("  %s %s %s", dir, arrow, rel.Other.ID)
			suffix := " [" + label + "]"
			extra := ontology.SafeText(rel.Other.Name)
			if ontology.Width(prefix+" "+extra+suffix) <= 100 {
				fmt.Fprintln(w, prefix+" "+extra+suffix)
			} else {
				if ontology.Width(prefix+suffix) <= 100 {
					fmt.Fprintln(w, prefix+suffix)
				} else {
					fmt.Fprintf(w, "  %s %s%s\n", dir, rel.Other.ID, suffix)
					fullLine(w, "    Relationship: ", kind, "      ")
				}
				fullLine(w, "    ", extra, "    ")
			}
			for _, s := range rel.Sources.Items {
				fmt.Fprintf(w, "    evidence: %s [%s]\n", ontology.SafeText(s.ID), s.Status)
			}
			if len(rel.Sources.Items) < rel.Sources.Total {
				nextEvidence := "see gl ontology export"
				if rel.Origin == ontology.LocalAuthoredLink {
					nextEvidence = "use --limit 2 to see both endpoints"
				}
				fmt.Fprintf(w, "    evidence: 1-%d of %d; %s\n", len(rel.Sources.Items), rel.Sources.Total, nextEvidence)
			}
			printNestedLinks(w, rel.AuthoredLinks)
		}
		printSection(w, "SOURCES", d.Sources.Total, len(d.Sources.Items), r.Offset)
		for _, s := range d.Sources.Items {
			prefix := fmt.Sprintf("  %s [%s]", ontology.SafeText(s.ID), s.Status)
			title := s.CurrentSummary
			if title != "" && s.Status == "changed" {
				title = "current summary: " + title
			}
			fullLine(w, prefix+"  ", title, "    ")
			if read == "" && s.Status != "deleted" {
				read = "gl show " + shellQuote(s.ID)
			}
		}
		if d.AuthoredLinks.Total > 0 {
			printSection(w, "AUTHORED LINKS", d.AuthoredLinks.Total, len(d.AuthoredLinks.Items), r.Offset)
			for _, id := range d.AuthoredLinks.Items {
				fmt.Fprintf(w, "  %s\n", ontology.SafeText(id))
			}
		}
		printAmbiguities(w, d.Ambiguities, r.Offset)
		if d.CorrectionReason != "" {
			fmt.Fprintf(w, "\nREVIEWED WORDING (source reading: %s)\n", d.SourceProvenance)
			for _, reason := range ontology.Wrap(d.CorrectionReason, 94) {
				fmt.Fprintln(w, "  "+reason)
			}
		}
		printSection(w, "REJECTED MERGES", d.RejectedMerges.Total, len(d.RejectedMerges.Items), r.Offset)
		for _, m := range d.RejectedMerges.Items {
			fmt.Fprintf(w, "  %s != %s\n", m.A, m.B)
			for _, line := range ontology.Wrap(m.Reason, 92) {
				fmt.Fprintln(w, "    "+line)
			}
		}
		more += " show " + d.ID
	default:
		more += " --view concepts"
		fmt.Fprintln(w, "o--o  ONTOLOGY")
		if r.Status == "empty" {
			fmt.Fprintln(w, "\nNo concepts extracted")
			if r.CompilerVersion != 0 && r.Coverage.Current > 0 {
				fmt.Fprintln(w, "Local extraction uses concept glyphs or leading Concept: declarations.")
			}
		}
		printPins(w, "CONCEPTS", r.Concepts, r.Offset)
		printSection(w, "CONNECTIONS", r.Relations.Total, len(r.Relations.Items), r.Offset)
		for _, rel := range r.Relations.Items {
			head := fmt.Sprintf("  %s --%s--> %s [%s]", rel.From, ontology.Clip(rel.Kind, 28), rel.To, relationLabel(rel))
			if room := 95 - len(head); room >= 20 {
				a, b := ontology.Clip(rel.FromName, (room-3)/2), ontology.Clip(rel.ToName, (room-3)/2)
				head += fmt.Sprintf(" (%s > %s)", a, b)
			}
			fmt.Fprintln(w, head)
		}
		printAmbiguities(w, r.Ambiguities, r.Offset)
		if r.TagGroups != nil && r.TagGroups.Total > 0 {
			printSection(w, "TAG GROUPS (not concepts)", r.TagGroups.Total, len(r.TagGroups.Items), r.Offset)
			for _, g := range r.TagGroups.Items {
				fmt.Fprintf(w, "  %s  %d tagged\n", ontology.Clip(g.Tag, 70), g.SourceCount)
			}
		}
		if len(r.Concepts.Items) > 0 {
			next = "gl ontology show " + r.Concepts.Items[0].ID
		}
	}
	c := r.Coverage
	if r.CompilerVersion > 0 {
		fmt.Fprintf(w, "\nlocal rev %d | %s | %d/%d sources processed | compiler %d\n", r.Revision, r.Freshness, c.Indexed, c.Current, r.CompilerVersion)
	} else {
		fmt.Fprintf(w, "\nrev %d | %s | %d/%d sources processed | %d unprocessed, %d changed, %d deleted\n",
			r.Revision, r.Freshness, c.Indexed, c.Current, c.Unprocessed, c.Changed, c.Deleted)
	}
	if imp := r.ImportedCoverage; imp != nil {
		fmt.Fprintf(w, "import rev %d | %s | %d/%d current processed | %d unprocessed, %d changed, %d deleted\n",
			r.ImportedRevision, r.ImportedFreshness, imp.Indexed, imp.Current, imp.Unprocessed, imp.Changed, imp.Deleted)
	}
	if r.CorrectionCount > 0 || r.RejectedMergeCount > 0 {
		fmt.Fprintf(w, "%d corrections | %d rejected merges\n", r.CorrectionCount, r.RejectedMergeCount)
	}
	if r.Freshness == "stale" {
		fmt.Fprintln(w, "Refresh workflow: gl skill --markdown")
	}
	if next != "" {
		fmt.Fprintln(w, "Next: "+next)
	}
	if read != "" {
		fmt.Fprintln(w, "Read: "+read)
	}
	if r.NextOffset != nil {
		if r.Limit != 8 {
			more += fmt.Sprintf(" --limit %d", r.Limit)
		}
		fmt.Fprintf(w, "More: %s --offset %d%s\n", more, *r.NextOffset, query)
	}
}

func printPins(w io.Writer, title string, p ontology.Page[ontology.ConceptPin], offset int) {
	printSection(w, title, p.Total, len(p.Items), offset)
	for _, c := range p.Items {
		suffix := fmt.Sprintf("  %d mapped sources", c.SourceCount)
		if c.SourceCount == 1 {
			suffix = "  1 mapped source"
		}
		switch c.Origin {
		case ontology.LocalAuthoredConcept:
			suffix += " [authored]"
		case ontology.ImportedSemantic:
			suffix += " [imported]"
		}
		available := 100 - len(c.ID) - len(suffix) - 8
		name := ontology.Clip(c.Name, max(10, min(34, available/2)))
		scope := ontology.Clip(c.Scope, max(10, available-ontology.Width(name)))
		fmt.Fprintf(w, "  %s  %s [%s]%s\n", c.ID, name, scope, suffix)
	}
}

func printAmbiguities(w io.Writer, p ontology.Page[ontology.Ambiguity], offset int) {
	printSection(w, "AMBIGUITIES", p.Total, len(p.Items), offset)
	for _, a := range p.Items {
		ids := make([]string, 0, len(a.Concepts.Items))
		for _, c := range a.Concepts.Items {
			ids = append(ids, c.ID)
		}
		label := ontology.Clip(a.Key, 30)
		tail := fmt.Sprintf(" (%d meanings)", a.Concepts.Total)
		fit := strings.Join(ids, " | ")
		if ontology.Width(fit)+ontology.Width(label)+len(tail) > 90 || len(ids) < a.Concepts.Total {
			fit = ids[0] + " | ..."
		}
		fmt.Fprintf(w, "  %q -> %s%s\n", label, fit, tail)
		if fit != strings.Join(ids, " | ") {
			fmt.Fprintf(w, "    Choices: gl ontology show -- %s\n", shellQuote(a.Key))
		}
	}
}

func relationLabel(rel ontology.RelationPin) string {
	if rel.Origin == ontology.LocalAuthoredLink {
		return "authored glyph link"
	}
	return rel.Provenance
}

func printSection(w io.Writer, title string, total, shown, offset int) {
	switch {
	case total == 0:
		fmt.Fprintf(w, "\n%s (none)\n", title)
	case total == shown && offset == 0:
		fmt.Fprintf(w, "\n%s (%d)\n", title, total)
	case shown > 0:
		fmt.Fprintf(w, "\n%s (%d-%d of %d)\n", title, offset+1, offset+shown, total)
	default:
		fmt.Fprintf(w, "\n%s (0 shown of %d)\n", title, total)
	}
}

func printNestedLinks(w io.Writer, p ontology.Page[string]) {
	for _, id := range p.Items {
		fmt.Fprintf(w, "    authored link: %s\n", ontology.SafeText(id))
	}
	if len(p.Items) < p.Total {
		fmt.Fprintf(w, "    authored links: 1-%d of %d; see gl ontology export\n", len(p.Items), p.Total)
	}
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-')
	}) < 0 && !strings.HasPrefix(s, "-") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
