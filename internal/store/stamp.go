package store

// FileStamp includes inode change time, so ordinary external edits remain visible
// even if they preserve file size and modification time. It is not a cryptographic
// guarantee against filesystem snapshots or adversarial metadata manipulation.
type FileStamp struct {
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime"`
	Ctime  int64  `json:"ctime"`
	Inode  uint64 `json:"inode"`
	Device uint64 `json:"device"`
}
