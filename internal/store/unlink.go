package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RemoveLinksResult struct {
	Removed []Edge `json:"removed"`
	Absent  []Edge `json:"absent"`
}

// RemoveLinks removes exact directed relations in one recoverable transaction.
// Endpoints need not still exist, so dangling links can also be removed.
// An empty rel selects the sole relationship for each pair, rejecting ambiguity.
func (s *Store) RemoveLinks(src string, destinations []string, rel string) (RemoveLinksResult, error) {
	out := RemoveLinksResult{Removed: []Edge{}, Absent: []Edge{}}
	if len(destinations) == 0 {
		return out, fmt.Errorf("no destinations")
	}
	unlock, err := s.lock()
	if err != nil {
		return out, err
	}
	defer unlock()
	byDestination := map[string][]Edge{}
	if rel == "" {
		files, err := os.ReadDir(filepath.Join(s.Dir, "links"))
		if err != nil {
			return out, err
		}
		for _, file := range files {
			if !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			b, err := readRegularFile(filepath.Join(s.Dir, "links", file.Name()))
			if err != nil {
				return out, err
			}
			var edge Edge
			if err := decodeJSON(b, &edge); err != nil {
				return out, err
			}
			if !validEdge(edge) || edgeID(edge)+".json" != file.Name() {
				return out, fmt.Errorf("invalid edge %s", file.Name())
			}
			if edge.Src == src {
				byDestination[edge.Dst] = append(byDestination[edge.Dst], edge)
			}
		}
	}
	seen := map[string]bool{}
	for _, dst := range destinations {
		if !validID(src) || !validID(dst) {
			return out, fmt.Errorf("invalid endpoint")
		}
		edge := Edge{Src: src, Dst: dst, Rel: rel}
		if rel == "" {
			matches := byDestination[dst]
			if len(matches) > 1 {
				sort.Slice(matches, func(i, j int) bool { return matches[i].Rel < matches[j].Rel })
				choices := []string{}
				for _, match := range matches {
					choices = append(choices, fmt.Sprintf("  %s --as %q", publicEdgeID(match), match.Rel))
				}
				return out, fmt.Errorf("multiple relationships from %s to %s; specify --as (nothing removed):\n%s", src, dst, strings.Join(choices, "\n"))
			}
			if len(matches) == 0 {
				if !seen[dst] {
					out.Absent = append(out.Absent, edge)
					seen[dst] = true
				}
				continue
			}
			edge.Rel = matches[0].Rel
		}
		if !validEdge(edge) {
			return out, fmt.Errorf("invalid edge")
		}
		key := edgeID(edge)
		if seen[key] {
			continue
		}
		seen[key] = true
		b, err := readRegularFile(filepath.Join(s.Dir, "links", key+".json"))
		if os.IsNotExist(err) {
			out.Absent = append(out.Absent, edge)
			continue
		}
		if err != nil {
			return out, err
		}
		var existing Edge
		if err := decodeJSON(b, &existing); err != nil {
			return out, err
		}
		if !validEdge(existing) || edgeID(existing) != key {
			return out, fmt.Errorf("invalid existing edge")
		}
		out.Removed = append(out.Removed, existing)
	}
	if len(out.Removed) > 0 {
		if err := s.commitBatchLocked(batchJournal{Version: 1, RemoveEdges: out.Removed}, nil); err != nil {
			return out, err
		}
	}
	for i, edge := range out.Removed {
		out.Removed[i].ID = publicEdgeID(edge)
	}
	return out, nil
}
