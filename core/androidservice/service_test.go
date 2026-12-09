package androidservice

import (
	"context"
	"testing"
)

func TestStartRejectsEmptySocketBeforeOpeningEndpoint(t *testing.T) {
	if _, err := Start(context.Background(), "", nil); err == nil {
		t.Fatal("empty Android Core socket name was accepted")
	}
}
