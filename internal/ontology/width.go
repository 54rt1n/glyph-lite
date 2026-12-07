package ontology

import (
	"sort"
	"unicode/utf8"
)

// Width measures terminal cells. Combining marks, emoji presentation and joined
// emoji are handled as clusters; wide East Asian characters occupy two cells.
func Width(s string) int {
	cells := 0
	for len(s) > 0 {
		end, width := displayCluster(s)
		cells += width
		s = s[end:]
	}
	return cells
}
func splitWidth(s string, width int) (string, string) {
	end, cells := 0, 0
	for end < len(s) {
		size, w := displayCluster(s[end:])
		if cells+w > width {
			break
		}
		end += size
		cells += w
	}
	return s[:end], s[end:]
}

const (
	gcOther rune = iota
	gcControl
	gcCR
	gcLF
	gcExtend
	gcZWJ
	gcRI
	gcPrepend
	gcSpacing
	gcPict
)

func rangeValue(table [][3]rune, r rune) rune {
	i := sort.Search(len(table), func(i int) bool { return table[i][1] >= r })
	if i < len(table) && table[i][0] <= r {
		return table[i][2]
	}
	return 0
}
func graphemeProperty(r rune) rune { return rangeValue(graphemeRanges, r) }
func controlProperty(p rune) bool  { return p == gcControl || p == gcCR || p == gcLF }
func hangulClass(r rune) int {
	switch {
	case r >= 0x1100 && r <= 0x115f || r >= 0xa960 && r <= 0xa97c:
		return 1 // L
	case r >= 0x1160 && r <= 0x11a7 || r >= 0xd7b0 && r <= 0xd7c6:
		return 2 // V
	case r >= 0x11a8 && r <= 0x11ff || r >= 0xd7cb && r <= 0xd7fb:
		return 3 // T
	case r >= 0xac00 && r <= 0xd7a3:
		if (r-0xac00)%28 == 0 {
			return 4
		}
		return 5 // LV/LVT
	}
	return 0
}
func hangulJoin(a, b rune) bool {
	x, y := hangulClass(a), hangulClass(b)
	return x == 1 && (y == 1 || y == 2 || y == 4 || y == 5) || (x == 2 || x == 4) && (y == 2 || y == 3) || (x == 3 || x == 5) && y == 3
}

// Segment with Unicode 15 grapheme rules (GB3–GB13). In particular, a ZWJ
// joins two pictographs, not arbitrary text on either side of the joiner.
func displayCluster(s string) (int, int) {
	first, size := utf8.DecodeRuneInString(s)
	firstProp := graphemeProperty(first)
	end, width := size, runeCells(first)
	previous, prop := first, firstProp
	riCount := 0
	if prop == gcRI {
		riCount = 1
	}
	pictSequence := prop == gcPict
	pictJoin := false
	for end < len(s) {
		r, n := utf8.DecodeRuneInString(s[end:])
		next := graphemeProperty(r)
		join := false
		switch {
		case prop == gcCR && next == gcLF:
			join = true
		case controlProperty(prop) || controlProperty(next):
		case hangulJoin(previous, r):
			join = true
		case next == gcExtend || next == gcZWJ || next == gcSpacing:
			join = true
		case prop == gcPrepend:
			join = true
		case pictJoin && next == gcPict:
			join = true
		case prop == gcRI && next == gcRI && riCount%2 == 1:
			join = true
		}
		if !join {
			break
		}
		if firstProp == gcPict {
			if r == 0xfe0f {
				width = 2
			}
			if r == 0xfe0e {
				width = 1
			}
		} else if firstProp != gcRI && hangulClass(first) != 1 {
			width += runeCells(r)
		}
		if r == 0x20e3 {
			width = 2
		} // emoji keycap
		if next == gcZWJ {
			pictJoin = pictSequence
			pictSequence = false
		} else if next != gcExtend {
			pictJoin = false
			pictSequence = next == gcPict
		} else if prop == gcZWJ {
			pictJoin = false
		}
		if next == gcRI {
			riCount++
		} else {
			riCount = 0
		}
		end += n
		previous, prop = r, next
	}
	return end, width
}
func runeCells(r rune) int {
	p := graphemeProperty(r)
	if controlProperty(p) || p == gcExtend || p == gcZWJ {
		return 0
	}
	if p == gcRI {
		return 2
	}
	if p == gcPict {
		if rangeValue(emojiRanges, r) != 0 {
			return 2
		}
		return 1
	}
	if r == 0x2e3a {
		return 3
	}
	if r == 0x2e3b {
		return 4
	}
	if rangeValue(wideRanges, r) != 0 {
		return 2
	}
	return 1
}
