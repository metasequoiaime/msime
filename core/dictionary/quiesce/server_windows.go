//go:build windows

package quiesce

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	// pipeBusyRetries and pipeBusyPause bound the wait for a free pipe instance when every instance is serving another client (quiesce.rs:418 and 435-437).
	pipeBusyRetries = 4
	pipeBusyPause   = 20 * time.Millisecond
	// replyBytes is the most of the Server's reply read (quiesce.rs:443).
	replyBytes = 8
)

var errServerKeptSessions = errors.New("the input method server did not release its sessions")

// Ask sends verb to the Server at pipeName (PipeName of this package's edition) and waits for its answer (server::ask, quiesce.rs:413-452). No pipe means no Server and so no sessions to release, which is success. Any other failure to reach it, a refused connection included, is reported rather than taken for release: going ahead would only meet the lock.
//
// Rust finds the pipe itself from the edition the Windows package declares (Edition::of_windows_package, quiesce.rs:420-425) and fails when that declaration is broken; here the caller resolves the edition and passes its pipe.
func Ask(pipeName, verb string) error {
	var pipe *os.File
	for attempt := 0; ; attempt++ {
		opened, err := os.OpenFile(pipeName, os.O_RDWR, 0)
		if err == nil {
			pipe = opened
			break
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if errors.Is(err, windows.ERROR_PIPE_BUSY) && attempt < pipeBusyRetries {
			time.Sleep(pipeBusyPause)
			continue
		}
		return err
	}
	defer pipe.Close()
	if _, err := pipe.Write(Message(verb)); err != nil {
		return err
	}
	var reply [replyBytes]byte
	count, err := pipe.Read(reply[:])
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !Answered(reply[:count]) {
		return errServerKeptSessions
	}
	return nil
}
