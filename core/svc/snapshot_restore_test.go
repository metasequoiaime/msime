package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestSnapshotRestoreRejectsMalformedRequestBeforeNetwork(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotRestoreRegister(c, &Deps{})
	for _, params := range []string{
		`{"request":{},"path":"/synthetic/snapshot.ndjson"}`,
		`{"request":{"revision":-1,"expected_sha256":"bad","access_token":"bad"},"path":"/synthetic/snapshot.ndjson"}`,
		`{"request":{"revision":0,"expected_sha256":"` + repeatHex(64) + `","access_token":"` + repeatHex(64) + `"},"path":"relative"}`,
	} {
		raw, err := c.Call(context.Background(), "snapshot_restore", []byte(params))
		if err != nil || string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params=%s raw=%s err=%v", params, raw, err)
		}
	}
}

func repeatHex(length int) string {
	result := make([]byte, length)
	for i := range result {
		result[i] = 'a'
	}
	return string(result)
}
