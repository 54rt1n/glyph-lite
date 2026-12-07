package ontology

import (
	"strings"
	"testing"
)

func TestTerminalCellsAndClusters(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
	}{
		{"plain", 5}, {"🗃", 1}, {"🗃️", 2}, {"a\u200db", 2}, {"中文", 4}, {"e\u0301", 1}, {"👩🏽‍💻", 2}, {"👨‍👩‍👧‍👦", 2}, {"🇺🇸", 2}, {"❤️", 2}, {"1️⃣", 2}, {"각", 2},
	} {
		t.Run(tc.text, func(t *testing.T) {
			if got := Width(tc.text); got != tc.width {
				t.Fatalf("width %d, want %d", got, tc.width)
			}
			if tc.width <= 2 && tc.text != "a\u200db" {
				head, tail := splitWidth(tc.text+"X", tc.width)
				if head != tc.text || tail != "X" {
					t.Fatalf("split cluster: %q %q", head, tail)
				}
			}
		})
	}
	for _, text := range []string{"中文中文中文", "e\u0301e\u0301e\u0301e\u0301", "👩🏽‍💻👩🏽‍💻👩🏽‍💻", "🇺🇸🇺🇸🇺🇸"} {
		lines := Wrap(text, 4)
		if strings.Join(lines, "") != text {
			t.Fatalf("lost content: %q", lines)
		}
		for _, line := range lines {
			if Width(line) > 4 {
				t.Fatalf("overflow: %q", line)
			}
		}
	}
	if got := Clip("中文中文", 5); got != "中..." {
		t.Fatal(got)
	}
}
