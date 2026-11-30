// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// These tests drive the window headless with nsgotest, on the real C library MSIME_ENGINE_LIB names and the fixture dictionary of ../../tests/fixture, built into a temporary directory as the binding's tests build it.

// TestMain hands the main thread to the platform under nsgo test -target.
func TestMain(m *testing.M) { nsgotest.Main(m) }

// wait is how long a test waits for the engine's goroutine; the fixture answers in milliseconds.
const wait = 10 * time.Second

func start(t *testing.T, config Config) *nsgotest.App {
	t.Helper()
	eng := NewEngine(config)
	// Cleanups run last-registered first: the app stops, then the engine closes, then TempDir removes the directory.
	t.Cleanup(func() {
		if err := eng.Close(); err != nil {
			t.Error(err)
		}
	})
	return nsgotest.Start(t, func(cx *core.Scope) core.Node { return App(cx, eng) }, nsgotest.Size(560, 380))
}

// ready starts the window on the fixture and waits until the engine has loaded.
func ready(t *testing.T) *nsgotest.App {
	t.Helper()
	lib := os.Getenv("MSIME_ENGINE_LIB")
	if lib == "" {
		t.Skip("MSIME_ENGINE_LIB is not set: set it to the absolute path of the engine library (target/debug/libmsime_engine_capi.dylib, .so on Linux, msime_engine_capi.dll on Windows)")
	}
	root := t.TempDir()
	// Under nsgo test -target the test runs inside an app bundle, away from the sources: there MSIME_ENGINE_RESOURCES names a fixture built beforehand, which the engine only reads.
	resources := os.Getenv("MSIME_ENGINE_RESOURCES")
	if resources == "" {
		resources = filepath.Join(root, "resources")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		script := filepath.Join("..", "..", "tests", "fixture", "make_fixture.py")
		if output, err := exec.CommandContext(ctx, "python3", script, resources).CombinedOutput(); err != nil {
			t.Fatalf("python3 %s: %v\n%s", script, err, output)
		}
	}
	app := start(t, Config{Library: lib, Resources: resources, Data: root})
	app.WaitFor("id:scheme-quanpin", wait)
	return app
}

func typeKeys(app *nsgotest.App, keys ...string) {
	for _, key := range keys {
		app.Key(key)
	}
}

func letters(word string) []string { return strings.Split(word, "") }

// shows waits until the composition, the committed text followed by the preedit, reads want.
func shows(t *testing.T, app *nsgotest.App, want string) {
	t.Helper()
	app.WaitUntil(wait, func() bool {
		views := app.Query("id:composition")
		return len(views) == 1 && views[0].Text == want
	})
}

// words waits until the candidate row shows want, in order.
func words(t *testing.T, app *nsgotest.App, want ...string) {
	t.Helper()
	app.WaitUntil(wait, func() bool {
		for i := 1; ; i++ {
			views := app.Query("id:word-" + string(rune('0'+i)))
			if len(views) == 0 {
				return i-1 == len(want)
			}
			if i > len(want) || views[0].Text != want[i-1] {
				return false
			}
		}
	})
}

func TestTypingPinyinShowsCandidatesAndAClickCommitsOne(t *testing.T) {
	app := ready(t)
	if !app.Exists("id:placeholder") {
		t.Fatal("an empty input box shows no placeholder")
	}
	typeKeys(app, letters("nihao")...)
	shows(t, app, "ni'hao")
	words(t, app, "你好", "拟好", "你", "泥", "拟")
	app.Press("id:candidate-2")
	shows(t, app, "拟好")
	if app.Exists("id:word-1") {
		t.Error("the candidate row stays after the commit")
	}
	typeKeys(app, letters("nihaoshijie")...)
	shows(t, app, "拟好ni'hao'shi'jie")
	app.Press("id:candidate-1")
	shows(t, app, "拟好你好世界")
}

func TestKeysEditSelectAndCommit(t *testing.T) {
	app := ready(t)
	typeKeys(app, letters("nihao")...)
	typeKeys(app, "2")
	shows(t, app, "拟好")
	typeKeys(app, letters("nihao")...)
	typeKeys(app, "space")
	shows(t, app, "拟好你好")
	typeKeys(app, letters("nih")...)
	typeKeys(app, "backspace")
	shows(t, app, "拟好你好ni")
	typeKeys(app, "enter")
	shows(t, app, "拟好你好ni")
	words(t, app)
	typeKeys(app, letters("wo")...)
	typeKeys(app, "escape")
	shows(t, app, "拟好你好ni")
	words(t, app)
	// Without a composition the keys are the text's own.
	typeKeys(app, "backspace", "backspace", "space", "1", "enter")
	shows(t, app, "拟好你好 1\n")
	typeKeys(app, letters("nihao")...)
	typeKeys(app, ",")
	shows(t, app, "拟好你好 1\n你好，")
	typeKeys(app, "shift+/")
	shows(t, app, "拟好你好 1\n你好，？")
}

