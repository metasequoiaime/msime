package svc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestCommunityResourceLibraryUsesGoForLoad(t *testing.T) {
	file := filepath.Join(t.TempDir(), "CommunityLibrary.json")
	c := wire.New(wire.Options{})
	defer c.Close()
	communityResourceLibraryRegister(c, &Deps{Rust: communityResourceLibraryRustMustNotRun{t: t}})
	raw, err := c.Call(context.Background(), "community_resource_library", []byte(`{"file":"`+file+`","action":{"operation":"load"}}`))
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("load created or could not inspect library file: %v", err)
	}
}

type communityResourceLibraryRustMustNotRun struct{ t *testing.T }

func (f communityResourceLibraryRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	f.t.Fatal("community_resource_library called the Rust fallback")
	return nil, nil
}
