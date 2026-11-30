package backup_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/backup"
	"msime/settings-nsgo/internal/pages/backup/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// hostShell is the phone shell as the app has it: native calls go to the embedding host over NSGo's host channel, here an nsgotest.Host.
type hostShell struct{ root *core.Scope }

func (s *hostShell) Can(c platform.Capability) bool {
	return c == platform.CanCallNative || c == platform.CanOpenLegacy
}
func (s *hostShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *hostShell) OpenLegacy(context.Context, string) error    { return nil }
func (s *hostShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (s *hostShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (s *hostShell) CallNative(ctx context.Context, name string, data any) (any, error) {
	type reply struct {
		v   any
		err error
	}
	ch := make(chan reply, 1)
	s.root.Post(func() {
		s.root.CallHostTimeout(name, data, 10*time.Second, func(v any, err error) { ch <- reply{v, err} })
	})
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// android is the Android host's LocalBackup side: its answers by call and operation, and what the page asked.
type android struct {
	mu      sync.Mutex
	answers map[string]any // "native.backup_export/export" -> answer; an error rejects the call, a held answer waits for its release
	calls   []string
	data    []map[string]any
}

func (a *android) handle(call *core.HostCall) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, _ := call.Data.(map[string]any)
	key := call.Name
	if op, ok := data["operation"].(string); ok {
		key += "/" + op
	}
	a.calls = append(a.calls, key)
	a.data = append(a.data, data)
	switch v := a.answers[key].(type) {
	case held:
		go func() {
			<-v.release
			call.Resolve(v.answer)
		}()
	case error:
		call.Reject(v)
	case nil:
		call.Resolve(map[string]any{})
	default:
		call.Resolve(v)
	}
}

// held is an answer the host gives only once release closes, as a slow storage access framework would.
type held struct {
	release chan struct{}
	answer  any
}

func (a *android) set(key string, v any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.answers[key] = v
}

func (a *android) asked() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

func (a *android) sent(key string) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := len(a.calls) - 1; i >= 0; i-- {
		if a.calls[i] == key {
			return a.data[i]
		}
	}
	return nil
}

const (
	authenticate = platform.NativeAuthenticate
	directory    = platform.NativeBackupExport + "/directory"
	choose       = platform.NativeBackupExport + "/choose_directory"
	forget       = platform.NativeBackupExport + "/clear_directory"
	export       = platform.NativeBackupExport + "/export"
	prepare      = platform.NativeBackupImport + "/prepare"
	restore      = platform.NativeBackupImport + "/restore"
	discard      = platform.NativeBackupImport + "/discard"
)

func start(t *testing.T, answers map[string]any) (*nsgotest.App, *android) {
	t.Helper()
	a := &android{answers: answers}
	h := core.NewHost()
	for _, name := range []string{platform.NativeAuthenticate, platform.NativeBackupExport, platform.NativeBackupImport} {
		h.Handle(name, a.handle)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sh := &hostShell{root: cx}
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Shell: sh,
			Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Shell: sh}})
		return ui.ScrollView{Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16)}, Children: []core.Node{backup.New(cx)}}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 1600))
	return app, a
}

func waitText(app *nsgotest.App, id, want string) {
	app.WaitUntil(5*time.Second, func() bool { return app.Exists(id) && strings.Contains(app.Find(id).Text, want) })
}

func granted() map[string]any { return map[string]any{"authenticated": true} }

func TestThePageWarnsAndShowsTheRememberedFolder(t *testing.T) {
	app, _ := start(t, map[string]any{directory: map[string]any{"saved": true, "name": "Backups", "available": true}})
	app.Find("text:备份文件里有你的输入记录，能看出你常打的字词和打字习惯。文件没有加密，请妥善保管，不要发给别人或传到公开的地方。")
	waitText(app, "directory-status", "已选择：Backups")
	app.Find("directory-clear")

	gone, _ := start(t, map[string]any{directory: map[string]any{"saved": true, "name": "Old", "available": false}})
	waitText(gone, "directory-status", "文件夹不可用，请重新选择")
}

