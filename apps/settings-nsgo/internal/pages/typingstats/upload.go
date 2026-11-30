package typingstats

import (
	"context"
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/pages/typingstats/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// MethodAccount is the account export, whose typing_upload_status, typing_upload_set and typing_upload operations run 上传到云端 against the signed-in account (msime_client.h).
const MethodAccount = "account"

// UploadState is the account's answer to the typing_upload operations.
type UploadState struct {
	Enabled bool `json:"enabled"`
	// LastUploadMs is when the last upload succeeded, nil before any.
	LastUploadMs *int64 `json:"last_upload_ms"`
	SignedIn     bool   `json:"signed_in"`
}

// uploader sends the typing_upload operations for one statistics directory: through the account directory on desktop, through the injected session store on phones.
type uploader struct {
	client  *rust.Client
	account string
	// host gives the device's User-Agent that desktop requests send with the account directory.
	host       caps.Caps
	statistics string
	platform   string
	today      func() string
}

func (u uploader) request(ctx context.Context, action map[string]any) (UploadState, error) {
	action["statistics_directory"] = u.statistics
	var agent string
	if u.account != "" {
		agent = caps.ClientAgent(ctx, u.client, u.host)
	}
	params := caps.AccountRequest(action, u.account, agent)
	var st UploadState
	err := u.client.Call(ctx, MethodAccount, params, &st)
	return st, err
}

func (u uploader) status(ctx context.Context) (UploadState, error) {
	return u.request(ctx, map[string]any{"operation": "typing_upload_status"})
}

func (u uploader) sync(ctx context.Context) (UploadState, error) {
	return u.request(ctx, map[string]any{"operation": "typing_upload", "day": u.today(), "platform": u.platform, "force": false})
}

func (u uploader) set(ctx context.Context, enabled bool) (UploadState, error) {
	return u.request(ctx, map[string]any{"operation": "typing_upload_set", "enabled": enabled, "day": u.today(), "platform": u.platform})
}

// uploadErrorMessage is what the page says when an upload or the deletion of the cloud copy failed.
func uploadErrorMessage(m locales.Messages, err error, enabling bool) string {
	var e *rust.Error
	if errors.As(err, &e) {
		switch e.Code {
		case "account_unauthorized":
			return m.UploadSignInFirst()
		case "account_rate_limited":
			return m.UploadRateLimited()
		case "storage", "account_storage":
			return m.UploadStorage()
		}
	}
	if enabling {
		return m.UploadEnableFailed()
	}
	return m.UploadDisableFailed()
}

// uploadChangedMessage is what the page says after the switch changed. Turning it on uploads at once, but with no counted day nothing is sent and no time is recorded, so the page does not claim an upload then; the next visit uploads.
func uploadChangedMessage(m locales.Messages, enabled bool, st UploadState) string {
	switch {
	case !enabled:
		return m.UploadDisabled()
	case st.LastUploadMs != nil:
		return m.UploadEnabled()
	}
	return m.UploadEnabledNothing()
}

// formatTime writes Unix milliseconds the way zh-CN's toLocaleString does in loc.
func formatTime(ms int64, loc *time.Location) string {
	return time.UnixMilli(ms).In(loc).Format("2006/1/2 15:04:05")
}

// uploadModel is 上传到云端 while the page shows (useTypingStatisticsUpload): an upload on entering, which Rust throttles to one per ten minutes and which falls back to reading the switch when it fails, and the switch's changes, each of which wins over an older read.
type uploadModel struct {
	cx      *core.Scope
	u       uploader
	status  *core.Signal[*UploadState]
	busy    *core.Signal[bool]
	message *core.Signal[string]
	reads   int
}

func newUpload(cx *core.Scope, u uploader) *uploadModel {
	m := &uploadModel{cx: cx, u: u, status: core.NewSignal[*UploadState](cx, nil), busy: core.NewSignal(cx, false), message: core.NewSignal(cx, "")}
	m.reads++
	read := m.reads
	var st UploadState
	rust.Do(cx, func(ctx context.Context) error {
		var err error
		if st, err = u.sync(ctx); err != nil {
			// A failed automatic upload does not bother the user: the switch is read instead, and left unknown when that fails too.
			st, err = u.status(ctx)
		}
		return err
	}, func(err error) {
		if err == nil && read == m.reads {
			m.status.Set(&st)
		}
	})
	return m
}

// enabled reports whether the switch is on, tracked.
func (m *uploadModel) enabled() bool {
	st := m.status.Get()
	return st != nil && st.Enabled
}

func (m *uploadModel) toggle(enabled bool) {
	if m.busy.GetUntracked() {
		return
	}
	m.reads++
	read := m.reads
	m.busy.Set(true)
	var st UploadState
	var changeErr, readErr error
	rust.Do(m.cx, func(ctx context.Context) error {
		st, changeErr = m.u.set(ctx, enabled)
		if changeErr != nil {
			// The account may have changed the switch and failed only the upload or the deletion: read what it is now.
			st, readErr = m.u.status(ctx)
		}
		return nil
	}, func(error) {
		m.busy.Set(false)
		msgs := locales.For(m.cx)
		if changeErr != nil {
			m.message.Set(uploadErrorMessage(msgs, changeErr, enabled))
			if readErr == nil && read == m.reads {
				m.status.Set(&st)
			}
			return
		}
		if read == m.reads {
			m.status.Set(&st)
		}
		m.message.Set(uploadChangedMessage(msgs, enabled, st))
	})
}

// view is the switch, the time of the last upload while it is on, and the outcome of the last change.
func (m *uploadModel) view(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	status := func() string {
		st := m.status.Get()
		if st == nil || st.SignedIn || st.Enabled {
			return ""
		}
		return locales.UploadSignedOut(cx)
	}
	nodes := []core.Node{
		switchrow.Row{Title: locales.Upload(cx), Help: []string{locales.UploadHelp(cx)}, Status: status, TestID: "upload",
			Checked: m.enabled, OnChange: m.toggle,
			// A switch left on stays possible to turn off after signing out.
			Disabled: func() bool {
				st := m.status.Get()
				return m.busy.Get() || st == nil || (!st.SignedIn && !st.Enabled)
			}},
		line(cx, "upload-last", func() string {
			st := m.status.Get()
			if st == nil || !st.Enabled || st.LastUploadMs == nil {
				return ""
			}
			return locales.UploadLast(cx, formatTime(*st.LastUploadMs, cx.WallTime().Location()))
		}, colors.Muted),
		line(cx, "upload-message", m.message.Get, colors.Muted),
	}
	return nodes
}

// line is a muted line of a group, hidden while empty.
func line(cx *core.Scope, id string, text func() string, color func() core.Color) core.Node {
	return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
		t := ui.Textf(text, 12, ui.Regular, color)
		t.Role = core.RoleText
		t.TestID = id
		t.Style.LineHeight = 17
		return core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{t}}
	}}
}
