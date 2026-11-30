package account

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAdoptLegacySessionMovesWithoutOverwriting(t *testing.T) {
	root := t.TempDir()
	legacy := NewFileSessionStorage(filepath.Join(root, "legacy"), NativeLayout)
	current := NewFileSessionStorage(filepath.Join(root, "current"), NativeLayout)
	AdoptLegacyAccountSession(legacy.Directory(), current.Directory())
	if _, err := os.Stat(current.Directory()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing legacy session created destination: %v", err)
	}
	saved := syntheticSavedSession(t)
	if err := legacy.Save(saved); err != nil {
		t.Fatal(err)
	}
	AdoptLegacyAccountSession(legacy.Directory(), legacy.Directory())
	if loaded, err := legacy.Load(); err != nil || loaded == nil {
		t.Fatalf("same-directory adoption removed source: %v", err)
	}
	AdoptLegacyAccountSession(legacy.Directory(), current.Directory())
	if loaded, err := current.Load(); err != nil || loaded == nil || loaded.Tokens.User.ID != saved.Tokens.User.ID {
		t.Fatalf("legacy session was not adopted: %v", err)
	}
	if loaded, err := legacy.Load(); err != nil || loaded != nil {
		t.Fatalf("adopted legacy source remains: %v", err)
	}
	saved.Tokens.User.ID = "synthetic-another-user"
	if err := legacy.Save(saved); err != nil {
		t.Fatal(err)
	}
	AdoptLegacyAccountSession(legacy.Directory(), current.Directory())
	if loaded, err := current.Load(); err != nil || loaded == nil || loaded.Tokens.User.ID == saved.Tokens.User.ID {
		t.Fatalf("adoption replaced current login: %v", err)
	}
	if loaded, err := legacy.Load(); err != nil || loaded == nil || loaded.Tokens.User.ID != saved.Tokens.User.ID {
		t.Fatalf("refused adoption removed source: %v", err)
	}
}

func TestAdoptLegacySessionConcurrentSourcesKeepOneWinner(t *testing.T) {
	root := t.TempDir()
	current := NewFileSessionStorage(filepath.Join(root, "current"), NativeLayout)
	var sources []*FileSessionStorage
	for i := range 16 {
		store := NewFileSessionStorage(filepath.Join(root, fmt.Sprintf("legacy-%d", i)), NativeLayout)
		saved := syntheticSavedSession(t)
		saved.Tokens.User.ID = fmt.Sprintf("synthetic-user-%d", i)
		if err := store.Save(saved); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, store)
	}
	var workers sync.WaitGroup
	start := make(chan struct{})
	for _, source := range sources {
		workers.Go(func() { <-start; AdoptLegacyAccountSession(source.Directory(), current.Directory()) })
	}
	close(start)
	workers.Wait()
	winner, err := current.Load()
	if err != nil || winner == nil {
		t.Fatalf("no adoption won: %v", err)
	}
	removed := 0
	for i, source := range sources {
		saved, err := source.Load()
		if err != nil {
			t.Fatal(err)
		}
		if saved == nil {
			removed++
			if winner.Tokens.User.ID != fmt.Sprintf("synthetic-user-%d", i) {
				t.Fatal("adoption removed a losing source")
			}
		}
	}
	if removed != 1 {
		t.Fatalf("removed %d sources, want exactly one", removed)
	}
}
