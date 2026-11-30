package dictionary_test

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// fakeSync is dictionary.sync: a drive this device has joined, with one device waiting for approval.
type fakeSync struct {
	mu      sync.Mutex
	actions []map[string]any
	params  []map[string]any
	refuse  map[string]string
	held    int
	applied int
}

func (s *fakeSync) calls(operation string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []map[string]any
	for _, a := range s.actions {
		if a["operation"] == operation {
			out = append(out, a)
		}
	}
	return out
}

func (s *fakeSync) status() map[string]any {
	return map[string]any{"device_id": "0123456789abcdef0123456789abcdef", "code": "1234 5678 9012 3456", "approved": true, "joined": true,
		"words": 42, "pending_upload": 1, "pending_apply": 0, "held_deletions": s.held, "clock_skew": false,
		"last_success_ms": 1_763_000_000_000, "last_error": nil, "budget_wait_until": nil}
}

func (s *fakeSync) devices() map[string]any {
	return map[string]any{"enabled": true, "status": "ready", "device_id": "0123456789abcdef0123456789abcdef", "code": "1234 5678 9012 3456",
		"devices": []map[string]any{
			{"device_id": "0123456789abcdef0123456789abcdef", "name": "MacBook", "created_at": "2026-11-01T08:00:00Z", "approved": true, "current": true, "code": "1234"},
			{"device_id": "fedcba9876543210fedcba9876543210", "name": "", "created_at": "2026-11-02T08:00:00Z", "approved": false, "current": false, "code": "9999 0000"},
		}}
}

func (s *fakeSync) handle(params json.RawMessage) (any, error) {
	var req map[string]any
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, rusttest.Failf("invalid_dictionary_sync", nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	action, _ := req["action"].(map[string]any)
	s.actions = append(s.actions, action)
	s.params = append(s.params, req)
	op, _ := action["operation"].(string)
	if code := s.refuse[op]; code != "" {
		return nil, rusttest.Failf(code, nil)
	}
	switch op {
	case "run":
		if action["confirm_deletions"] == true || action["restore_deletions"] == true {
			s.held = 0
		}
		return map[string]any{"network": true, "next_check_ms": 60_000, "status": s.status(),
			"report": map[string]any{"captured": 0, "received_events": 0, "applied": s.applied, "deferred": false, "published_ops": 0, "pending_key": false, "compacted": false, "rejoined": false}}, nil
	case "status":
		return s.status(), nil
	case "devices", "approve", "reject":
		return s.devices(), nil
	case "probe":
		return map[string]any{}, nil
	}
	return nil, rusttest.Failf("dictionary_sync_unavailable", nil)
}

var syncMethod = rust.Method{Name: "dictionary.sync", Shape: "multi", Job: rust.JobAllowed,
	Args: []rust.Arg{{Name: "host_options", Enc: rust.EncText}, {Name: "account_directory", Enc: rust.EncText}, {Name: "action", Enc: rust.EncJSON}}}

func startSync(t *testing.T, configured bool, s *fakeSync) *fixture {
	t.Helper()
	doc := map[string]any{}
	if configured {
		doc["dictionary_sync_webdav"] = map[string]any{"url": "https://dav.jianguoyun.com/dav/", "username": "me@example.com", "password": "app-password"}
	}
	f := start(t, setup{platform: hostenv.PlatformMacOS, account: accountDir, doc: doc, core: func(c *rusttest.Core) { c.Handle(syncMethod, s.handle) }})
	f.settle()
	f.app.Press("tab-manage")
	return f
}

func (s *fakeSync) waitCalls(f *fixture, operation string, n int) []map[string]any {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(20 * time.Millisecond)
		return len(s.calls(operation)) >= n
	})
	return s.calls(operation)
}

func TestAConfiguredSyncRunsOnOpeningAndShowsItsState(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{}}
	f := startSync(t, true, s)
	runs := s.waitCalls(f, "run", 1)
	if runs[0]["trigger"] != "opened" {
		t.Errorf("first run = %v, want opened", runs[0])
	}
	s.mu.Lock()
	first := s.params[0]
	s.mu.Unlock()
	if first["account_directory"] != accountDir || first["host_options"] != hostOptions {
		t.Errorf("params = %v", first)
	}
	f.waitText("sync-counts", "共享词库有 42 个词条；待发送 1 项，待写入本机 0 项。")
	f.waitText("sync-last", "上次同步：")
	// The device list comes once a registered device opens the page; the unnamed one waits for approval.
	f.waitText("devices-waiting", "有 1 台设备请求同步词库")
	f.app.Find("text:未命名设备")
	f.app.Find("text:MacBook（本机）")
	f.app.Press("device-fedcba9876543210fedcba9876543210-approve")
	approvals := s.waitCalls(f, "approve", 1)
	if approvals[0]["device_id"] != "fedcba9876543210fedcba9876543210" {
		t.Errorf("approve = %v", approvals[0])
	}
	f.app.Press("sync-now")
	runs = s.waitCalls(f, "run", 2)
	if runs[len(runs)-1]["trigger"] != "manual" {
		t.Errorf("立即同步 ran %v", runs[len(runs)-1])
	}
	f.waitText("sync-notice", "已同步。")
}

