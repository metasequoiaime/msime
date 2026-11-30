//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// BundleIdentifierAt is the bundle identifier of the application at path: [NSBundle bundleWithPath:].bundleIdentifier. False when path is no application (a document, a script, a folder that is only named .app) or does not exist (crates/host-macos/src/lib.rs:699-710, native/file_picker.mm:97-104).
func BundleIdentifierAt(path string) (string, bool) {
	path, ok := objcArgument(path)
	if !ok {
		return "", false
	}
	return objcWithPool(func(r *objcRuntime) (string, bool) {
		location := r.objcString(path)
		if location == 0 {
			return "", false
		}
		bundle := r.nsBundle.Send(r.bundleWithPath, location)
		if bundle == 0 {
			return "", false
		}
		return r.goString(bundle.Send(r.bundleIdentifier))
	})
}

// DisplayNameAt is the name the user sees for path in the Finder, localized and with .app hidden as the Finder settings say: [NSFileManager displayNameAtPath:]. False when path does not exist (lib.rs:712-723, file_picker.mm:106-113).
func DisplayNameAt(path string) (string, bool) {
	path, ok := objcArgument(path)
	if !ok {
		return "", false
	}
	return objcWithPool(func(r *objcRuntime) (string, bool) {
		location := r.objcString(path)
		if location == 0 {
			return "", false
		}
		return r.displayName(location)
	})
}

// displayName is displayNameAtPath: of an existing path.
func (r *objcRuntime) displayName(location objc.ID) (string, bool) {
	manager := r.nsFileManager.Send(r.defaultManager)
	if !objc.Send[bool](manager, r.fileExistsAtPath, location) {
		return "", false
	}
	return r.goString(manager.Send(r.displayNameAtPath, location))
}

// ApplicationName is the name of the installed application with bundleIdentifier, as the Finder shows it: [NSWorkspace URLForApplicationWithBundleIdentifier:] and displayNameAtPath: of its path. False when no such application is installed here, a rule synced from another Mac or an application since removed (lib.rs:725-740, file_picker.mm:115-125).
func ApplicationName(bundleIdentifier string) (string, bool) {
	bundleIdentifier, ok := objcArgument(bundleIdentifier)
	if !ok {
		return "", false
	}
	return objcWithPool(func(r *objcRuntime) (string, bool) {
		identifier := r.objcString(bundleIdentifier)
		if identifier == 0 {
			return "", false
		}
		url := r.nsWorkspace.Send(r.sharedWorkspace).Send(r.urlForApplicationWithBundleIdentifier, identifier)
		if url == 0 {
			return "", false
		}
		manager := r.nsFileManager.Send(r.defaultManager)
		return r.goString(manager.Send(r.displayNameAtPath, url.Send(r.path)))
	})
}
