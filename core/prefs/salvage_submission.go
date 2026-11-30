package prefs

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"msime/core/base/sjson"
)

// PreferencesFromSubmission is Preferences::from_submission (crates/client-core/src/preferences.rs:5499-5515): the preferences a host or the settings page submits to be saved (the JSON a save entry point receives), as a tree as sjson reads any.
//
// The lenient reading of the disk (an order that drops unknown and repeated actions, enabled lists and fuzzy rules that drop unknown names) exists so a document another version wrote still reads. A submission comes from this version's settings page or host, so a name it does not know is the host's bug: tidying it into a valid value would turn "save failed" into "changed but has no effect". So this stays strict: the text edit order must be a complete arrangement of this version's actions without repeats, and the enabled list, the selected scheme and the fuzzy rules must not hold a name this version does not know (Json, or InvalidTextEditButtonOrder for the order).
func PreferencesFromSubmission(value any) (Preferences, error) {
	if newer := unknownNewerListValues(value); len(newer) > 0 {
		written, err := sjson.Marshal(newer[0].value)
		if err != nil {
			return Preferences{}, storeJSONError(err)
		}
		return Preferences{}, storeJSONError(fmt.Errorf("unknown value %s in %s", written, strings.Join(newer[0].path, ".")))
	}
	var order []TextEditButton
	member, ordered := unknownLookup(value, "touch_text_edit_button_order")
	if ordered {
		var err error
		if order, err = salvageStrictTextEditOrder(member); err != nil {
			return Preferences{}, storeJSONError(err)
		}
	}
	encoded, err := sjson.Marshal(value)
	if err != nil {
		return Preferences{}, storeJSONError(err)
	}
	var preferences Preferences
	if err := sjson.Unmarshal(encoded, &preferences); err != nil {
		return Preferences{}, storeJSONError(err)
	}
	if ordered && !slices.Equal(order, []TextEditButton(preferences.TouchTextEditButtonOrder)) {
		return Preferences{}, &PreferencesError{Kind: PreferencesInvalidTextEditButtonOrder}
	}
	return preferences, nil
}

// salvageStrictTextEditOrder is Vec::<TextEditButton>::deserialize: an array whose every element is an action name this version knows; anything else, null included, is an error.
func salvageStrictTextEditOrder(value any) ([]TextEditButton, error) {
	elements, ok := value.([]any)
	if !ok {
		return nil, errors.New("invalid type: expected a sequence")
	}
	order := make([]TextEditButton, 0, len(elements))
	for _, element := range elements {
		encoded, err := sjson.Marshal(element)
		if err != nil {
			return nil, err
		}
		var button TextEditButton
		if err := sjson.Unmarshal(encoded, &button); err != nil {
			return nil, err
		}
		order = append(order, button)
	}
	return order, nil
}
