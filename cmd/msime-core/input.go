//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/input"
	"msime/core/svc"
	"msime/core/wire"
	msimeengine "msime/engine-go"
)

const inputSessionRequestLimit = 1 << 20

type inputOpenRequest struct {
	sjson.DenyUnknownFields
	HostJSON   json.RawMessage  `json:"host_json"`
	TablesJSON *json.RawMessage `json:"tables_json"`
}

type inputKeyRequest struct {
	sjson.DenyUnknownFields
	Session uint64        `json:"session"`
	Event   inputKeyEvent `json:"event"`
}

type inputKeyEvent struct {
	sjson.DenyUnknownFields
	Kind          uint32  `json:"kind"`
	Codepoint     uint32  `json:"codepoint"`
	Modifiers     uint32  `json:"modifiers"`
	Press         uint32  `json:"press"`
	CapsLock      bool    `json:"caps_lock"`
	ContextBefore uint32  `json:"context_before"`
	GeometryID    uint32  `json:"geometry_id"`
	X             float32 `json:"x"`
	Y             float32 `json:"y"`
}

type inputFocusRequest struct {
	sjson.DenyUnknownFields
	Session uint64 `json:"session"`
	Op      uint32 `json:"op"`
	Traits  uint32 `json:"traits"`
}

func registerInputMethods(core *wire.Core, registry *input.Registry) {
	core.OnClose(func() { _ = registry.CloseAll() })
	core.Handle(wire.Method{Name: "input_session_open", Args: []wire.Arg{{Name: "host_json", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		if len(params) > inputSessionRequestLimit {
			return nil, wire.Fail("input_invalid", nil)
		}
		var request inputOpenRequest
		if sjson.Unmarshal(params, &request) != nil || len(request.HostJSON) == 0 || string(request.HostJSON) == "null" {
			return nil, wire.Fail("input_invalid", nil)
		}
		var id uint64
		var err error
		if request.TablesJSON == nil {
			id, err = registry.Open(request.HostJSON)
		} else {
			id, err = registry.OpenWithTables(request.HostJSON, *request.TablesJSON)
		}
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return map[string]uint64{"session": id}, nil
	})
	core.Handle(wire.Method{Name: "input_session_key"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputKeyRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, err := registry.Key(request.Session, inputKey(request.Event))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_set_tables", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "tables", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "tables", Kind: svc.KindJSON}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_set_tables", err.Error())
		}
		if err := registry.SetTables(args[0].(uint64), args[1].([]byte)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
	core.Handle(wire.Method{Name: "input_session_reload", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "preferences", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "preferences", Kind: svc.KindJSON}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_reload", err.Error())
		}
		if err := registry.Reload(args[0].(uint64), args[1].([]byte)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
	core.Handle(wire.Method{Name: "input_session_command", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "command", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "command", Kind: svc.KindU32}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_command", err.Error())
		}
		result, err := registry.Command(args[0].(uint64), msimeengine.InputCommand(args[1].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_select", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "index", Enc: wire.EncU64}, {Name: "op", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "generation", Kind: svc.KindU64}, {Name: "index", Kind: svc.KindU32}, {Name: "op", Kind: svc.KindU8}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_select", err.Error())
		}
		result, err := registry.Select(args[0].(uint64), args[1].(uint64), uint32(args[2].(uint64)), msimeengine.InputSelectOp(args[3].(uint64)), 0)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_select_edge", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "index", Enc: wire.EncU64}, {Name: "edge", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "generation", Kind: svc.KindU64}, {Name: "index", Kind: svc.KindU32}, {Name: "edge", Kind: svc.KindU8}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_select_edge", err.Error())
		}
		result, err := registry.SelectEdge(args[0].(uint64), args[1].(uint64), uint32(args[2].(uint64)), msimeengine.Edge(args[3].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_candidate", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "row", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "generation", Kind: svc.KindU64}, {Name: "row", Kind: svc.KindU32}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_candidate", err.Error())
		}
		candidate, err := registry.Candidate(args[0].(uint64), args[1].(uint64), uint32(args[2].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputCandidate(candidate), nil
	})
	core.Handle(wire.Method{Name: "input_session_candidates", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "start", Enc: wire.EncU64}, {Name: "count", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "start", Kind: svc.KindU32}, {Name: "count", Kind: svc.KindU32}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_candidates", err.Error())
		}
		candidates, err := registry.CandidatesJSON(args[0].(uint64), uint32(args[1].(uint64)), uint32(args[2].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return candidates, nil
	})
	core.Handle(wire.Method{Name: "input_session_set_mode", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "mode", Enc: wire.EncU64}, {Name: "value", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "mode", Kind: svc.KindU32}, {Name: "value", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_set_mode", err.Error())
		}
		applied, err := registry.SetMode(args[0].(uint64), msimeengine.InputMode(args[1].(uint64)), int64(args[2].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return map[string]int64{"applied": applied}, nil
	})
	core.Handle(wire.Method{Name: "input_session_focus"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputFocusRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, err := registry.Focus(request.Session, msimeengine.Field{Op: msimeengine.FocusOp(request.Op), Traits: msimeengine.FieldTraits(request.Traits)})
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_reset_cache", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_reset_cache", err.Error())
		}
		if err := registry.ResetCache(args[0].(uint64)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
	core.Handle(wire.Method{Name: "input_session_events", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_events", err.Error())
		}
		events, err := registry.TakeEvents(args[0].(uint64))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return events, nil
	})
	core.Handle(wire.Method{Name: "input_session_set_key_geometry", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "geometry", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "geometry", Kind: svc.KindJSON}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_set_key_geometry", err.Error())
		}
		if err := registry.SetKeyGeometry(args[0].(uint64), args[1].([]byte)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
	core.Handle(wire.Method{Name: "input_session_grid_key", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "key", Enc: wire.EncU64}, {Name: "op", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "key", Kind: svc.KindU32}, {Name: "op", Kind: svc.KindU8}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_grid_key", err.Error())
		}
		result, err := registry.GridKey(args[0].(uint64), rune(args[1].(uint64)), msimeengine.GridKeyOp(args[2].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_balance_paired", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "opening", Enc: wire.EncText}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "opening", Kind: svc.KindText}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_balance_paired", err.Error())
		}
		result, err := registry.BalancePaired(args[0].(uint64), args[1].(string))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_nine_key", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "op", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "index", Enc: wire.EncU64}, {Name: "arg", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "op", Kind: svc.KindU8}, {Name: "generation", Kind: svc.KindU64}, {Name: "index", Kind: svc.KindU32}, {Name: "arg", Kind: svc.KindJSON}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_nine_key", err.Error())
		}
		result, err := registry.NineKey(args[0].(uint64), msimeengine.NineKeyOp(args[1].(uint64)), args[2].(uint64), uint32(args[3].(uint64)), args[4].([]byte))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_typing_effect", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "event", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "event", Kind: svc.KindU32}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_typing_effect", err.Error())
		}
		answer, err := registry.TypingEffect(args[0].(uint64), uint32(args[1].(uint64)))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return map[string]uint32{"answer": answer}, nil
	})
	core.Handle(wire.Method{Name: "input_session_view", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_view", err.Error())
		}
		view, err := registry.ViewJSON(args[0].(uint64))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return view, nil
	})
	core.Handle(wire.Method{Name: "input_session_close", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_close", err.Error())
		}
		if err := registry.Close(args[0].(uint64)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
}

func inputKey(event inputKeyEvent) msimeengine.KeyEvent {
	return msimeengine.KeyEvent{
		Kind: msimeengine.InputKeyKind(event.Kind), Codepoint: rune(event.Codepoint), Modifiers: event.Modifiers,
		Press: event.Press, CapsLock: event.CapsLock, ContextBefore: rune(event.ContextBefore), GeometryID: event.GeometryID,
		X: event.X, Y: event.Y,
	}
}

func inputResult(result msimeengine.InputResult) map[string]any {
	return map[string]any{
		"flags": result.Flags, "generation": result.Generation, "caret": result.Caret,
		"selected_position": result.SelectedPosition, "efficiency_rank": result.EfficiencyRank,
		"tail_chars": result.TailChars, "sound_cue": result.SoundCue, "typing_effect": result.TypingEffect,
		"commit_source": result.CommitSource, "commit_scheme": result.CommitScheme,
		"commit_local_mode": result.CommitLocalMode, "answer": result.Answer,
		"commit": result.Commit, "commit_cursor_suffix": result.CommitCursorSuffix,
		"preedit": result.Preedit, "diagnostic": result.Diagnostic,
	}
}

func inputCandidate(candidate msimeengine.InputCandidate) map[string]any {
	return map[string]any{
		"flags": candidate.Flags, "generation": candidate.Generation, "row": candidate.Row, "seat": candidate.Seat,
		"source": candidate.Source, "fixed_position": candidate.FixedPosition, "text": candidate.Text,
		"code": candidate.Code, "annotation": candidate.Annotation, "translation": candidate.Translation,
		"script_annotation": candidate.ScriptAnnotation,
	}
}
