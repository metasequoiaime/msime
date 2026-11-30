package dictionary

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// webdavKey is the preference holding the dictionary sync's WebDAV folder, account and application password.
const webdavKey = "dictionary_sync_webdav"

// The bounds of one periodic run's delay: Rust gives at least a second; the upper bound keeps a timer representable (DICTIONARY_SYNC_MIN_DELAY_MS, DICTIONARY_SYNC_MAX_DELAY_MS).
const (
	syncMinDelay = time.Second
	syncMaxDelay = 30 * time.Minute
)

// syncDelay is when the next periodic run goes.
func syncDelay(nextCheckMs int64) time.Duration {
	d := time.Duration(nextCheckMs) * time.Millisecond
	return min(syncMaxDelay, max(syncMinDelay, d))
}

// syncStatus is the status action's value, also the status inside a run's (DictionarySyncStatus).
type syncStatus struct {
	DeviceID        string `json:"device_id"`
	Code            string `json:"code"`
	Approved        bool   `json:"approved"`
	Joined          bool   `json:"joined"`
	Words           int64  `json:"words"`
	PendingUpload   int64  `json:"pending_upload"`
	PendingApply    int64  `json:"pending_apply"`
	HeldDeletions   int64  `json:"held_deletions"`
	ClockSkew       bool   `json:"clock_skew"`
	LastSuccessMs   int64  `json:"last_success_ms"`
	LastError       string `json:"last_error"`
	BudgetWaitUntil int64  `json:"budget_wait_until"`
}

// parseSyncStatus reads a status, false when it is not one (no approved or joined flag).
func parseSyncStatus(raw json.RawMessage) (syncStatus, bool) {
	var probe struct {
		Approved *bool `json:"approved"`
		Joined   *bool `json:"joined"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.Approved == nil || probe.Joined == nil {
		return syncStatus{}, false
	}
	var loose map[string]any
	_ = json.Unmarshal(raw, &loose)
	count := func(key string) int64 {
		if f, ok := loose[key].(float64); ok && f >= 0 && f == float64(int64(f)) {
			return int64(f)
		}
		return 0
	}
	text := func(key string) string {
		s, _ := loose[key].(string)
		return s
	}
	skew, _ := loose["clock_skew"].(bool)
	return syncStatus{DeviceID: text("device_id"), Code: text("code"), Approved: *probe.Approved, Joined: *probe.Joined,
		Words: count("words"), PendingUpload: count("pending_upload"), PendingApply: count("pending_apply"),
		HeldDeletions: count("held_deletions"), ClockSkew: skew, LastSuccessMs: count("last_success_ms"),
		LastError: text("last_error"), BudgetWaitUntil: count("budget_wait_until")}, true
}

// syncRun is a run's value (DictionarySyncRun): a failed run has no report and names its error.
type syncRun struct {
	nextCheckMs int64
	status      syncStatus
	applied     int64
	errCode     string
}

func parseSyncRun(raw json.RawMessage) (syncRun, bool) {
	var v struct {
		NextCheckMs float64         `json:"next_check_ms"`
		Status      json.RawMessage `json:"status"`
		Report      *struct {
			Applied float64 `json:"applied"`
		} `json:"report"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return syncRun{}, false
	}
	status, ok := parseSyncStatus(v.Status)
	if !ok {
		return syncRun{}, false
	}
	r := syncRun{nextCheckMs: max(0, int64(v.NextCheckMs)), status: status}
	if v.Report != nil {
		r.applied = max(0, int64(v.Report.Applied))
	} else {
		r.errCode = v.Error
		if r.errCode == "" {
			r.errCode = "dictionary_sync_unavailable"
		}
	}
	return r, true
}

// syncDevice is one device of the dictionary key ring.
type syncDevice struct {
	DeviceID  string `json:"device_id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	Approved  bool   `json:"approved"`
	Current   bool   `json:"current"`
	Code      string `json:"code"`
}

// parseDevices reads a device management answer, false when it is not one.
func parseDevices(raw json.RawMessage) ([]syncDevice, bool) {
	var v struct {
		Status  string            `json:"status"`
		Devices []json.RawMessage `json:"devices"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Devices == nil || (v.Status != "ready" && v.Status != "pending" && v.Status != "disabled") {
		return nil, false
	}
	out := []syncDevice{}
	for _, d := range v.Devices {
		var device syncDevice
		var fields map[string]json.RawMessage
		if json.Unmarshal(d, &fields) != nil || json.Unmarshal(d, &device) != nil {
			continue
		}
		complete := true
		for _, key := range []string{"device_id", "name", "created_at", "approved", "current", "code"} {
			if _, ok := fields[key]; !ok {
				complete = false
			}
		}
		if complete {
			out = append(out, device)
		}
	}
	return out, true
}

