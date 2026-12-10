//go:build android && !msime_engine_static

package main

import (
	"msime/core/input"
	"msime/core/svc"
)

func configureAndroidEngine(*svc.Deps, string) (*input.Registry, error) { return nil, nil }
