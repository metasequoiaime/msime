package account

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// Channels of the verification code sign-in.
const (
	ChannelEmail = "email"
	ChannelPhone = "phone"
)

// ResendInterval is how long after a code was sent another may be asked for.
const ResendInterval = 60 * time.Second

// CodeDigits keeps the digits of a typed code, at most six (AccountVerificationCodeField).
func CodeDigits(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
			if n++; n == 6 {
				break
			}
		}
	}
	return b.String()
}

// SixDigits reports whether code is a whole verification code.
func SixDigits(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ResendSeconds is the countdown before another code may be asked for: the seconds left, rounded up, 0 once it may.
func ResendSeconds(resendAt, now time.Time) int {
	left := resendAt.Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + time.Second - 1) / time.Second)
}

// signIn is the sign-in card's state: the verification code channel and its challenge, the Google browser sign-in and the consent (useAccountVerification, useAccountGoogleLogin, useLoginConsent).
type signIn struct {
	p *page

	channel   *core.Signal[string]
	target    *core.Signal[string]
	code      *core.Signal[string]
	challenge *core.Signal[*Challenge]
	expiresAt *core.Signal[time.Time]
	resendAt  *core.Signal[time.Time]
	now       *core.Signal[time.Time]
	ticking   bool

	googleWaiting *core.Signal[bool]
	mu            sync.Mutex
	job           *rust.Job
	cancelAsked   bool

	agreed    *core.Signal[bool]
	prompting *core.Signal[bool]
}

func newSignIn(p *page) *signIn {
	cx := p.cx
	return &signIn{p: p,
		channel: core.NewSignal(cx, ""), target: core.NewSignal(cx, ""), code: core.NewSignal(cx, ""),
		challenge: core.NewSignal[*Challenge](cx, nil),
		expiresAt: core.NewSignalFunc(cx, time.Time{}, time.Time.Equal), resendAt: core.NewSignalFunc(cx, time.Time{}, time.Time.Equal),
		now:           core.NewSignalFunc(cx, cx.Now(), time.Time.Equal),
		googleWaiting: core.NewSignal(cx, false),
		agreed:        core.NewSignal(cx, false), prompting: core.NewSignal(cx, false)}
}

// consent is the explicit agreement to the terms and the privacy policy every sign-in asks for first: without it no request goes out, and the prompt says why.
func (s *signIn) consent() bool {
	if s.agreed.GetUntracked() {
		return true
	}
	s.prompting.Set(true)
	return false
}

func (s *signIn) consentReset() {
	s.agreed.Set(false)
	s.prompting.Set(false)
}

func (s *signIn) setAgreed(v bool) {
	s.agreed.Set(v)
	if v {
		s.prompting.Set(false)
	}
}

// tick keeps now current every second while a challenge lives or the resend countdown runs.
func (s *signIn) tick() {
	if s.ticking {
		return
	}
	s.ticking = true
	var step func()
	step = func() {
		s.now.Set(s.p.cx.Now())
		if s.challenge.GetUntracked() == nil && ResendSeconds(s.resendAt.GetUntracked(), s.now.GetUntracked()) == 0 {
			s.ticking = false
			return
		}
		s.p.cx.AfterFunc(time.Second, step)
	}
	s.p.cx.AfterFunc(time.Second, step)
}

func (s *signIn) resendSeconds() int { return ResendSeconds(s.resendAt.Get(), s.now.Get()) }

func (s *signIn) expired() bool {
	return s.challenge.Get() != nil && !s.expiresAt.Get().After(s.now.Get())
}

func (s *signIn) selectChannel(v string) {
	s.cancelGoogle()
	s.channel.Set(v)
	s.target.Set("")
	s.code.Set("")
	s.challenge.Set(nil)
	s.p.failure.Set("")
	s.p.notice.Set("")
}

func (s *signIn) updateTarget(v string) {
	s.target.Set(v)
	s.challenge.Set(nil)
	s.code.Set("")
}

