package account

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// SessionStoreItem 的值与 msime_client_session_item 保持一致。
type SessionStoreItem uint32

const (
	StoreAccount SessionStoreItem = 1 + iota
	StoreClipboardKeystore
	StoreAnonymous
	StoreAnonymousIdentity
)

func (item SessionStoreItem) Capacity() int {
	if item == StoreClipboardKeystore {
		return maxKeystoreBytes
	}
	return maxSessionBytes
}

type WriteOutcome uint8

const (
	Written WriteOutcome = iota
	AlreadyExists
)

// SessionStoreBackend 只负责原子字节读写与宿主锁；AnonymousIdentity 的写入必须是不存在才发布。
type SessionStoreBackend interface {
	Read(SessionStoreItem, int) ([]byte, error)
	Write(SessionStoreItem, []byte) (WriteOutcome, error)
	Remove(SessionStoreItem) error
	Lock(SessionStoreItem, time.Duration) (uint64, error)
	Unlock(SessionStoreItem, uint64)
	SharedAcrossProcesses() bool
	Layout() SessionFileLayout
}

type HostSessionSlot uint8

const (
	AccountSlot HostSessionSlot = iota
	AnonymousSlot
)

func (slot HostSessionSlot) item() SessionStoreItem {
	if slot == AnonymousSlot {
		return StoreAnonymous
	}
	return StoreAccount
}

// HostSessionStorage 的同一 store 两个槽必须共用一个 HostStoreLocks。
type HostSessionStorage struct {
	backend SessionStoreBackend
	slot    HostSessionSlot
	guard   *HostStoreLocks
}

func NewHostSessionStorage(backend SessionStoreBackend, slot HostSessionSlot, guard *HostStoreLocks) *HostSessionStorage {
	return &HostSessionStorage{backend: backend, slot: slot, guard: guard}
}

func (s *HostSessionStorage) Load() (*SavedSession, error) {
	item := s.slot.item()
	data, err := s.backend.Read(item, item.Capacity())
	if err != nil || data == nil {
		return nil, err
	}
	if len(data) > item.Capacity() {
		return nil, Storage
	}
	return decodeCurrentSession(data)
}

func (s *HostSessionStorage) Save(saved SavedSession) error {
	item := s.slot.item()
	data, err := encodeSession(s.backend.Layout(), saved)
	if err != nil || len(data) > item.Capacity() {
		return Storage
	}
	return s.write(item, data)
}

func (s *HostSessionStorage) write(item SessionStoreItem, data []byte) error {
	outcome, err := s.backend.Write(item, data)
	if err != nil {
		return err
	}
	if outcome != Written {
		return Storage
	}
	return nil
}

func (s *HostSessionStorage) Clear() error {
	session := s.backend.Remove(s.slot.item())
	if s.slot == AccountSlot {
		keystore := s.backend.Remove(StoreClipboardKeystore)
		if session == nil {
			return keystore
		}
	}
	return session
}

func (s *HostSessionStorage) LoadClipboardKeystore() (*string, error) {
	if s.slot != AccountSlot {
		return nil, Storage
	}
	data, err := s.backend.Read(StoreClipboardKeystore, StoreClipboardKeystore.Capacity())
	if err != nil || data == nil {
		return nil, err
	}
	if len(data) > StoreClipboardKeystore.Capacity() || !utf8.Valid(data) {
		return nil, Storage
	}
	value := strings.TrimRight(string(data), "\r\n")
	return &value, nil
}

func (s *HostSessionStorage) SaveClipboardKeystore(value string) error {
	if s.slot != AccountSlot || value == "" || len(value) > StoreClipboardKeystore.Capacity() {
		return Storage
	}
	return s.write(StoreClipboardKeystore, []byte(value))
}

func (s *HostSessionStorage) SharedAcrossProcesses() bool { return s.backend.SharedAcrossProcesses() }

func (s *HostSessionStorage) WithRefreshLock(ctx context.Context, body func() error) error {
	return s.guard.withRefreshLock(ctx, s.backend, s.slot, body)
}
