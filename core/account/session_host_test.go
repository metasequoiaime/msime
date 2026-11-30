package account

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

var _ SessionStorage = (*HostSessionStorage)(nil)

type heldHostFile struct {
	lock   *filelock.Scoped
	item   SessionStoreItem
	thread uint64
}

// 宿主原语使用真实私有文件与 OS 文件锁；记录线程和令牌，核对上层没有改变宿主的调用契约。
type hostSessionFiles struct {
	t       *testing.T
	files   *FileSessionStorage
	shared  bool
	layout  SessionFileLayout
	mu      sync.Mutex
	next    uint64
	held    map[uint64]heldHostFile
	locks   atomic.Int32
	reads   atomic.Int32
	removes []SessionStoreItem
}

func hostStores(t *testing.T, shared bool, layout SessionFileLayout) (*hostSessionFiles, *HostSessionStorage, *HostSessionStorage) {
	t.Helper()
	backend := &hostSessionFiles{t: t, files: NewFileSessionStorage(t.TempDir(), layout), shared: shared, layout: layout, held: make(map[uint64]heldHostFile)}
	locks := NewHostStoreLocks()
	return backend, NewHostSessionStorage(backend, AccountSlot, locks), NewHostSessionStorage(backend, AnonymousSlot, locks)
}

func hostItemFile(item SessionStoreItem) string { return fmt.Sprintf("item-%d", item) }

func (b *hostSessionFiles) Read(item SessionStoreItem, capacity int) ([]byte, error) {
	b.reads.Add(1)
	return b.files.readPrivate(hostItemFile(item), int64(capacity))
}

func (b *hostSessionFiles) Write(item SessionStoreItem, data []byte) (WriteOutcome, error) {
	if item != StoreAnonymousIdentity {
		return Written, b.files.writePrivate(hostItemFile(item), data)
	}
	if err := b.files.createDirectory(); err != nil {
		return Written, err
	}
	directory, err := storage.OpenPrivateDirectory(b.files.Directory())
	if err != nil {
		return Written, Storage
	}
	defer directory.Close()
	written, err := directory.WriteFileNoClobber(hostItemFile(item), data)
	if err != nil {
		return Written, Storage
	}
	if !written {
		return AlreadyExists, nil
	}
	return Written, nil
}

func (b *hostSessionFiles) Remove(item SessionStoreItem) error {
	b.mu.Lock()
	b.removes = append(b.removes, item)
	b.mu.Unlock()
	return b.files.removePrivate(hostItemFile(item))
}

