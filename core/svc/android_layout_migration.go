package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

const androidLayoutMigrationRequestLimit = 64 * 1024

type androidLayoutMigrationRequest struct {
	_                   sjson.DenyUnknownFields
	Directory           *string  `json:"directory"`
	Revision            *uint64  `json:"revision"`
	LongSpace           *bool    `json:"long_space"`
	NumberRow           *bool    `json:"number_row"`
	NineKeySymbols      []string `json:"nine_key_symbols"`
	NineKeyDigitSymbols []string `json:"nine_key_digit_symbols"`
	NineKeySwipe        *string  `json:"nine_key_swipe"`
}

func init() { addArea("android_layout_migration", androidLayoutMigrationRegister) }

func androidLayoutMigrationRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "migrate_android_key_layout", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, androidLayoutMigration)
}

func androidLayoutMigration(r *Request) []byte {
	if len(r.Params) > androidLayoutMigrationRequestLimit {
		return Err("invalid layout migration request", nil)
	}
	var request androidLayoutMigrationRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Directory == nil || request.Revision == nil || request.LongSpace == nil || request.NumberRow == nil {
		return Err("invalid layout migration request", nil)
	}
	if !pathtrust.IsAbs(*request.Directory) {
		return Err("preferences directory must be absolute", nil)
	}
	swipe := prefs.TouchNineKeySwipeOff
	if request.NineKeySwipe != nil {
		if parsed, ok := prefs.ParseTouchNineKeySwipeDigits(*request.NineKeySwipe); ok {
			swipe = parsed
		}
	}
	snapshot, err := prefs.NewPreferencesStore(*request.Directory).MigrateAndroidKeyLayout(
		*request.Revision,
		*request.LongSpace,
		*request.NumberRow,
		request.NineKeySymbols,
		request.NineKeyDigitSymbols,
		swipe,
	)
	if err != nil {
		return Err(prefsErrorText(err), nil)
	}
	value, failure := prefsValue(snapshot)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(value)
}