// deviceGroups lists each device once, merging several registrations of one device id (approved and current if any is, the last name), as the approved ones (with this one) and the waiting ones.
func deviceGroups(devices []syncDevice) (approved, waiting []syncDevice) {
	var order []string
	merged := map[string]syncDevice{}
	for _, d := range devices {
		seen, ok := merged[d.DeviceID]
		if !ok {
			order = append(order, d.DeviceID)
			merged[d.DeviceID] = d
			continue
		}
		if d.Name != "" {
			seen.Name = d.Name
		}
		seen.Approved = seen.Approved || d.Approved
		seen.Current = seen.Current || d.Current
		merged[d.DeviceID] = seen
	}
	for _, id := range order {
		d := merged[id]
		if d.Approved || d.Current {
			approved = append(approved, d)
		} else {
			waiting = append(waiting, d)
		}
	}
	return approved, waiting
}

// syncErrorMessage words a sync failure; probe is the 测试连接 result, where dictionary_sync_unsupported means the drive cannot do what the sync needs (dictionarySyncErrorMessage).
func syncErrorMessage(m locales.Messages, code string, probe bool) string {
	switch code {
	case "dictionary_sync_not_configured":
		return m.SyncNotConfigured()
	case "invalid_dictionary_sync":
		return m.SyncInvalid()
	case "dictionary_sync_unauthorized":
		return m.SyncUnauthorized()
	case "dictionary_sync_unavailable":
		return m.SyncUnavailable()
	case "dictionary_sync_rate_limited":
		return m.SyncRateLimited()
	case "dictionary_sync_too_large":
		return m.SyncTooLarge()
	case "dictionary_sync_rollback":
		return m.SyncRollback()
	case "dictionary_sync_unsupported":
		if probe {
			return m.SyncProbeUnsupported()
		}
		return m.SyncUnsupported()
	case "dictionary_sync_corrupt":
		return m.SyncCorrupt()
	case "dictionary_sync_storage":
		return m.SyncStorage()
	case "clipboard_device_pending":
		return m.SyncDevicePending()
	case "not_found":
		return m.SyncDeviceGone()
	case "clipboard_key_conflict", "clipboard_keystore_conflict":
		return m.SyncKeyConflict()
	case "clipboard_device_limit":
		return m.SyncDeviceLimit()
	}
	if probe {
		return m.SyncProbeFailed()
	}
	return m.SyncFailed()
}

// budgetWaitMessage says when automatic sync continues after the request budget ran out: the local time, with the date when it is not today; "" when it is not waiting (dictionarySyncBudgetWaitMessage).
func budgetWaitMessage(m locales.Messages, until int64, now time.Time) string {
	if until <= 0 || until <= now.UnixMilli() {
		return ""
	}
	at := time.UnixMilli(until).In(now.Location())
	clock := fmt.Sprintf("%02d:%02d", at.Hour(), at.Minute())
	if y, mo, d := at.Date(); y == now.Year() && mo == now.Month() && d == now.Day() {
		return m.SyncBudgetWait(clock)
	}
	return m.SyncBudgetWait(m.SyncBudgetDate(itoa(int(at.Month())), itoa(at.Day()), clock))
}

// formatTime writes a time the way the page shows the last sync and a device's registration.
func formatTime(t time.Time) string { return t.Format("2006-01-02 15:04:05") }

// registeredAt is a device's registration time, as given when it does not parse.
func registeredAt(value string) string {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return formatTime(t.Local())
	}
	return value
}

// The bounds of the WebDAV fields, as client-core's valid_relay_url, valid_webdav_username and valid_webdav_password check them.
const (
	maxURLBytes        = 2048
	maxCredentialBytes = 256
)

func hasControl(s string, upper rune) bool {
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= upper) {
			return true
		}
	}
	return false
}

// urlIssue is what is wrong with the WebDAV folder address, "" when nothing: https (http only for a loopback host), a host name, optionally a path, never a query, a fragment or user information (cloudClipboardWebDavUrlIssue).
func urlIssue(m locales.Messages, raw string) string {
	if raw == "" {
		return m.UrlMissing()
	}
	if len(raw) > maxURLBytes {
		return m.UrlTooLong()
	}
	if hasControl(raw, 0x7f) {
		return m.UrlControl()
	}
	full := m.UrlIncomplete()
	parsed, err := url.Parse(raw)
	i := strings.Index(raw, "://")
	if err != nil || i < 0 || strings.HasPrefix(raw[i+3:], "/") || parsed.Hostname() == "" {
		return full
	}
	if parsed.User != nil {
		return m.UrlCredentials()
	}
	if strings.ContainsAny(raw, "?#") {
		return m.UrlQuery()
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return ""
	case "http":
		switch parsed.Hostname() {
		case "localhost", "127.0.0.1", "::1":
			return ""
		}
		return m.UrlInsecure()
	}
	return full
}

// usernameIssue is what is wrong with the WebDAV account: 1 to 256 bytes, no control character, no colon, which HTTP Basic uses to separate it from the password.
func usernameIssue(m locales.Messages, s string) string {
	switch {
	case s == "":
		return m.UsernameMissing()
	case len(s) > maxCredentialBytes:
		return m.UsernameTooLong()
	case hasControl(s, 0x9f):
		return m.UsernameControl()
	case strings.Contains(s, ":"):
		return m.UsernameColon()
	}
	return ""
}

