package ipc

import (
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func testEndpoint(t testing.TB) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return `\\.\pipe\MsimeCorePipe-spike-` + hex.EncodeToString(b[:])
}

// otherIdentity is LocalSystem, which a test never runs as. The pipe's DACL still admits the current user, so the connection reaches the server's SID check.
func otherIdentity(t *testing.T) string {
	self, err := CurrentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if self == "S-1-5-18" {
		return "S-1-5-19"
	}
	return "S-1-5-18"
}

// FILE_FLAG_FIRST_PIPE_INSTANCE makes a second server on the same name fail instead of squatting beside the first.
func TestEchoPipeFirstInstance(t *testing.T) {
	endpoint := testEndpoint(t)
	l, err := Listen(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if second, err := Listen(endpoint); err == nil {
		second.Close()
		t.Fatal("a second Listen on the same pipe name succeeded")
	}
}
