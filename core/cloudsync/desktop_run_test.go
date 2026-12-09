package cloudsync

import (
	"context"
	"testing"
	"time"
)

func TestDesktopRunLeavesNativeCapabilitiesToTheHost(t *testing.T) {
	_, err := DesktopRun(context.Background(), t.TempDir(), t.TempDir(), nil, DesktopRunAction{
		Capabilities: map[string]bool{"settings": true, "dictionary": true},
	}, time.UnixMilli(1_700_000_000_000))
	if err != ErrUnsupported {
		t.Fatalf("error = %v", err)
	}
}

func TestDesktopRunRequiresAtLeastOneSupportedSection(t *testing.T) {
	_, err := DesktopRun(context.Background(), t.TempDir(), t.TempDir(), nil, DesktopRunAction{}, time.UnixMilli(1_700_000_000_000))
	if err != ErrUnsupported {
		t.Fatalf("error = %v", err)
	}
}
