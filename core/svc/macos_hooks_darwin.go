//go:build darwin

package svc

import (
	"context"
	"io"
	"os"
	"sync"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/router"
	"msime/core/wire"
)

// This file is the macos_hooks area: the parts of crates/settings-host that wrap other methods on macOS so the running input method hears of a change at once.
//
//   - typing_statistics 的后置钩子（macos_typing_statistics.rs:1-99）：set_enabled 成功后向对应版本的输入法发送统计开关通知。它的范围是 router.GoRouted；回退到 libmsime_settings_host 时由该库自己的钩子负责，Go 钩子只处理 Go 核心回答的调用。
//   - dictionary.sync (macos_quiesce.rs:1-45), which answers exactly what the Rust method of the same name answers, by calling it through Deps.Rust, and wakes the input method once the quiesce lease is live. The Rust override announced from inside the call, right after QuiescedHosts wrote the lease; the Go core cannot be called back from inside the Rust call, so it reads <user_data>/.msime-dictionary-quiesce the way the input method does (quiesce.Live) every macos.WakePollInterval while the call runs and posts once, up to that interval after Rust would have. The notification only shortens the input method's own timer, which reads the same lease.
//
// dictionary.settings 不再是这里的一部分：它已由 Go 的 dictionary_settings 直接实现，并在自己写下租约时立刻唤醒输入法（dictionary_settings_announce）。
//
// Only a process that runs from an application bundle posts anything (is_bundle_executable, macos_typing_statistics.rs:38-58): the notifications reach the input method the user has installed, so test binaries and msime-core-bridge never post. The Rust wake had no such check, since Edition::of_macos_bundle is full outside a bundle (crates/host-macos/src/lib.rs:276-295), so a Rust test process posted full's name; the Go area does not. Both notifications name the edition init named, else the one the bundle declares, as the typing statistics hook does (notify_input_method, macos_typing_statistics.rs:27-35); the Rust wake used the bundle's alone, which in the NSGo settings app, whose bundle declares none, is full.

func init() {
	addArea("macos_hooks", macosHooksRegister)
	addPostHooks("macos_hooks", macosHooksPostHooks)
}

// macosHooksStatisticsMethod is the export the hook follows (macos_typing_statistics.rs:13-14).
const macosHooksStatisticsMethod = "typing_statistics"

const (
	// macosHooksMaxPathBytes is the longest host_options path the Rust methods accept (dictionary.rs:21-22).
	macosHooksMaxPathBytes = 16 * 1024
	// macosHooksMaxHostOptionsBytes is the largest HostOptions document the Rust methods read (dictionary.rs:24-25).
	macosHooksMaxHostOptionsBytes = 2 << 20
)

// macosHooksInBundle is whether this process runs from an application bundle, decided once as register decides it (macos_typing_statistics.rs:93-99).
var macosHooksInBundle = sync.OnceValue(macos.RunningFromAppBundle)

// macosHooksHost is how the area reaches the Rust core and the input method; tests replace every member.
type macosHooksHost struct {
	// rust calls the Rust core directly; nil before RouterOptions set it.
	rust func() router.Caller
	// syncGo runs the shared Go dictionary sync boundary. It is set for real hosts and nil only in tests that exercise the legacy forwarding seam.
	syncGo func(*Request) []byte
	// params is what settings_host.init recorded.
	params func() (HostParams, bool)
	// bundleEdition is the edition this process's bundle declares.
	bundleEdition func() (*edition.Edition, error)
	// postStatistics and postWake post the notifications; nil in a process that must not reach the input method.
	postStatistics func(name string, enabled bool)
	postWake       func(name string)
	// watch reads the quiesce lease.
	watch macos.LeaseWatch
}

// macosHooksNewHost is the host of a real process: it posts only from an application bundle.
func macosHooksNewHost(d *Deps) *macosHooksHost {
	h := &macosHooksHost{
		rust:          func() router.Caller { return d.Rust },
		syncGo:        func(r *Request) []byte { return macosHooksDictionarySyncGo(r, d) },
		params:        d.HostParams,
		bundleEdition: edition.OfMacosBundle,
	}
	if macosHooksInBundle() {
		h.postStatistics = macos.PostTypingStatisticsEnabled
		h.postWake = macos.PostDictionaryMaintenance
	}
	return h
}

func macosHooksDictionarySyncGo(r *Request, d *Deps) []byte {
	object, ok := macosHooksParamsObject(r.Params)
	if !ok {
		return Err("invalid_dictionary_sync", nil)
	}
	path, ok := object["host_options"].(string)
	if !ok {
		return Err("invalid_dictionary_sync", nil)
	}
	document, ok := ReadHostOptions(path)
	if !ok {
		return Err("storage", nil)
	}
	object["host_options"] = document
	params, err := sjson.Marshal(object)
	if err != nil {
		return Err("invalid_dictionary_sync", nil)
	}
	return dictionarySyncBoundary(&Request{Ctx: r.Ctx, Method: "dictionary_sync", Params: params, Job: r.Job}, d)
}

// macosHooksRegister registers dictionary.sync, described as the Rust override describes it (macos_quiesce.rs:24-45, with DICTIONARY_SYNC_ARGS of dictionary.rs:247-258).
func macosHooksRegister(c *wire.Core, d *Deps) {
	macosHooksNewHost(d).handle(c)
}

func (h *macosHooksHost) handle(c *wire.Core) {
	Handle(c, Spec{Name: "dictionary.sync", Flags: FlagJobAllowed, Shape: wire.ShapeMulti, Args: []wire.Arg{
		{Name: "host_options", Enc: wire.EncText},
		{Name: "account_directory", Enc: wire.EncText},
		{Name: "action", Enc: wire.EncJSON},
	}}, h.sync)
}