func TestPagesTurn(t *testing.T) {
	app := ready(t)
	first := []string{"你好世界", "你好", "拟好", "你", "泥"}
	pages := func(previous, next bool) {
		t.Helper()
		if app.Enabled("id:page-previous") != previous || app.Enabled("id:page-next") != next {
			t.Errorf("previous page %v, next page %v; want %v, %v", app.Enabled("id:page-previous"), app.Enabled("id:page-next"), previous, next)
		}
	}
	typeKeys(app, letters("nihaoshijie")...)
	words(t, app, first...)
	pages(false, true)
	typeKeys(app, "pagedown")
	words(t, app, "拟")
	pages(true, false)
	typeKeys(app, "pagedown")
	words(t, app, "拟")
	typeKeys(app, "-")
	words(t, app, first...)
	app.Press("id:page-next")
	words(t, app, "拟")
	typeKeys(app, "pageup")
	words(t, app, first...)
	typeKeys(app, "=")
	words(t, app, "拟")
	// A digit selects on the page shown: the sixth row, the first character, which leaves the rest composing.
	typeKeys(app, "1")
	shows(t, app, "拟hao'shi'jie")
	words(t, app, "好世界", "好", "号", "浩")
	typeKeys(app, "escape")
	shows(t, app, "拟")
	// Punctuation past the first page finishes with the highlighted row, then adds the Chinese punctuation.
	typeKeys(app, letters("nihaoshijie")...)
	typeKeys(app, "pagedown")
	words(t, app, "拟")
	typeKeys(app, ",")
	shows(t, app, "拟拟好世界，")
	// A digit past the rows of the page shown selects nothing and leaves the page where it is.
	typeKeys(app, letters("nihaoshijie")...)
	typeKeys(app, "pagedown")
	words(t, app, "拟")
	typeKeys(app, "9")
	words(t, app, "拟")
	typeKeys(app, "0")
	words(t, app, "拟")
	shows(t, app, "拟拟好世界，ni'hao'shi'jie")
	typeKeys(app, "1")
	shows(t, app, "拟拟好世界，拟hao'shi'jie")
}

func TestPunctuationWithoutAChineseMarkFinishesAndFollows(t *testing.T) {
	app := ready(t)
	// + has no Chinese mark: the composition ends with the highlighted row and the key's own character follows it, on the first page and past it.
	typeKeys(app, letters("nihao")...)
	typeKeys(app, "shift+=")
	shows(t, app, "你好+")
	words(t, app)
	typeKeys(app, letters("nihaoshijie")...)
	typeKeys(app, "pagedown")
	words(t, app, "拟")
	typeKeys(app, "/")
	shows(t, app, "你好+拟好世界/")
	words(t, app)
	// Without a composition the character is the text's own.
	typeKeys(app, "shift+=")
	shows(t, app, "你好+拟好世界/+")
}

func TestShuangpin(t *testing.T) {
	app := ready(t)
	app.Press("id:scheme-shuangpin")
	app.WaitUntil(wait, func() bool { return app.Find("id:scheme-shuangpin").Props.Pressed })
	typeKeys(app, letters("nihc")...)
	words(t, app, "你好", "拟好", "你", "泥", "拟")
	typeKeys(app, "1")
	shows(t, app, "你好")
}

func TestShowsWhyTheEngineCannotStart(t *testing.T) {
	app := start(t, Config{Library: "", Resources: t.TempDir(), Data: t.TempDir()})
	problem := app.WaitFor("id:problem", wait)
	if !strings.Contains(problem.Text, "MSIME_ENGINE_LIB") {
		t.Errorf("problem %q", problem.Text)
	}
	if app.Exists("id:scheme-quanpin") {
		t.Error("the scheme switch shows without an engine")
	}
}

func TestShowsWhyTheDictionaryCannotLoad(t *testing.T) {
	lib := os.Getenv("MSIME_ENGINE_LIB")
	if lib == "" {
		t.Skip("MSIME_ENGINE_LIB is not set")
	}
	root := t.TempDir()
	app := start(t, Config{Library: lib, Resources: filepath.Join(root, "missing"), Data: root})
	problem := app.WaitFor("id:problem", wait)
	if !strings.Contains(problem.Text, "msime_engine_prepare_runtime_for") {
		t.Errorf("problem %q", problem.Text)
	}
}
