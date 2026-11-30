package svc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/edition"
	platformwindows "msime/core/platform/windows"
	"msime/core/wire"
)

// The tests of crates/settings-host/src/windows_shell.rs:454-941, one Go test per Rust test, over the handlers with the system replaced: no test opens a pipe or the shell, and the windows area itself is never registered here (it installs the package-wide settings.host_paths resolver).

// windowsShellScratch is a temporary directory by its real path: on macOS the temporary directory sits behind the /var alias, which this code, written for Windows, refuses as a link.
func windowsShellScratch(t *testing.T) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return real
}

// windowsShellFixture is the Rust tests' Fixture: the environment variables, the Server's state directory and the package's edition.
type windowsShellFixture struct {
	vars       map[string]string
	server     string
	pkg        *edition.Edition
	pkgFailure error
}

func windowsShellNewFixture(local string) *windowsShellFixture {
	return &windowsShellFixture{vars: map[string]string{"LOCALAPPDATA": local}, pkg: edition.Full()}
}

func (f *windowsShellFixture) env() platformwindows.ShellEnvironment {
	return platformwindows.ShellEnvironment{
		Getenv:               func(key string) string { return f.vars[key] },
		ServerStateDirectory: func() (string, bool) { return f.server, f.server != "" },
		PackageEdition: func() (*edition.Edition, error) {
			if f.pkgFailure != nil {
				return nil, f.pkgFailure
			}
			return f.pkg, nil
		},
		ParseValue: ParseValue,
	}
}

func windowsShellParamsOf(path string, ed *edition.Edition) HostParams {
	return HostParams{Edition: ed, HostOptionsPath: path}
}

func windowsShellWrite(t *testing.T, path string, document any) {
	t.Helper()
	data, err := sjson.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func windowsShellEnvelope(t *testing.T, envelope []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(envelope, &v); err != nil {
		t.Fatalf("%s: %v", envelope, err)
	}
	return v
}

func windowsShellEdition(t *testing.T, id string) *edition.Edition {
	t.Helper()
	ed := edition.ByID(id)
	if ed == nil {
		t.Fatalf("no edition %s", id)
	}
	return ed
}

func windowsShellAccount(local string, ed *edition.Edition) string {
	return filepath.Join(local, ed.Windows().UserDataDirectory, "account")
}

func windowsShellJoin(directory string) string {
	return filepath.Join(directory, platformwindows.ShellOptionsFile)
}

// the_server_s_launch_names_the_state_root_and_the_resources (windows_shell.rs:536-567).
func TestWindowsShellServerLaunchNamesStateRootAndResources(t *testing.T) {
	root := windowsShellScratch(t)
	local := filepath.Join(root, "AppData", "Local")
	state := filepath.Join(root, "数据 目录")
	options := windowsShellJoin(state)
	resources := filepath.Join(root, "server", "resources")
	windowsShellWrite(t, options, map[string]any{"resources": resources, "preferences_directory": filepath.Join(root, "elsewhere")})
	fixture := windowsShellNewFixture(local)
	fixture.vars["MSIME_CLIENT_STATE_DIR"] = state
	paths, err := windowsShellHostPaths(windowsShellParamsOf(options, nil), fixture.env())
	if err != nil {
		t.Fatal(err)
	}
	want := HostPaths{PreferencesDirectory: state, AccountDirectory: windowsShellAccount(local, edition.Full()), Resources: &resources, StateDirectory: state}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("host paths %+v, want %+v", paths, want)
	}
	context := windowsShellEnvelope(t, windowsShellContextWith(windowsShellParamsOf(options, nil), true, fixture.env()))
	wantValue := map[string]any{"state_root": state, "host_options": options, "resources": resources}
	if !reflect.DeepEqual(context["value"], wantValue) {
		t.Fatalf("context %v, want %v", context, wantValue)
	}
	// The members are written in the Rust declaration order.
	raw := windowsShellContextWith(windowsShellParamsOf(options, nil), true, fixture.env())
	if !bytes.HasPrefix(raw, []byte(`{"ok":true,"value":{"state_root":`)) || !bytes.Contains(raw, []byte(`,"host_options":`)) || !bytes.HasSuffix(raw, []byte(`"}}`)) {
		t.Fatalf("context bytes %s", raw)
	}
}