func (b *hostSessionFiles) Lock(item SessionStoreItem, timeout time.Duration) (uint64, error) {
	if timeout != 20*time.Second || item != StoreAccount && item != StoreAnonymous {
		b.t.Error("unexpected host lock contract")
	}
	if err := b.files.createDirectory(); err != nil {
		return 0, err
	}
	file, err := storage.OpenPrivateLockFile(filepath.Join(b.files.Directory(), hostItemFile(item)+".lock"))
	if err != nil {
		return 0, Storage
	}
	lock, err := filelock.Exclusive(file)
	if err != nil {
		return 0, Storage
	}
	thread, err := sessionThreadID()
	if err != nil {
		lock.Release()
		return 0, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.next++
	b.held[b.next] = heldHostFile{lock, item, thread}
	b.locks.Add(1)
	return b.next, nil
}

func (b *hostSessionFiles) Unlock(item SessionStoreItem, token uint64) {
	thread, err := sessionThreadID()
	b.mu.Lock()
	held, found := b.held[token]
	delete(b.held, token)
	b.mu.Unlock()
	if !found || err != nil || held.item != item || held.thread != thread {
		b.t.Error("host unlock did not match the original thread/item/token exactly once")
	}
	if found {
		held.lock.Release()
	}
}

func (b *hostSessionFiles) SharedAcrossProcesses() bool { return b.shared }
func (b *hostSessionFiles) Layout() SessionFileLayout   { return b.layout }

func TestHostSessionStoreBytesAndIndependentSlots(t *testing.T) {
	for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
		backend, account, anonymous := hostStores(t, true, layout)
		saved := syntheticSavedSession(t)
		for _, store := range []*HostSessionStorage{account, anonymous} {
			if err := store.Save(saved); err != nil {
				t.Fatal(err)
			}
			data, err := backend.Read(store.slot.item(), maxSessionBytes)
			want, encodeErr := encodeSession(layout, saved)
			if err != nil || encodeErr != nil || !bytes.Equal(data, want) {
				t.Fatalf("host bytes differ from the original file layout: %v/%v", err, encodeErr)
			}
			loaded, err := store.Load()
			if err != nil || loaded == nil || !reflect.DeepEqual(*loaded, saved) {
				t.Fatalf("host session round trip: %v", err)
			}
		}
		if err := account.SaveClipboardKeystore("v1.synthetic\r\n"); err != nil {
			t.Fatal(err)
		}
		if key, err := account.LoadClipboardKeystore(); err != nil || key == nil || *key != "v1.synthetic" {
			t.Fatalf("host keystore: %v", err)
		}
		if _, err := anonymous.LoadClipboardKeystore(); err != Storage {
			t.Fatal("anonymous slot read the account keystore")
		}
		if err := anonymous.SaveClipboardKeystore("x"); err != Storage {
			t.Fatal("anonymous slot wrote the account keystore")
		}
		if err := account.Clear(); err != nil {
			t.Fatal(err)
		}
		if value, err := account.Load(); err != nil || value != nil {
			t.Fatal("account clear retained a session")
		}
		if value, err := account.LoadClipboardKeystore(); err != nil || value != nil {
			t.Fatal("account clear retained a keystore")
		}
		if value, err := anonymous.Load(); err != nil || value == nil {
			t.Fatal("account clear removed the anonymous session")
		}
	}
}

func TestHostSessionStoreReadsEverySharedDocument(t *testing.T) {
	data, err := os.ReadFile("../../shared/contracts/account-session-layouts/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Cases []struct {
			Name, Layout, Document, Error string
			Session                       json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.Cases) != 8 {
		t.Fatal("incomplete shared session contract")
	}
	for _, row := range contract.Cases {
		for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
			backend, account, _ := hostStores(t, true, layout)
			if _, err := backend.Write(StoreAccount, []byte(row.Document)); err != nil {
				t.Fatal(err)
			}
			saved, err := account.Load()
			if row.Error != "" {
				if err != Storage {
					t.Fatalf("%s: %v", row.Name, err)
				}
				continue
			}
			if err != nil || saved == nil {
				t.Fatalf("%s: %v", row.Name, err)
			}
			encoded, err := encodeSession(NativeLayout, *saved)
			want := goldenJSONValue(t, row.Session).(map[string]any)
			if want["session_id"] == nil {
				delete(want, "session_id")
			}
			if err != nil {
				t.Fatal(err)
			}
			got := goldenJSONValue(t, encoded).(map[string]any)
			if row.Layout == "harmony_flat" {
				// 与原 Rust 宿主存储回归相同：扁平文档的剩余秒数依赖当前时钟，至少为 1。
				if saved.Tokens.ExpiresIn < 1 {
					t.Fatal("flat session lost its minimum remaining lifetime")
				}
				delete(got["tokens"].(map[string]any), "expires_in")
				delete(want["tokens"].(map[string]any), "expires_in")
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s layout=%d changed the shared document", row.Name, layout)
			}
		}
	}
}

