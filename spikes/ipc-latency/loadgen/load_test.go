// Package loadgen is the background CPU load for the latency runs: go test -cpu=4 -run TestCPULoad ./loadgen keeps GOMAXPROCS goroutines hashing until IPC_LOAD_SECONDS (default 1) have passed, so the load always ends on its own.
package loadgen

import (
	"crypto/sha256"
	"os"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestCPULoad(t *testing.T) {
	seconds := 1.0
	if v := os.Getenv("IPC_LOAD_SECONDS"); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil || parsed <= 0 || parsed > 3600 {
			t.Fatalf("IPC_LOAD_SECONDS=%q is not a duration in (0, 3600]", v)
		}
		seconds = parsed
	}
	deadline := time.Now().Add(time.Duration(seconds * float64(time.Second)))
	workers := runtime.GOMAXPROCS(0)
	rounds := make([]uint64, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			block := make([]byte, 4096)
			for time.Now().Before(deadline) {
				for range 64 {
					sum := sha256.Sum256(block)
					copy(block, sum[:])
				}
				rounds[w]++
			}
		}()
	}
	wg.Wait()
	var total uint64
	for _, r := range rounds {
		total += r
	}
	t.Logf("%d workers, %.1f s, %d rounds of 64 SHA-256 blocks", workers, seconds, total)
}
