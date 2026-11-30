//go:build bridge || hostlib

package crosslang_test

import (
	"testing"
	"time"
)

func TestCrosslangTimeoutBudgetIsPositiveAndBounded(t *testing.T) {
	for _, row := range []struct {
		text  string
		want  time.Duration
		valid bool
	}{
		{"", 4 * time.Minute, true}, {"10m", 10 * time.Minute, true}, {"30m", 30 * time.Minute, true}, {"1ns", time.Nanosecond, true},
		{"0", 0, false}, {"0s", 0, false}, {"-1s", 0, false}, {"30m1ns", 0, false}, {"1h", 0, false}, {"invalid", 0, false},
	} {
		t.Run(row.text, func(t *testing.T) {
			got, err := crosslangParseTimeout(row.text)
			if (err == nil) != row.valid || got != row.want {
				t.Fatalf("timeout %q: got %v, %v; want %v, valid=%v", row.text, got, err, row.want, row.valid)
			}
		})
	}
}
