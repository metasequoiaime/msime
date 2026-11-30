//go:build bridge && engine && linux && !android

package difftest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRustVsGoLinuxDataDir(t *testing.T) {
	methods := []string{"linux.data_directory_status", "linux.data_directory_move"}
	sessions := RequireSessions(t, methods...)
	library := os.Getenv("MSIME_ENGINE_LIB")
	if library == "" || !filepath.IsAbs(library) {
		t.Fatal("MSIME_ENGINE_LIB must name the absolute real engine library")
	}
	// 既有录制显式使用每侧 HOME 内的空 PATH；完整重放，不摘取或跳过同会话的其它方法。
	for _, session := range sessions {
		if session.Env["PATH"] != "{{home}}/empty" {
			t.Fatalf("review command isolation before replaying %s", session.Name)
		}
	}
	rust := rustBridge(t)
	bridge := buildCoreBridge(t, rust)
	bridge.Env = append(bridge.Env, "MSIME_ENGINE_LIB="+library)
	routed := GoRouted(bridge, methods...)
	GoRouteReplay(t, rust, routed, sessions)
	// 有效迁移只调用私有 PATH 中的合成命令；既不探测也不重启机器上的输入法。
	for _, restarted := range []bool{true, false} {
		t.Run(fmt.Sprintf("valid-move-restart-%t", restarted), func(t *testing.T) { GoRouteReplay(t, rust, routed, []*Session{linuxDataDirDiffSession(restarted)}) })
	}
}

func linuxDataDirDiffSession(restarted bool) *Session {
	text := func(value string) *string { return &value }
	root, target := "{{home}}/config/msime-client", "{{home}}/target"
	session := &Session{Name: fmt.Sprintf("linux-datadir-synthetic-%t", restarted), Platform: "linux", Env: map[string]string{"HOME": "{{home}}", "XDG_CONFIG_HOME": "{{home}}/config", "MSIME_CLIENT_HOST_OPTIONS": root + "/runtime-options.json", "PATH": "{{home}}/bin"}}
	for _, directory := range []string{"{{home}}/bin", root + "/user", target} {
		session.Seeds = append(session.Seeds, Seed{Path: directory, Mode: "0700", Dir: true})
	}
	exit := 1
	if restarted {
		exit = 0
	}
	for _, file := range []struct{ path, mode, contents string }{
		{root + "/preferences.json", "0640", "synthetic-preferences"},
		{root + "/user/msime_user.db", "0600", "synthetic-dictionary"},
		{root + "/ai-provider.json", "0600", "synthetic-credential"},
		{root + "/runtime-options.json", "0640", fmt.Sprintf(`{"preferences_directory":%q,"user_data":%q,"dictionaries":[{"path":%q}],"resources":"{{home}}/resources","outside":"/synthetic/outside","redundant":%q,"parent":%q,"boundary":%q}`, root, root+"/user", root+"/user/msime_user.db", root+"/nested//./file", root+"/nested/../file", root+"-other")},
		{"{{home}}/bin/fcitx5-remote", "0700", "#!/bin/sh\n[ \"$1\" = '--check' ] || exit 99\nexit 1\n"},
		{"{{home}}/bin/ibus", "0700", fmt.Sprintf("#!/bin/sh\n[ \"$1\" = 'restart' ] && [ \"$#\" = 1 ] || exit 99\nprintf 'synthetic-restart\\n' >> \"$HOME/restart.log\"\nexit %d\n", exit)},
		{"{{home}}/bin/gdbus", "0700", "#!/bin/sh\nexit 99\n"},
	} {
		session.Seeds = append(session.Seeds, Seed{Path: file.path, Mode: file.mode, Text: text(file.contents)})
	}
	status := func(path string, isDefault bool) []byte {
		return Encode(map[string]any{"ok": true, "value": map[string]any{"path": path, "isDefault": isDefault}})
	}
	move := func(path string, isDefault bool) []byte {
		return Encode(map[string]any{"ok": true, "value": map[string]any{"ok": true, "value": map[string]any{"path": path, "isDefault": isDefault, "retainedOldData": false, "inputMethodRestarted": restarted}}})
	}
	session.Steps = []Step{
		{Step: 1, Method: "linux.data_directory_status", Params: []byte(`null`), Envelope: status(root, true)},
		{Step: 2, Method: "job.start", Params: Encode(map[string]any{"method": "linux.data_directory_move", "params": map[string]any{"target": target}}), Envelope: []byte(`{"ok":true,"value":{"cancellable":false,"job":"{{job:1}}"}}`)},
		{Step: 3, Method: "job.result", Params: []byte(`{"job":"{{job@2}}"}`), Envelope: move(target, false)},
		{Step: 4, Method: "linux.data_directory_status", Params: []byte(`{}`), Envelope: status(target, false)},
		{Step: 5, Method: "job.start", Params: Encode(map[string]any{"method": "linux.data_directory_move", "params": map[string]any{"target": root}}), Envelope: []byte(`{"ok":true,"value":{"cancellable":false,"job":"{{job:2}}"}}`)},
		{Step: 6, Method: "job.result", Params: []byte(`{"job":"{{job@5}}"}`), Envelope: move(root, true)},
		{Step: 7, Method: "linux.data_directory_status", Params: []byte(`null`), Envelope: status(root, true)},
	}
	return session
}
