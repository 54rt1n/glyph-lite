package cli

import (
	"fmt"
	"glyph-lite/internal/articles"
	"glyph-lite/internal/ontology"
	"io"
	"strings"
)

func printArticleReport(w io.Writer, r articles.Report) {
	switch r.Status {
	case "articles":
		fmt.Fprintln(w, "o--o  ARTICLE CLASSIFICATION")
		printSection(w, "ARTICLES", r.Articles.Total, len(r.Articles.Items), r.Offset)
		for _, a := range r.Articles.Items {
			fullLine(w, "  ", a.Path+" ["+a.Status+"]", "    ")
			if a.Status != "ready" {
				continue
			}
			if a.Title != "" {
				fullLine(w, "    ", a.Title, "    ")
			}
			if a.Topics.Total == 0 {
				fmt.Fprintln(w, "    No salient term selected")
			}
			for _, t := range a.Topics.Items {
				fullLine(w, "    "+t.ID+"  ", t.Label+" [salient in this article]", "      ")
			}
			if len(a.Topics.Items) < a.Topics.Total {
				fmt.Fprintf(w, "    local topics: %d of %d\n", len(a.Topics.Items), a.Topics.Total)
			}
			for _, t := range a.SharedTopics.Items {
				fullLine(w, "    "+t.ID+"  ", t.Label+" [shared wording]", "      ")
			}
			if len(a.SharedTopics.Items) < a.SharedTopics.Total {
				fmt.Fprintf(w, "    shared labels: %d of %d\n", len(a.SharedTopics.Items), a.SharedTopics.Total)
			}
		}
	case "ambiguous_alias":
		fullLine(w, "AMBIGUOUS ARTICLE ALIAS: ", r.Query, "  ")
	case "candidate", "topic", "mention":
		d := r.Detail
		label := "discovered phrase candidate"
		if r.Status == "topic" {
			label = "shared wording; not a semantic group"
		}
		if r.Status == "mention" {
			label = "source-local mention"
		}
		fullLine(w, d.ID+"  ", d.Label+" ["+label+"; not a definition or entailment]", "  ")
		if d.Contexts != "" {
			fmt.Fprintln(w, "  "+d.Contexts)
		}
		printSection(w, "ARTICLE PASSAGES", d.Evidence.Total, len(d.Evidence.Items), r.Offset)
		for _, e := range d.Evidence.Items {
			printArticleEvidence(w, e, "  ")
		}
		if d.QualifiedRows.Total > 0 {
			printSection(w, "QUALIFIED SOURCE ROWS (not asserted claims)", d.QualifiedRows.Total, len(d.QualifiedRows.Items), r.Offset)
			for _, row := range d.QualifiedRows.Items {
				fmt.Fprintf(w, "  %s:%d\n", ontology.SafeText(row.Evidence.Path), row.Evidence.LineStart)
				for _, c := range row.Columns {
					fullLine(w, "    ", fmt.Sprintf("%s [header line %d; cell line %d]", strings.TrimSpace(c.Header.Excerpt), c.Header.LineStart, c.Cell.LineStart), "      ")
					for _, line := range ontology.Wrap(c.Cell.Excerpt, 91) {
						fmt.Fprintln(w, "      "+line)
					}
				}
			}
		}
		if d.Mentions.Total > 1 {
			printSection(w, "SOURCE CONTEXTS (no sense merge)", d.Mentions.Total, len(d.Mentions.Items), r.Offset)
			for _, m := range d.Mentions.Items {
				fmt.Fprintf(w, "  %s  %s\n", m.ID, ontology.SafeText(m.Path))
			}
		}
		if d.Aliases.Total > 0 {
			printSection(w, "EXPLICIT ALIASES (source-local)", d.Aliases.Total, len(d.Aliases.Items), r.Offset)
			for _, a := range d.Aliases.Items {
				fullLine(w, "  ", a.Term.Text+" = "+a.Alternative.Text+" ["+a.Method+"]", "    ")
				printArticleEvidence(w, a.Evidence, "    ")
			}
		}
		if d.CandidateID != "" {
			fmt.Fprintln(w, "Candidate: "+d.CandidateID)
		}
		if r.Status == "candidate" {
			printSection(w, "SIMILAR PHRASES (suggestions)", d.Neighbors.Total, len(d.Neighbors.Items), r.Offset)
			for _, n := range d.Neighbors.Items {
				fullLine(w, "  "+n.ID+"  ", fmt.Sprintf("%s [%s %.3f]", n.Label, strings.ReplaceAll(n.Kind, "_", " "), n.Score), "    ")
			}
		}
	default:
		printSection(w, "ARTICLE TERM CANDIDATES", r.Candidates.Total, len(r.Candidates.Items), r.Offset)
		for _, p := range r.Candidates.Items {
			fullLine(w, "  "+p.ID+"  ", p.Label+" ["+articleCount(p.SourceCount)+"]", "    ")
		}
		printSection(w, "CROSS-ARTICLE SHARED WORDING", r.Topics.Total, len(r.Topics.Items), r.Offset)
		for _, p := range r.Topics.Items {
			fullLine(w, "  "+p.ID+"  ", p.Label+" ["+articleCount(p.SourceCount)+"]", "    ")
		}
	}
	if r.Relations.Total > 0 {
		printSection(w, "EXTRACTED RELATION CANDIDATES (not certified)", r.Relations.Total, len(r.Relations.Items), r.Offset)
		for _, rel := range r.Relations.Items {
			fullLine(w, "  ", fmt.Sprintf("%s --%s--> %s [%s]", rel.Subject.Text, rel.Kind, rel.Object.Text, rel.Method), "    ")
			printArticleEvidence(w, rel.Evidence, "    ")
		}
	}
	if r.Ambiguities.Total > 0 {
		printSection(w, "UNRESOLVED ALIASES", r.Ambiguities.Total, len(r.Ambiguities.Items), r.Offset)
		for _, m := range r.Ambiguities.Items {
			fullLine(w, "  "+m.ID+"  ", m.Alternative+" -> "+m.Label, "    ")
			fmt.Fprintf(w, "    %s:%d\n", ontology.SafeText(m.Path), m.Evidence.LineStart)
		}
	}

	if r.SourceIssues.Total > 0 {
		printSection(w, "UNPROCESSED ARTICLE SOURCES", r.SourceIssues.Total, len(r.SourceIssues.Items), r.Offset)
		for _, e := range r.SourceIssues.Items {
			fullLine(w, "  ", e.Path+" ["+e.Status+"]", "    ")
		}
	}
	fmt.Fprintf(w, "\narticle rev %d | %d/%d processed | %s similarity\n", r.Revision, r.Processed, r.Registered, r.SimilarityMode)

}

func articleCount(n int) string {
	if n == 1 {
		return "1 article"
	}
	return fmt.Sprintf("%d articles", n)
}

func printArticleEvidence(w io.Writer, e articles.Evidence, indent string) {
	fmt.Fprintf(w, "%s%s:%d-%d (bytes %d-%d; %s)\n", indent, ontology.SafeText(e.Path), e.LineStart, e.LineEnd, e.ByteStart, e.ByteEnd, e.Kind)
	for _, line := range ontology.Wrap(e.Excerpt, 94) {
		fmt.Fprintln(w, indent+"  "+line)
	}
}
