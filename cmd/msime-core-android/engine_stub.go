//go:build android && !msime_engine_static

package main

import "msime/core/svc"

func configureAndroidEngine(*svc.Deps, string) error { return nil }
