// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Command engine-nsgo-example is a pinyin input box on the msime engine's C library through its Go binding (msime/engine-go), in an NSGo window. It loads the library MSIME_ENGINE_LIB names, prepares the dictionary in MSIME_ENGINE_RESOURCES into user_data and cache under a temporary directory of its own, which it removes as it exits, and routes every key as the engine's README says. run.sh builds the fixture dictionary and runs it with go tool nsgo dev.
package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	data, err := os.MkdirTemp("", "msime-engine-nsgo-")
	if err != nil {
		log.Fatal(err)
	}
	eng := NewEngine(Config{Library: os.Getenv("MSIME_ENGINE_LIB"), Resources: os.Getenv("MSIME_ENGINE_RESOURCES"), Data: data})
	// nsgo dev and a terminal's Ctrl-C end the app with SIGINT, which NSGo leaves to the app: quit as closing the window does, so Run returns and the cleanup below runs.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	nsgo.Run(func(cx *core.Scope) core.Node {
		go func() {
			<-signals
			cx.Post(cx.Quit)
		}()
		return App(cx, eng)
	}, nsgo.WindowSize(560, 380))
	if err := eng.Close(); err != nil {
		log.Print(err)
	}
	if err := os.RemoveAll(data); err != nil {
		log.Print(err)
	}
}
