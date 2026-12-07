package store

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// newGlyphIDLocked allocates a short ID while the store lock is held.
// Never reuse live, deleted, or already reserved batch IDs.
func (s *Store) newGlyphIDLocked(random io.Reader, reserved map[string]bool) (string, error) {
	for _, size := range []int{2, 2, 2, 3, 3, 4, 6, 6} {
		b := make([]byte, size)
		if _, err := io.ReadFull(random, b); err != nil {
			return "", err
		}
		id := "g-" + hex.EncodeToString(b)
		if reserved[id] {
			continue
		}
		occupied := false
		for _, dir := range []string{"glyphs", "deleted"} {
			if _, err := os.Lstat(filepath.Join(s.Dir, dir, id+".json")); err == nil {
				occupied = true
				break
			} else if !os.IsNotExist(err) {
				return "", err
			}
		}
		if !occupied {
			return id, nil
		}
	}
	return "", fmt.Errorf("could not allocate an unused glyph ID after collision retries")
}

func newEdgeID(random io.Reader, used map[string]bool) (string, error) {
	for attempt := 0; attempt < 100; attempt++ {
		var b [4]byte
		if _, err := io.ReadFull(random, b[:]); err != nil {
			return "", err
		}
		id := "e-" + hex.EncodeToString(b[:])
		if !used[id] {
			return id, nil
		}
	}
	return "", fmt.Errorf("could not allocate an unused edge ID")
}
