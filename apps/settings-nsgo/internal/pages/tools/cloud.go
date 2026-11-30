package tools

import (
	"context"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/rust"
)

// cloudRequester sends the settings window's own cloud clipboard actions by the route the preferences choose (cloud_clipboard_source): the user's relay or WebDAV drive through relay_cloud_clipboard, with its key ring in the account directory, else the account through account_cloud_clipboard, by the account directory on desktop and the injected session store on phones. Phones do not reach a relay from here: Android keeps the relay's key ring in AndroidKeyStore itself, so a configured relay answers relay_unsupported and nothing goes to the account.
type cloudRequester struct {
	client      *rust.Client
	mobile      bool
	account     string
	preferences string
}

// newCloudRequester is the cloud clipboard of this host, ok false where it has none: no account method, or no account directory on desktop and no session store on phones.
func newCloudRequester(client *rust.Client, env hostenv.Env, paths hostenv.Paths) (cloudRequester, bool) {
	r := cloudRequester{client: client, mobile: env.Mobile, account: paths.AccountDirectory, preferences: paths.PreferencesDirectory}
	if !client.Has(MethodAccountCloud) {
		return r, false
	}
	if env.Mobile {
		return r, env.SessionStore != 0
	}
	return r, r.account != "" && r.preferences != ""
}

// relaySupported reports whether this host can send through a relay.
func (r cloudRequester) relaySupported() bool { return !r.mobile && r.client.Has(MethodRelayCloud) }

// source is cloud_clipboard_source's answer.
type source struct {
	Source   string `json:"source"`
	Backend  string `json:"backend"`
	Revision *int64 `json:"revision"`
}

func (r cloudRequester) request(ctx context.Context, action map[string]any, out any) error {
	var src source
	if r.client.Has(MethodCloudSource) {
		if err := r.client.Call(ctx, MethodCloudSource, r.preferences, &src); err != nil {
			return err
		}
	}
	if src.Source == "relay" {
		if !r.relaySupported() {
			return &rust.Error{Code: "relay_unsupported"}
		}
		params := map[string]any{"preferences_directory": r.preferences, "directory": r.account, "action": action}
		if src.Revision != nil {
			params["expected_revision"] = *src.Revision
		}
		return r.client.Call(ctx, MethodRelayCloud, params, out)
	}
	params := map[string]any{"action": action, "preferences_directory": r.preferences}
	if !r.mobile {
		params["directory"] = r.account
	}
	return r.client.Call(ctx, MethodAccountCloud, params, out)
}

// listAnswer is the part of a list answer the page reads.
type listAnswer struct {
	Enabled *bool `json:"enabled"`
	E2E     *struct {
		Status string `json:"status"`
	} `json:"e2e"`
}

// cloud is sending history entries to the cloud clipboard (use-clipboard-history-cloud.ts): one check of the route's availability while the list shows, again whenever the saved route changes, and one send at a time whose blocking failures change the availability.
type cloud struct {
	cx           *core.Scope
	r            cloudRequester
	availability *core.Signal[Availability]
	notice       *core.Signal[string]
	sending      *core.Signal[bool]
	// gen numbers the checks; a send or a check answered for an older route changes nothing.
	gen uint64
}

func newCloud(cx *core.Scope, r cloudRequester, shown func() bool, route func() string) *cloud {
	c := &cloud{cx: cx, r: r, availability: core.NewSignal(cx, Checking), notice: core.NewSignal(cx, ""), sending: core.NewSignal(cx, false)}
	cx.Effect(func() {
		visible := shown()
		route()
		core.Untracked(cx, func() bool {
			c.gen++
			c.availability.Set(Checking)
			c.notice.Set("")
			c.sending.Set(false)
			if visible {
				c.check()
			}
			return true
		})
	})
	return c
}

func (c *cloud) check() {
	gen := c.gen
	var answer listAnswer
	rust.Do(c.cx, func(ctx context.Context) error {
		return c.r.request(ctx, map[string]any{"operation": "list", "search": ""}, &answer)
	}, func(err error) {
		if gen != c.gen {
			return
		}
		if err != nil {
			c.availability.Set(Failure(err))
			return
		}
		status := ""
		if answer.E2E != nil {
			status = answer.E2E.Status
		}
		c.availability.Set(listAvailability(answer.Enabled, status))
	})
}

// note is the group's status line: the outcome of the last send, else why sending is blocked.
func (c *cloud) note() string {
	if n := c.notice.Get(); n != "" {
		return n
	}
	return AvailabilityNote(locales.For(c.cx), c.availability.Get())
}

func (c *cloud) canSend() bool { return c.availability.Get() == Ready && !c.sending.Get() }

func (c *cloud) send(text string) {
	if c.availability.GetUntracked() != Ready || c.sending.GetUntracked() {
		return
	}
	m := locales.For(c.cx)
	if utf16Length(text) > CloudMaxUTF16 {
		c.notice.Set(m.CloudTooLong(strconv.Itoa(CloudMaxUTF16)))
		return
	}
	gen := c.gen
	c.sending.Set(true)
	c.notice.Set(m.CloudSending())
	rust.Do(c.cx, func(ctx context.Context) error {
		return c.r.request(ctx, map[string]any{"operation": "add", "text": text}, nil)
	}, func(err error) {
		if gen != c.gen {
			return
		}
		c.sending.Set(false)
		if err == nil {
			c.notice.Set(m.CloudSent())
			return
		}
		// A blocking failure has the user act first; an ordinary service failure may be retried.
		if f := Failure(err); f != Unavailable {
			c.notice.Set("")
			c.availability.Set(f)
			return
		}
		c.notice.Set(CloudErrorMessage(m, err, m.CloudSendFailed()))
	})
}
