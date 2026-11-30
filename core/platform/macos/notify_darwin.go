//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ebitengine/purego/objc"

	"msime/core/base/pathtrust"
	"msime/core/edition"
)

// The distributed notifications the settings app posts to the macOS input method, as InputController.mm listens for them (crates/host-macos/src/lib.rs:86-91).
const (
	// DictionaryMaintenanceNotification asks the input method to let go of its dictionary sessions now, once a quiesce lease is up (DICTIONARY_MAINTENANCE_NOTIFICATION).
	DictionaryMaintenanceNotification = "MSIMEDictionaryMaintenanceWillBeginNotification"
	// TypingStatisticsNotification tells the input method the typing statistics switch changed; its userInfo is {enabled} (TYPING_STATISTICS_NOTIFICATION).
	TypingStatisticsNotification = "MetasequoiaTypingStatisticsEnabledChangedNotification"
)

// EditionNotificationName is the name a notification of base carries for ed (edition_notification_name, crates/host-macos/src/lib.rs:74-84): full keeps base, every other edition appends .<id>, so one edition's settings app never wakes or changes another edition's input method. It matches MSIMEEditionNotificationName of platforms/macos/src/core/EditionIdentity.h.
func EditionNotificationName(base string, ed *edition.Edition) string {
	if ed.IsFull() {
		return base
	}
	return base + "." + ed.ID
}

// IsBundleExecutable reports whether executable is the main executable of an application bundle, <name>.app/Contents/MacOS/<executable> (is_bundle_executable, crates/settings-host/src/macos_typing_statistics.rs:38-52). The components are compared as Rust's Path does: an extension is what follows the last dot of a name that does not start with it.
func IsBundleExecutable(executable string) bool {
	macosDirectory, ok := pathtrust.Parent(executable)
	if !ok {
		return false
	}
	contents, ok := pathtrust.Parent(macosDirectory)
	if !ok {
		return false
	}
	if name, ok := pathtrust.FileName(macosDirectory); !ok || name != "MacOS" {
		return false
	}
	if name, ok := pathtrust.FileName(contents); !ok || name != "Contents" {
		return false
	}
	bundle, ok := pathtrust.Parent(contents)
	if !ok {
		return false
	}
	name, ok := pathtrust.FileName(bundle)
	if !ok {
		return false
	}
	dot := strings.LastIndexByte(name, '.')
	return dot > 0 && name[dot+1:] == "app"
}

// RunningFromAppBundle reports whether this process runs from an application bundle, its executable path resolved through symbolic links first (running_from_app_bundle, macos_typing_statistics.rs:54-58). Test binaries, msime-core-bridge and development runs do not, so they never reach the input method the user has installed.
func RunningFromAppBundle() bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		if absolute, err := filepath.Abs(resolved); err == nil {
			executable = absolute
		}
	}
	return IsBundleExecutable(executable)
}

// notifyRuntime is what posting needs besides objcRuntime: the notification centers and the userInfo builders.
type notifyRuntime struct {
	nsNotificationCenter, nsDistributedNotificationCenter, nsDictionary, nsNumber objc.ID

	defaultCenter, postNotificationNameObject, postNotificationNameObjectUserInfoDeliverImmediately objc.SEL
	dictionaryWithObjectForKey, numberWithBool                                                      objc.SEL
}

var (
	notifyOnce   sync.Once
	notifyLoaded *notifyRuntime
)

// notifyLoad looks up the classes and selectors posting uses, once; Foundation is loaded by objcLoad.
func notifyLoad() *notifyRuntime {
	notifyOnce.Do(func() {
		notifyLoaded = &notifyRuntime{
			nsNotificationCenter:            objc.ID(objc.GetClass("NSNotificationCenter")),
			nsDistributedNotificationCenter: objc.ID(objc.GetClass("NSDistributedNotificationCenter")),
			nsDictionary:                    objc.ID(objc.GetClass("NSDictionary")),
			nsNumber:                        objc.ID(objc.GetClass("NSNumber")),
			defaultCenter:                   objc.RegisterName("defaultCenter"),
			postNotificationNameObject:      objc.RegisterName("postNotificationName:object:"),
			postNotificationNameObjectUserInfoDeliverImmediately: objc.RegisterName("postNotificationName:object:userInfo:deliverImmediately:"),
			dictionaryWithObjectForKey:                           objc.RegisterName("dictionaryWithObject:forKey:"),
			numberWithBool:                                       objc.RegisterName("numberWithBool:"),
		}
	})
	return notifyLoaded
}

// notifyPost runs post inside an autorelease pool with the notification name as an NSString; nothing when the frameworks cannot be loaded, the name is empty or holds a NUL (the CString::new and name.length checks of lib.rs:288-293 and native/dictionary.mm:6-7). Posting needs no main thread (macos_quiesce.rs:3).
func notifyPost(name string, post func(r *objcRuntime, n *notifyRuntime, name objc.ID)) {
	if _, ok := objcArgument(name); !ok || name == "" {
		return
	}
	objcWithPool(func(r *objcRuntime) (string, bool) {
		n := notifyLoad()
		if n.nsDistributedNotificationCenter == 0 || n.nsNotificationCenter == 0 {
			return "", false
		}
		ns := r.objcString(name)
		if ns == 0 || objc.Send[uint](ns, r.length) == 0 {
			return "", false
		}
		post(r, n, ns)
		return "", true
	})
}

// PostDictionaryMaintenance posts name to this process's notification center and, delivered at once, to the distributed one (msime_macos_quiesce_input_sessions, crates/host-macos/native/dictionary.mm:4-13). The input method lets go only while a live quiesce lease asks it to, so a stray notification drops nothing. It carries no input, credentials or paths.
func PostDictionaryMaintenance(name string) {
	notifyPost(name, func(_ *objcRuntime, n *notifyRuntime, ns objc.ID) {
		n.nsNotificationCenter.Send(n.defaultCenter).Send(n.postNotificationNameObject, ns, objc.ID(0))
		n.nsDistributedNotificationCenter.Send(n.defaultCenter).Send(n.postNotificationNameObjectUserInfoDeliverImmediately, ns, objc.ID(0), objc.ID(0), true)
	})
}

// PostTypingStatisticsEnabled posts name to the distributed notification center, delivered at once, with userInfo {enabled} (msime_macos_notify_typing_statistics_enabled, native/dictionary.mm:16-24). Only the boolean crosses the process boundary.
func PostTypingStatisticsEnabled(name string, enabled bool) {
	notifyPost(name, func(r *objcRuntime, n *notifyRuntime, ns objc.ID) {
		number := n.nsNumber.Send(n.numberWithBool, enabled)
		userInfo := n.nsDictionary.Send(n.dictionaryWithObjectForKey, number, r.objcString("enabled"))
		if userInfo == 0 {
			return
		}
		n.nsDistributedNotificationCenter.Send(n.defaultCenter).Send(n.postNotificationNameObjectUserInfoDeliverImmediately, ns, objc.ID(0), userInfo, true)
	})
}