// sendCode asks for a code to the typed address or number.
func (s *signIn) sendCode() {
	if !s.consent() {
		return
	}
	channel := s.channel.GetUntracked()
	target := strings.TrimSpace(s.target.GetUntracked())
	if channel == "" {
		return
	}
	var c Challenge
	a := s.p.api
	s.p.run(func(ctx context.Context) error {
		if target == "" {
			return errInvalid
		}
		var err error
		c, err = a.requestCode(ctx, channel, target)
		return err
	}, func() {
		now := s.p.cx.Now()
		s.now.Set(now)
		s.challenge.Set(&c)
		s.expiresAt.Set(now.Add(time.Duration(c.ExpiresIn) * time.Second))
		s.resendAt.Set(now.Add(ResendInterval))
		s.code.Set("")
		s.p.notice.Set(locales.CodeSent(s.p.cx))
		s.tick()
	}, false)
}

// signInWithCode trades the typed code for a session, then reads the profile.
func (s *signIn) signInWithCode() {
	if !s.consent() {
		return
	}
	c := s.challenge.GetUntracked()
	code := s.code.GetUntracked()
	expired := c == nil || !s.expiresAt.GetUntracked().After(s.p.cx.Now())
	a := s.p.api
	var user User
	var prof *Profile
	var profErr error
	s.p.run(func(ctx context.Context) error {
		if expired || !SixDigits(code) {
			return errInvalid
		}
		var err error
		if user, err = a.login(ctx, c.ChallengeID, code); err != nil {
			return err
		}
		prof, profErr = profileOf(ctx, a)
		return nil
	}, func() {
		s.channel.Set("")
		s.challenge.Set(nil)
		s.code.Set("")
		s.p.finishSignIn(user, prof, profErr)
	}, false)
}

func profileOf(ctx context.Context, a api) (*Profile, error) {
	prof, err := a.profile(ctx)
	if err != nil {
		return nil, err
	}
	return &prof, nil
}

// finishSignIn shows a signed-in user and the profile read after it, or why the profile could not be read.
func (p *page) finishSignIn(user User, prof *Profile, profErr error) {
	p.setUser(&user)
	if profErr != nil {
		if !Cancelled(profErr) {
			p.failure.Set(Message(p.cx, profErr))
		}
		return
	}
	if prof != nil {
		p.applyProfile(*prof)
	}
	p.notice.Set(locales.SignedIn(p.cx))
}

// googleOffered reports whether this host can sign in with Google in the browser: the service offers it and the browser opens, on Windows by the core itself, on macOS and Linux through this app's open_url. Phones sign in with Google natively, which this app cannot.
func (s *signIn) googleOffered() bool {
	p := s.p
	if p.mobile || !s.p.providers.Get().Google {
		return false
	}
	switch p.caps.Platform {
	case hostenv.PlatformWindows:
		return true
	case hostenv.PlatformMacOS, hostenv.PlatformLinux:
		return p.caps.Can(platform.CanOpenURL)
	}
	return false
}

// google signs in through the browser, as a job the page can cancel.
func (s *signIn) google() {
	p := s.p
	if p.busy.GetUntracked() || !s.consent() {
		return
	}
	p.busy.Set(true)
	p.failure.Set("")
	p.notice.Set("")
	s.googleWaiting.Set(true)
	s.mu.Lock()
	s.cancelAsked = false
	s.mu.Unlock()
	a := p.api
	var user User
	var prof *Profile
	var profErr error
	rust.Do(p.cx, func(ctx context.Context) error {
		job, err := a.startGoogle(ctx)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.job = job
		asked := s.cancelAsked
		s.mu.Unlock()
		if asked {
			go cancelJob(job)
		}
		var st struct {
			User *User `json:"user"`
		}
		err = job.Wait(ctx, &st)
		s.mu.Lock()
		s.job = nil
		s.mu.Unlock()
		if user, err = signedIn(st.User, err); err != nil {
			return err
		}
		prof, profErr = profileOf(ctx, a)
		return nil
	}, func(err error) {
		p.busy.Set(false)
		s.googleWaiting.Set(false)
		if err != nil {
			if !Cancelled(err) {
				p.failure.Set(Message(p.cx, err))
			}
			return
		}
		p.finishSignIn(user, prof, profErr)
	})
}

func cancelJob(job *rust.Job) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = job.Cancel(ctx)
}

// cancelGoogle ends a browser sign-in still waiting; the sign-in itself then reports the cancellation, which says nothing. A cancel that comes while the job is still being started is sent as soon as it has started.
func (s *signIn) cancelGoogle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil {
		go cancelJob(s.job)
		return
	}
	s.cancelAsked = true
}

