package prefs

// The preference-side rule of the trailing / that turns a shuangpin composition into super jianpin (local_modes.super_jianpin_slash, #10860), the Go port of crates/client-core/src/jianpin_slash.rs: who already holds /. The Engine yields under the same conditions (msime_engine super_jianpin_slash_ready); a settings page that greys the switch out and names the holder calls this instead of writing the rule again.

// SlashConflict is what already holds / so the trailing super jianpin yields (jianpin_slash.rs:5-15). It is serialised (Serialize only) as its snake_case name.
type SlashConflict uint8

const (
	// SlashConflictDirectHelpcodeSlash is the Wanxiang-style shuangpin helpcode ending its four codes with / (shuangpin_helpcode.modes.direct_helpcode and direct_helpcode_slash).
	SlashConflictDirectHelpcodeSlash SlashConflict = iota
	// SlashConflictHelpcodeTriggerKey is / as the shuangpin helpcode lead key (shuangpin_helpcode.trigger_key).
	SlashConflictHelpcodeTriggerKey
	// SlashConflictEnumerationComma is / typing the enumeration comma under Chinese punctuation (enumeration_comma_slash).
	SlashConflictEnumerationComma
)

var sectionsInputSlashConflictCodec = enumsCodec{rust: "SlashConflict", names: []string{"direct_helpcode_slash", "helpcode_trigger_key", "enumeration_comma"}}

func (c SlashConflict) String() string { return sectionsInputSlashConflictCodec.name(uint8(c)) }

func (c SlashConflict) MarshalText() ([]byte, error) {
	return sectionsInputSlashConflictCodec.marshalText(uint8(c))
}

// SuperJianpinSlashConflict is super_jianpin_slash_conflict (jianpin_slash.rs:17-30) over the two preferences it reads: preferences.shuangpin_helpcode, and preferences.enumeration_comma_slash, which is what punctuation_marks resolves enumeration_comma_slash to (engine-runtime punctuation.rs resolve_punctuation_marks passes it through unchanged). ok is false when / is free. It looks only at who holds /, not at whether super_jianpin or the switch itself is on.
func SuperJianpinSlashConflict(shuangpinHelpcode HelpcodePreferences, enumerationCommaSlash bool) (SlashConflict, bool) {
	if shuangpinHelpcode.Modes.DirectHelpcode && shuangpinHelpcode.Modes.DirectHelpcodeSlash {
		return SlashConflictDirectHelpcodeSlash, true
	}
	if shuangpinHelpcode.TriggerKey == "/" {
		return SlashConflictHelpcodeTriggerKey, true
	}
	if enumerationCommaSlash {
		return SlashConflictEnumerationComma, true
	}
	return 0, false
}