func TestAnExportAuthenticatesFirstAndShowsLocalBackupsSentence(t *testing.T) {
	app, a := start(t, map[string]any{authenticate: granted(),
		export: map[string]any{"to_directory": false, "message": "已导出 3 条常用语……"}})
	waitText(app, "directory-status", "未设置时每次导出都选择文件")
	app.Press("export-button")
	app.WaitFor("backup-result-ok", 5*time.Second)
	app.Find("text:已导出 3 条常用语……")
	got := a.asked()
	if i, j := indexOf(got, authenticate), indexOf(got, export); i < 0 || j < i {
		t.Fatalf("calls %v", got)
	}
	if d := a.sent(authenticate); d["title"] != "验证身份" || d["reason"] != "导出备份包含输入记录" {
		t.Errorf("authenticate %v", d)
	}
	app.Press("backup-result-ok")
	app.WaitForGone("backup-result-ok", 5*time.Second)
	if !app.Enabled("export-button") {
		t.Error("the page stays busy")
	}
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func TestAFailedOrUnavailableAuthenticationExportsNothing(t *testing.T) {
	app, a := start(t, map[string]any{authenticate: map[string]any{"authenticated": false}})
	app.Press("export-button")
	waitText(app, "backup-problem", "未通过系统认证，没有导出备份")
	if indexOf(a.asked(), export) >= 0 {
		t.Error("exported without the authentication")
	}
	none, _ := start(t, map[string]any{authenticate: map[string]any{"authenticated": false, "unavailable": true}})
	none.Press("export-button")
	waitText(none, "backup-problem", "这台设备没有可用的系统认证")
}

func TestAFailedExportSaysWhereToLook(t *testing.T) {
	app, _ := start(t, map[string]any{authenticate: granted(), export: map[string]any{"to_directory": true}})
	app.Press("export-button")
	app.WaitFor("text:没有导出成功，请检查备份保存位置后重试。", 5*time.Second)
	picked, _ := start(t, map[string]any{authenticate: granted(), export: errors.New("io")})
	picked.Press("export-button")
	picked.WaitFor("text:没有导出成功，请稍后重试。", 5*time.Second)
	cancelled, a := start(t, map[string]any{authenticate: granted(), export: map[string]any{"cancelled": true}})
	cancelled.Press("export-button")
	cancelled.WaitUntil(5*time.Second, func() bool { return indexOf(a.asked(), export) >= 0 && cancelled.Enabled("export-button") })
	if cancelled.Exists("backup-result") {
		t.Error("a cancelled export shows a result")
	}
}

func TestTheFolderIsChosenAndForgotten(t *testing.T) {
	app, a := start(t, map[string]any{choose: map[string]any{"chosen": true, "name": "Documents"}})
	waitText(app, "directory-status", "未设置时每次导出都选择文件")
	if app.Exists("directory-clear") {
		t.Error("forgetting shows without a folder")
	}
	app.Press("directory-choose")
	waitText(app, "directory-status", "已选择：Documents")
	waitText(app, "backup-notice", "已设置备份保存位置")
	app.Press("directory-clear")
	waitText(app, "directory-status", "未设置时每次导出都选择文件")
	if indexOf(a.asked(), forget) < 0 {
		t.Error("the folder was not forgotten")
	}
	a.set(choose, map[string]any{"picker_unavailable": true})
	app.Press("directory-choose")
	waitText(app, "backup-problem", "系统文件夹选择器不可用")
	a.set(choose, errors.New("no grant"))
	app.Press("directory-choose")
	waitText(app, "backup-problem", "无法保存文件夹，请选择可读写的文件夹并允许长期访问")
	a.set(forget, errors.New("write"))
	a.set(choose, map[string]any{"chosen": true, "name": "D"})
	app.Press("directory-choose")
	waitText(app, "directory-status", "已选择：D")
	app.Press("directory-clear")
	waitText(app, "backup-problem", "设置失败，请重试")
}

func TestAFolderChosenWhileTheRememberedOneIsReadStays(t *testing.T) {
	release := make(chan struct{})
	app, a := start(t, map[string]any{directory: held{release: release, answer: map[string]any{"saved": false}},
		choose: map[string]any{"chosen": true, "name": "Documents"}})
	app.Press("directory-choose")
	waitText(app, "directory-status", "已选择：Documents")
	close(release)
	// The late answer resolves off the graph goroutine; give it time to arrive before checking that it changed nothing.
	time.Sleep(100 * time.Millisecond)
	app.Settle()
	if got := app.Find("directory-status").Text; !strings.Contains(got, "已选择：Documents") {
		t.Errorf("the folder line says %q after the earlier read answered", got)
	}
	if !app.Exists("directory-clear") {
		t.Error("forgetting the chosen folder is no longer offered")
	}
	if indexOf(a.asked(), directory) < 0 {
		t.Error("the remembered folder was never read")
	}
}

func ok(extra map[string]any) map[string]any {
	m := map[string]any{"prepared": true, "token": "t1", "compatibility": "ok", "app": "水杉输入法", "app_version": "3.2.0",
		"created_at": "2026-10-08T01:15:00Z", "phrases": 12, "words": 340, "learning": 0}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestARestoreAsksWithWhatTheFileHoldsAndRestoresIt(t *testing.T) {
	app, a := start(t, map[string]any{prepare: ok(nil), restore: map[string]any{"message": "已恢复。"}})
	app.Press("restore-button")
	app.WaitFor("restore-confirm-ok", 5*time.Second)
	app.Find("text:" + backup.Summary(locales.In("zh-Hans"), backup.Prepared{App: "水杉输入法", AppVersion: "3.2.0", CreatedAt: "2026-10-08T01:15:00Z",
		Phrases: 12, Words: 340}, time.Local))
	app.Press("restore-confirm-ok")
	app.WaitFor("text:已恢复。", 5*time.Second)
	if d := a.sent(restore); d["token"] != "t1" {
		t.Errorf("restore %v", d)
	}
	if indexOf(a.asked(), discard) >= 0 {
		t.Error("a restored file was discarded")
	}
}

func TestCancellingTheRestoreDiscardsTheCopy(t *testing.T) {
	app, a := start(t, map[string]any{prepare: ok(nil)})
	app.Press("restore-button")
	app.WaitFor("restore-confirm-cancel", 5*time.Second)
	app.Press("restore-confirm-cancel")
	app.WaitUntil(5*time.Second, func() bool { return indexOf(a.asked(), discard) >= 0 })
	if d := a.sent(discard); d["token"] != "t1" {
		t.Errorf("discard %v", d)
	}
	if indexOf(a.asked(), restore) >= 0 {
		t.Error("restored after a cancel")
	}
}

func TestAFileThatCannotBeRestoredSaysWhy(t *testing.T) {
	for answer, want := range map[string]string{
		"not_a_backup": "这不是水杉输入法导出的备份文件。",
		"newer_format": "这份备份来自更新的版本，请先把应用更新到最新版再恢复。",
		"damaged":      "这份备份文件已损坏或不完整，没有恢复，本机没有任何改动。请换一份备份，或重新导出后再试。",
	} {
		app, _ := start(t, map[string]any{prepare: ok(map[string]any{"compatibility": answer})})
		app.Press("restore-button")
		app.WaitFor("text:"+want, 5*time.Second)
		if app.Exists("restore-confirm") {
			t.Errorf("%s reaches the confirmation", answer)
		}
	}
	app, _ := start(t, map[string]any{prepare: map[string]any{"prepared": false}})
	app.Press("restore-button")
	app.WaitFor("text:读不出这份文件，请确认选的是导出的备份 .zip 文件。", 5*time.Second)
	failed, _ := start(t, map[string]any{prepare: ok(nil), restore: map[string]any{}})
	failed.Press("restore-button")
	failed.WaitFor("restore-confirm-ok", 5*time.Second)
	failed.Press("restore-confirm-ok")
	failed.WaitFor("text:没有恢复成功，请重试。", 5*time.Second)
}

func TestTheSummaryLeavesOutWhatTheManifestLacks(t *testing.T) {
	m := locales.In("zh-Hans")
	utc8 := time.FixedZone("UTC+8", 8*3600)
	full := backup.Summary(m, backup.Prepared{App: "水杉输入法", AppVersion: "3.2.0", CreatedAt: "2026-10-08T01:15:00Z", Phrases: 1, Words: 2, Learning: 3}, utc8)
	if want := "这份备份来自水杉输入法 3.2.0，导出于 2026-10-08 09:15，有 1 条常用语、2 个词、3 条输入记录和全部设置。\n\n恢复后设置按备份改写；皮肤、常用语、词和输入记录合并进来，本机已有的不会删除。"; full != want {
		t.Errorf("summary %q", full)
	}
	bare := backup.Summary(m, backup.Prepared{CreatedAt: "yesterday"}, utc8)
	if !strings.HasPrefix(bare, "这份备份有 0 条常用语、0 个词和全部设置。") {
		t.Errorf("a bare manifest reads %q", bare)
	}
}
