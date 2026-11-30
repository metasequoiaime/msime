package svc

import (
	"time"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/update"
	"msime/core/wire"
)

const updateCheckRequestLimit = 1 << 20

func init() { addArea("update_check", updateCheckRegister) }

type updateCheckRequest struct {
	_              sjson.DenyUnknownFields
	Platform       string  `json:"platform"`
	CurrentVersion string  `json:"current_version"`
	Edition        *string `json:"edition,omitzero"`
	Arch           *string `json:"arch,omitzero"`
	Channel        *string `json:"channel,omitzero"`
}

func updateCheckRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "update_check",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return updateCheck(r, d) })
}

func updateCheck(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > updateCheckRequestLimit {
		return Err("update_check_invalid", nil)
	}
	var request updateCheckRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("update_check_invalid", nil)
	}
	checkRequest := update.CheckRequest{
		Platform:       request.Platform,
		CurrentVersion: request.CurrentVersion,
		Edition:        request.Edition,
		Arch:           request.Arch,
		Channel:        request.Channel,
	}
	if _, _, ok := update.ValidateRequest(checkRequest); !ok {
		return Err("update_check_invalid", nil)
	}
	if d.Network == nil {
		return Err("update_check_unavailable", nil)
	}
	client, err := d.Network.Client(netx.Profile{
		Endpoint:      "https://api.github.com",
		UserAgent:     "msime-client",
		TotalTimeout:  10 * time.Second,
		RedirectLimit: 10,
	})
	if err != nil {
		return Err("update_check_unavailable", nil)
	}
	defer client.Close()
	result, err := update.Check(r.Ctx, client, checkRequest, update.ParseBuildRun(d.Getenv("MSIME_BUILD_RUN")))
	if err != nil {
		if err == update.ErrInvalid {
			return Err("update_check_invalid", nil)
		}
		return Err("update_check_unavailable", nil)
	}
	return OK(result)
}
