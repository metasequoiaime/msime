package about

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
)

// Update check methods: update_check runs as a job (the network may take its ten seconds per request, and more), update_pending reads what the background check recorded (Linux only, which has one).
const (
	MethodUpdateCheck   = "update_check"
	MethodUpdatePending = "update_pending"
)

// Channels are the update channels the preference update_channel takes; any other value reads as stable (update-manifest.ts updateChannelOf).
var Channels = []string{"stable", "beta", "nightly"}

// ChannelOf is the channel a preference value names.
func ChannelOf(v string) string {
	for _, c := range Channels {
		if c == v {
			return c
		}
	}
	return "stable"
}

// CheckRequest is update_check's request and, with Directory, update_pending's.
type CheckRequest struct {
	Directory      string `json:"directory,omitempty"`
	Platform       string `json:"platform"`
	CurrentVersion string `json:"current_version"`
	Edition        string `json:"edition,omitempty"`
	Arch           string `json:"arch,omitempty"`
	Channel        string `json:"channel,omitempty"`
}

// HostUpdate is a release as client-services' update_check reports it.
type HostUpdate struct {
	Version struct {
		Display string `json:"display"`
	} `json:"version"`
	ReleaseURL      string          `json:"release_url"`
	InstallerName   *string         `json:"installer_name"`
	InstallerSHA256 *string         `json:"installer_sha256"`
	Signed          *bool           `json:"signed"`
	Channel         string          `json:"channel"`
	BuildRun        json.RawMessage `json:"build_run"`
}

// CheckResult is update_check's value: available or current with the release, or none when the platform has no release yet. update_pending answers the same shape, or null.
type CheckResult struct {
	Status string      `json:"status"`
	Update *HostUpdate `json:"update"`
}

// Update is a release the page can show safely (update-manifest.ts ValidatedUpdate).
type Update struct {
	Version         string
	ReleaseURL      string
	InstallerName   string
	InstallerSHA256 string
	// Signed is nil where the platform does not say.
	Signed   *bool
	Channel  string
	BuildRun int64
	HasRun   bool
}

var (
	versionShape       = regexp.MustCompile(`(?i)^v?(\d+(?:\.\d+)*)(?:[-+].*)?$`)
	sha256Shape        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	installerNameShape = regexp.MustCompile(`^[A-Za-z0-9][\w.+~-]*$`)
	unsafeURLCharacter = regexp.MustCompile("[\\s\"'`<>\\\\|&]")
	releaseTagURL      = regexp.MustCompile(`^https://github\.com/metasequoiaime/([\w.-]+)/releases/tag/([\w.+-]+)$`)
	editionIDShape     = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
)

// FromHost turns a host release into one the page shows, or false when it cannot be shown safely: the release page must be a tag page of the project's repository, and values that do not look like an installer name or a digest are dropped. The Rust check guarantees this already; the page does not trust a URL it will open unconditionally.
func FromHost(h *HostUpdate) (Update, bool) {
	if h == nil || !strings.HasPrefix(h.ReleaseURL, appinfo.ReleasesPageURL+"/tag/") || unsafeURLCharacter.MatchString(h.ReleaseURL) {
		return Update{}, false
	}
	m := versionShape.FindStringSubmatch(strings.TrimSpace(h.Version.Display))
	if m == nil {
		return Update{}, false
	}
	u := Update{Version: m[1], ReleaseURL: h.ReleaseURL, Signed: h.Signed, Channel: ChannelOf(h.Channel)}
	if h.InstallerName != nil && installerNameShape.MatchString(*h.InstallerName) {
		u.InstallerName = *h.InstallerName
	}
	if h.InstallerSHA256 != nil && sha256Shape.MatchString(*h.InstallerSHA256) {
		u.InstallerSHA256 = *h.InstallerSHA256
	}
	if run, err := strconv.ParseInt(string(h.BuildRun), 10, 64); err == nil && run >= 0 && run <= 1<<53-1 {
		u.BuildRun, u.HasRun = run, true
	}
	return u, true
}

// MirrorURL is the installer on the mirror in China, the same file the page's SHA256 is for, or "" when the release page is not a tag or no installer was picked.
func MirrorURL(u Update) string {
	m := releaseTagURL.FindStringSubmatch(u.ReleaseURL)
	if m == nil || u.InstallerName == "" {
		return ""
	}
	return appinfo.DownloadMirrorPrefix + "https://github.com/metasequoiaime/" + m[1] + "/releases/download/" + m[2] + "/" + u.InstallerName
}

// Trust is what the page says about checking an installer: a warning, and the digest with the command that verifies it.
type Trust struct {
	Warning string
	SHA256  string
	Command string
}

// editionInstallerPrefix is the Windows installer name prefix of an edition (client-services update_check's edition_installer_prefix).
func editionInstallerPrefix(edition string) string {
	if edition == "" {
		edition = "full"
	}
	if !editionIDShape.MatchString(edition) {
		return ""
	}
	return "MetasequoiaIME-" + strings.ToUpper(edition[:1]) + edition[1:] + "_Setup_v"
}

// TrustMessages are the texts InstallerTrust words its warnings with.
type TrustMessages struct {
	UnsignedLinux, UnsignedLinuxNoDigest, UnsignedWindows, UnsignedWindowsVerify string
	UnsignedWindowsNoDigest                                                      func(name string) string
	VersionPlaceholder                                                           string
}

// InstallerTrust is update-manifest.ts describeInstallerTrust: on Linux sha256sum of the picked package, on Windows Get-FileHash of the installer, with the warnings an unsigned build needs.
func InstallerTrust(u Update, platform, edition string, m TrustMessages) Trust {
	unsigned := u.Signed != nil && !*u.Signed
	if platform == hostenv.PlatformLinux {
		if u.InstallerName != "" && u.InstallerSHA256 != "" {
			t := Trust{SHA256: u.InstallerSHA256, Command: "sha256sum " + u.InstallerName}
			if unsigned {
				t.Warning = m.UnsignedLinux
			}
			return t
		}
		if unsigned {
			return Trust{Warning: m.UnsignedLinuxNoDigest}
		}
		return Trust{}
	}
	name := u.InstallerName
	if name == "" {
		prefix := editionInstallerPrefix(edition)
		if prefix == "" {
			prefix = "MetasequoiaIME-Full_Setup_v"
		}
		name = prefix + m.VersionPlaceholder + ".exe"
	}
	if unsigned && u.InstallerSHA256 == "" {
		return Trust{Warning: m.UnsignedWindows + m.UnsignedWindowsNoDigest(name)}
	}
	t := Trust{}
	if unsigned {
		t.Warning = m.UnsignedWindows + m.UnsignedWindowsVerify
	}
	if u.InstallerSHA256 != "" {
		t.SHA256, t.Command = u.InstallerSHA256, `Get-FileHash .\`+name+" -Algorithm SHA256"
	}
	return t
}
