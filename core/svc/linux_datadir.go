//go:build linux && !android

package svc

import (
	"fmt"
	"io"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/platform/linux"
	"msime/core/wire"
)

func init() { addArea("linux_datadir", linuxDataDirRegister) }

type linuxDataDirArea struct {
	d       *Deps
	restart func() bool
}

func linuxDataDirRegister(core *wire.Core, deps *Deps) {
	area := &linuxDataDirArea{d: deps, restart: func() bool {
		if err := linux.SetupRestartInputMethod(); err != nil {
			fmt.Fprintf(os.Stderr, "msime-settings-host: data directory moved, but restarting the input method failed (%s)\n", linux.SetupErrorCode(err))
			return false
		}
		return true
	}}
	Handle(core, Spec{Name: "linux.data_directory_status", Shape: wire.ShapeVoid}, area.status)
	Handle(core, Spec{Name: "linux.data_directory_move", Flags: FlagJobRequired, Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "target", Enc: wire.EncText}}}, area.move)
}

type linuxDataDirMoveParams struct {
	_      Serde  `serde:"MoveParams,deny_unknown_fields"`
	Target string `serde:"target"`
}

func (area *linuxDataDirArea) options() (map[string]any, string, string, bool) {
	path := (&linuxSetupArea{d: area.d}).optionsPath()
	document, ok := linuxSetupReadOptions(path)
	root, valid := linux.DataDirDefaultRoot(area.d.Getenv)
	return document, path, root, ok && valid
}

func (area *linuxDataDirArea) status(request *Request) []byte {
	if envelope := linuxSetupNoParams(request); envelope != nil {
		return envelope
	}
	document, _, root, ok := area.options()
	if !ok {
		return Err("data_directory_unavailable", nil)
	}
	status, err := linux.DataDirStatus(document, root)
	if err != nil {
		return Err(linux.DataDirErrorCode(err), nil)
	}
	return OK(status)
}

func (area *linuxDataDirArea) move(request *Request) []byte {
	var params linuxDataDirMoveParams
	if envelope := request.Parse(&params); envelope != nil {
		return envelope
	}
	if len(params.Target) > 16*1024 || !pathtrust.IsAbs(params.Target) {
		return Err("data_directory_invalid", nil)
	}
	document, path, root, ok := area.options()
	if !ok {
		return Err("data_directory_unavailable", nil)
	}
	moved, err := linux.DataDirMove(document, path, params.Target, root, func(userData, dictionaries string) (io.Closer, error) {
		return linux.DataDirHoldHostsForMove(userData, dictionaries, area.d.AcquireMaintenanceLease)
	}, area.restart)
	if err != nil {
		return Err(linux.DataDirErrorCode(err), nil)
	}
	return OK(moved)
}
