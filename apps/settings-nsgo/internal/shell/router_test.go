package shell

import (
	"testing"

	"msime/settings-nsgo/internal/hostenv"
)

func TestResolve(t *testing.T) {
	// Every page exists but "nope", as the registry would answer.
	all := func(id string) bool { return id != "nope" }
	noAI := func(id string) bool { return id != "ai" && id != "nope" }
	route := func(raw string) hostenv.Route {
		r, err := hostenv.ParseRoute(raw)
		if err != nil {
			t.Fatalf("ParseRoute(%q): %v", raw, err)
		}
		return r
	}
	for _, tc := range []struct {
		name   string
		route  hostenv.Route
		mobile bool
		exists func(string) bool
		want   Target
	}{
		{"no route opens the default page", hostenv.Route{}, false, all, Target{Page: "input"}},
		{"settings alone", route("settings"), false, all, Target{Page: "input"}},
		{"a page", route("settings:handwriting"), false, all, Target{Page: "handwriting"}},
		{"desktop mcp is the AI page", route("settings:mcp"), false, all, Target{Page: "ai"}},
		{"desktop feedback is the about page", route("settings:feedback"), false, all, Target{Page: "about"}},
		{"desktop help is under about, feedback's host", route("settings:help"), false, all, Target{Page: "help", Parent: "about"}},
		{"a sub-page keeps its parent", route("settings:chat"), false, all, Target{Page: "chat", Parent: "ai"}},
		{"a sub-page without its parent stands alone", route("settings:chat"), false, noAI, Target{Page: "chat"}},
		{"an unknown page falls back", route("settings:nope"), false, all, Target{Page: "input", Fallback: true}},
		{"a page this host lacks falls back", route("settings:ai"), false, noAI, Target{Page: "input", Fallback: true}},
		{"a panel route opens settings", route("emoji"), false, all, Target{Page: "input"}},
		{"phones keep feedback", route("settings:feedback"), true, all, Target{Page: "feedback"}},
		{"phones keep mcp", route("settings:mcp"), true, all, Target{Page: "mcp"}},
		{"phones' help is under feedback", route("settings:help"), true, all, Target{Page: "help", Parent: "feedback"}},
		{"phones without a route show the list", hostenv.Route{}, true, all, Target{}},
		{"phones' unknown page shows the list", route("settings:nope"), true, all, Target{Fallback: true}},
		{"home belongs to the phone host", route("home"), true, all, Target{Host: "home"}},
		{"try-keyboard belongs to the phone host", route("try-keyboard"), true, all, Target{Host: "try-keyboard"}},
		{"desktop has no home", route("home"), false, all, Target{Page: "input"}},
	} {
		if got := Resolve(tc.route, tc.mobile, tc.exists); got != tc.want {
			t.Errorf("%s: Resolve(%q) = %+v, want %+v", tc.name, tc.route, got, tc.want)
		}
	}
}

func TestSidebarLeavesMergedPagesOut(t *testing.T) {
	all := func(string) bool { return true }
	var tools, support []string
	for _, g := range navGroups {
		switch g.id {
		case "tools":
			tools = sidebarPages(g, all)
		case "support":
			support = sidebarPages(g, all)
		}
	}
	if len(tools) != 3 || tools[2] != "plugins" {
		t.Errorf("tools = %v, want mcp left out", tools)
	}
	if len(support) != 2 || support[1] != "about" {
		t.Errorf("support = %v, want feedback left out", support)
	}
	if got := mobilePages(navGroups[3], all); len(got) != 4 {
		t.Errorf("phones list %v, want mcp too", got)
	}
}