// passwordIssue is what is wrong with the application password: 1 to 256 bytes, no control character.
func passwordIssue(m locales.Messages, s string) string {
	switch {
	case s == "":
		return m.PasswordMissing()
	case len(s) > maxCredentialBytes:
		return m.PasswordTooLong()
	case hasControl(s, 0x9f):
		return m.PasswordControl()
	}
	return ""
}

// webdav is the saved WebDAV configuration.
type webdav struct{ url, username, password string }

// syncModel is the dictionary sync while the page shows (useDictionarySync): with a drive configured it runs opened at once and periodic after next_check_ms, records local_change after the user's edits, and reads the offline status when the window comes back. Rust decides whether a run reaches the network.
type syncModel struct {
	p  *page
	cx *core.Scope

	status         *core.Signal[*syncStatus]
	errCode        *core.Signal[string]
	busy           *core.Signal[bool]
	syncing        *core.Signal[bool]
	devices        *core.Signal[[]syncDevice]
	devicesLoaded  *core.Signal[bool]
	devicesLoading *core.Signal[bool]
	notice         *core.Signal[string]

	// queue sends one request at a time: Rust holds a file lock for a whole sync, so concurrent requests would only wait for each other.
	queue sync.Mutex
	// gen counts configurations; a request queued for an older one is not sent and its answer changes nothing. Written on the graph goroutine, read by the requests too.
	gen         atomic.Int64
	stopTimer   func() bool
	localQueued bool
}

func newSyncModel(cx *core.Scope, p *page) *syncModel {
	s := &syncModel{p: p, cx: cx, status: core.NewSignal[*syncStatus](cx, nil), errCode: core.NewSignal(cx, ""), busy: core.NewSignal(cx, false),
		syncing: core.NewSignal(cx, false), devices: core.NewSignalFunc[[]syncDevice](cx, nil, nil), devicesLoaded: core.NewSignal(cx, false),
		devicesLoading: core.NewSignal(cx, false), notice: core.NewSignal(cx, "")}
	key := core.NewMemo(cx, func() string {
		w := s.saved()
		if w.url == "" {
			return ""
		}
		return w.url + "\n" + w.username + "\n" + w.password
	})
	cx.Effect(func() {
		configured := key.Get() != ""
		core.Untracked(cx, func() bool { s.restart(configured); return true })
	})
	active := core.NewMemo(cx, func() bool { return cx.Env().Lifecycle() == core.LifecycleActive })
	was := true
	cx.Effect(func() {
		now := active.Get()
		if now && !was {
			core.Untracked(cx, func() bool { s.refreshStatus(); return true })
		}
		was = now
	})
	cx.Cleanup(func() {
		s.gen.Add(1)
		if s.stopTimer != nil {
			s.stopTimer()
		}
	})
	return s
}

// saved is the saved configuration.
func (s *syncModel) saved() webdav {
	m, _ := s.p.store.Get(webdavKey).(map[string]any)
	str := func(k string) string { v, _ := m[k].(string); return v }
	return webdav{url: str("url"), username: str("username"), password: str("password")}
}

func (s *syncModel) configured() bool { return s.saved().url != "" }

// restart starts over for a new configuration.
func (s *syncModel) restart(configured bool) {
	s.gen.Add(1)
	if s.stopTimer != nil {
		s.stopTimer()
	}
	s.localQueued = false
	s.status.Set(nil)
	s.errCode.Set("")
	s.devices.Set(nil)
	s.devicesLoaded.Set(false)
	s.devicesLoading.Set(false)
	s.busy.Set(false)
	s.syncing.Set(false)
	s.notice.Set("")
	if configured {
		s.run(s.gen.Load(), "opened", nil, nil)
	}
}

// request sends one action, after the requests before it, for configuration owner.
func (s *syncModel) request(ctx context.Context, owner int64, action map[string]any) (json.RawMessage, error) {
	s.queue.Lock()
	defer s.queue.Unlock()
	if owner != s.gen.Load() {
		return nil, &rust.Error{Code: "dictionary_sync_not_configured"}
	}
	var out json.RawMessage
	err := s.p.api.client.Call(ctx, methodSync, map[string]any{"host_options": s.p.api.hostOptions,
		"account_directory": s.p.paths.AccountDirectory, "action": action}, &out)
	return out, err
}

// call sends action for the current configuration and hands its value to done on the graph goroutine, unless the configuration changed meanwhile.
func (s *syncModel) call(action map[string]any, done func(json.RawMessage, error)) {
	owner := s.gen.Load()
	var out json.RawMessage
	rust.Do(s.cx, func(ctx context.Context) error {
		var err error
		out, err = s.request(ctx, owner, action)
		return err
	}, func(err error) {
		if owner != s.gen.Load() {
			return
		}
		done(out, err)
	})
}

// schedule arms the next periodic run.
func (s *syncModel) schedule(owner int64, next time.Duration) {
	if owner != s.gen.Load() {
		return
	}
	if s.stopTimer != nil {
		s.stopTimer()
	}
	s.stopTimer = s.cx.AfterFunc(next, func() { s.run(owner, "periodic", nil, nil) })
}

