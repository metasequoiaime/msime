package about

import (
	"context"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// ChannelKey is the preference holding the update channel (client-core UpdateChannel).
const ChannelKey = "update_channel"

// describe is how the page names a release (update-manifest.ts describeUpdateVersion): the version for stable, 测试版 vX for beta, 每日构建 vX（构建 N） for nightly, whose build number tells a new nightly of the same version apart.
func describe(cx *core.Scope, u Update) string {
	v := "v" + u.Version
	switch u.Channel {
	case "beta":
		return locales.VersionBeta(cx, v)
	case "nightly":
		if u.HasRun {
			return locales.VersionNightlyRun(cx, v, strconv.FormatInt(u.BuildRun, 10))
		}
		return locales.VersionNightly(cx, v)
	}
	return v
}

// updates is the version panel's update check (use-update-check.ts): the release the background check recorded, shown at once, and a manual check that runs as a job so a slow network never holds the page.
type updates struct {
	cx        *core.Scope
	client    *rust.Client
	caps      caps.Caps
	paths     hostenv.Paths
	app       func() appinfo.App
	known     func() bool
	channel   func() string
	showsChan bool

	status   *core.Signal[string]
	busy     *core.Signal[bool]
	found    *core.Signal[*Update]
	recorded *core.Signal[bool]
	// generation counts resets; an answer of an older one is dropped.
	generation int
	manual     bool
}

// checkSupported reports whether this host checks for updates here: Linux and Windows through update_check, macOS in the legacy settings, whose Sparkle updater needs the Tauri bundle.
func checkSupported(c caps.Caps) bool {
	switch c.Platform {
	case hostenv.PlatformLinux, hostenv.PlatformWindows:
		return true
	case hostenv.PlatformMacOS:
		return c.Can(platform.CanOpenLegacy)
	}
	return false
}

// channelShown reports whether the host offers the update channel: macOS and Linux.
func channelShown(c caps.Caps) bool {
	return c.Platform == hostenv.PlatformMacOS || c.Platform == hostenv.PlatformLinux
}

// newUpdates makes the page's update check on the page's own scope, so a check and its result outlive a switch of tabs.
func newUpdates(cx *core.Scope, c caps.Caps) *updates {
	app, known := appinfo.UseAppState(cx)
	u := &updates{cx: cx, client: rust.Use(cx), caps: c, paths: hostenv.UsePaths(cx), app: app, known: known, showsChan: channelShown(c),
		status: core.NewSignal(cx, ""), busy: core.NewSignal(cx, false), found: core.NewSignal[*Update](cx, nil), recorded: core.NewSignal(cx, false)}
	store := prefs.Use(cx)
	u.channel = func() string { return "" }
	channelReady := func() bool { return true }
	if u.showsChan && store != nil {
		get := prefs.String(store, ChannelKey, "stable")
		u.channel = func() string { return ChannelOf(get()) }
		channelReady = func() bool { return store.State() == prefs.Ready }
	}
	// The record is read once the version and the channel are known, and again whenever either changes: a change of channel drops what the old one found.
	read, last := false, ""
	cx.Effect(func() {
		if !known() || !channelReady() {
			return
		}
		channel, version := u.channel(), app().Version
		key := channel + "\x00" + version
		if read && key == last {
			return
		}
		if read {
			u.reset()
		}
		read, last = true, key
		core.Untracked(cx, func() struct{} { u.readPending(channel, version); return struct{}{} })
	})
	return u
}

var updatesKey = core.NewKey[*updates]("msime.about.updates", nil)

func (u *updates) reset() {
	u.generation++
	u.manual = false
	u.busy.Set(false)
	u.status.Set("")
	u.found.Set(nil)
	u.recorded.Set(false)
}

func (u *updates) request(channel, version string) CheckRequest {
	r := CheckRequest{Platform: u.caps.Platform, CurrentVersion: version, Edition: appinfo.EditionOf(u.caps).ID, Arch: u.caps.String("arch")}
	if u.showsChan {
		r.Channel = channel
	}
	return r
}

// readPending shows what the background check recorded (Linux, the only desktop with one), unless a manual check took over meanwhile.
func (u *updates) readPending(channel, version string) {
	if u.client == nil || u.caps.Platform != hostenv.PlatformLinux || u.paths.StateDirectory == "" || !u.client.Has(MethodUpdatePending) {
		return
	}
	req := u.request(channel, version)
	req.Directory = u.paths.StateDirectory
	generation := u.generation
	var result *CheckResult
	rust.Do(u.cx, func(ctx context.Context) error { return u.client.Call(ctx, MethodUpdatePending, req, &result) }, func(err error) {
		if err != nil || generation != u.generation || u.manual || result == nil || result.Status != "available" {
			return
		}
		update, ok := FromHost(result.Update)
		if !ok {
			return
		}
		u.recorded.Set(true)
		if u.found.GetUntracked() == nil {
			u.found.Set(&update)
		}
		if u.status.GetUntracked() == "" {
			u.status.Set(locales.Found(u.cx, describe(u.cx, update)))
		}
	})
}

// check runs the manual check. On macOS it opens the legacy settings' about page, where Sparkle checks.
func (u *updates) check() {
	if u.busy.GetUntracked() {
		return
	}
	if u.caps.Platform == hostenv.PlatformMacOS {
		u.status.Set("")
		legacy.Open(u.cx, legacy.Route(ID), func(err error) {
			if err != nil {
				u.status.Set(locales.LegacyFailed(u.cx, err.Error()))
			}
		})
		return
	}
	if u.client == nil {
		return
	}
	u.manual = true
	u.found.Set(nil)
	u.recorded.Set(false)
	u.status.Set("")
	u.busy.Set(true)
	generation := u.generation
	req := u.request(core.Untracked(u.cx, u.channel), core.Untracked(u.cx, u.app).Version)
	var result CheckResult
	rust.Do(u.cx, func(ctx context.Context) error {
		job, err := u.client.Start(ctx, MethodUpdateCheck, req)
		if err != nil {
			return err
		}
		return job.Wait(ctx, &result)
	}, func(err error) {
		if generation != u.generation {
			return
		}
		u.busy.Set(false)
		if err != nil {
			u.status.Set(locales.CheckFailed(u.cx))
			return
		}
		if result.Status == "none" {
			u.status.Set(locales.NoRelease(u.cx))
			return
		}
		update, ok := FromHost(result.Update)
		switch {
		case !ok || (result.Status != "available" && result.Status != "current"):
			u.status.Set(locales.CheckFailed(u.cx))
		case result.Status == "available":
			u.found.Set(&update)
			u.status.Set(locales.Found(u.cx, describe(u.cx, update)))
		default:
			u.status.Set(locales.Latest(u.cx))
		}
	})
}

// stale reports whether the release shown is a recorded beta or nightly, whose installer may have been replaced since the record (a nightly re-uploads every day, a rerun beta replaces its installer): its mirror link and digest are left out until a manual check.
func (u *updates) stale() bool {
	f := u.found.Get()
	return f != nil && u.recorded.Get() && f.Channel != "stable"
}

// versionPanel is 版本更新: the brand, the running version with the check, the channel, a found release and the other platforms.
func versionPanel(cx *core.Scope, c caps.Caps) []core.Node {
	u := updatesKey.Use(cx)
	if u == nil {
		u = newUpdates(cx, c)
	}
	app := u.app
	store := prefs.Use(cx)
	problem := core.NewSignal(cx, "")
	versionText := func() string {
		return appinfo.FormatVersion(app(), func(date string) string { return locales.Released(cx, date) })
	}
	current := row.Row{Title: locales.CurrentVersion(cx), Status: func() string {
		if s := u.status.Get(); s != "" {
			return versionText() + "\n" + s
		}
		return versionText()
	}, TestID: "current-version"}
	if checkSupported(c) {
		if c.Platform == hostenv.PlatformMacOS {
			current.Help = []string{locales.CheckUpdateMacOSHelp(cx)}
		}
		current.Control = appinfo.Button{Text: func() string {
			if u.busy.Get() {
				return locales.Checking(cx)
			}
			return locales.CheckUpdate(cx)
		}, Variant: ui.ButtonSecondary, Disabled: func() bool { return u.busy.Get() || !u.known() }, OnPress: u.check, TestID: "check-update"}
	}
	rows := []core.Node{current}
	if u.showsChan && store != nil {
		help := []string{locales.ChannelHelp(cx)}
		if c.Platform == hostenv.PlatformLinux {
			help = append(help, locales.ChannelHelpLinux(cx))
		}
		rows = append(rows, selectrow.Row[string]{Title: locales.Channel(cx), Help: help, TestID: "channel",
			Options: []ui.Option[string]{
				{Value: "stable", Label: locales.ChannelStable(cx), TestID: "channel-stable"},
				{Value: "beta", Label: locales.ChannelBeta(cx), TestID: "channel-beta"},
				{Value: "nightly", Label: locales.ChannelNightly(cx), TestID: "channel-nightly"},
			},
			Value:    u.channel,
			OnChange: func(v string) { store.Set(ChannelKey, ChannelOf(v)) },
			Disabled: func() bool { return store.State() != prefs.Ready },
		})
	}
	rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
		if found := u.found.Get(); found != nil {
			return foundRow(cx, c, *found, u, problem)
		}
		return nil
	}))
	if !c.Mobile && c.Can(platform.CanOpenURL) {
		rows = append(rows,
			linkRow(cx, "other-platforms", locales.OtherPlatforms(cx), locales.OtherPlatformsHelp(cx), appinfo.DownloadURL),
			linkRow(cx, "history", locales.History(cx), locales.HistoryHelp(cx), appinfo.ReleasesPageURL))
	}
	return []core.Node{
		hero(cx, c),
		row.Group{Title: locales.VersionGroup(cx), Rows: rows, Note: problem.Get, TestID: "version"},
	}
}

