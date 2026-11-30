package svc

import (
	"io"
	"os"
)

// MaxHostOptionsBytes is how much of a HostOptions document is read, as msime_client_vocabulary_due_count accepts (crates/settings-host/src/settings.rs:24-25).
const MaxHostOptionsBytes = 1024 * 1024

// ReadHostOptions reads a HostOptions document as settings-host's read_host_options does (settings.rs:85-94): the file is opened (following a symlink), its first MaxHostOptionsBytes are read, so a longer document is cut and then fails to parse, and the bytes are read as a serde_json::Value (ParseValue: the last of two equal keys wins). False when the file cannot be opened or read or is not JSON.
func ReadHostOptions(path string) (any, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxHostOptionsBytes))
	if err != nil {
		return nil, false
	}
	v, err := ParseValue(data)
	if err != nil {
		return nil, false
	}
	return v, true
}

// HostOptionsDocument is the HostOptions document Init named, when it names one and it reads as JSON (settings.rs:80-83).
func HostOptionsDocument() (any, bool) {
	p, ok := Params()
	if !ok || p.HostOptionsPath == "" {
		return nil, false
	}
	return ReadHostOptions(p.HostOptionsPath)
}
