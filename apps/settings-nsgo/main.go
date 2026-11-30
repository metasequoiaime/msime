// Command msime-settings-nsgo is msime's settings app on NSGo: one Go app for macOS, Windows, Linux, iOS and Android over the Rust core's generic msime_client_call entry.
package main

import (
	"fmt"
	"os"

	"github.com/nsgo-dev/nsgo"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/instance"
	_ "msime/settings-nsgo/internal/pages/all"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/shell"
	_ "msime/settings-nsgo/locales"
)

func main() {
	platform.Preflight()
	env := hostenv.FromProcess(os.Args, os.Getenv)
	var inst *instance.Instance
	if !hostenv.IsMobile(env.Platform) {
		// A settings window may already be open: hand it this launch's route and leave. This runs before nsgo.Run and makes no Rust call, so a forwarded launch never opens a window.
		dir, err := hostenv.InstanceDirectory(env)
		if err == nil {
			var primary bool
			inst, primary, err = instance.Acquire(dir, env.Route.String())
			if err == nil && !primary {
				return
			}
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "msime-settings-nsgo: single instance: %v\n", err)
		}
		defer inst.Close()
	}
	nsgo.Run(shell.App(shell.Options{Env: env, Instance: inst}), nsgo.WindowSize(1040, 720))
}