// foundRow is the release a check or the background record found: what it is, how to verify its installer, and where to get it.
func foundRow(cx *core.Scope, c caps.Caps, update Update, u *updates, problem *core.Signal[string]) core.Node {
	messages := TrustMessages{UnsignedLinux: locales.UnsignedLinux(cx), UnsignedLinuxNoDigest: locales.UnsignedLinuxNoDigest(cx),
		UnsignedWindows: locales.UnsignedWindows(cx), UnsignedWindowsVerify: locales.UnsignedWindowsVerify(cx),
		UnsignedWindowsNoDigest: func(name string) string { return locales.UnsignedWindowsNoDigest(cx, name) }, VersionPlaceholder: locales.VersionPlaceholder(cx)}
	edition := appinfo.EditionOf(c).ID
	status := func() string {
		lines := locales.Released2(cx, describe(cx, update))
		if u.stale() {
			return lines + "\n" + locales.StaleHelp(cx)
		}
		trust := InstallerTrust(update, c.Platform, edition, messages)
		if trust.Warning != "" {
			lines += "\n" + trust.Warning
		}
		if trust.SHA256 != "" {
			lines += "\n" + locales.Sha256(cx, trust.SHA256) + "\n" + locales.VerifyCommand(cx, trust.Command)
		}
		return lines
	}
	// The download page lists stable releases only; betas and nightlies are on their own GitHub release pages.
	target, label := appinfo.DownloadURL, locales.ToDownload(cx)
	if update.Channel != "stable" {
		target, label = update.ReleaseURL, locales.ToRelease(cx)
	}
	var buttons []core.Node
	if c.Can(platform.CanOpenURL) {
		buttons = append(buttons, core.Show{When: func() bool { return !u.stale() && MirrorURL(update) != "" }, Then: func(*core.Scope) core.Node {
			return ui.Button{Text: locales.Mirror(cx), Variant: ui.ButtonSecondary, TestID: "mirror",
				OnPress: func() { openURL(cx, MirrorURL(update), problem.Set) }}
		}}, ui.Button{Text: label, TestID: "download", OnPress: func() { openURL(cx, target, problem.Set) }})
	}
	return row.Row{Title: locales.NewRelease(cx), Status: status, Stacked: true, TestID: "found",
		Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: buttons}}
}

