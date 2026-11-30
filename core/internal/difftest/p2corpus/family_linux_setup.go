package main

// The Linux setup family: the linux.* setup methods with a stand-in msime-linux-setup on PATH below HOME that prints what the real script prints for the settings app (stage, note and result lines, a download list, a status document) and writes the runtime options a first setup leaves, so first setup, the dictionary update and the download list run as jobs and calls end to end; with no script on PATH; and the openers and the restart of the input method only with params their registration refuses.
func init() {
	register(family{
		name:    "linux_setup",
		goos:    []string{"linux"},
		methods: func(string) []string { return linuxSetupMethods },
		sessions: func(string) []spec {
			env := map[string]string{"PATH": "{{home}}/bin:/usr/bin:/bin", "MSIME_CLIENT_HOST_OPTIONS": "{{home}}/state/runtime-options.json"}
			return []spec{
				// The stand-in run by the setup job writes the state directory between calls: those are the core's writes, not the caller's.
				{env: env, setup: linuxSetupScript(linuxSetupStub), run: linuxSetupRound, coreWrites: []string{"state"}},
				{env: env, setup: linuxSetupScript(linuxSetupFailing), run: linuxSetupRound, coreWrites: []string{"state"}},
				{env: env, setup: func(sb *sandbox) error {
					if err := linuxSetupScript(linuxSetupStub)(sb); err != nil {
						return err
					}
					// A state directory that holds something other than the installer's anonymous account: setup refuses to prepare over it.
					return sb.write("state/notes.txt", []byte("user file\n"), 0o600)
				}, run: linuxSetupRound, coreWrites: []string{"state"}},
				{env: map[string]string{"PATH": "{{home}}/empty", "MSIME_CLIENT_HOST_OPTIONS": "{{home}}/state/runtime-options.json"}, run: linuxSetupRound},
				{env: map[string]string{"PATH": "{{home}}/empty"}, run: func(s *session) {
					for _, m := range linuxSetupMethods {
						s.invalid(m)
					}
					s.call("linux.run_setup", map[string]any{"download": false, "cloud_candidates": false})
					s.call("linux.run_dictionary_update", nil)
					s.call("linux.run_setup", map[string]any{"download": false, "other": 1})
					s.job("linux.run_setup", map[string]any{"download": "yes"})
					s.job("linux.run_dictionary_update", map[string]any{"x": 1})
					s.job("linux.dictionary_downloads", []any{})
					s.call("linux.setup_status", nil)
				}},
			}
		},
	})
}

var linuxSetupMethods = []string{
	"linux.setup_status", "linux.run_setup", "linux.run_dictionary_update", "linux.dictionary_downloads", "linux.open_fcitx5_configtool", "linux.open_input_method_settings", "linux.restart_input_method",
}

// linuxSetupStub stands in for msime-linux-setup: --list-downloads --json prints a download list, --status --json a status document, --state DIR [--update] prepares or updates DIR. Every line goes to stdout, one reader, so the events keep one order.
const linuxSetupStub = `#!/bin/sh
# p2corpus stand-in for msime-linux-setup.
case " $* " in
*" --list-downloads "*)
  echo '{"directory":"/usr/share/msime-client/downloads","artifacts":[{"name":"msime-dict.db","url":"https://example.com/msime-dict.db","mirrorUrl":"https://mirror.example.com/msime-dict.db","size":3,"sha256":"2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"}]}'
  exit 0 ;;
*" --status "*)
  echo '{"enabled":true,"current":false,"host":"fcitx5","list":"fcitx5"}'
  exit 0 ;;
esac
[ "$1" = "--state" ] || { echo "usage: msime-linux-setup --state DIR"; exit 2; }
state=$2
echo "report=$MSIME_LINUX_SETUP_REPORT"
echo 'msime-setup-stage: "verify"'
echo 'checking the dictionaries'
case " $* " in
*" --update "*)
  echo 'msime-setup-stage: "download"'
  echo 'msime-setup-stage: "update"'
  echo 'switched to the new dictionary generation'
  exit 0 ;;
esac
case " $* " in *" --download "*) echo 'msime-setup-stage: "download"' ;; esac
case " $* " in *" --cloud-candidates "*) echo 'cloud candidates on' ;; esac
echo 'msime-setup-stage: "prepare"'
mkdir -p "$state" || exit 1
chmod 700 "$state"
printf '%s\n' '{"preferences_directory":"'"$state"'"}' > "$state/runtime-options.json" || exit 1
chmod 600 "$state/runtime-options.json"
echo 'msime-setup-stage: "services"'
echo 'msime-setup-stage: "register"'
echo 'msime-setup-note: "log out and back in to finish"'
echo 'msime-setup-result: {"host":"fcitx5","enabled":true}'
echo 'msime-setup-stage: "nonsense"'
exit 0
`

// linuxSetupFailing fails every run after printing a line, as a script that hit an error does.
const linuxSetupFailing = `#!/bin/sh
# p2corpus stand-in for a failing msime-linux-setup.
echo 'msime-setup-stage: "verify"'
echo 'the lock file is damaged'
exit 3
`

func linuxSetupScript(body string) func(sb *sandbox) error {
	return func(sb *sandbox) error {
		return sb.write("bin/msime-linux-setup", []byte(body), 0o700)
	}
}

func linuxSetupRound(s *session) {
	s.call("linux.setup_status", nil)
	s.call("linux.dictionary_downloads", nil)
	s.job("linux.dictionary_downloads", nil)
	s.job("linux.run_dictionary_update", nil)
	s.job("linux.run_setup", map[string]any{"download": true, "cloud_candidates": true})
	s.call("linux.setup_status", map[string]any{})
	s.job("linux.run_setup", map[string]any{})
	s.job("linux.run_dictionary_update", nil)
	s.call("linux.setup_status", nil)
	s.call("settings.oobe_status", map[string]any{"directory": s.state})
}
