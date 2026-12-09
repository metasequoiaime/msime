package cloudsync

import (
	"context"
	"testing"
	"time"

	"msime/core/ioskeyboard"
)

func TestIOSRunLeavesDictionaryRoundsToTheNativeDriver(t *testing.T) {
	_, err := IOSRun(context.Background(), t.TempDir(), t.TempDir(), nil, IOSRunAction{
		Capabilities: map[string]bool{"settings": true, "dictionary": true},
		Native:       ioskeyboard.Preferences{},
	}, time.UnixMilli(1_700_000_000_000))
	if err != ErrUnsupported {
		t.Fatalf("error = %v", err)
	}
}