// run runs one sync with trigger; choice carries the user's answer to held deletions; done gets the run when it landed.
func (s *syncModel) run(owner int64, trigger string, choice map[string]any, done func(syncRun, bool, error)) {
	if owner != s.gen.Load() {
		return
	}
	action := map[string]any{"operation": "run", "trigger": trigger}
	for k, v := range choice {
		action[k] = v
	}
	if trigger == "local_change" {
		s.localQueued = false
	}
	s.syncing.Set(true)
	s.call(action, func(raw json.RawMessage, err error) {
		s.syncing.Set(false)
		if err != nil {
			s.errCode.Set(codeOr(err, "dictionary_sync_unavailable"))
			// Without a time for the next run (the preferences cannot be read, say), try again in half an hour rather than at once.
			s.schedule(owner, syncMaxDelay)
			if done != nil {
				done(syncRun{}, false, err)
			}
			return
		}
		r, ok := parseSyncRun(raw)
		s.applyRun(owner, r, ok)
		if done != nil {
			done(r, ok, nil)
		}
	})
}

func (s *syncModel) applyRun(owner int64, r syncRun, ok bool) {
	if owner != s.gen.Load() {
		return
	}
	if !ok {
		s.errCode.Set("dictionary_sync_unavailable")
		return
	}
	st := r.status
	s.status.Set(&st)
	s.errCode.Set(r.errCode)
	s.schedule(owner, syncDelay(r.nextCheckMs))
	// Words from the drive landed in the dictionary: the page lists again so the table catches up.
	if r.applied > 0 {
		s.p.reload(s.p.offset.GetUntracked())
	}
}

// codeOr is err's code, def for an error without one.
func codeOr(err error, def string) string {
	if c := codeOf(err); c != "" {
		return c
	}
	return def
}

// localChange records an edit the user made in these settings; several in a row are sent once.
func (s *syncModel) localChange() {
	if !s.configured() || s.localQueued {
		return
	}
	s.localQueued = true
	s.run(s.gen.Load(), "local_change", nil, nil)
}

// refreshStatus reads the offline status after the window comes back: the input method syncs on its own timer, and its results reach this page only so.
func (s *syncModel) refreshStatus() {
	if !s.configured() {
		return
	}
	s.call(map[string]any{"operation": "status"}, func(raw json.RawMessage, err error) {
		if err == nil {
			if st, ok := parseSyncStatus(raw); ok {
				s.status.Set(&st)
			}
		}
	})
}

// userAction is an action the user started: busy while it runs, its failure's code kept.
func (s *syncModel) userAction(fn func(finish func(error))) {
	if s.busy.GetUntracked() {
		return
	}
	s.busy.Set(true)
	s.notice.Set("")
	owner := s.gen.Load()
	fn(func(err error) {
		if owner != s.gen.Load() {
			return
		}
		s.busy.Set(false)
		if err != nil {
			s.errCode.Set(codeOr(err, "dictionary_sync_unavailable"))
		}
	})
}

func (s *syncModel) syncNow() {
	s.userAction(func(finish func(error)) {
		s.run(s.gen.Load(), "manual", nil, func(r syncRun, ok bool, err error) {
			if err == nil && ok && r.errCode == "" && r.status.Approved {
				s.notice.Set(locales.SyncDone(s.cx))
			}
			finish(err)
		})
	})
}

func (s *syncModel) resolveDeletions(confirm bool) {
	choice := map[string]any{"restore_deletions": true}
	if confirm {
		choice = map[string]any{"confirm_deletions": true}
	}
	s.userAction(func(finish func(error)) {
		s.run(s.gen.Load(), "manual", choice, func(_ syncRun, _ bool, err error) { finish(err) })
	})
}

// loadDevices lists the key ring's devices, then the offline status: registering on the first listing gives this device its code. quiet is the listing the page makes by itself, which neither holds the buttons nor reports a failure.
func (s *syncModel) loadDevices(quiet bool) {
	load := func(finish func(error)) {
		s.devicesLoading.Set(true)
		s.call(map[string]any{"operation": "devices"}, func(raw json.RawMessage, err error) {
			if err != nil {
				s.devicesLoading.Set(false)
				finish(err)
				return
			}
			s.applyDevices(raw)
			s.call(map[string]any{"operation": "status"}, func(raw json.RawMessage, err error) {
				s.devicesLoading.Set(false)
				if err == nil {
					if st, ok := parseSyncStatus(raw); ok {
						s.status.Set(&st)
					}
				}
				finish(err)
			})
		})
	}
	if quiet {
		load(func(error) {})
		return
	}
	s.userAction(load)
}

func (s *syncModel) applyDevices(raw json.RawMessage) {
	if devices, ok := parseDevices(raw); ok {
		s.devices.Set(devices)
		s.devicesLoaded.Set(true)
	}
}

