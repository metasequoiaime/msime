// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"
)

type goldenQuery struct{ query, provider any }

type goldenDriver struct {
	t           *testing.T
	session     *InputSession
	preferences map[string]any
	queries     map[string]goldenQuery
	capsLock    bool
	returned    any
}

func goldenNumber(value any) uint64 {
	number, ok := value.(json.Number)
	if !ok {
		return 0
	}
	result, _ := strconv.ParseUint(string(number), 10, 64)
	return result
}

func goldenFields(value any) map[string]any {
	fields, _ := value.(map[string]any)
	return fields
}

func goldenFloat(value any) float32 {
	switch value {
	case "nan":
		return float32(math.NaN())
	case "inf":
		return float32(math.Inf(1))
	case "-inf":
		return float32(math.Inf(-1))
	}
	result, _ := value.(json.Number).Float64()
	return float32(result)
}

func goldenCharacter(value any) (rune, bool) {
	if text, ok := value.(string); ok {
		return rune(text[0]), text[0] >= 'A' && text[0] <= 'Z'
	}
	fields := goldenFields(value)
	shift, _ := fields["shift"].(bool)
	return rune(fields["char"].(string)[0]), shift
}

func goldenMerge(base, patch map[string]any) {
	for key, value := range patch {
		left, right := goldenFields(base[key]), goldenFields(value)
		if left != nil && right != nil {
			goldenMerge(left, right)
		} else {
			base[key] = value
		}
	}
}

func goldenGeneration(view map[string]any, arg map[string]any) uint64 {
	generation := goldenNumber(view["generation"])
	if arg["stale"] == true {
		if generation == 0 {
			return 1
		}
		return generation - 1
	}
	return generation
}

func (d *goldenDriver) view(all bool) map[string]any {
	d.t.Helper()
	var data []byte
	var err error
	if all {
		data, err = d.session.CandidatesJSON(0, 0)
	} else {
		data, err = d.session.ViewJSON()
	}
	if err != nil {
		d.t.Fatal(err)
	}
	return goldenDecode(d.t, data).(map[string]any)
}

func (d *goldenDriver) candidate(arg map[string]any, all bool) (uint64, uint32) {
	d.t.Helper()
	view := d.view(all)
	rows, _ := view["candidates"].([]any)
	index := goldenNumber(arg["index"])
	if text, ok := arg["text"].(string); ok {
		found := false
		for _, row := range rows {
			candidate := goldenFields(row)
			if candidate["text"] == text {
				index = goldenNumber(goldenFields(candidate["id"])["index"])
				found = true
				break
			}
		}
		if !found {
			d.t.Fatalf("missing named candidate %q: %s", text, goldenJSON(d.t, view))
		}
	} else if global, ok := arg["global"]; ok {
		index = goldenNumber(global)
	} else if !all && index < uint64(len(rows)) {
		index = goldenNumber(goldenFields(goldenFields(rows[index])["id"])["index"])
	}
	return goldenGeneration(view, arg), uint32(index)
}

func goldenCommand(t *testing.T, arg any) InputCommand {
	t.Helper()
	name, named := arg.(string)
	if !named {
		return InputCommand(goldenNumber(arg))
	}
	commands := map[string]InputCommand{
		"backspace": InputCommandBackspace, "commit_candidate": InputCommandCommitCandidate, "commit_raw": InputCommandCommitRaw, "cancel": InputCommandCancel, "move_left": InputCommandMoveLeft, "move_right": InputCommandMoveRight, "move_home": InputCommandMoveHome, "move_end": InputCommandMoveEnd, "delete_forward": InputCommandDeleteForward, "finish_composition": InputCommandFinishComposition, "cycle_kana_variant": InputCommandCycleKanaVariant, "commit_reading": InputCommandCommitReading, "backspace_segment": InputCommandBackspaceSegment, "move_left_segment": InputCommandMoveLeftSegment, "move_right_segment": InputCommandMoveRightSegment, "commit_raw_without_learning": InputCommandCommitRawWithoutLearning, "convert_hanja": InputCommandOpenCandidateList, "open_candidate_list": InputCommandOpenCandidateList, "conversion_left": InputCommandConversionLeft, "conversion_right": InputCommandConversionRight, "cancel_after_host_commit": InputCommandCancelAfterHostCommit, "finish_on_focus_loss": InputCommandFinishOnFocusLoss,
		"next_page": InputCommandNextPage, "page_down": InputCommandNextPage, "previous_page": InputCommandPreviousPage, "page_up": InputCommandPreviousPage, "next_candidate": InputCommandNextCandidate, "down": InputCommandNextCandidate, "previous_candidate": InputCommandPreviousCandidate, "up": InputCommandPreviousCandidate, "first_candidate": InputCommandFirstCandidate, "last_candidate": InputCommandLastCandidate, "first_candidate_or_home": InputCommandFirstCandidateOrHome,
	}
	command, ok := commands[name]
	if !ok {
		t.Fatalf("unknown golden command: %s", name)
	}
	return command
}

