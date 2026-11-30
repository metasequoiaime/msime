package account

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestClientAgentSharedContract(t *testing.T) {
	data, err := os.ReadFile("../../shared/contracts/client-agent/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Cases []struct {
			Platform, Version, Edition string
			Device, System             *string
			Agent, Error               *string
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.Cases) < 20 {
		t.Fatalf("incomplete contract: %d", len(contract.Cases))
	}
	value := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, c := range contract.Cases {
		t.Run(c.Platform+"/"+c.Version+"/"+value(c.Device), func(t *testing.T) {
			agent, err := ClientAgent(c.Platform, c.Version, value(c.Device), value(c.System), c.Edition)
			switch {
			case c.Agent != nil && c.Error == nil:
				if err != nil || agent != *c.Agent || !ValidClientAgent(agent) {
					t.Fatalf("got %q, %v; want %q", agent, err, *c.Agent)
				}
			case c.Agent == nil && c.Error != nil:
				if err != Invalid || Invalid.Code() != *c.Error {
					t.Fatalf("got %q, %v; want %q", agent, err, *c.Error)
				}
			default:
				t.Fatal("contract needs exactly one outcome")
			}
		})
	}
}

func TestClientAgentValidation(t *testing.T) {
	for _, agent := range []string{"msime-ios/1", "msime-linux/1 ()", "msime-windows/1 (anything; edition=other)", "msime-macos/" + strings.Repeat("a", 32), "msime-ios/1 (" + strings.Repeat("a", 242) + ")"} {
		if !ValidClientAgent(agent) {
			t.Errorf("rejected %q", agent)
		}
	}
	for _, agent := range []string{DefaultUserAgent, "msime-web/1", "msime-IOS/1", "msime-ios/", "msime-ios/1 ", "msime-ios/1 () ", "msime-ios/1 ((a))", "msime-ios/1 (a) (b)", "msime-ios/1 (中文)", "msime-ios/1 (a\n)", "msime-ios/" + strings.Repeat("1", 33), "msime-ios/1 (" + strings.Repeat("a", 243) + ")"} {
		if ValidClientAgent(agent) {
			t.Errorf("accepted %q", agent)
		}
	}
	long := strings.Repeat("x", 200)
	agent, err := ClientAgent("harmony", strings.Repeat("9", 40), long, long, long)
	if err != nil || len(agent) > 256 || !ValidClientAgent(agent) {
		t.Fatalf("longest parts: %q, %v", agent, err)
	}
}
