package store

import (
	"os"
	"syscall"
)

func fileStamp(info os.FileInfo) FileStamp {
	st := info.Sys().(*syscall.Stat_t)
	return FileStamp{Size: info.Size(), Mtime: info.ModTime().UnixNano(), Ctime: st.Ctimespec.Sec*1e9 + st.Ctimespec.Nsec, Inode: st.Ino, Device: uint64(st.Dev)}
}
