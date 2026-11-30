package feedback

import (
	"context"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/feedback/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// MethodAccount is msime_client_account; the in-app report is its feedback operation.
const MethodAccount = "account"

// Submission is the account request's feedback action (msime_client.h, operation "feedback").
type Submission struct {
	Operation   string            `json:"operation"`
	Type        string            `json:"type"`
	Text        string            `json:"text"`
	Platform    string            `json:"platform"`
	AppVersion  string            `json:"app_version"`
	Edition     string            `json:"edition"`
	Diagnostics map[string]string `json:"diagnostics,omitempty"`
}

// Diagnostics are the fields a report with 附带诊断信息 carries (feedback-contracts.ts feedbackDiagnostics), empty values left out: the system, the app version, the edition, the scheme, the keyboard layout, the skin and, where the host can tell, whether the keyboard is enabled and the default.
func Diagnostics(c caps.Caps, version string, values map[string]string, enabled, current *bool) map[string]string {
	fields := [][2]string{
		{"os", ""},
		{"app_version", version},
		{"edition", appinfo.EditionOf(c).ID},
		{"scheme", values["scheme"]},
		{"keyboard_layout", values["touch_keyboard_layout"]},
		{"skin", values["global_theme"]},
	}
	if os := c.String("os_version"); os != "" {
		fields[0][1] = appinfo.OSName(c.Platform) + " " + os
	}
	if enabled != nil {
		fields = append(fields, [2]string{"ime_enabled", strconv.FormatBool(*enabled)})
	}
	if current != nil {
		fields = append(fields, [2]string{"ime_default", strconv.FormatBool(*current)})
	}
	out := map[string]string{}
	for _, f := range fields {
		if f[1] != "" {
			out[f[0]] = f[1]
		}
	}
	return out
}

// submissionFailure is what the form says when a report did not go through, as Android's feedback page words it, pointing at the channels below when retrying will not help.
func submissionFailure(cx *core.Scope, err error) string {
	switch {
	case rust.IsCode(err, "account_rate_limited"):
		return locales.FailRateLimited(cx)
	case rust.IsCode(err, "account_unauthorized"):
		return locales.FailUnauthorized(cx)
	case rust.IsCode(err, "account_unavailable"):
		return locales.FailUnavailable(cx)
	}
	return locales.FailOther(cx)
}

// imeStatus asks the phone host whether the keyboard is enabled and the default; nil where it cannot say.
func imeStatus(ctx context.Context, shell platform.Shell) (enabled, current *bool) {
	if shell == nil || !shell.Can(platform.CanCallNative) {
		return nil, nil
	}
	res, err := shell.CallNative(ctx, platform.NativeIMEStatus, nil)
	if err != nil {
		return nil, nil
	}
	m, _ := res.(map[string]any)
	if b, ok := m["enabled"].(bool); ok {
		enabled = &b
	}
	if b, ok := m["current"].(bool); ok {
		current = &b
	}
	return enabled, current
}

// Form is the phone's in-app report (feedback-report-fields.tsx FeedbackSubmissionForm, Android FeedbackPage): a type and the 附带诊断信息 switch, the text with its N / 500 count, and a full-width submit. It sends through msime_client_account's feedback operation; the diagnostics are built when it sends, so they describe the state the user reports from. Editing after a report makes the button usable again.
func Form(cx *core.Scope) []core.Node {
	c := caps.Use(cx)
	client := rust.Use(cx)
	store := prefs.Use(cx)
	shell := platform.Use(cx)
	paths := hostenv.UsePaths(cx)
	app := appinfo.UseApp(cx)
	kind := core.NewSignal(cx, "bug")
	attach := core.NewSignal(cx, false)
	text := core.NewSignal(cx, "")
	sending := core.NewSignal(cx, false)
	sent := core.NewSignal(cx, false)
	failure := core.NewSignal(cx, "")
	ready := func() bool {
		t := text.Get()
		return !sending.Get() && !sent.Get() && strings.TrimSpace(t) != "" && UTF16Length(t) <= MaxSubmission
	}
	submit := func() {
		if !core.Untracked(cx, ready) || client == nil {
			return
		}
		sending.Set(true)
		failure.Set("")
		values := map[string]string{}
		if store != nil {
			for _, key := range []string{"scheme", "touch_keyboard_layout", "global_theme"} {
				values[key] = prefs.String(store, key, "")()
			}
		}
		action := Submission{Operation: "feedback", Type: kind.GetUntracked(), Text: strings.TrimSpace(text.GetUntracked()),
			Platform: c.Platform, AppVersion: core.Untracked(cx, app).Version, Edition: appinfo.EditionOf(c).ID}
		withDiagnostics := attach.GetUntracked()
		rust.Do(cx, func(ctx context.Context) error {
			if withDiagnostics {
				enabled, current := imeStatus(ctx, shell)
				action.Diagnostics = Diagnostics(c, action.AppVersion, values, enabled, current)
			}
			var directory, agent string
			if !c.Mobile && paths.AccountDirectory != "" {
				directory, agent = paths.AccountDirectory, caps.ClientAgent(ctx, client, c)
			}
			return client.Call(ctx, MethodAccount, caps.AccountRequest(action, directory, agent), nil)
		}, func(err error) {
			sending.Set(false)
			if err != nil {
				failure.Set(submissionFailure(cx, err))
				return
			}
			sent.Set(true)
		})
	}
	types := []ui.Option[string]{
		{Value: "bug", Label: locales.TypeBug(cx), TestID: "type-bug"},
		{Value: "suggestion", Label: locales.TypeSuggestion(cx), TestID: "type-suggestion"},
		{Value: "dictionary", Label: locales.TypeDictionary(cx), TestID: "type-dictionary"},
	}
	counter := func() string {
		return locales.Counter(cx, strconv.Itoa(UTF16Length(text.Get())), strconv.Itoa(MaxSubmission))
	}
	status := func() string {
		if sent.Get() {
			return locales.Thanks(cx)
		}
		return ""
	}
	return []core.Node{
		row.Group{Title: locales.FormTypeGroup(cx), TestID: "form-type", Rows: []core.Node{
			selectrow.Row[string]{Title: locales.FormType(cx), Options: types, Value: kind.Get, OnChange: kind.Set, TestID: "form-kind"},
			switchrow.Row{Title: locales.Attach(cx), Help: []string{locales.AttachHelp(cx)}, Checked: attach.Get, OnChange: attach.Set, TestID: "form-attach"},
		}},
		row.Group{Title: locales.FormTextGroup(cx), TestID: "form-text", Rows: []core.Node{
			row.Row{Title: locales.FormTextGroup(cx), Status: counter, Problem: failure.Get, Stacked: true, TestID: "form-detail",
				Control: core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
					ui.Input{Value: text.Get, OnChange: func(v string) {
						text.Set(v)
						sent.Set(false)
						failure.Set("")
					}, Multiline: true, MaxLength: MaxSubmission, Placeholder: locales.FormPlaceholder(cx), Label: locales.FormTextGroup(cx),
						TestID: "form-input", Style: core.Style{MinHeight: core.Pt(120)}},
					appinfo.Button{Text: func() string {
						switch {
						case sent.Get():
							return locales.Submitted(cx)
						case sending.Get():
							return locales.Submitting(cx)
						}
						return locales.Submit(cx)
					}, Disabled: func() bool { return !ready() }, OnPress: submit, TestID: "form-submit"},
					core.Show{When: func() bool { return status() != "" }, Then: func(cx *core.Scope) core.Node {
						t := ui.Textf(status, 12, ui.Regular, ui.ColorsOf(cx).Muted)
						t.TestID = "form-result"
						return t
					}},
				}}},
		}},
	}
}
