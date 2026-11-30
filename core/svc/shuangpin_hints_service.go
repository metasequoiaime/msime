package svc

import (
	"sort"
	"strings"

	"msime/core/prefs"
	"msime/core/shuangpin"
	"msime/core/wire"
)

var shuangpinHintKeyOrder = []string{"Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P", "A", "S", "D", "F", "G", "H", "J", "K", "L", "Z", "X", "C", "V", "B", "N", "M", ";"}

const shuangpinHintsProfileLimit = 64

func init() { addArea("shuangpin_hints", shuangpinHintsRegister) }

func shuangpinHintsRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "shuangpin_key_hints", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "profile", Enc: wire.EncText}}}, shuangpinKeyHints)
	Handle(c, Spec{Name: "shuangpin_zero_initials", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "profile", Enc: wire.EncText}}}, shuangpinZeroInitials)
}

func shuangpinProfileFromRequest(r *Request) (*prefs.ShuangpinCustomProfile, []byte) {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "profile", Kind: KindText}}, r.Params)
	if err != nil {
		return nil, InvalidParams(r.Method, err.Error())
	}
	profile := args[0].(string)
	if len(profile) > shuangpinHintsProfileLimit {
		return nil, Err("invalid shuangpin profile buffer", nil)
	}
	name, ok := prefs.ParseShuangpinProfile(profile)
	if !ok {
		return nil, nil
	}
	return shuangpin.Builtin(name), nil
}

func shuangpinKeyHints(r *Request) []byte {
	profile, failure := shuangpinProfileFromRequest(r)
	if failure != nil {
		return failure
	}
	if profile == nil {
		return OK(map[string]string{})
	}
	hints := make(map[string]string)
	for _, key := range shuangpinHintKeyOrder {
		initials := shuangpinUnitsOnKey(profile.Initials, key)
		finals := shuangpinUnitsOnKey(profile.Finals, key)
		switch {
		case initials == "" && finals == "":
			continue
		case initials == "":
			hints[key] = finals
		case finals == "":
			hints[key] = initials
		default:
			hints[key] = initials + " / " + finals
		}
	}
	return OK(hints)
}

func shuangpinZeroInitials(r *Request) []byte {
	profile, failure := shuangpinProfileFromRequest(r)
	if failure != nil {
		return failure
	}
	if profile == nil {
		return OK(map[string]string{})
	}
	return OK(profile.ZeroInitials)
}

func shuangpinUnitsOnKey(mapping map[string]string, key string) string {
	units := make([]string, 0)
	for unit, mapped := range mapping {
		if !strings.EqualFold(mapped, key) {
			continue
		}
		if strings.HasPrefix(unit, "v") {
			unit = "ü" + strings.TrimPrefix(unit, "v")
		}
		units = append(units, unit)
	}
	sort.Strings(units)
	return strings.Join(units, " ")
}
