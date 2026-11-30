package prefs

import "msime/core/base/sjson"

// What core/prefs/settingsdoc (crates/client-core/src/settings_document.rs) needs from this package and cannot rebuild outside it: the exact tree serde_json::to_value builds from a Preferences, and deserialize_keeping_unknown together with newer_list_values, which walk the read forms this package keeps private.

// SettingsdocTree is serde_json::to_value(preferences) as export_document and import_document build it (settings_document.rs:70, :110): the encoded preferences as a tree of map[string]any, []any and the number types sjson uses for any, every member Preferences writes included (touch_text_edit_button_order too, which only DocumentForDisk leaves out). A fresh tree on every call.
func SettingsdocTree(preferences Preferences) (map[string]any, error) {
	encoded, err := sjson.Marshal(preferences)
	if err != nil {
		return nil, err
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		return nil, err
	}
	return tree.(map[string]any), nil
}

// SettingsdocDecodeStrict is how import_document reads a preferences object (settings_document.rs:118-124): deserialize_keeping_unknown::<Preferences>(object, &[]) and newer_list_values(object). newer reports whether object holds a member Preferences does not declare or a list value only a newer version knows; the error is the one reading object as Preferences gives.
func SettingsdocDecodeStrict(object map[string]any) (preferences Preferences, newer bool, err error) {
	preferences, unknown, err := unknownDeserializeKeeping[Preferences](object, nil)
	if err != nil {
		return Preferences{}, false, err
	}
	return preferences, len(unknown) > 0 || len(unknownNewerListValues(object)) > 0, nil
}