// linkRow is a row opening a page of the project's site in the browser.
func linkRow(cx *core.Scope, id, title, help, target string) core.Node {
	problem := core.NewSignal(cx, "")
	r := row.Row{Title: title, Problem: problem.Get, TestID: id,
		Control: ui.Button{Text: locales.Open(cx), Variant: ui.ButtonGhost, TestID: id + "-button", OnPress: func() { openURL(cx, target, problem.Set) }}}
	if help != "" {
		r.Help = []string{help}
	}
	return r
}

// openURL opens target off the graph goroutine and reports a failure through fail.
func openURL(cx *core.Scope, target string, fail func(string)) {
	shell := platform.Use(cx)
	fail("")
	rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, target) }, func(err error) {
		if err != nil {
			fail(locales.OpenFailed(cx))
		}
	})
}

// hero is the brand header in a group of its own (about-hero-section.tsx): the product's names and the platform's line.
func hero(cx *core.Scope, c caps.Caps) core.Node {
	colors := ui.ColorsOf(cx)
	var line string
	switch c.Platform {
	case hostenv.PlatformMacOS:
		line = locales.AboutMacOS(cx)
	case hostenv.PlatformLinux:
		line = locales.AboutLinux(cx)
	case hostenv.PlatformIOS:
		line = locales.AboutIOS(cx)
	case hostenv.PlatformAndroid:
		line = locales.AboutAndroid(cx)
	default:
		line = locales.AboutWindows(cx)
	}
	eyebrow := ui.Text(locales.Eyebrow(cx), 11, ui.Semibold, colors.Accent)
	title := ui.Text(locales.Product(cx), 22, ui.Semibold, colors.Text)
	title.Role = core.RoleHeader
	description := ui.Text(line, 13, ui.Regular, colors.Muted)
	description.TestID = "hero-description"
	return row.Group{TestID: "hero", Rows: []core.Node{core.View{Style: core.Style{Gap: 4, Padding: core.All(16)}, Children: []core.Node{eyebrow, title, description}}}}
}