func goldenSource(value any) uint32 {
	switch value {
	case "cloud":
		return 0
	case "ai":
		return 1
	}
	return uint32(goldenNumber(value))
}

func goldenOnlineKind(source uint32) OnlineKind {
	if source > 1 {
		return OnlineKind(math.MaxUint32)
	}
	if source == 0 {
		return OnlineCloud
	}
	return OnlineAI
}

func (d *goldenDriver) key(event KeyEvent) error {
	event.CapsLock = d.capsLock
	result, err := d.session.Key(event)
	if event.Kind == InputKeyPress && err == nil {
		d.returned = json.Number(strconv.FormatUint(uint64(result.Answer), 10))
	}
	return err
}

func (d *goldenDriver) step(op string, arg any) []error {
	d.t.Helper()
	d.returned = nil
	if op == "type" || op == "grid_key" {
		var results []error
		for _, key := range []byte(arg.(string)) {
			if op == "type" {
				results = append(results, d.step("char", string(key))...)
			} else {
				_, err := d.session.GridKey(rune(key), GridKey)
				results = append(results, err)
			}
		}
		return results
	}
	fields := goldenFields(arg)
	var err error
	switch op {
	case "char", "touch":
		key, shift := goldenCharacter(arg)
		event := KeyEvent{Kind: InputKeyChar, Codepoint: key}
		if shift {
			event.Modifiers = InputKeyShift
		}
		if op == "touch" {
			event.Kind, event.GeometryID = InputKeyTouch, uint32(goldenNumber(fields["geometry"]))
			event.X, event.Y = goldenFloat(fields["x"]), goldenFloat(fields["y"])
		}
		err = d.key(event)
	case "punctuation", "punctuation_ascii", "punctuation_with_context":
		event := KeyEvent{Kind: InputKeyPunct}
		if op == "punctuation_with_context" {
			event.Codepoint = rune(fields["char"].(string)[0])
			event.ContextBefore = rune(goldenNumber(fields["preceding"]))
		} else {
			event.Codepoint = rune(arg.(string)[0])
		}
		if op == "punctuation_ascii" {
			event.Kind = InputKeyPunctASCII
		}
		err = d.key(event)
	case "command":
		_, err = d.session.Command(goldenCommand(d.t, arg))
	case "select", "select_any", "pin", "remove", "fix_position", "clear_position":
		generation, index := d.candidate(fields, op == "select_any")
		actions := map[string]InputSelectOp{"select": InputSelect, "select_any": InputSelectAny, "pin": InputSelectPin, "remove": InputSelectRemove, "fix_position": InputSelectFixPosition, "clear_position": InputSelectClearPosition}
		_, err = d.session.Select(generation, index, actions[op], int32(goldenNumber(fields["position"])))
	case "select_edge":
		generation, index := d.candidate(fields, false)
		edge := Edge(goldenNumber(fields["edge"]))
		if fields["edge"] == "first" {
			edge = EdgeFirstHan
		} else if fields["edge"] == "last" {
			edge = EdgeLastHan
		}
		_, err = d.session.SelectEdge(generation, index, edge)
	case "choose_nine_key_spelling":
		view := d.view(false)
		index := goldenNumber(fields["index"])
		if spelling, ok := fields["spelling"].(string); ok {
			found := false
			for position, item := range view["nine_key_spellings"].([]any) {
				if item == spelling {
					index, found = uint64(position), true
					break
				}
			}
			if !found {
				d.t.Fatalf("missing spelling: %s", spelling)
			}
		}
		_, err = d.session.NineKey(NineKeyChooseSpelling, goldenGeneration(view, fields), uint32(index), nil)
	case "set_key_geometry":
		var data []byte
		if arg != nil {
			data = goldenJSON(d.t, arg)
		}
		err = d.session.SetKeyGeometry(data)
	case "grid_helpcode":
		var key rune
		if letter, ok := fields["letter"].(string); ok {
			key = rune(letter[0])
		}
		_, err = d.session.GridKey(key, GridKeyOp(goldenNumber(fields["op"])+1))
	case "balance_paired_punctuation":
		_, err = d.session.BalancePaired(arg.(string))
	case "focus", "set_field_traits", "set_active":
		field := Field{Op: FocusIn}
		if op == "set_field_traits" {
			field.Op, field.Traits = FocusTraits, FieldTraits(goldenNumber(arg))
		} else if op == "focus" {
			if !arg.(bool) {
				field.Op = FocusOut
			}
		} else {
			field.Op = FocusDeactivate
			if arg.(bool) {
				field.Op = FocusActivate
			}
		}
		var result InputResult
		result, err = d.session.Focus(field)
		if err == nil && op == "set_active" {
			d.returned = result.Answer != 0
		} else if err == nil && op == "set_field_traits" {
			d.returned = json.Number(strconv.FormatUint(uint64(result.Answer), 10))
		}
	case "key":
		err = d.key(KeyEvent{Kind: InputKeyPress, Press: uint32(goldenNumber(arg))})
	case "view":
		_, err = d.session.ViewJSON()
	case "all_candidates", "candidate_range":
		_, err = d.session.CandidatesJSON(uint32(goldenNumber(fields["start"])), uint32(goldenNumber(fields["count"])))
	case "reset_cache":
		err = d.session.ResetCache()
	case "update_preferences":
		if patch := goldenFields(fields["patch"]); patch != nil {
			goldenMerge(d.preferences, patch)
		}
		err = d.session.Reload(goldenJSON(d.t, map[string]any{"format_version": 1, "revision": goldenNumber(fields["revision"]), "preferences": d.preferences}))
	case "online_query":
		var raw []byte
		raw, err = d.session.PendingQuery(OnlineCloud)
		if err == nil {
			query := goldenDecode(d.t, raw)
			if query != nil {
				name, ok := arg.(string)
				if !ok {
					name = "current"
				}
				// 配置快照必须深拷贝；后续偏好更新不能改写此前查询的 provider 身份。
				provider := goldenDecode(d.t, goldenJSON(d.t, d.preferences["cloud_candidate_provider"]))
				d.queries[name] = goldenQuery{query, provider}
			}
		}
	case "apply_online_candidate", "apply_online_candidates", "apply_cloud_response", "resolve_online_candidates":
		name, ok := fields["query"].(string)
		if !ok {
			name = "current"
		}
		query, found := d.queries[name]
		if !found {
			query.query = name
		}
		source := goldenSource(fields["source"])
		if op == "apply_cloud_response" {
			source = 0
		}
		actions := map[string]string{"apply_online_candidate": "candidate", "apply_online_candidates": "candidates", "apply_cloud_response": "cloud_response", "resolve_online_candidates": "resolve"}
		answer := map[string]any{"op": actions[op], "query": query.query, "source": source}
		for _, key := range []string{"candidate", "candidates", "body"} {
			if value, ok := fields[key]; ok {
				answer[key] = value
			}
		}
		if op == "apply_cloud_response" {
			answer["provider_json"] = query.provider
		}
		_, err = d.session.ApplyOnline(goldenNumber(goldenFields(query.query)["generation"]), goldenOnlineKind(source), goldenJSON(d.t, answer))
	case "clear_online_candidates":
		_, err = d.session.ClearOnline(goldenOnlineKind(goldenSource(fields["source"])))
	case "set_ai_credential":
		err = d.session.SetAICredential([]byte(arg.(string)))
	default:
		modes := map[string]InputMode{"set_chinese_punctuation": InputModeChinesePunct, "set_paired_punctuation": InputModePairedPunct, "set_punctuation_lock": InputModePunctLock, "set_english_mode": InputModeEnglish, "set_character_width": InputModeWidth, "set_multilingual_output": InputModeMultilingual, "set_nine_key_mode": InputModeNineKey, "set_key_grid": InputModeKeyGrid, "set_caps_lock": InputModeCapsLock, "set_candidate_page_size": InputModePageSize, "set_private_session": InputModePrivateSession, "set_lifecycle": InputModeLifecycle}
		mode, ok := modes[op]
		if !ok {
			d.t.Fatalf("no formal G1 mapping for host golden op %s", op)
		}
		value := int64(goldenNumber(arg))
		if enabled, boolean := arg.(bool); boolean && enabled {
			value = 1
		}
		if op == "set_caps_lock" {
			d.capsLock = value != 0
		}
		var applied int64
		applied, err = d.session.SetMode(mode, value)
		if err == nil && op == "set_lifecycle" {
			d.returned = json.Number(strconv.FormatInt(applied, 10))
		}
	}
	return []error{err}
}
