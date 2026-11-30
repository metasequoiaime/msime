package svc

import (
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/update"
	"msime/core/wire"
)

func init() { addArea("update_background_check", updateBackgroundCheckRegister) }

type updateBackgroundCheckRequest struct {
	_              sjson.DenyUnknownFields
	Directory      string  `json:"directory"`
	Platform       string  `json:"platform"`
	CurrentVersion string  `json:"current_version"`
	Edition        *string `json:"edition,omitzero"`
	Arch           *string `json:"arch,omitzero"`
	Channel        *string `json:"channel,omitzero"`
}

func updateBackgroundCheckRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "update_background_check",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return updateBackgroundCheck(r, d) })
}

func updateBackgroundCheck(r *Request, d *Deps) []byte {
	var request updateBackgroundCheckRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid update check request", nil)
	}
	checkRequest := update.CheckRequest{
		Platform:       request.Platform,
		CurrentVersion: request.CurrentVersion,
		Edition:        request.Edition,
		Arch:           request.Arch,
		Channel:        request.Channel,
	}
	disabled := update.BackgroundCheckDisabled("", d.Getenv("MSIME_DISABLE_UPDATE_CHECK"))
	outcome, err := update.RunBackgroundCheck(r.Ctx, request.Directory, checkRequest, d.Network, time.Now(), update.ParseBuildRun(d.Getenv("MSIME_BUILD_RUN")), disabled)
	if err == update.ErrBackgroundInvalid {
		return Err("invalid update check request", nil)
	}
	if err != nil {
		return Err("the update check record is unavailable", nil)
	}
	return OK(outcome)
}