func TestASyncAfterAnEditRecordsTheLocalChange(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{}}
	f := startSync(t, true, s)
	s.waitCalls(f, "run", 1)
	f.app.Press("tab-lookup")
	f.app.Press("add-entry")
	f.app.Type("entry-key", "dz")
	f.app.Type("entry-value", "地址")
	f.app.Press("entry-save")
	f.waitCalls("edit", 1)
	runs := s.waitCalls(f, "run", 2)
	if runs[1]["trigger"] != "local_change" {
		t.Errorf("run after the edit = %v, want local_change", runs[1])
	}
}

func TestHeldDeletionsWaitForTheUsersChoice(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{}, held: 3}
	f := startSync(t, true, s)
	f.app.WaitUntil(5*time.Second, func() bool { f.app.Advance(20 * time.Millisecond); return f.app.Exists("sync-held") })
	f.app.Find(`text:本机比上次同步时少了 3 个词条，这些删除还没有发到网盘。如果是你自己删的，选「同步删除」，其他设备上也会删掉；如果是本机词库被重置或损坏了，选「从网盘恢复」把它们写回本机。`)
	f.app.Press("sync-confirm-deletions")
	f.app.Press("confirm-yes")
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(20 * time.Millisecond)
		for _, r := range s.calls("run") {
			if r["confirm_deletions"] == true && r["trigger"] == "manual" {
				return true
			}
		}
		return false
	})
	f.app.WaitForGone("sync-held", 5*time.Second)
}

func TestASyncFailureIsWorded(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{"run": "dictionary_sync_unauthorized"}}
	f := startSync(t, true, s)
	f.waitText("sync-error", "网盘拒绝了这个账号或应用密码。")
}

func TestTheDriveIsSavedOnlyAfterTheProbePasses(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{"probe": "dictionary_sync_unsupported"}}
	f := startSync(t, false, s)
	if f.app.Exists("sync-state") || f.app.Exists("devices") {
		t.Fatal("an unconfigured sync shows its state")
	}
	f.app.Type("sync-url-input", "http://dav.example.com/")
	f.waitText("sync-url-problem", "WebDAV 服务器必须使用 HTTPS")
	if f.app.Enabled("sync-save") {
		t.Error("保存 is enabled with an insecure address")
	}
	f.app.Clear("sync-url-input")
	f.app.Type("sync-url-input", "https://dav.example.com/dav/")
	f.app.Type("sync-username-input", "me:you")
	f.waitText("sync-username-problem", "网盘账号不能包含冒号。")
	f.app.Clear("sync-username-input")
	f.app.Type("sync-username-input", "me@example.com")
	f.app.Type("sync-password-input", "secret")
	f.app.Press("sync-save")
	f.waitText("sync-probe-state", "这个网盘不支持词库同步需要的文件操作")
	if f.prefs.Get("dictionary_sync_webdav") != nil {
		t.Fatal("a drive that failed the probe was saved")
	}
	s.mu.Lock()
	delete(s.refuse, "probe")
	s.mu.Unlock()
	f.app.Press("sync-save")
	f.app.WaitUntil(5*time.Second, func() bool {
		m, _ := f.prefs.Get("dictionary_sync_webdav").(map[string]any)
		return m["url"] == "https://dav.example.com/dav/" && m["username"] == "me@example.com" && m["password"] == "secret"
	})
	probes := s.calls("probe")
	if len(probes) < 2 || probes[len(probes)-1]["url"] != "https://dav.example.com/dav/" {
		t.Errorf("probes = %v", probes)
	}
	// Saved, the sync starts with the new drive.
	runs := s.waitCalls(f, "run", 1)
	if runs[0]["trigger"] != "opened" {
		t.Errorf("run = %v", runs[0])
	}
}

func TestStoppingTheSyncClearsTheSavedDrive(t *testing.T) {
	s := &fakeSync{refuse: map[string]string{}}
	f := startSync(t, true, s)
	s.waitCalls(f, "run", 1)
	f.app.Press("sync-stop")
	f.app.Press("confirm-yes")
	f.app.WaitUntil(5*time.Second, func() bool {
		m, _ := f.prefs.Get("dictionary_sync_webdav").(map[string]any)
		return m != nil && m["url"] == "" && m["password"] == ""
	})
	f.app.WaitForGone("sync-state", 5*time.Second)
}

func TestTheSyncIsOfferedOnlyWithAnAccountDirectory(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, core: func(c *rusttest.Core) { c.Handle(syncMethod, (&fakeSync{}).handle) }})
	f.settle()
	f.app.Press("tab-manage")
	if f.app.Exists("sync") {
		t.Error("the sync is offered without the account directory")
	}
	w := start(t, setup{platform: hostenv.PlatformWindows, account: accountDir, core: func(c *rusttest.Core) { c.Handle(syncMethod, (&fakeSync{}).handle) }})
	w.settle()
	w.app.Press("tab-manage")
	if w.app.Exists("sync") {
		t.Error("Windows offers the sync")
	}
}