// macosHooksPostHooks declares the typing_statistics hook.
func macosHooksPostHooks(d *Deps) []router.Hook {
	h := macosHooksNewHost(d)
	return []router.Hook{{Method: macosHooksStatisticsMethod, Scope: router.GoRouted, Fn: h.afterTypingStatistics}}
}

// edition is the edition the notifications name: the one init named, else the bundle's; nil when neither is known (macos_typing_statistics.rs:27-35).
func (h *macosHooksHost) edition() *edition.Edition {
	if p, ok := h.params(); ok && p.Edition != nil {
		return p.Edition
	}
	if ed, err := h.bundleEdition(); err == nil && ed != nil {
		return ed
	}
	return nil
}

// macosHooksStatisticsParams and macosHooksStatisticsAction are macos_typing_statistics.rs's Params and Action (:60-71): unknown members are ignored.
type macosHooksStatisticsParams struct {
	_      Serde                      `serde:"Params"`
	Action macosHooksStatisticsAction `serde:"action"`
}

type macosHooksStatisticsAction struct {
	_         Serde  `serde:"Action"`
	Operation string `serde:"operation"`
	Enabled   *bool  `serde:"enabled"`
}

// macosHooksSwitched is the switch a call set, when it was a set_enabled with an enabled member the export answered ok (switched, macos_typing_statistics.rs:73-84).
func macosHooksSwitched(params, envelope []byte) (bool, bool) {
	var p macosHooksStatisticsParams
	if Parse(params, &p) != nil || p.Action.Operation != "set_enabled" {
		return false, false
	}
	answer, err := ParseValue(envelope)
	if err != nil {
		return false, false
	}
	object, ok := answer.(map[string]any)
	if !ok || object["ok"] != true {
		return false, false
	}
	if p.Action.Enabled == nil {
		return false, false
	}
	return *p.Action.Enabled, true
}

// afterTypingStatistics posts the switch a successful set_enabled made and passes the envelope on unchanged (after_typing_statistics, macos_typing_statistics.rs:86-91).
func (h *macosHooksHost) afterTypingStatistics(_ context.Context, _ string, params, envelope []byte) []byte {
	enabled, ok := macosHooksSwitched(params, envelope)
	if !ok || h.postStatistics == nil {
		return envelope
	}
	if ed := h.edition(); ed != nil {
		h.postStatistics(macos.EditionNotificationName(macos.TypingStatisticsNotification, ed), enabled)
	}
	return envelope
}

// wake posts the dictionary maintenance notification for the edition (quiesce_input_sessions, crates/host-macos/src/lib.rs:272-296); nothing when it is not known.
func (h *macosHooksHost) wake() {
	if ed := h.edition(); ed != nil {
		h.postWake(macos.EditionNotificationName(macos.DictionaryMaintenanceNotification, ed))
	}
}

// sync is dictionary.sync: the Rust method's answer, with the input method woken once while a sync the user waits for holds the lease: a manual or opened run, a device removal, a reset or a restart (the interactive actions of dictionary_webdav.rs:440-450).
func (h *macosHooksHost) sync(r *Request) []byte {
	userData := ""
	if object, ok := macosHooksParamsObject(r.Params); ok {
		if action, ok := object["action"].(map[string]any); ok {
			interactive := false
			switch action["operation"] {
			case "run":
				interactive = action["trigger"] == "manual" || action["trigger"] == "opened"
			case "remove", "reset", "restart":
				interactive = true
			}
			if interactive {
				userData = macosHooksUserData(object)
			}
		}
	}
	return h.forward(r, userData)
}

// forward calls the Rust method of the same name with the same params and answers what it answers; while it runs, the lease below userData, when there is one to watch and this process may post, is read and the input method woken once it is live.
func (h *macosHooksHost) forward(r *Request, userData string) []byte {
	var watching sync.WaitGroup
	ctx, stop := context.WithCancel(r.Ctx)
	if userData != "" && h.postWake != nil {
		watching.Add(1)
		go func() {
			defer watching.Done()
			h.watch.WatchQuiesceLease(ctx, userData, h.wake)
		}()
	}
	var envelope []byte
	var err error
	if h.syncGo != nil {
		envelope = h.syncGo(r)
	} else if rust := h.rust(); rust != nil {
		envelope, err = rust.Call(r.Ctx, r.Method, r.Params)
	} else {
		stop()
		watching.Wait()
		return Err(wire.CodeHostUnavailable, nil)
	}
	stop()
	watching.Wait()
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return envelope
}

// macosHooksParamsObject is the params as a JSON object.
func macosHooksParamsObject(params []byte) (map[string]any, bool) {
	value, err := ParseValue(params)
	if err != nil {
		return nil, false
	}
	object, ok := value.(map[string]any)
	return object, ok
}

// macosHooksUserData is the user data directory the Rust method puts its lease below: the user_data member of the HostOptions document host_options names, read as read_host_options reads it (dictionary.rs:67-94), when it is absolute (QuiescedHosts::new, crates/client-services/src/dictionary/quiesce.rs:315-322). Empty when there is none, in which case the Rust method puts up no lease either.
func macosHooksUserData(params map[string]any) string {
	path, ok := params["host_options"].(string)
	if !ok || len(path) > macosHooksMaxPathBytes || !pathtrust.IsAbs(path) {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, macosHooksMaxHostOptionsBytes+1))
	if err != nil || len(data) > macosHooksMaxHostOptionsBytes {
		return ""
	}
	document, err := ParseValue(data)
	if err != nil {
		return ""
	}
	object, ok := document.(map[string]any)
	if !ok {
		return ""
	}
	userData, ok := object["user_data"].(string)
	if !ok || !pathtrust.IsAbs(userData) {
		return ""
	}
	return userData
}
