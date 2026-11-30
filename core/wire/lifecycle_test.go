package wire

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestOnCloseRegistrationRaceRunsEveryHookOnce(t *testing.T) {
	c := New(Options{})
	var count atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); c.OnClose(func() { count.Add(1); c.Emit("closed", nil) }) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); _ = c.Close() }()
	wg.Wait()
	if count.Load() != 100 {
		t.Fatal(count.Load())
	}
	c.OnClose(func() { count.Add(1) })
	if count.Load() != 101 {
		t.Fatal(count.Load())
	}
}

func TestCloseWaitsForSynchronousHooks(t *testing.T) {
	c := New(Options{})
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	c.OnClose(func() { close(entered); <-release })
	go func() { _ = c.Close(); close(done) }()
	<-entered
	select {
	case <-done:
		t.Fatal("close returned before cleanup")
	default:
	}
	close(release)
	<-done
	_ = c.Close()
}
