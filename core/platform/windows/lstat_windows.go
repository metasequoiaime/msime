package windows

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"

	syswindows "golang.org/x/sys/windows"
)

// shellLstat is std::fs::symlink_metadata's file type on Windows (library/std/src/sys/fs/windows.rs, lstat and metadata): the path is opened without access rights, with backup semantics and without following a reparse point, and its attributes and reparse tag decide. A reparse point is a link only when its tag is a name surrogate (FileType::is_symlink), so junctions are links and cloud placeholders are not. When the open is refused for a sharing violation or for access, the directory's cached entry (FindFirstFile) answers instead, as std falls back to FindFirstFileExW. os.Lstat cannot stand in: since Go 1.23 it reports junctions as ModeIrregular rather than ModeSymlink and every other reparse point as irregular too.
func shellLstat(path string) (shellEntryKind, error) {
	name, err := syswindows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, err := syswindows.CreateFile(name, 0, syswindows.FILE_SHARE_READ|syswindows.FILE_SHARE_WRITE|syswindows.FILE_SHARE_DELETE, nil, syswindows.OPEN_EXISTING, syswindows.FILE_FLAG_BACKUP_SEMANTICS|syswindows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if !errors.Is(err, syswindows.ERROR_SHARING_VIOLATION) && !errors.Is(err, syswindows.ERROR_ACCESS_DENIED) {
			return 0, err
		}
		var data syswindows.Win32finddata
		find, findErr := syswindows.FindFirstFile(name, &data)
		if findErr != nil {
			return 0, err
		}
		syswindows.FindClose(find)
		return shellKindOf(data.FileAttributes, data.Reserved0), nil
	}
	defer syswindows.CloseHandle(handle)
	var info syswindows.ByHandleFileInformation
	if err := syswindows.GetFileInformationByHandle(handle, &info); err != nil {
		return 0, err
	}
	var tag uint32
	if info.FileAttributes&syswindows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		// FILE_ATTRIBUTE_TAG_INFO; std ignores a failure here and keeps no tag.
		var tagInfo struct {
			FileAttributes uint32
			ReparseTag     uint32
		}
		if syswindows.GetFileInformationByHandleEx(handle, syswindows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tagInfo)), uint32(unsafe.Sizeof(tagInfo))) == nil && tagInfo.FileAttributes&syswindows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			tag = tagInfo.ReparseTag
		}
	}
	return shellKindOf(info.FileAttributes, tag), nil
}

// shellKindOf is FileType::new (std's windows.rs): a link is a reparse point whose tag is a name surrogate.
func shellKindOf(attributes, reparseTag uint32) shellEntryKind {
	switch {
	case attributes&syswindows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && reparseTag&0x20000000 != 0:
		return shellEntryLink
	case attributes&syswindows.FILE_ATTRIBUTE_DIRECTORY != 0:
		return shellEntryDirectory
	}
	return shellEntryFile
}

// shellIsNotFound is io::ErrorKind::NotFound on Windows (std's sys/io/error/windows.rs): a missing file, path, drive or network path or share. fs.ErrNotExist leaves out the drive and the share.
func shellIsNotFound(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case syswindows.ERROR_FILE_NOT_FOUND, syswindows.ERROR_PATH_NOT_FOUND, syswindows.ERROR_INVALID_DRIVE, syswindows.ERROR_BAD_NETPATH, syswindows.ERROR_BAD_NET_NAME:
		return true
	}
	return false
}

// shellAbsolute is std::path::absolute on Windows: a verbatim path (\\?\) as it is, anything else through GetFullPathNameW, which drops "." and ".." levels and writes every separator as a backslash. filepath.Abs would clean the result once more.
func shellAbsolute(path string) (string, error) {
	if strings.HasPrefix(path, `\\?\`) {
		if strings.IndexByte(path, 0) >= 0 {
			return "", syswindows.ERROR_INVALID_NAME
		}
		return path, nil
	}
	return syswindows.FullPath(path)
}
