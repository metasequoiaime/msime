package docfile_test

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// rust: preferences/tests.rs::save_waits_for_a_reader_that_briefly_holds_the_document_open
//
// Antivirus and backup tools often open preferences.json for a few milliseconds without sharing delete access, and Windows refuses the replacement meanwhile. The write has to wait that out rather than fail and let the settings page reread the old values.
func TestDocfileWriteWaitsForAReaderThatBrieflyHoldsTheDocumentOpen(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	docfileWrite(t, store, []byte(docfileValidDocument))
	path, err := windows.UTF16PtrFromString(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	reader := os.NewFile(uintptr(handle), store.Path())
	released := make(chan struct{})
	go func() {
		time.Sleep(100 * time.Millisecond)
		reader.Close()
		close(released)
	}()
	second := []byte("{\n  \"format_version\": 1,\n  \"revision\": 4,\n  \"preferences\": {}\n}")
	docfileWrite(t, store, second)
	<-released
	if on, _ := os.ReadFile(store.Path()); string(on) != string(second) {
		t.Fatalf("document = %q", on)
	}
}