// without_the_server_s_variables_the_document_decides (windows_shell.rs:569-606).
func TestWindowsShellWithoutServerVariablesTheDocumentDecides(t *testing.T) {
	root := windowsShellScratch(t)
	local := filepath.Join(root, "Local")
	server := filepath.Join(root, "MSIME-Client")
	options := windowsShellJoin(server)
	configured := filepath.Join(root, "configured")
	windowsShellWrite(t, options, map[string]any{"preferences_directory": configured})
	fixture := windowsShellNewFixture(local)
	fixture.server = server
	// A standalone launch (the Start menu) reads the Server's own document; its preferences_directory is the state root.
	paths, err := windowsShellHostPaths(windowsShellParamsOf("", nil), fixture.env())
	if err != nil {
		t.Fatal(err)
	}
	if paths.PreferencesDirectory != configured || paths.StateDirectory != configured || paths.Resources != nil {
		t.Fatalf("host paths %+v", paths)
	}
	// Without one, or with a relative one, the state root is the directory holding the document, as the WinUI window falls back to the Server's state directory.
	for _, document := range []string{`{}`, `{"preferences_directory":null}`, `{"preferences_directory":""}`, `{"preferences_directory":"relative\\state"}`, `{"preferences_directory":7}`} {
		if err := os.WriteFile(options, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		paths, err := windowsShellHostPaths(windowsShellParamsOf("", nil), fixture.env())
		if err != nil {
			t.Fatalf("%s: %v", document, err)
		}
		if paths.PreferencesDirectory != server {
			t.Fatalf("%s: preferences directory %s, want %s", document, paths.PreferencesDirectory, server)
		}
	}
	// The document init named wins over the located one.
	named := filepath.Join(root, "named", platformwindows.ShellOptionsFile)
	windowsShellWrite(t, named, map[string]any{})
	paths, err = windowsShellHostPaths(windowsShellParamsOf(named, nil), fixture.env())
	if err != nil {
		t.Fatal(err)
	}
	if paths.PreferencesDirectory != filepath.Dir(named) {
		t.Fatalf("preferences directory %s, want %s", paths.PreferencesDirectory, filepath.Dir(named))
	}
}

// the_edition_picks_the_account_directory (windows_shell.rs:608-644).
func TestWindowsShellEditionPicksAccountDirectory(t *testing.T) {
	root := windowsShellScratch(t)
	local := filepath.Join(root, "Local")
	options := windowsShellJoin(filepath.Join(root, "state"))
	fixture := windowsShellNewFixture(local)
	account := func(init *edition.Edition) (string, error) {
		paths, err := windowsShellHostPaths(windowsShellParamsOf(options, init), fixture.env())
		return paths.AccountDirectory, err
	}
	expect := func(init *edition.Edition, want *edition.Edition) {
		t.Helper()
		got, err := account(init)
		if err != nil {
			t.Fatal(err)
		}
		if w := windowsShellAccount(local, want); got != w {
			t.Fatalf("account %s, want %s", got, w)
		}
	}
	refused := func(why string) {
		t.Helper()
		if _, err := account(nil); err == nil {
			t.Fatalf("%s resolved", why)
		}
	}
	// The document's edition, when it names one.
	windowsShellWrite(t, options, map[string]any{"edition": "wubi"})
	expect(nil, windowsShellEdition(t, "wubi"))
	// init's edition wins over the document's.
	expect(windowsShellEdition(t, "pinyin"), windowsShellEdition(t, "pinyin"))
	// A document without one is the package's, the edition declared beside the executable.
	windowsShellWrite(t, options, map[string]any{})
	fixture.pkg = windowsShellEdition(t, "japanese")
	expect(nil, windowsShellEdition(t, "japanese"))
	fixture.pkgFailure = errors.New("the package declares an edition this build does not know")
	refused("a broken package declaration")
	// An edition the build does not know is refused, never taken for full.
	windowsShellWrite(t, options, map[string]any{"edition": "nonexistent"})
	refused("an unknown edition")
	windowsShellWrite(t, options, map[string]any{"edition": 3})
	refused("a number for the edition")
}

// bad_documents_and_environments_never_resolve (windows_shell.rs:646-727).
func TestWindowsShellBadDocumentsAndEnvironmentsNeverResolve(t *testing.T) {
	root := windowsShellScratch(t)
	local := filepath.Join(root, "Local")
	options := windowsShellJoin(filepath.Join(root, "state"))
	windowsShellWrite(t, options, map[string]any{})
	resolveWith := func(fixture *windowsShellFixture, init string) error {
		_, err := windowsShellHostPaths(windowsShellParamsOf(init, nil), fixture.env())
		return err
	}
	expect := func(fixture *windowsShellFixture, init, want string) {
		t.Helper()
		err := resolveWith(fixture, init)
		if err == nil || err.Error() != want {
			t.Fatalf("error %v, want %q", err, want)
		}
	}
	const noDocument = "no HostOptions document yet: open the settings from the input method once"
	// No document named and no Server state: the Server has not prepared anything yet.
	expect(windowsShellNewFixture(local), "", noDocument)
	// The Server's state directory exists but holds no document yet.
	fixture := windowsShellNewFixture(local)
	fixture.server = filepath.Join(root, "empty")
	expect(fixture, "", noDocument)
	// A named document that is missing is an error of its own.
	fixture = windowsShellNewFixture(local)
	expect(fixture, filepath.Join(root, "missing.json"), "Cannot read prepared HostOptions JSON")
	for _, c := range []struct {
		data   []byte
		detail string
	}{
		{[]byte("[]"), "Prepared HostOptions JSON must be an object"},
		{[]byte("{"), "Cannot parse prepared HostOptions JSON"},
		{bytes.Repeat([]byte(" "), platformwindows.ShellMaxOptionsBytes+1), "Prepared HostOptions JSON exceeds size limit"},
	} {
		if err := os.WriteFile(options, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		expect(fixture, options, c.detail)
	}
	windowsShellWrite(t, options, map[string]any{})
	// A relative state override is refused rather than resolved against the working directory.
	fixture = windowsShellNewFixture(local)
	fixture.vars["MSIME_CLIENT_STATE_DIR"] = "relative"
	expect(fixture, options, "MSIME_CLIENT_STATE_DIR must be absolute")
	// An empty one is unset.
	fixture.vars["MSIME_CLIENT_STATE_DIR"] = ""
	if err := resolveWith(fixture, options); err != nil {
		t.Fatal(err)
	}
	// The account directory needs an absolute LOCALAPPDATA.
	fixture = windowsShellNewFixture(local)
	fixture.vars = map[string]string{"LOCALAPPDATA": "relative"}
	expect(fixture, options, "LOCALAPPDATA is not an absolute directory")
	fixture.vars = map[string]string{}
	expect(fixture, options, "LOCALAPPDATA is not an absolute directory")
	// Before init there is nothing to resolve from.
	before := windowsShellEnvelope(t, windowsShellContextWith(HostParams{}, false, windowsShellNewFixture(local).env()))
	if before["error"] != "host_paths_unavailable" || before["detail"] != "the settings host is not initialized" {
		t.Fatalf("before init %v", before)
	}
	context := windowsShellEnvelope(t, windowsShellContextWith(windowsShellParamsOf(filepath.Join(root, "missing.json"), nil), true, windowsShellNewFixture(local).env()))
	if context["error"] != "host_paths_unavailable" || context["detail"] != "Cannot read prepared HostOptions JSON" {
		t.Fatalf("missing document %v", context)
	}
}

// open_directory_creates_the_directory_before_explorer_opens_it (windows_shell.rs:754-777).
func TestWindowsShellOpenDirectoryCreatesBeforeExplorerOpens(t *testing.T) {
	root := windowsShellScratch(t)
	directory := filepath.Join(root, "skins 皮肤", "custom")
	var opened string
	answer := windowsShellOpenDirectoryWith(directory, func(path string) bool {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			t.Errorf("%s is not a directory when the opener runs", path)
		}
		opened = path
		return true
	})
	if string(answer) != `{"ok":true,"value":null}` {
		t.Fatalf("answer %s", answer)
	}
	if opened != directory {
		t.Fatalf("opened %q, want %q", opened, directory)
	}
	marker := filepath.Join(directory, "marker")
	if err := os.WriteFile(marker, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	// An existing directory is opened as it is, its files kept; an opener that fails is storage.
	if got := windowsShellEnvelope(t, windowsShellOpenDirectoryWith(directory, func(string) bool { return true })); got["ok"] != true {
		t.Fatalf("existing directory %v", got)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "kept" {
		t.Fatalf("marker %q, %v", data, err)
	}
	if got := windowsShellEnvelope(t, windowsShellOpenDirectoryWith(directory, func(string) bool { return false })); got["error"] != "storage" {
		t.Fatalf("failing opener %v", got)
	}
}

// open_directory_refuses_files_and_links_without_opening (windows_shell.rs:779-804).
func TestWindowsShellOpenDirectoryRefusesFilesAndLinks(t *testing.T) {
	root := windowsShellScratch(t)
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := []string{file, filepath.Join(file, "below")}
	// Creating a link on Windows takes a privilege a test cannot count on, so links are checked where any user can make one.
	if runtime.GOOS != "windows" {
		outside := filepath.Join(root, "outside")
		if err := os.MkdirAll(outside, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "redirect")
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
		refused = append(refused, link, filepath.Join(link, "skins"))
	}
	for _, path := range refused {
		answer := windowsShellEnvelope(t, windowsShellOpenDirectoryWith(path, func(string) bool {
			t.Errorf("must not open %s", path)
			return true
		}))
		if answer["error"] != "storage" {
			t.Fatalf("%s: %v", path, answer)
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "synthetic" {
		t.Fatalf("file %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "outside", "skins")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a directory was created through the link: %v", err)
	}
}

// windowsShellSink records what the restart writes, as the Rust test's Sink.
type windowsShellSink struct {
	buffer *bytes.Buffer
	closed *bool
}

func (s windowsShellSink) Write(p []byte) (int, error) { return s.buffer.Write(p) }

func (s windowsShellSink) Close() error {
	*s.closed = true
	return nil
}

// restart_writes_the_verb_to_this_edition_s_pipe (windows_shell.rs:806-838).
func TestWindowsShellRestartWritesVerbToEditionPipe(t *testing.T) {
	var written bytes.Buffer
	closed := false
	var opened []string
	answer := windowsShellRestartWith(windowsShellEdition(t, "wubi"), func(pipe string) (io.WriteCloser, error) {
		opened = append(opened, pipe)
		return windowsShellSink{&written, &closed}, nil
	}, func(time.Duration) { t.Fatal("no retry needed") })
	if string(answer) != `{"ok":true,"value":null}` {
		t.Fatalf("answer %s", answer)
	}
	if want := []string{`\\.\pipe\FanyImeAuxNamedPipe.wubi`}; !reflect.DeepEqual(opened, want) {
		t.Fatalf("opened %q, want %q", opened, want)
	}
	// "RestartServer" as UTF-16LE without a terminator.
	want := []byte{'R', 0, 'e', 0, 's', 0, 't', 0, 'a', 0, 'r', 0, 't', 0, 'S', 0, 'e', 0, 'r', 0, 'v', 0, 'e', 0, 'r', 0}
	if !bytes.Equal(written.Bytes(), want) {
		t.Fatalf("written % x, want % x", written.Bytes(), want)
	}
	if !closed {
		t.Fatal("the pipe was left open")
	}
}

// restart_retries_briefly_and_then_reports_unavailable (windows_shell.rs:840-882).
func TestWindowsShellRestartRetriesThenReportsUnavailable(t *testing.T) {
	attempts := 0
	var sleeps []time.Duration
	answer := windowsShellEnvelope(t, windowsShellRestartWith(edition.Full(), func(string) (io.WriteCloser, error) {
		attempts++
		return nil, os.ErrNotExist
	}, func(delay time.Duration) { sleeps = append(sleeps, delay) }))
	if answer["error"] != "unavailable" {
		t.Fatalf("answer %v", answer)
	}
	if attempts != platformwindows.ShellRestartAttempts {
		t.Fatalf("attempts %d, want %d", attempts, platformwindows.ShellRestartAttempts)
	}
	want := make([]time.Duration, platformwindows.ShellRestartAttempts-1)
	for i := range want {
		want[i] = platformwindows.ShellRestartRetryDelay
	}
	if !reflect.DeepEqual(sleeps, want) {
		t.Fatalf("sleeps %v, want %v", sleeps, want)
	}
	// A pipe that appears on a later try is written to.
	attempts = 0
	var written bytes.Buffer
	closed := false
	answer = windowsShellEnvelope(t, windowsShellRestartWith(edition.Full(), func(string) (io.WriteCloser, error) {
		attempts++
		if attempts < 3 {
			return nil, os.ErrNotExist
		}
		return windowsShellSink{&written, &closed}, nil
	}, func(time.Duration) {}))
	if answer["ok"] != true || written.Len() == 0 {
		t.Fatalf("answer %v, written %d bytes", answer, written.Len())
	}
	// Without an edition there is no pipe to name.
	answer = windowsShellEnvelope(t, windowsShellRestartWith(nil, func(string) (io.WriteCloser, error) {
		t.Fatal("no pipe to open")
		return nil, nil
	}, func(time.Duration) {}))
	if answer["error"] != "unavailable" {
		t.Fatalf("answer %v", answer)
	}
}

// restart_speaks_to_the_edition_the_state_resolves_to (windows_shell.rs:884-903).
func TestWindowsShellRestartSpeaksToResolvedEdition(t *testing.T) {
	root := windowsShellScratch(t)
	options := windowsShellJoin(filepath.Join(root, "state"))
	windowsShellWrite(t, options, map[string]any{"edition": "tibetan"})
	fixture := windowsShellNewFixture(filepath.Join(root, "Local"))
	if got := windowsShellRestartEdition(windowsShellParamsOf(options, nil), true, fixture.env()); got != windowsShellEdition(t, "tibetan") {
		t.Fatalf("edition %v, want tibetan", got)
	}
	// Before init, or when the state does not resolve, the package's edition.
	if got := windowsShellRestartEdition(HostParams{}, false, fixture.env()); got != edition.Full() {
		t.Fatalf("edition %v, want full", got)
	}
	if got := windowsShellRestartEdition(windowsShellParamsOf(filepath.Join(root, "missing.json"), nil), true, fixture.env()); got != edition.Full() {
		t.Fatalf("edition %v, want full", got)
	}
}

// the_methods_check_their_params (windows_shell.rs:905-940).
func TestWindowsShellMethodsCheckTheirParams(t *testing.T) {
	d := &Deps{HostParams: func() (HostParams, bool) { return HostParams{}, false }}
	d.fill()
	fixture := windowsShellNewFixture(windowsShellScratch(t))
	sys := windowsShellSystem{
		openDirectory: func(path string) bool {
			t.Errorf("must not open %s", path)
			return false
		},
		openPipe: func(pipe string) (io.WriteCloser, error) {
			t.Errorf("must not open %s", pipe)
			return nil, os.ErrNotExist
		},
		sleep: func(time.Duration) {},
	}
	request := func(method string, params string) *Request {
		return &Request{Method: method, Params: []byte(params)}
	}
	for _, params := range []string{`{"path":"relative\\skins"}`, `{"path":""}`, `{"path":"/x","extra":1}`, `{}`, `null`} {
		if got := windowsShellEnvelope(t, windowsShellOpenDirectory(request("windows.open_directory", params), sys.openDirectory)); got["error"] != wire.CodeInvalidParams {
			t.Fatalf("%s: %v", params, got)
		}
	}
	handlers := map[string]func(*Request) []byte{
		"windows.shell_context":        func(r *Request) []byte { return windowsShellContext(r, d, fixture.env()) },
		"windows.restart_input_method": func(r *Request) []byte { return windowsShellRestartInputMethod(r, d, fixture.env(), sys) },
	}
	for method, handler := range handlers {
		for _, params := range []string{`{"x":1}`, `[]`} {
			got := windowsShellEnvelope(t, handler(request(method, params)))
			if got["error"] != wire.CodeInvalidParams || got["method"] != method || got["detail"] != "takes no params" {
				t.Fatalf("%s %s: %v", method, params, got)
			}
		}
	}
}

// The three methods describe themselves as settings-host registers them (windows_shell.rs:38-68): without_params is shape void with args null, with_args is shape multi, JOB_ALLOWED is job allowed. No recorded session holds a Windows describe yet, so the expected entries are written out in the recorded describe's form (see macos.open_directory and macos.open_input_source_settings in testdata/difftest/p2/darwin/pure.1.jsonl).
func TestWindowsShellDescribe(t *testing.T) {
	for _, c := range []struct {
		spec Spec
		want string
	}{
		{windowsShellContextSpec, `{"args":null,"cancel":null,"job":"never","name":"windows.shell_context","ret":"envelope","shape":"void","store":false,"writes_preferences":false}`},
		{windowsShellOpenDirSpec, `{"args":[{"enc":"text","name":"path"}],"cancel":null,"job":"never","name":"windows.open_directory","ret":"envelope","shape":"multi","store":false,"writes_preferences":false}`},
		{windowsShellRestartSpec, `{"args":null,"cancel":null,"job":"allowed","name":"windows.restart_input_method","ret":"envelope","shape":"void","store":false,"writes_preferences":false}`},
	} {
		got, err := json.Marshal(c.spec.Describe())
		if err != nil {
			t.Fatal(err)
		}
		if !svcTestSameJSON(t, got, json.RawMessage(c.want)) {
			t.Errorf("%s: %s, want %s", c.spec.Name, got, c.want)
		}
	}
	// Handle accepts every spec as wire describes it.
	c := wire.New(wire.Options{})
	for _, spec := range []Spec{windowsShellContextSpec, windowsShellOpenDirSpec, windowsShellRestartSpec} {
		Handle(c, spec, func(*Request) []byte { return OK(nil) })
	}
}
