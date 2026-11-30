package windows

// shellEntryKind is what Rust's symlink_metadata says about one path, the only distinctions the walks here make.
type shellEntryKind uint8

const (
	// shellEntryLink is a symbolic link; on Windows any name-surrogate reparse point, junctions included (FileType::is_symlink).
	shellEntryLink shellEntryKind = iota + 1
	// shellEntryDirectory is a directory that is not a link (FileType::is_dir).
	shellEntryDirectory
	// shellEntryFile is a regular file that is not a link (FileType::is_file): on Windows anything that is neither a link nor a directory.
	shellEntryFile
	// shellEntryOther is anything else Unix has: a device, a FIFO, a socket.
	shellEntryOther
)
