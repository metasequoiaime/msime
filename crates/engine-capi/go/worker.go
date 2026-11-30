// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"runtime"
	"sync"
)

// worker is the OS thread of one session. From ABI 1.2 the library's input handles are bound to the thread that created them (a call from another thread returns MSIME_ENGINE_WRONG_THREAD), while Go moves goroutines between threads freely; so a group that owns such a handle creates it with workerCall on the session's worker and makes every later call to it, the free included, on the same worker.
//
// The worker is one goroutine that holds runtime.LockOSThread for its whole life, so it costs one OS thread per open session. It runs the calls submitted to it one at a time in the order they arrive, which also serializes the session; calls from several goroutines may be submitted at once. msime_engine_last_error is read on the same thread as the failing call, so Library.call works unchanged inside a submitted call.
type worker struct {
	calls chan func()
	done  chan struct{}

	// mu is held for reading while a call is submitted and run, and for writing by close, so close waits for the calls in flight and no call is submitted after it.
	mu     sync.RWMutex
	closed bool
}

// newWorker starts a worker and its thread.
func newWorker() *worker {
	w := &worker{calls: make(chan func()), done: make(chan struct{})}
	go w.run()
	return w
}

func (w *worker) run() {
	// The goroutine exits still locked, so Go ends the thread with it instead of reusing a thread whose thread-local library state belongs to a freed handle.
	runtime.LockOSThread()
	defer close(w.done)
	for call := range w.calls {
		call()
	}
}

// do runs call on the worker's thread and returns once it has finished. After close it does not run call and returns ErrClosed. A panic in call is raised again in the caller's goroutine, and the worker goes on with the next call.
func (w *worker) do(call func()) error {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return ErrClosed
	}
	w.submit(call)
	return nil
}

// submit hands call to the worker and waits for it. The caller holds w.mu.
func (w *worker) submit(call func()) {
	finished := make(chan any, 1)
	w.calls <- func() {
		var recovered any
		defer func() { finished <- recovered }()
		defer func() { recovered = recover() }()
		call()
	}
	if recovered := <-finished; recovered != nil {
		panic(recovered)
	}
}

// close waits for the calls in flight, runs final on the worker's thread (nil runs nothing) and ends the thread. Later do calls return ErrClosed; closing again does not run final and returns ErrClosed.
func (w *worker) close(final func()) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ErrClosed
	}
	w.closed = true
	defer func() {
		close(w.calls)
		<-w.done
	}()
	if final != nil {
		w.submit(final)
	}
	return nil
}

// closeIf 在独占关闭事务里运行 final；失败或 panic 时保留 worker，只有成功才停止线程。它不改变 close 的无条件关闭语义。
func (w *worker) closeIf(final func() error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ErrClosed
	}
	if final != nil {
		var err error
		w.submit(func() { err = final() })
		if err != nil {
			return err
		}
	}
	w.closed = true
	close(w.calls)
	<-w.done
	return nil
}

// workerCall runs call on w's thread and returns its result, or ErrClosed after close.
func workerCall[T any](w *worker, call func() T) (T, error) {
	var value T
	err := w.do(func() { value = call() })
	return value, err
}
