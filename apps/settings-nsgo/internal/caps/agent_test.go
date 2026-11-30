package caps_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func agentCore(platform string) *rusttest.Core {
	core := rusttest.New(rusttest.Options{Platform: platform})
	core.Handle(rust.Method{Name: caps.MethodClientAgent, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"}, func(params json.RawMessage) (any, error) {
		var req struct{ Platform, Version, Device, System, Edition string }
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, rusttest.Failf("account_invalid", nil)
		}
		return "MSIME/" + req.Platform + " (" + req.System + "; " + req.Device + "; " + req.Edition + ")", nil
	})
	return core
}

func TestTheDesktopAgentComesFromTheHost(t *testing.T) {
	core := agentCore(hostenv.PlatformMacOS)
	host := map[string]json.RawMessage{"os_version": json.RawMessage(`"15.1"`), "device_model": json.RawMessage(`"Mac14,2"`), "edition": json.RawMessage(`{"id":"wubi"}`)}
	agent := caps.ClientAgent(context.Background(), client(t, core), caps.Caps{Platform: hostenv.PlatformMacOS, Host: host})
	if agent != "MSIME/macos (macOS 15.1; Mac14,2; wubi)" {
		t.Errorf("agent %q", agent)
	}
	req := caps.AccountRequest(map[string]any{"operation": "status"}, "/account", agent)
	if req["directory"] != "/account" || req["client_agent"] != agent {
		t.Errorf("request %v", req)
	}
}

func TestPhonesAndCoresWithoutTheMethodSendNoAgent(t *testing.T) {
	core := agentCore(hostenv.PlatformAndroid)
	if agent := caps.ClientAgent(context.Background(), client(t, core), caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true}); agent != "" {
		t.Errorf("a phone assembled %q", agent)
	}
	if n := len(core.CallsTo(caps.MethodClientAgent)); n != 0 {
		t.Errorf("%d client_agent calls on a phone", n)
	}
	bare := rusttest.New(rusttest.Options{Platform: hostenv.PlatformLinux})
	if agent := caps.ClientAgent(context.Background(), client(t, bare), caps.Caps{Platform: hostenv.PlatformLinux}); agent != "" {
		t.Errorf("a core without client_agent gave %q", agent)
	}
	// Without a directory the request names neither, which a phone's core answers by its injected session store; an agent never goes alone.
	req := caps.AccountRequest(map[string]any{"operation": "status"}, "", "MSIME/test")
	if _, has := req["directory"]; has {
		t.Errorf("request %v", req)
	}
	if _, has := req["client_agent"]; has {
		t.Errorf("request %v", req)
	}
	if req := caps.AccountRequest(nil, "/account", ""); req["client_agent"] != nil {
		t.Errorf("an empty agent was sent: %v", req)
	}
}
