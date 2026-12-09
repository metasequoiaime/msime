//go:build android

package svc

import (
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestAndroidInitAcceptsAndroidPlatform(t *testing.T) {
	value, err := json.Marshal(map[string]string{"platform": "android"})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := wire.ParseEnvelope(Init(value))
	if err != nil {
		t.Fatal(err)
	}
	if !envelope.OK {
		t.Fatalf("Android platform was rejected: %s", envelope.Value)
	}
}
