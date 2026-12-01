package webdav

import "testing"

func TestNewDictionaryStoreRejectsInvalidConfigurationWithoutNetwork(t *testing.T) {
	if _, err := NewDictionaryStore(nil, "https://dav.example.test", "user@example.test", "password"); err == nil {
		t.Fatal("missing network service accepted")
	}
	if _, err := NewDictionaryStore(nil, "relative", "user@example.test", "password"); err == nil {
		t.Fatal("invalid URL accepted")
	}
}
