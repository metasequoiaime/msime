//go:build linux && !android && engine

package linux

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"msime/core/dictionary/quiesce"
	msimeengine "msime/engine-go"
)

var datadirTestNative struct {
	once    sync.Once
	library *msimeengine.Library
	err     error
}

func datadirTestLibrary(t *testing.T) *msimeengine.Library {
	t.Helper()
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Fatal("MSIME_ENGINE_LIB must name the real engine library")
	}
	datadirTestNative.once.Do(func() { datadirTestNative.library, datadirTestNative.err = msimeengine.Open(path) })
	datadirTestMust(t, datadirTestNative.err)
	return datadirTestNative.library
}

type datadirTestNativeLease struct{ lease *msimeengine.Lease }

func (held datadirTestNativeLease) Close() error { return held.lease.Release() }
func datadirTestAcquire(library *msimeengine.Library) DataDirAcquireMaintenance {
	return func(user, dictionaries string, budget time.Duration) (io.Closer, error) {
		lease, err := library.AcquireLease(msimeengine.Paths{UserData: user, Dictionaries: dictionaries}, msimeengine.LeaseMaintenance, budget)
		if errors.Is(err, msimeengine.StatusBusy) {
			return nil, errors.Join(DataDirLeaseBusy, err)
		}
		if err != nil {
			return nil, err
		}
		return datadirTestNativeLease{lease}, nil
	}
}
func datadirTestSession(library *msimeengine.Library, user string) (*msimeengine.Lease, error) {
	return library.AcquireLease(msimeengine.Paths{UserData: user, Dictionaries: user}, msimeengine.LeaseSession, 0)
}
func datadirTestHost(t *testing.T, library *msimeengine.Library, user string) func() {
	t.Helper()
	session, err := datadirTestSession(library, user)
	datadirTestMust(t, err)
	stop, done := make(chan struct{}), make(chan struct{})
	var hostErr error
	go func() {
		defer close(done)
		defer func() {
			if err := session.Release(); hostErr == nil {
				hostErr = err
			}
		}()
		deadline := time.NewTimer(30 * time.Second)
		defer deadline.Stop()
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			names, err := os.ReadDir(user)
			if err != nil {
				hostErr = err
				return
			}
			for _, name := range names {
				if quiesce.IsLeaseFile(name.Name()) && name.Name() != quiesce.LeaseLockName {
					return
				}
			}
			select {
			case <-stop:
				return
			case <-deadline.C:
				hostErr = fmt.Errorf("quiesce lease never appeared")
				return
			case <-tick.C:
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
	return func() { <-done; datadirTestMust(t, hostErr) }
}
func datadirTestHold(library *msimeengine.Library, user string) func() (io.Closer, error) {
	return func() (io.Closer, error) { return DataDirHoldHostsForMove(user, user, datadirTestAcquire(library)) }
}

// 对应 Rust linux_data_directory_a_session_that_stays_open_makes_the_move_busy_and_leaves_the_source_as_it_was。
func TestLinuxDataDirectoryASessionThatStaysOpenMakesTheMoveBusyAndLeavesTheSourceAsItWas(t *testing.T) {
	l := datadirTestSetup(t)
	library := datadirTestLibrary(t)
	user := filepath.Join(l.root, "user")
	before := datadirTestRead(t, l.locator)
	session, err := datadirTestSession(library, user)
	datadirTestMust(t, err)
	defer session.Release()
	_, _, err = DataDirMoveHoldingHosts(datadirTestPlan(t, l, l.root, l.target), datadirTestHold(library, user), datadirTestUnexpectedRestart(t))
	if !errors.Is(err, DataDirBusy) {
		t.Fatal(err)
	}
	if datadirTestHasLease(t, user) {
		t.Fatal("lease retained")
	}
	datadirTestEmpty(t, l.target)
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("locator changed")
	}
	datadirTestExists(t, filepath.Join(user, "msime_user.db"), true)
}

// 对应 Rust linux_data_directory_the_hosts_stay_off_the_old_directory_until_the_restart_and_the_copy_carries_no_lease。
func TestLinuxDataDirectoryTheHostsStayOffTheOldDirectoryUntilTheRestartAndTheCopyCarriesNoLease(t *testing.T) {
	l := datadirTestSetup(t)
	library := datadirTestLibrary(t)
	source := filepath.Join(filepath.Dir(l.root), "external-source")
	user := filepath.Join(source, "user")
	datadirTestMust(t, os.MkdirAll(user, 0700))
	datadirTestWrite(t, filepath.Join(user, "msime_user.db"), []byte("synthetic-dictionary"))
	datadirTestJSON(t, l.locator, map[string]any{"user_data": user, "preferences_directory": source})
	join := datadirTestHost(t, library, user)
	restarts := 0
	out, restarted, err := DataDirMoveHoldingHosts(datadirTestPlan(t, l, source, l.target), datadirTestHold(library, user), func() bool {
		restarts++
		if !datadirTestHasLease(t, user) {
			t.Fatal("quiesce ended before restart")
		}
		lease, err := datadirTestSession(library, user)
		if lease != nil {
			lease.Release()
		}
		if !errors.Is(err, msimeengine.StatusBusy) {
			t.Fatalf("host reopened old directory: %v", err)
		}
		if datadirTestDocument(t, l)["user_data"] != filepath.Join(l.target, "user") {
			t.Fatal("locator not published before restart")
		}
		return true
	})
	datadirTestMust(t, err)
	join()
	if restarts != 1 || !restarted || !out.RetainedOldData || datadirTestHasLease(t, user) {
		t.Fatal(restarts, restarted, out)
	}
	moved := filepath.Join(l.target, "user")
	if datadirTestHasLease(t, moved) {
		t.Fatal("lease copied")
	}
	datadirTestExists(t, filepath.Join(moved, quiesce.LeaseLockName), false)
	datadirTestBytes(t, filepath.Join(moved, "msime_user.db"), "synthetic-dictionary")
	session, err := datadirTestSession(library, moved)
	datadirTestMust(t, err)
	datadirTestMust(t, session.Release())
}

// 对应 Rust linux_data_directory_an_owned_source_is_gone_before_the_hosts_are_let_back_and_a_failed_restart_is_reported。
func TestLinuxDataDirectoryAnOwnedSourceIsGoneBeforeTheHostsAreLetBackAndAFailedRestartIsReported(t *testing.T) {
	l := datadirTestSetup(t)
	library := datadirTestLibrary(t)
	user := filepath.Join(l.root, "user")
	join := datadirTestHost(t, library, user)
	out, restarted, err := DataDirMoveHoldingHosts(datadirTestPlan(t, l, l.root, l.target), datadirTestHold(library, user), func() bool { datadirTestExists(t, user, false); return false })
	datadirTestMust(t, err)
	join()
	if restarted || out.RetainedOldData {
		t.Fatal(restarted, out)
	}
	datadirTestExists(t, user, false)
	moved := filepath.Join(l.target, "user")
	if datadirTestHasLease(t, moved) {
		t.Fatal("lease copied")
	}
	datadirTestExists(t, filepath.Join(moved, quiesce.LeaseLockName), false)
	datadirTestNoStaging(t, l.root)
	datadirTestBytes(t, filepath.Join(moved, "msime_user.db"), "synthetic-dictionary")
}

// 对应 Rust linux_data_directory_a_hold_waits_for_the_session_to_close_and_keeps_the_lease_until_dropped。
func TestLinuxDataDirectoryAHoldWaitsForTheSessionToCloseAndKeepsTheLeaseUntilDropped(t *testing.T) {
	library := datadirTestLibrary(t)
	user := t.TempDir()
	join := datadirTestHost(t, library, user)
	acquire := datadirTestAcquire(library)
	held, err := datadirHoldWith(user, 30*time.Second, func() (io.Closer, error) { return acquire(user, user, 0) })
	datadirTestMust(t, err)
	if held == nil {
		t.Fatal("no hold")
	}
	defer held.Close()
	join()
	datadirTestExists(t, filepath.Join(user, quiesce.LeaseName), true)
	session, err := datadirTestSession(library, user)
	if session != nil {
		session.Release()
	}
	if !errors.Is(err, msimeengine.StatusBusy) {
		t.Fatal(err)
	}
	datadirTestMust(t, held.Close())
	datadirTestExists(t, filepath.Join(user, quiesce.LeaseName), false)
	deadline := time.Now().Add(30 * time.Second)
	for {
		session, err := datadirTestSession(library, user)
		if err == nil {
			datadirTestMust(t, session.Release())
			break
		}
		if !errors.Is(err, msimeengine.StatusBusy) {
			t.Fatal(err)
		}
		if !time.Now().Before(deadline) {
			t.Fatal("lock stayed held")
		}
		time.Sleep(time.Millisecond)
	}
}