func TestHostSessionStoreLockScopeAndReentry(t *testing.T) {
	for _, shared := range []bool{false, true} {
		backend, account, anonymous := hostStores(t, shared, NativeLayout)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := account.WithRefreshLock(ctx, func() error {
			for _, nested := range []*HostSessionStorage{account, anonymous} {
				if err := nested.WithRefreshLock(ctx, func() error { t.Error("nested store lock entered"); return nil }); err != Unavailable {
					t.Errorf("nested lock was not refused immediately: %v", err)
				}
			}
			return Conflict
		}); err != Conflict {
			t.Fatalf("body result lost: %v", err)
		}
		func() {
			defer func() {
				if recover() != "synthetic" {
					t.Error("test did not reach the lock body panic")
				}
			}()
			_ = anonymous.WithRefreshLock(ctx, func() error { panic("synthetic") })
		}()
		if err := anonymous.WithRefreshLock(ctx, func() error { return nil }); err != nil {
			t.Fatalf("previous error or panic poisoned the store: %v", err)
		}
		wantLocks := int32(0)
		if shared {
			wantLocks = 3
		}
		if backend.locks.Load() != wantLocks || len(backend.held) != 0 {
			t.Fatal("host lock count or lifetime changed")
		}
	}
}

func TestHostSessionStoreConcurrentRefreshAndCancelledWait(t *testing.T) {
	backend, account, _ := hostStores(t, true, NativeLayout)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	go func() {
		finished <- account.WithRefreshLock(ctx, func() error { close(entered); <-release; return nil })
	}()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("host lock did not start")
	}
	wait, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	if err := account.WithRefreshLock(wait, func() error { t.Error("cancelled wait entered"); return nil }); err != Cancelled {
		t.Fatalf("process mutex ignored cancellation: %v", err)
	}
	unblock()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	var inside atomic.Int32
	for range 32 {
		workers.Go(func() {
			if err := account.WithRefreshLock(ctx, func() error {
				if inside.Add(1) != 1 {
					t.Error("same-process refresh scopes overlapped")
				}
				inside.Add(-1)
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if backend.locks.Load() != 33 || len(backend.held) != 0 {
		t.Fatal("cancelled wait acquired a host lock or a lock was not released")
	}
}

type refusingHostStore struct {
	*hostSessionFiles
	oversize bool
}

func (b refusingHostStore) Read(item SessionStoreItem, capacity int) ([]byte, error) {
	if b.oversize {
		return bytes.Repeat([]byte{'x'}, capacity+1), nil
	}
	return []byte{0xff}, nil
}

func (b refusingHostStore) Write(SessionStoreItem, []byte) (WriteOutcome, error) {
	return AlreadyExists, nil
}

func (b refusingHostStore) Remove(item SessionStoreItem) error {
	_ = b.hostSessionFiles.Remove(item)
	if item == StoreAccount {
		return Storage
	}
	return nil
}

func TestHostSessionStoreRejectsBackendContractViolations(t *testing.T) {
	backend, _, _ := hostStores(t, true, NativeLayout)
	for _, oversize := range []bool{false, true} {
		store := NewHostSessionStorage(refusingHostStore{backend, oversize}, AccountSlot, NewHostStoreLocks())
		if _, err := store.Load(); err != Storage {
			t.Fatal("invalid host bytes accepted")
		}
		if _, err := store.LoadClipboardKeystore(); err != Storage {
			t.Fatal("invalid host keystore accepted")
		}
		if err := store.Save(syntheticSavedSession(t)); err != Storage {
			t.Fatal("already-exists result accepted for a session overwrite")
		}
		if err := store.SaveClipboardKeystore("v1.synthetic"); err != Storage {
			t.Fatal("already-exists result accepted for a keystore overwrite")
		}
		if err := store.SaveClipboardKeystore(strings.Repeat("x", maxKeystoreBytes+1)); err != Storage {
			t.Fatal("oversize keystore accepted")
		}
	}
	store := NewHostSessionStorage(refusingHostStore{backend, false}, AccountSlot, NewHostStoreLocks())
	if err := store.Clear(); err != Storage || !reflect.DeepEqual(backend.removes, []SessionStoreItem{StoreAccount, StoreClipboardKeystore}) {
		t.Fatal("first clear failure prevented the keystore cleanup")
	}
}
