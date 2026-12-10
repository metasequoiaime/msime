// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"encoding/json"
	"testing"

	"msime/core/input"
	msimeengine "msime/engine-go"
)

type inputCapabilityFixture struct {
	inputEngineSession
}

func (inputCapabilityFixture) PendingQuery(kind msimeengine.OnlineKind) (json.RawMessage, error) {
	if kind == msimeengine.OnlineAI {
		return json.RawMessage(`{"generation":7}`), nil
	}
	return json.RawMessage(`null`), nil
}

func (inputCapabilityFixture) StartSettled() (msimeengine.SettledResult, error) {
	return msimeengine.SettledResult{Status: msimeengine.SettledPending, Token: 17}, nil
}

func (inputCapabilityFixture) Close() error { return nil }

func (inputCapabilityFixture) View() (msimeengine.InputView, error) {
	return msimeengine.InputView{}, nil
}

func TestWrappedInputSessionRetainsOnlineAndSettledCapabilities(t *testing.T) {
	registry := input.NewRegistry(func(host []byte) (input.Session, error) {
		return wrapInputSession(inputCapabilityFixture{}, host, nil), nil
	})
	t.Cleanup(func() {
		if err := registry.CloseAll(); err != nil {
			t.Error(err)
		}
	})
	id, err := registry.Open([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	query, err := registry.PendingQuery(id, msimeengine.OnlineAI)
	if err != nil || string(query) != `{"generation":7}` {
		t.Fatalf("pending query = %s, %v", query, err)
	}
	settled, err := registry.StartSettled(id)
	if err != nil || settled.Status != msimeengine.SettledPending || settled.Token != 17 {
		t.Fatalf("settled = %+v, %v", settled, err)
	}
}
