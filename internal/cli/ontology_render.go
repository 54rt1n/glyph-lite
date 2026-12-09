package cli

import (
	"fmt"
	"glyph-lite/internal/ontology"
	"io"
	"strings"
)

func printOntology(w io.Writer, r ontology.Report) {
	if r.Status == "not_generated" {
		fmt.Fprintf(w, "o--o  ONTOLOGY | not generated\n%d source glyphs\n", r.Coverage.Current)
		return
	}
	if r.Freshness == "stale" {
		fmt.Fprintln(w, "WARNING: ontology sources changed; report reflects the last compilation.")
	}
	if r.ImportedFreshness == "stale" {
		fmt.Fprintln(w, "WARNING: imported evidence changed; imported claims are retained, not revalidated.")
	}
	switch r.Status {
	case "ambiguous":
		fullLine(w, "AMBIGUOUS: ", r.Query, "  ")
		printPins(w, "Choices", r.Concepts, r.Offset)
	case "concept":
		d := r.Detail
		label := d.Provenance
		if d.Origin == ontology.LocalAuthoredConcept {
			label = "authored concept"
		}
		fullLine(w, d.ID+"  ", d.Name+" ["+label+"]", "  ")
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
		if d.Origin != ontology.LocalAuthoredConcept && d.Scope != "" {
			fullLine(w, "  Scope: ", d.Scope, "    ")
		}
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
			prefix := fmt.Sprintf("  %s %s %s  ", dir, arrow, rel.Other.ID)
			fullLine(w, prefix, rel.Other.Name+" ["+label+"]", "    ")
			for _, s := range rel.Sources.Items {
				fmt.Fprintf(w, "    evidence: %s [%s]\n", ontology.SafeText(s.ID), s.Status)
			}
			if len(rel.Sources.Items) < rel.Sources.Total {
				fmt.Fprintf(w, "    evidence: %d of %d\n", len(rel.Sources.Items), rel.Sources.Total)
			}
			printNestedLinks(w, rel.AuthoredLinks)
		}
		printSection(w, "SOURCES", d.Sources.Total, len(d.Sources.Items), r.Offset)
		for _, s := range d.Sources.Items {
			prefix := "  " + ontology.SafeText(s.ID)
			title := s.CurrentSummary
			if title != "" && s.Status == "changed" {
				title = "current summary: " + title
			}
			fullLine(w, prefix+"  ", title+" ["+s.Status+"]", "    ")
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
	default:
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
			fullLine(w, "  From "+rel.From+"  ", rel.FromName, "    ")
			fullLine(w, "    --[", rel.Kind+"]--> ["+relationLabel(rel)+"]", "      ")
			fullLine(w, "  To   "+rel.To+"  ", rel.ToName, "    ")
		}
		printAmbiguities(w, r.Ambiguities, r.Offset)
		if r.TagGroups != nil && r.TagGroups.Total > 0 {
			printSection(w, "TAG GROUPS (not concepts)", r.TagGroups.Total, len(r.TagGroups.Items), r.Offset)
			for _, g := range r.TagGroups.Items {
				fullLine(w, "  ", fmt.Sprintf("%s  %d tagged", g.Tag, g.SourceCount), "    ")
			}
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

}

func printPins(w io.Writer, title string, p ontology.Page[ontology.ConceptPin], offset int) {
	printSection(w, title, p.Total, len(p.Items), offset)
	for _, c := range p.Items {
		parts := []string{}
		switch c.Origin {
		case ontology.LocalAuthoredConcept:
			parts = append(parts, "authored")
		case ontology.ImportedSemantic:
			parts = append(parts, "imported")
		}
		count := fmt.Sprintf("%d sources", c.SourceCount)
		if c.SourceCount == 1 {
			count = "1 source"
		}
		parts = append(parts, count)
		if c.Origin != ontology.LocalAuthoredConcept && c.Scope != "" {
			parts = append(parts, "scope: "+c.Scope)
		}
		fullLine(w, "  "+c.ID+"  ", c.Name+" ["+strings.Join(parts, "; ")+"]", "    ")
	}
}

func printAmbiguities(w io.Writer, p ontology.Page[ontology.Ambiguity], offset int) {
	printSection(w, "AMBIGUITIES", p.Total, len(p.Items), offset)
	for _, a := range p.Items {
		ids := make([]string, 0, len(a.Concepts.Items))
		for _, c := range a.Concepts.Items {
			ids = append(ids, c.ID)
		}
		fullLine(w, "  ", fmt.Sprintf("%q -> %s (%d meanings)", a.Key, strings.Join(ids, " | "), a.Concepts.Total), "    ")
		if len(ids) < a.Concepts.Total {
			fmt.Fprintf(w, "    Choices: %d of %d\n", len(ids), a.Concepts.Total)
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
		return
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
		fmt.Fprintf(w, "    authored links: %d of %d\n", len(p.Items), p.Total)
	}
}