// enabledProviders counts the sign-in methods this host can draw.
func (s *signIn) enabledProviders() int {
	pr := s.p.providers.Get()
	n := 0
	for _, on := range []bool{pr.Email, pr.Phone, s.googleOffered()} {
		if on {
			n++
		}
	}
	return n
}

// view is the signed-out card: the methods, or the verification form of the chosen one, and the consent.
func (s *signIn) view(cx *core.Scope) core.Node {
	p := s.p
	colors := ui.ColorsOf(cx)
	title := func() string {
		switch s.channel.Get() {
		case ChannelEmail:
			return locales.EmailSignIn(cx)
		case ChannelPhone:
			return locales.PhoneSignIn(cx)
		}
		return locales.Welcome(cx)
	}
	help := func() string {
		switch {
		case s.channel.Get() != "":
			return locales.CodeHelp(cx)
		case p.mobile:
			return locales.WelcomeHelpMobile(cx)
		case p.syncOffered():
			return locales.WelcomeHelpSync(cx)
		}
		return locales.WelcomeHelp(cx)
	}
	header := core.Dynamic(func(cx *core.Scope) core.Node {
		t := ui.Text(title(), 17, ui.Medium, colors.Text)
		t.Role = core.RoleHeader
		t.TestID = "sign-in-title"
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			ui.Avatar{Name: locales.Mark(cx), Size: 44},
			t, row.Help{Title: title(), Paragraphs: []string{help()}, TestID: "sign-in-help"},
		}}
	})
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if s.channel.Get() != "" {
			return s.form(cx)
		}
		return s.methods(cx)
	})
	return core.View{TestID: "sign-in", Style: core.Style{Gap: 14, Padding: core.All(16), CornerRadius: 12, BorderWidth: 1, BorderColor: colors.Border()},
		Children: []core.Node{header, body, s.consentView(cx)}}
}

func (s *signIn) methods(cx *core.Scope) core.Node {
	p := s.p
	busy := p.busy.Get
	var nodes []core.Node
	if s.googleOffered() {
		nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.Google(cx)
			if s.googleWaiting.Get() {
				text = locales.GoogleWaiting(cx)
			}
			return ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: "google", Disabled: busy, OnPress: s.google}
		}), core.Show{When: s.googleWaiting.Get, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.GoogleCancel(cx), Variant: ui.ButtonGhost, TestID: "google-cancel", OnPress: s.cancelGoogle}
		}})
	}
	pr := p.providers.Get()
	if pr.Email {
		nodes = append(nodes, ui.Button{Text: locales.EmailSignIn(cx), Variant: ui.ButtonSecondary, TestID: "channel-email", OnPress: func() { s.selectChannel(ChannelEmail) }})
	}
	if pr.Phone {
		nodes = append(nodes, ui.Button{Text: locales.PhoneSignIn(cx), Variant: ui.ButtonSecondary, TestID: "channel-phone", OnPress: func() { s.selectChannel(ChannelPhone) }})
	}
	enabled := s.enabledProviders()
	if enabled == 0 {
		nodes = append(nodes, line(cx, func() string {
			switch {
			case p.providersLoaded.Get():
				return locales.NoProviders(cx)
			case p.busy.Get():
				return locales.ProvidersLoading(cx)
			}
			return locales.ProvidersFailed(cx)
		}, false, "providers-status"))
	}
	var footer []core.Node
	if enabled == 0 {
		footer = append(footer, ui.Button{Text: locales.RefreshProviders(cx), Variant: ui.ButtonGhost, TestID: "refresh-providers", Disabled: busy, OnPress: p.refreshProviders})
	}
	if p.sessionUnreadable.Get() {
		footer = append(footer, ui.Button{Text: locales.ClearExpired(cx), Variant: ui.ButtonGhost, TestID: "clear-expired", Disabled: busy, OnPress: p.clearExpired})
	}
	if len(footer) > 0 {
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: footer})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: nodes}
}

// refreshProviders reads the sign-in methods again, offered when none could be drawn.
func (p *page) refreshProviders() {
	if p.busy.GetUntracked() {
		return
	}
	p.providersLoaded.Set(false)
	var v Providers
	p.run(func(ctx context.Context) error {
		var err error
		v, err = p.api.providers(ctx)
		return err
	}, func() { p.applyProviders(v) }, false)
}