// manage approves or rejects a device.
func (s *syncModel) manage(operation, id string) {
	s.userAction(func(finish func(error)) {
		s.call(map[string]any{"operation": operation, "device_id": id}, func(raw json.RawMessage, err error) {
			if err == nil {
				s.applyDevices(raw)
				s.errCode.Set("")
			}
			finish(err)
		})
	})
}

// rekey removes a device or resets the key, both answered with the devices and the run that rewrote the shared dictionary.
func (s *syncModel) rekey(action map[string]any) {
	owner := s.gen.Load()
	s.userAction(func(finish func(error)) {
		s.call(action, func(raw json.RawMessage, err error) {
			if err == nil {
				var v struct {
					Devices json.RawMessage `json:"devices"`
					Run     json.RawMessage `json:"run"`
				}
				_ = json.Unmarshal(raw, &v)
				s.applyDevices(v.Devices)
				r, ok := parseSyncRun(v.Run)
				s.applyRun(owner, r, ok)
			}
			finish(err)
		})
	})
}

func (s *syncModel) restartFromHere() {
	s.userAction(func(finish func(error)) {
		s.call(map[string]any{"operation": "restart"}, func(raw json.RawMessage, err error) {
			if err == nil {
				if st, ok := parseSyncStatus(raw); ok {
					s.status.Set(&st)
				}
				s.errCode.Set("")
				s.notice.Set(locales.SyncRestarted(s.cx))
			}
			finish(err)
		})
	})
}

// trustRemote accepts the drive as it is after a rollback the user caused, forgetting what was waiting to be sent, then syncs.
func (s *syncModel) trustRemote() {
	w := s.saved()
	if w.url == "" {
		return
	}
	s.userAction(func(finish func(error)) {
		s.call(map[string]any{"operation": "probe", "url": w.url, "username": w.username, "password": w.password, "trust_remote": true},
			func(_ json.RawMessage, err error) {
				if err != nil {
					finish(err)
					return
				}
				s.run(s.gen.Load(), "manual", nil, func(_ syncRun, _ bool, err error) { finish(err) })
			})
	})
}

// probeState is the 测试连接 result.
type probeState struct {
	kind    string // "", "probing", "passed", "failed"
	message string
}

// syncForm is the drive's draft: saved only after 测试连接 passes; an empty password keeps the saved one, which never fills the field (useDictionarySyncForm).
type syncForm struct {
	s                       *syncModel
	urlText, user, password *core.Signal[string]
	probe                   *core.Signal[probeState]
	draftGen                int
}

func newSyncForm(cx *core.Scope, s *syncModel) *syncForm {
	f := &syncForm{s: s, urlText: core.NewSignal(cx, ""), user: core.NewSignal(cx, ""), password: core.NewSignal(cx, ""),
		probe: core.NewSignal(cx, probeState{})}
	saved := core.NewMemo(cx, func() webdav { return s.saved() })
	cx.Effect(func() {
		w := saved.Get()
		core.Untracked(cx, func() bool {
			f.urlText.Set(w.url)
			f.user.Set(w.username)
			f.password.Set("")
			f.probe.Set(probeState{})
			f.draftGen++
			return true
		})
	})
	return f
}

func (f *syncForm) draft() webdav {
	password := f.password.Get()
	if password == "" {
		password = f.s.saved().password
	}
	return webdav{url: strings.TrimSpace(f.urlText.Get()), username: strings.TrimSpace(f.user.Get()), password: password}
}

func (f *syncForm) issues(m locales.Messages) (u, n, p string) {
	d := f.draft()
	u, n = urlIssue(m, d.url), usernameIssue(m, d.username)
	if f.password.Get() != "" || f.s.saved().password == "" {
		p = passwordIssue(m, f.password.Get())
	}
	return u, n, p
}

func (f *syncForm) canProbe(m locales.Messages) bool {
	u, n, p := f.issues(m)
	return !f.s.p.busy.Get() && u == "" && n == "" && p == "" && f.probe.Get().kind != "probing"
}

func (f *syncForm) canSave(m locales.Messages) bool {
	return f.canProbe(m) && f.draft() != f.s.saved()
}

func (f *syncForm) edit(target *core.Signal[string]) func(string) {
	return func(v string) {
		f.draftGen++
		f.probe.Set(probeState{})
		target.Set(v)
	}
}

// runProbe tests the draft and calls passed when it passed and the draft did not change meanwhile.
func (f *syncForm) runProbe(passed func(webdav)) {
	d := core.Untracked(f.s.cx, f.draft)
	gen := f.draftGen
	f.probe.Set(probeState{kind: "probing"})
	var err error
	m := locales.For(f.s.cx)
	owner := f.s.gen.Load()
	rust.Do(f.s.cx, func(ctx context.Context) error {
		_, err = f.s.request(ctx, owner, map[string]any{"operation": "probe", "url": d.url, "username": d.username, "password": d.password})
		return nil
	}, func(error) {
		if gen != f.draftGen {
			return
		}
		if err != nil {
			f.probe.Set(probeState{kind: "failed", message: syncErrorMessage(m, codeOf(err), true)})
			return
		}
		f.probe.Set(probeState{kind: "passed"})
		if passed != nil {
			passed(d)
		}
	})
}

