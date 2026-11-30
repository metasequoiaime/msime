package svc

import (
	"io/fs"
	"runtime/debug"
	"strings"
	"time"

	"msime"
	"msime/core/wire"
)

// This file is the support area: support.app_info -> {version, release_date}, the version of the app the settings belong to and its release day, which the about page shows and sends with update_check, feedback and diagnostics (crates/host-api/src/dispatch/ext/support.rs:1-100). host-api registers it on every platform it builds for; the Go core only builds the desktop settings, so the area registers it on macOS, Windows and Linux, where package msime embeds the version files.
//
// The version is the one the release workflow tags the platform with: supportBuildVersion when the build set it, as MSIME_VERSION is set while compiling host-api (support.rs:47-56, :89), else platforms/<os>/version.txt (msime.PlatformVersions, support.rs:20-45), else host-api's own crate version.
//
// The release date is YYYY-MM-DD or null (support.rs:58-80, :90-93): supportBuildReleaseDate when the build set it to a date, as MSIME_RELEASE_DATE is set while compiling (the release script passes it), else the date the build found, which crates/settings-host/build.rs takes from platforms/<os>/release-date.txt and then from the commit date of HEAD (git log -1 --format=%cs). A Go build has neither of the last two at compile time the way a build script does: package msime cannot embed release-date.txt, which only source tarballs hold (//go:embed fails on a pattern without a match), and the HEAD commit comes from the VCS stamp go build records (runtime/debug.ReadBuildInfo, vcs.time). vcs.time is the committer time in UTC without the committer's time zone, while %cs is the calendar date in the committer's own zone, so the date is taken in the local time zone of the process: where that zone is the committer's it is the date Rust baked, and elsewhere it can differ by a day around midnight, where the UTC date would differ for every commit made between midnight and the committer's UTC offset (00:00-09:00 for +0900). A build without VCS stamping (-buildvcs=false, no git, a tree git refuses) has no date, as Rust's has none without git.
//
// The two variables are set with go build -ldflags "-X msime/core/svc.supportBuildVersion=0.7.4 -X msime/core/svc.supportBuildReleaseDate=2026-11-16". The nsgo command builds the settings app with -ldflags of its own and nsgo.yaml has no member that adds -X flags (nsgo cmd/nsgo/project.go:407-436, build.go:448-450), and go build lets the command line -ldflags replace one given in GOFLAGS, so an nsgo build cannot set them: it reports version.txt and the VCS date.

var (
	// supportBuildVersion is the release version the build set, MSIME_VERSION's place; empty when none.
	supportBuildVersion string
	// supportBuildReleaseDate is the release date the build set, MSIME_RELEASE_DATE's place; empty when none.
	supportBuildReleaseDate string
)

// supportCrateVersion is env!("CARGO_PKG_VERSION") of msime-host-api, the workspace version (Cargo.toml:26), the last fallback of the version.
const supportCrateVersion = "0.1.0"

func init() {
	addArea("support", supportRegister)
}

// supportInfo is support.app_info's value as json! writes it: members in key order.
type supportInfo struct {
	ReleaseDate *string `json:"release_date"`
	Version     string  `json:"version"`
}

func supportRegister(c *wire.Core, _ *Deps) {
	platform, ok := supportPlatformVersion()
	if !ok {
		return
	}
	info := supportInfo{
		Version:     supportAppVersion(supportBuildVersion, platform),
		ReleaseDate: supportAppReleaseDate(supportBuildReleaseDate, supportVCSDate()),
	}
	// support.rs:98-109: Origin HostApiExt, no flags, without params.
	Handle(c, Spec{Name: "support.app_info", Shape: wire.ShapeVoid}, func(r *Request) []byte {
		return supportAppInfo(r, info)
	})
}

// supportAppInfo answers support.app_info (app_info, support.rs:82-96): params that do not parse fail as Request::parse fails them, params other than null or {} are refused with "takes no params".
func supportAppInfo(r *Request, info supportInfo) []byte {
	var params any
	if env := r.Parse(&params); env != nil {
		return env
	}
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	return OK(info)
}

// supportPlatformVersion is PLATFORM_VERSION (support.rs:20-45) for the platform this program was built for: the content of its platforms/<os>/version.txt; false where the Go core embeds none.
func supportPlatformVersion() (string, bool) {
	platform, ok := compiledPlatform()
	if !ok {
		return "", false
	}
	data, err := fs.ReadFile(msime.PlatformVersions, "platforms/"+platform.AsStr()+"/version.txt")
	if err != nil {
		return "", false
	}
	return string(data), true
}

// supportAppVersion is app_version (support.rs:47-56): the first of explicit and platform that is not empty once trimmed, trimmed, else the crate version.
func supportAppVersion(explicit, platform string) string {
	for _, v := range []string{explicit, platform} {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return supportCrateVersion
}

// supportReleaseDate is release_date (support.rs:58-76): value trimmed, when it is a four-digit year, a month 01-12 and a day 01-31 joined by '-'.
func supportReleaseDate(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return "", false
	}
	for i := range len(value) {
		if i != 4 && i != 7 && (value[i] < '0' || value[i] > '9') {
			return "", false
		}
	}
	month := int(value[5]-'0')*10 + int(value[6]-'0')
	day := int(value[8]-'0')*10 + int(value[9]-'0')
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	return value, true
}

// supportAppReleaseDate is app_release_date (support.rs:78-80): the explicit date when it is one, else the embedded one, else none.
func supportAppReleaseDate(explicit, embedded string) *string {
	for _, v := range []string{explicit, embedded} {
		if date, ok := supportReleaseDate(v); ok {
			return &date
		}
	}
	return nil
}

// supportVCSDate is the calendar date, in the local time zone, of the commit go build stamped (vcs.time); empty without a stamp.
func supportVCSDate() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return supportVCSDateOf(info.Settings, time.Local)
}

// supportVCSDateOf is supportVCSDate over the settings of a build: vcs.time, an RFC 3339 time, as its date in zone.
func supportVCSDateOf(settings []debug.BuildSetting, zone *time.Location) string {
	for _, s := range settings {
		if s.Key != "vcs.time" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, s.Value)
		if err != nil {
			return ""
		}
		return at.In(zone).Format(time.DateOnly)
	}
	return ""
}
