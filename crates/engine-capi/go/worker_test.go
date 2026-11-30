// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These tests need no library: they check the worker's own guarantees. Run them with -race as well; testlib_test.go checks a worker against the library's thread-local state.

func closeWorker(t *testing.T, w *worker) {
	t.Helper()
	if err := w.close(nil); err != nil && !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
}

func TestWorkerRunsCallsInSubmissionOrder(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	var got []int
	for i := range 100 {
		if err := w.do(func() { got = append(got, i) }); err != nil {
			t.Fatal(err)
		}
	}
	for i, value := range got {
		if value != i {
			t.Fatalf("call %d ran as call %d: %v", value, i, got)
		}
	}
	if len(got) != 100 {
		t.Fatalf("%d calls ran, want 100", len(got))
	}
}

func TestWorkerRunsOneCallAtATime(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	const goroutines, calls = 8, 200
	var running, overlaps atomic.Int32
	// Each goroutine's calls append to its own slice; the worker is the only goroutine that touches them, and -race checks that the hand-over orders those writes before the caller's reads.
	orders := make([][]int, goroutines)
	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Go(func() {
			for i := range calls {
				err := w.do(func() {
					if running.Add(1) != 1 {
						overlaps.Add(1)
					}
					orders[g] = append(orders[g], i)
					running.Add(-1)
				})
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Errorf("%d calls overlapped another call", n)
	}
	for g, order := range orders {
		if len(order) != calls || !slices.IsSorted(order) {
			t.Errorf("goroutine %d: calls ran as %v, want 0..%d in order", g, order, calls-1)
		}
	}
}

func TestWorkerCallReturnsItsResult(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	for i := range 10 {
		got, err := workerCall(w, func() int { return i * i })
		if err != nil {
			t.Fatal(err)
		}
		if got != i*i {
			t.Fatalf("workerCall = %d, want %d", got, i*i)
		}
	}
}

func TestWorkerCloseRunsTheFinalCallLastAndEndsTheThread(t *testing.T) {
	w := newWorker()
	var got []string
	for _, name := range []string{"a", "b"} {
		if err := w.do(func() { got = append(got, name) }); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.close(func() { got = append(got, "final") }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "final"}; !slices.Equal(got, want) {
		t.Fatalf("calls ran as %v, want %v", got, want)
	}
	select {
	case <-w.done:
	default:
		t.Fatal("the worker goroutine is still running after close returned")
	}
}

func TestWorkerCloseWaitsForTheCallInFlight(t *testing.T) {
	w := newWorker()
	started, release := make(chan struct{}), make(chan struct{})
	var got []string
	var wg sync.WaitGroup
	wg.Go(func() {
		err := w.do(func() {
			close(started)
			<-release
			got = append(got, "call")
		})
		if err != nil {
			t.Error(err)
		}
	})
	<-started
	closed := make(chan error, 1)
	go func() { closed <- w.close(func() { got = append(got, "final") }) }()
	select {
	case err := <-closed:
		t.Fatalf("close returned %v while a call was running", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if want := []string{"call", "final"}; !slices.Equal(got, want) {
		t.Fatalf("calls ran as %v, want %v", got, want)
	}
}

func TestWorkerCallAfterCloseReturnsErrClosed(t *testing.T) {
	w := newWorker()
	if err := w.close(nil); err != nil {
		t.Fatal(err)
	}
	ran := false
	if err := w.do(func() { ran = true }); !errors.Is(err, ErrClosed) {
		t.Errorf("do after close = %v, want ErrClosed", err)
	}
	if _, err := workerCall(w, func() bool { ran = true; return true }); !errors.Is(err, ErrClosed) {
		t.Errorf("workerCall after close = %v, want ErrClosed", err)
	}
	if err := w.close(func() { ran = true }); !errors.Is(err, ErrClosed) {
		t.Errorf("second close = %v, want ErrClosed", err)
	}
	if ran {
		t.Error("a call submitted after close ran")
	}
}

func TestWorkerRaisesAPanicInTheCaller(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	func() {
		defer func() {
			if recovered := recover(); recovered != "boom" {
				t.Errorf("recovered %v, want the call's panic", recovered)
			}
		}()
		_ = w.do(func() { panic("boom") })
		t.Error("do returned after its call panicked")
	}()
	got, err := workerCall(w, func() int { return 7 })
	if err != nil || got != 7 {
		t.Fatalf("after a panic workerCall = %d, %v; want 7, nil", got, err)
	}
}

func TestWorkerCloseIfFailureKeepsTheWorkerForRetry(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	want := errors.New("synthetic storage failure")
	if err := w.closeIf(func() error { return want }); !errors.Is(err, want) {
		t.Fatalf("closeIf = %v, want %v", err, want)
	}
	select {
	case <-w.done:
		t.Fatal("failed close stopped the worker")
	default:
	}
	if got, err := workerCall(w, func() int { return 42 }); err != nil || got != 42 {
		t.Fatalf("call after failed close = %d, %v", got, err)
	}
	if err := w.closeIf(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.done:
	default:
		t.Fatal("successful retry did not stop the worker")
	}
	if err := w.closeIf(func() error { t.Error("final ran twice"); return nil }); !errors.Is(err, ErrClosed) {
		t.Fatalf("second successful close = %v", err)
	}
}

func TestWorkerCloseIfWaitsForCalls(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	started, release := make(chan struct{}), make(chan struct{})
	var order []string
	callDone := make(chan error, 1)
	go func() {
		callDone <- w.do(func() {
			close(started)
			<-release
			order = append(order, "call")
		})
	}()
	<-started
	closed := make(chan error, 1)
	go func() {
		closed <- w.closeIf(func() error { order = append(order, "final"); return nil })
	}()
	select {
	case err := <-closed:
		t.Fatalf("closeIf returned %v before in-flight call ended", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-callDone; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"call", "final"}) {
		t.Fatal(order)
	}
}

func TestWorkerCloseIfPanicPreservesTheWorker(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	func() {
		defer func() {
			if got := recover(); got != "synthetic final panic" {
				t.Errorf("panic = %v", got)
			}
		}()
		_ = w.closeIf(func() error { panic("synthetic final panic") })
		t.Error("closeIf returned after panic")
	}()
	if err := w.do(func() {}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerCloseIfSerializesConcurrentRetries(t *testing.T) {
	w := newWorker()
	defer closeWorker(t, w)
	var attempts int
	want := errors.New("synthetic storage failure")
	errorsSeen := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			errorsSeen <- w.closeIf(func() error {
				attempts++
				if attempts < 4 {
					return want
				}
				return nil
			})
		})
	}
	wg.Wait()
	close(errorsSeen)
	var failures, successes, alreadyClosed int
	for err := range errorsSeen {
		switch {
		case errors.Is(err, want):
			failures++
		case err == nil:
			successes++
		case errors.Is(err, ErrClosed):
			alreadyClosed++
		default:
			t.Error(err)
		}
	}
	if attempts != 4 || failures != 3 || successes != 1 || alreadyClosed != 4 {
		t.Fatalf("attempts=%d, failed/success/closed=%d/%d/%d", attempts, failures, successes, alreadyClosed)
	}
}