func (f *syncForm) save() {
	f.runProbe(func(d webdav) {
		f.s.p.store.Set(webdavKey, map[string]any{"url": d.url, "username": d.username, "password": d.password})
	})
}

// stop clears the saved drive; Rust leaves an empty configuration out of the document.
func (f *syncForm) stop() {
	f.s.p.store.Set(webdavKey, map[string]any{"url": "", "username": "", "password": ""})
}

// field is one draft field of the drive, with its validation once it has text.
func field(cx *core.Scope, title, label string, help []string, value *core.Signal[string], onChange func(string), placeholder func() string,
	masked bool, issue func() string, disabled func() bool, id string) core.Node {
	problem := func() string {
		if value.Get() == "" {
			return ""
		}
		return issue()
	}
	input := ui.Input{Value: value.Get, OnChange: onChange, PlaceholderFunc: placeholder, Masked: masked, Disabled: disabled, Label: label,
		NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: id + "-input", Style: core.Style{FlexGrow: 1}}
	return row.Row{Title: title, Help: help, Problem: problem, Stacked: true, TestID: id, Control: input}
}

// settingsGroup is 词库同步: the drive's address, account and password (saved after 测试连接 passes), the sync status with 立即同步, held deletions, and the device's approval prompt.
func (s *syncModel) settingsGroup(cx *core.Scope) core.Node {
	m := locales.For(cx)
	f := newSyncForm(cx, s)
	disabled := s.p.busy.Get
	colors := ui.ColorsOf(cx)
	urlField := field(cx, m.SyncUrl(), m.SyncUrlLabel(), []string{m.SyncUrlHelp()}, f.urlText, f.edit(f.urlText),
		func() string { return "https://dav.jianguoyun.com/dav/" }, false,
		func() string { u, _, _ := f.issues(locales.For(cx)); return u }, disabled, "sync-url")
	userField := field(cx, m.SyncUsername(), m.SyncUsernameLabel(), []string{m.SyncUsernameHelp()}, f.user, f.edit(f.user), nil, false,
		func() string { _, n, _ := f.issues(locales.For(cx)); return n }, disabled, "sync-username")
	passwordField := field(cx, m.SyncPassword(), m.SyncPasswordLabel(), []string{m.SyncPasswordHelp()}, f.password, f.edit(f.password),
		func() string {
			if s.saved().password != "" {
				return locales.SyncPasswordKeep(cx)
			}
			return ""
		}, true,
		func() string { _, _, p := f.issues(locales.For(cx)); return p }, disabled, "sync-password")
	text := func(id string, fn func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return fn() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(fn, 12, ui.Regular, color)
			t.TestID = id
			t.Style.LineHeight = 16
			return t
		}}
	}
	buttons := core.View{Style: core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap}, Children: []core.Node{
		ui.Button{Text: m.SyncProbe(), Label: m.SyncProbeLabel(), Variant: ui.ButtonSecondary, TestID: "sync-probe",
			Disabled: func() bool { return !f.canProbe(locales.For(cx)) }, OnPress: func() { f.runProbe(nil) }},
		ui.Button{Text: m.SyncSave(), Label: m.SyncSaveLabel(), Variant: ui.ButtonSecondary, TestID: "sync-save",
			Disabled: func() bool { return !f.canSave(locales.For(cx)) }, OnPress: f.save},
		core.Show{When: s.configured, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: m.SyncStop(), Variant: ui.ButtonSecondary, TestID: "sync-stop", Disabled: disabled,
				OnPress: func() {
					s.p.confirm.ask(confirmation{title: m.SyncStopTitle(), message: m.SyncStopMessage(), confirm: m.SyncStop(), yes: f.stop})
				}}
		}},
	}}
	probeLine := text("sync-probe-state", func() string {
		switch st := f.probe.Get(); st.kind {
		case "probing":
			return locales.SyncProbing(cx)
		case "passed":
			return locales.SyncProbePassed(cx)
		case "failed":
			return st.message
		}
		return ""
	}, colors.Muted)
	draft := core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{buttons, probeLine}}
	state := core.Show{When: s.configured, Then: func(cx *core.Scope) core.Node { return s.stateView(cx) }}
	return row.Group{Title: m.SyncGroup(), Help: []string{m.SyncHelp(), m.SyncQuotaHelp()}, TestID: "sync",
		Rows: []core.Node{urlField, userField, passwordField, draft, state}}
}

