package telemetry

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/netx"
)

func TestFlushDisabledClearsWithoutCreatingANetworkClient(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, queueFile), []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Flush(context.Background(), BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input"}, nil, time.Unix(1_000_000, 0))
	if err != nil || result.Enabled {
		t.Fatalf("flush = %+v, err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(directory, queueFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("queue remains, err=%v", err)
	}
}

func TestFlushRejectsAnInvalidRequestBeforeNetwork(t *testing.T) {
	_, err := Flush(context.Background(), BeginRequest{Directory: "relative", Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, nil, time.Unix(1_000_000, 0))
	if err != ErrInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestFlushKeepsQueueWhenConsentCheckStopsSending(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, queueFile), []byte(`[{"id":"event-1234567890123456","kind":"session","platform":"linux","version":"1.2.3"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	network := netx.NewService(netx.Options{})
	defer network.Close()
	calls := 0
	result, err := Flush(context.Background(), BeginRequest{
		Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true,
		BeforeSend: func() bool {
			calls++
			return false
		},
	}, network, time.Unix(1_000_000, 0))
	if err != nil || !result.Enabled || result.Remaining != 2 || calls != 1 {
		t.Fatalf("flush = %+v, calls=%d, err=%v", result, calls, err)
	}
}
