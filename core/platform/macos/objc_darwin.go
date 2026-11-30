//go:build darwin

package macos

import (
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The frameworks the bundle lookups message: Foundation (NSString, NSBundle, NSFileManager, NSURL) and AppKit (NSWorkspace). purego/objc loads libobjc itself.
const (
	objcFoundationPath = "/System/Library/Frameworks/Foundation.framework/Foundation"
	objcAppKitPath     = "/System/Library/Frameworks/AppKit.framework/AppKit"
	objcLibraryPath    = "/usr/lib/libobjc.A.dylib"
)

// objcRuntime is what the lookups need, loaded on first use.
type objcRuntime struct {
	poolPush func() uintptr
	poolPop  func(uintptr)

	nsString, nsBundle, nsFileManager, nsWorkspace objc.ID

	stringWithUTF8String, utf8String, length                     objc.SEL
	bundleWithPath, bundleIdentifier                             objc.SEL
	defaultManager, fileExistsAtPath, displayNameAtPath          objc.SEL
	sharedWorkspace, urlForApplicationWithBundleIdentifier, path objc.SEL
}

var (
	objcOnce   sync.Once
	objcLoaded *objcRuntime
	objcErr    error
)

// objcLoad loads Foundation and AppKit and looks up the classes and selectors once.
func objcLoad() (*objcRuntime, error) {
	objcOnce.Do(func() {
		for _, path := range []string{objcFoundationPath, objcAppKitPath} {
			if _, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
				objcErr = err
				return
			}
		}
		library, err := purego.Dlopen(objcLibraryPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			objcErr = err
			return
		}
		r := &objcRuntime{}
		purego.RegisterLibFunc(&r.poolPush, library, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&r.poolPop, library, "objc_autoreleasePoolPop")
		r.nsString = objc.ID(objc.GetClass("NSString"))
		r.nsBundle = objc.ID(objc.GetClass("NSBundle"))
		r.nsFileManager = objc.ID(objc.GetClass("NSFileManager"))
		r.nsWorkspace = objc.ID(objc.GetClass("NSWorkspace"))
		r.stringWithUTF8String = objc.RegisterName("stringWithUTF8String:")
		r.utf8String = objc.RegisterName("UTF8String")
		r.length = objc.RegisterName("length")
		r.bundleWithPath = objc.RegisterName("bundleWithPath:")
		r.bundleIdentifier = objc.RegisterName("bundleIdentifier")
		r.defaultManager = objc.RegisterName("defaultManager")
		r.fileExistsAtPath = objc.RegisterName("fileExistsAtPath:")
		r.displayNameAtPath = objc.RegisterName("displayNameAtPath:")
		r.sharedWorkspace = objc.RegisterName("sharedWorkspace")
		r.urlForApplicationWithBundleIdentifier = objc.RegisterName("URLForApplicationWithBundleIdentifier:")
		r.path = objc.RegisterName("path")
		objcLoaded = r
	})
	return objcLoaded, objcErr
}

// objcWithPool runs fn inside an autorelease pool on one OS thread, as the @autoreleasepool blocks of file_picker.mm do, and returns what it returns; false when the frameworks cannot be loaded. None of the calls fn makes needs the main thread.
func objcWithPool(fn func(r *objcRuntime) (string, bool)) (string, bool) {
	r, err := objcLoad()
	if err != nil {
		return "", false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := r.poolPush()
	defer r.poolPop(pool)
	return fn(r)
}

// objcString is an autoreleased NSString of value, nil for an empty one (MSIMEStringFromUTF8 and the length checks of file_picker.mm:85-87).
func (r *objcRuntime) objcString(value string) objc.ID {
	if value == "" {
		return 0
	}
	return r.nsString.Send(r.stringWithUTF8String, value)
}

// goString is MSIMECopyString followed by take_native_string (file_picker.mm:89-92, crates/host-macos/src/lib.rs:742-758): nil and empty strings, and text that is not UTF-8, are none.
func (r *objcRuntime) goString(value objc.ID) (string, bool) {
	if value == 0 || objc.Send[uint](value, r.length) == 0 {
		return "", false
	}
	text := objc.Send[string](value, r.utf8String)
	if text == "" || !utf8.ValidString(text) {
		return "", false
	}
	return text, true
}

// objcArgument is a Go string as the C string the Rust wrappers pass: none when it holds a NUL, which CString::new refuses (lib.rs:707-708).
func objcArgument(value string) (string, bool) {
	return value, !strings.ContainsRune(value, 0)
}
