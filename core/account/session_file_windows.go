package account

import "io/fs"

func tightenSessionDirectory(string, fs.FileInfo) error { return nil }

func trustedSessionFile(fs.FileInfo, fs.FileInfo) bool { return true }

func trustedPublishedSessionFile(fs.FileInfo, fs.FileInfo) bool { return true }