// stateView is the configured sync's state and actions.
func (s *syncModel) stateView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	m := locales.For(cx)
	busy := func() bool { return s.p.busy.Get() || s.busy.Get() }
	text := func(id string, fn func() string, color func() core.Color) core.Node {
		return core.Show{When: func() bool { return fn() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(fn, 12, ui.Regular, color)
			t.TestID = id
			t.Style.LineHeight = 16
			return t
		}}
	}
	errCode := func() string {
		if c := s.errCode.Get(); c != "" {
			return c
		}
		if st := s.status.Get(); st != nil {
			return st.LastError
		}
		return ""
	}
	heldDeletions := core.NewMemo(cx, func() int64 {
		if st := s.status.Get(); st != nil {
			return st.HeldDeletions
		}
		return 0
	})
	children := []core.Node{
		text("sync-last", func() string {
			switch st := s.status.Get(); {
			case s.syncing.Get():
				return locales.Syncing(cx)
			case st != nil && st.LastSuccessMs > 0:
				return locales.SyncLast(cx, formatTime(time.UnixMilli(st.LastSuccessMs)))
			}
			return locales.SyncNever(cx)
		}, colors.Muted),
		text("sync-counts", func() string {
			if st := s.status.Get(); st != nil && st.Joined {
				return locales.SyncCounts(cx, fmt.Sprint(st.Words), fmt.Sprint(st.PendingUpload), fmt.Sprint(st.PendingApply))
			}
			return ""
		}, colors.Muted),
		text("sync-budget", func() string {
			if st := s.status.Get(); st != nil {
				return budgetWaitMessage(locales.For(cx), st.BudgetWaitUntil, time.Now())
			}
			return ""
		}, colors.Muted),
		text("sync-error", func() string {
			if c := errCode(); c != "" {
				return syncErrorMessage(locales.For(cx), c, false)
			}
			return ""
		}, colors.Danger),
		core.Show{When: func() bool { return errCode() == "dictionary_sync_rollback" }, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: m.SyncTrustRemote(), Variant: ui.ButtonSecondary, TestID: "sync-trust",
				Disabled: func() bool { return busy() || s.syncing.Get() },
				OnPress: func() {
					s.p.confirm.ask(confirmation{title: m.SyncTrustRemote(), message: m.SyncTrustMessage(), confirm: m.SyncTrustConfirm(), danger: true,
						yes: s.trustRemote})
				}}
		}},
		text("sync-skew", func() string {
			if st := s.status.Get(); st != nil && st.ClockSkew {
				return locales.SyncClockSkew(cx)
			}
			return ""
		}, colors.Muted),
		core.Dynamic(func(cx *core.Scope) core.Node {
			st := s.status.Get()
			if st == nil || st.DeviceID == "" || st.Code == "" || st.Approved {
				return core.View{}
			}
			code := ui.Text(st.Code, 18, ui.Semibold, colors.Text)
			code.Style.FontFamily = ui.Mono
			code.TestID = "sync-code"
			code.Label = locales.SyncCodeLabel(cx)
			return core.View{TestID: "sync-waiting", Style: core.Style{Gap: 6}, Children: []core.Node{
				ui.Text(locales.SyncWaitingApproval(cx), 12, ui.Regular, colors.Muted), code}}
		}),
		// Built again only when the count changes: the status is replaced on every poll and run, and buttons built again between a press's down and up lose the press.
		core.Dynamic(func(cx *core.Scope) core.Node {
			n := heldDeletions.Get()
			if n <= 0 {
				return core.View{}
			}
			held := fmt.Sprint(n)
			return core.View{TestID: "sync-held", Style: core.Style{Gap: 6}, Children: []core.Node{
				ui.Text(locales.SyncHeld(cx, held), 12, ui.Regular, colors.Muted),
				core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					ui.Button{Text: m.SyncConfirmDeletions(), Variant: ui.ButtonSecondary, Color: colors.Danger, Disabled: busy, TestID: "sync-confirm-deletions",
						OnPress: func() {
							s.p.confirm.ask(confirmation{title: m.SyncConfirmDeletions(), message: m.SyncConfirmDeletionsMessage(held),
								confirm: m.SyncConfirmDeletions(), danger: true, yes: func() { s.resolveDeletions(true) }})
						}},
					ui.Button{Text: m.SyncRestoreDeletions(), Variant: ui.ButtonSecondary, Disabled: busy, TestID: "sync-restore-deletions",
						OnPress: func() { s.resolveDeletions(false) }},
				}},
			}}
		}),
		ui.Button{Text: m.SyncNow(), Variant: ui.ButtonSecondary, TestID: "sync-now", Disabled: func() bool { return busy() || s.syncing.Get() },
			OnPress: s.syncNow},
		text("sync-notice", s.notice.Get, colors.Muted),
	}
	return core.View{TestID: "sync-state", Label: m.SyncStateLabel(), Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: children}
}

