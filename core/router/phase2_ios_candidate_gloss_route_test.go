//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type iosCandidateGlossProcessor struct{}

func (iosCandidateGlossProcessor) ProcessCandidateGloss([]byte, string) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"generation":7}}`), nil
}

func TestIOSCandidateGlossRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{CandidateGlossProcessor: iosCandidateGlossProcessor{}})
	method, ok := methodCore.Lookup("candidate_gloss_request")
	if !ok {
		t.Fatal("candidate_gloss_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"generation":7,"candidates":[]},"resources":"/synthetic/resources"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{CandidateGlossProcessor: iosCandidateGlossProcessor{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("candidate_gloss_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("candidate_gloss_request"))
	}
	raw, err := selected.Call(context.Background(), "candidate_gloss_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":7}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "candidate_gloss_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{CandidateGlossProcessor: iosCandidateGlossProcessor{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("candidate_gloss_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("candidate_gloss_request"))
	}
	raw, err = rolled.Call(context.Background(), "candidate_gloss_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