// form is the verification code form of the chosen channel (AccountVerificationForm).
func (s *signIn) form(cx *core.Scope) core.Node {
	p := s.p
	busy := p.busy.Get
	email := s.channel.Get() == ChannelEmail
	targetLabel := locales.PhoneTarget(cx)
	keyboard, complete := core.KeyboardPhone, core.AutoCompleteTel
	if email {
		targetLabel = locales.EmailTarget(cx)
		keyboard, complete = core.KeyboardEmail, core.AutoCompleteEmail
	}
	label := func(s string) core.Node { return ui.Text(s, 12, ui.Medium, ui.ColorsOf(cx).Muted) }
	canSignIn := func() bool { return !busy() && !s.expired() && SixDigits(s.code.Get()) }
	request := core.Dynamic(func(cx *core.Scope) core.Node {
		text := locales.RequestCode(cx)
		if n := s.resendSeconds(); n > 0 {
			text = locales.ResendIn(cx, strconv.Itoa(n))
		}
		variant := ui.ButtonPrimary
		if s.challenge.Get() != nil {
			variant = ui.ButtonSecondary
		}
		return ui.Button{Text: text, Variant: variant, TestID: "request-code", OnPress: s.sendCode,
			Disabled: func() bool { return busy() || strings.TrimSpace(s.target.Get()) == "" || s.resendSeconds() > 0 }}
	})
	nodes := []core.Node{
		label(targetLabel),
		ui.Input{Label: targetLabel, TestID: "target", Value: s.target.Get, OnChange: s.updateTarget, Disabled: busy, MaxLength: 320,
			KeyboardType: keyboard, AutoComplete: complete, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone},
		request,
		core.Show{When: func() bool { return s.challenge.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				label(locales.CodeLabel(cx)),
				ui.Input{Label: locales.CodeLabel(cx), TestID: "code", Value: s.code.Get, Disabled: busy, MaxLength: 6,
					KeyboardType: core.KeyboardNumber, AutoComplete: core.AutoCompleteOneTimeCode,
					OnChange: func(v string) { s.code.Set(CodeDigits(v)) },
					OnSubmit: func(string) {
						if core.Untracked(cx, canSignIn) {
							s.signInWithCode()
						}
					}},
				core.Dynamic(func(cx *core.Scope) core.Node {
					text := locales.SignInButton(cx)
					switch {
					case s.expired():
						text = locales.CodeExpired(cx)
					case busy():
						text = locales.SigningIn(cx)
					}
					return ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "sign-in-code", OnPress: s.signInWithCode,
						Disabled: func() bool { return !canSignIn() }}
				}),
			}}
		}},
		line(cx, func() string { return locales.CodePrivate(cx) }, false, "code-private"),
		ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonGhost, TestID: "channel-cancel", Disabled: busy, OnPress: func() { s.channel.Set("") }},
	}
	return core.View{TestID: "verification", Style: core.Style{Gap: 8}, Children: nodes}
}

// consentView is 我已阅读并同意《用户协议》和《隐私政策》, each document opening its page where this host opens URLs, and the prompt after a sign-in without it.
func (s *signIn) consentView(cx *core.Scope) core.Node {
	p := s.p
	colors := ui.ColorsOf(cx)
	doc := func(title, url, id string) core.Node {
		if !p.caps.Can(platform.CanOpenURL) {
			return ui.Text(title, 12.5, ui.Regular, colors.Text)
		}
		return ui.Button{Text: title, Variant: ui.ButtonGhost, TestID: id, OnPress: func() { p.openURL(url) }}
	}
	return core.View{TestID: "consent", Style: core.Style{Gap: 4}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 2}, Children: []core.Node{
			ui.Checkbox{Text: locales.ConsentAgree(cx), Label: locales.ConsentLabel(cx), TestID: "consent-agree", Checked: s.agreed.Get, OnChange: s.setAgreed},
			doc(locales.TermsDoc(cx), TermsURL, "consent-terms"),
			ui.Text(locales.ConsentAnd(cx), 12.5, ui.Regular, colors.Text),
			doc(locales.PrivacyDoc(cx), PrivacyURL, "consent-privacy"),
		}},
		line(cx, func() string {
			if s.prompting.Get() {
				return locales.ConsentPrompt(cx)
			}
			return ""
		}, true, "consent-prompt"),
	}}
}

// firstRune is a name's first character, what an avatar without an image shows.
func firstRune(s string) string {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return string(r)
		}
	}
	return ""
}