// devicesGroup is 词库同步设备: the devices waiting for approval (checked against their codes), the approved ones (others removable), and the rarely needed key reset and restart. Shown while a drive is configured.
func (s *syncModel) devicesGroup(cx *core.Scope) core.Node {
	return core.Show{When: s.configured, Then: func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		colors := ui.ColorsOf(cx)
		busy := func() bool { return s.p.busy.Get() || s.busy.Get() }
		registered := func() bool { st := s.status.Get(); return st != nil && st.DeviceID != "" }
		// A device already registered on the drive lists the devices once when the page opens, so waiting devices show; one not registered yet waits for its first sync.
		loaded := false
		cx.Effect(func() {
			if loaded || !registered() || s.devicesLoaded.Get() {
				return
			}
			loaded = true
			core.Untracked(cx, func() bool { s.loadDevices(true); return true })
		})
		list := core.Dynamic(func(cx *core.Scope) core.Node {
			if !s.devicesLoaded.Get() {
				note := locales.DevicesFirstSync(cx)
				switch {
				case s.devicesLoading.Get():
					note = locales.DevicesLoading(cx)
				case registered():
					note = locales.DevicesShowHint(cx)
				}
				return core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
					ui.Text(note, 12, ui.Regular, colors.Muted),
					ui.Button{Text: m.DevicesShow(), Variant: ui.ButtonSecondary, TestID: "devices-show",
						Disabled: func() bool { return busy() || s.devicesLoading.Get() }, OnPress: func() { s.loadDevices(false) }},
				}}
			}
			st := s.status.Get()
			canManage := st == nil || st.Approved
			approved, waiting := deviceGroups(s.devices.Get())
			var rows []core.Node
			if canManage && len(waiting) > 0 {
				waitingNote := ui.Text(locales.DevicesWaiting(cx, itoa(len(waiting))), 12, ui.Regular, colors.Muted)
				waitingNote.TestID = "devices-waiting"
				rows = append(rows, core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{waitingNote}})
				for _, d := range waiting {
					device := d
					name := deviceName(cx, d)
					rows = append(rows, row.Row{Title: name, TestID: "device-" + d.DeviceID,
						Status: func() string { return locales.DeviceWaitingDetail(cx, registeredAt(device.CreatedAt), device.Code) },
						Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
							ui.Button{Text: m.DeviceApprove(), Label: m.DeviceApproveLabel(name), Variant: ui.ButtonSecondary, Disabled: busy,
								TestID: "device-" + d.DeviceID + "-approve", OnPress: func() { s.manage("approve", device.DeviceID) }},
							ui.Button{Text: m.DeviceReject(), Label: m.DeviceRejectLabel(name), Variant: ui.ButtonSecondary, Disabled: busy,
								TestID: "device-" + d.DeviceID + "-reject", OnPress: func() { s.manage("reject", device.DeviceID) }},
						}}})
				}
			}
			for _, d := range approved {
				device := d
				name := deviceName(cx, d)
				title := name
				if d.Current {
					title = locales.DeviceCurrent(cx, name)
				}
				var control core.Node
				if canManage && !d.Current {
					control = ui.Button{Text: m.DeviceRemove(), Label: m.DeviceRemoveLabel(name), Variant: ui.ButtonSecondary, Color: colors.Danger,
						Disabled: busy, TestID: "device-" + d.DeviceID + "-remove",
						OnPress: func() {
							s.p.confirm.ask(confirmation{title: m.DeviceRemoveTitle(), message: m.DeviceRemoveMessage(name), confirm: m.DeviceRemove(),
								danger: true, yes: func() { s.rekey(map[string]any{"operation": "remove", "device_id": device.DeviceID}) }})
						}}
				}
				rows = append(rows, row.Row{Title: title, TestID: "device-" + d.DeviceID,
					Status: func() string { return locales.DeviceRegistered(cx, registeredAt(device.CreatedAt)) }, Control: control})
			}
			rows = append(rows, core.View{Style: core.Style{Padding: core.Symmetric(8, 12)}, Children: []core.Node{
				ui.Button{Text: m.DevicesRefresh(), Variant: ui.ButtonSecondary, TestID: "devices-refresh",
					Disabled: func() bool { return busy() || s.devicesLoading.Get() }, OnPress: func() { s.loadDevices(false) }}}})
			return core.View{Children: rows}
		})
		rare := row.Row{Title: m.DevicesRare(), Help: []string{m.DevicesRareHelp()}, TestID: "devices-rare",
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 6, Wrap: core.Wrap}, Children: []core.Node{
				ui.Button{Text: m.SyncReset(), Variant: ui.ButtonSecondary, Color: colors.Danger, Disabled: busy, TestID: "sync-reset",
					OnPress: func() {
						s.p.confirm.ask(confirmation{title: m.SyncResetTitle(), message: m.SyncResetMessage(), confirm: m.SyncReset(), danger: true,
							yes: func() { s.rekey(map[string]any{"operation": "reset"}) }})
					}},
				ui.Button{Text: m.SyncRestart(), Variant: ui.ButtonSecondary, Color: colors.Danger, Disabled: busy, TestID: "sync-restart",
					OnPress: func() {
						s.p.confirm.ask(confirmation{title: m.SyncRestart(), message: m.SyncRestartMessage(), confirm: m.SyncRestartConfirm(), danger: true,
							yes: s.restartFromHere})
					}},
			}}}
		return row.Group{Title: m.DevicesGroup(), TestID: "devices", Rows: []core.Node{list, rare}}
	}}
}

// deviceName is a device's name, or 未命名设备.
func deviceName(cx *core.Scope, d syncDevice) string {
	if strings.TrimSpace(d.Name) != "" {
		return d.Name
	}
	return locales.DeviceUnnamed(cx)
}
