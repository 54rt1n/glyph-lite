//go:build linux || darwin

package store

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func (s *Store) lock() (func(), error) {
	unlock, e := lockFile(filepath.Join(s.Dir, ".lock"))
	if e != nil {
		return nil, e
	}
	for _, sub := range []string{"glyphs", "links", "cache", "deleted"} {
		st, e := os.Lstat(filepath.Join(s.Dir, sub))
		if os.IsNotExist(e) && (sub == "cache" || sub == "deleted") {
			continue
		}
		if e != nil {
			unlock()
			return nil, e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			unlock()
			return nil, fmt.Errorf("store path %s must be a real directory", sub)
		}
	}
	if e = s.recoverBatchLocked(); e != nil {
		unlock()
		return nil, e
	}
	return unlock, nil
}
func lockFile(path string) (func(), error) {
	fd, e := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	if st, e := f.Stat(); e != nil {
		f.Close()
		return nil, e
	} else if !st.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("lock must be a regular file")
	}
	for {
		e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if e != syscall.EINTR {
			break
		}
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}

// readRegularFile rejects symlinks at the file itself and opens FIFOs
// nonblocking so their type can be rejected even if a path changes.
func readRegularFile(path string) ([]byte, error) {
	fd, e := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if e != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: e}
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file", path)
	}
	return io.ReadAll(f)
}
