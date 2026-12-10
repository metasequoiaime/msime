// Package dispatch 注册桌面和 Android 共用的输入会话 RPC。
package dispatch

import (
	"context"
	"encoding/json"
	"fmt"

	"msime/core/base/sjson"
	"msime/core/input"
	"msime/core/prefs"
	"msime/core/providers/ai"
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

type inputOnlineQueryRequest struct {
	sjson.DenyUnknownFields
	Session uint64 `json:"session"`
	Kind    uint32 `json:"kind"`
}

type inputOnlineApplyRequest struct {
	sjson.DenyUnknownFields
	Session    uint64          `json:"session"`
	Generation uint64          `json:"generation"`
	Kind       uint32          `json:"kind"`
	Document   json.RawMessage `json:"document"`
}

type inputOnlineClearRequest struct {
	sjson.DenyUnknownFields
	Session uint64 `json:"session"`
	Kind    uint32 `json:"kind"`
}

type inputAICredentialRequest struct {
	sjson.DenyUnknownFields
	Session uint64 `json:"session"`
	Token   string `json:"token"`
}

type inputSettledPollRequest struct {
	sjson.DenyUnknownFields
	Session uint64 `json:"session"`
	Token   uint64 `json:"token"`
	Accept  bool   `json:"accept"`
}

type inputAIRequestRequest struct {
	sjson.DenyUnknownFields
	Session uint64          `json:"session"`
	Query   json.RawMessage `json:"query"`
}

type inputHostDocument struct {
	Preferences json.RawMessage `json:"preferences"`
}

type inputPreferencesSource struct {
	sjson.DenyUnknownFields
	Dir string          `json:"dir"`
	Doc json.RawMessage `json:"doc"`
}

type inputPreferencesDocument struct {
	Preferences json.RawMessage `json:"preferences"`
}

type inputOnlineQuery struct {
	Mode           string         `json:"mode"`
	AIContext      string         `json:"ai_context"`
	QueryText      string         `json:"query_text"`
	PinyinSegments []string       `json:"pinyin_segments"`
	AIEligible     bool           `json:"ai_eligible"`
	AIAssistant    *inputAIConfig `json:"ai_assistant"`
}

type inputAIConfig struct {
	Enabled        bool   `json:"enabled"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	Endpoint       string `json:"endpoint"`
	CandidateLimit uint8  `json:"candidate_limit"`
	Thinking       string `json:"thinking"`
	PromptID       string `json:"prompt_id"`
	PromptCustom1  string `json:"prompt_custom_1"`
	PromptCustom2  string `json:"prompt_custom_2"`
	PromptCustom3  string `json:"prompt_custom_3"`
}

type smartPunctuationRequest struct {
	sjson.DenyUnknownFields
	Session uint64          `json:"session"`
	Request json.RawMessage `json:"request"`
}

// Register 把输入会话的 wire 契约接到同一注册表。
func Register(core *wire.Core, registry *input.Registry) {
	core.OnClose(func() { _ = registry.CloseAll() })
	core.Handle(wire.Method{Name: "input_session_open", Args: []wire.Arg{{Name: "host_json", Enc: wire.EncJSON}, {Name: "tables_json", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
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
	selectValues := func(session, generation, index, op uint64, position int32) (any, error) {
		result, err := registry.Select(session, generation, uint32(index), msimeengine.InputSelectOp(op), position)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	}
	selectRequest := func(params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "generation", Kind: svc.KindU64}, {Name: "index", Kind: svc.KindU32}, {Name: "op", Kind: svc.KindU8}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_select", err.Error())
		}
		return selectValues(args[0].(uint64), args[1].(uint64), args[2].(uint64), args[3].(uint64), 0)
	}
	core.Handle(wire.Method{Name: "input_session_select", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "index", Enc: wire.EncU64}, {Name: "op", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		return selectRequest(params)
	})
	core.Handle(wire.Method{Name: "input_session_select_position", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "generation", Enc: wire.EncU64}, {Name: "index", Enc: wire.EncU64}, {Name: "op", Enc: wire.EncU64}, {Name: "position", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "generation", Kind: svc.KindU64}, {Name: "index", Kind: svc.KindU32}, {Name: "op", Kind: svc.KindU8}, {Name: "position", Kind: svc.KindU8}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_select_position", err.Error())
		}
		return selectValues(args[0].(uint64), args[1].(uint64), args[2].(uint64), args[3].(uint64), int32(args[4].(uint64)))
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
	core.Handle(wire.Method{Name: "input_session_pending_query"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputOnlineQueryRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		query, err := registry.PendingQuery(request.Session, msimeengine.OnlineKind(request.Kind))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputAddAIConfig(registry, request.Session, query), nil
	})
	core.Handle(wire.Method{Name: "input_session_ai_request"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputAIRequestRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 || len(request.Query) == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		descriptor, failure := inputAIRequest(registry, request.Session, request.Query)
		if failure != "" {
			return nil, wire.Fail("input_error", map[string]any{"detail": failure})
		}
		return descriptor, nil
	})
	core.Handle(wire.Method{Name: "input_session_smart_punctuation_arm"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request smartPunctuationRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 || len(request.Request) == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		preferences, err := inputPreferences(registry, request.Session)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		answer, err := registry.SmartPunctuationArm(request.Session, request.Request, smartPunctuationSettings(preferences))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return answer, nil
	})
	core.Handle(wire.Method{Name: "input_session_smart_punctuation_decide"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request smartPunctuationRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 || len(request.Request) == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		preferences, err := inputPreferences(registry, request.Session)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		answer, err := registry.SmartPunctuationDecide(request.Session, request.Request, smartPunctuationSettings(preferences))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return answer, nil
	})
	core.Handle(wire.Method{Name: "input_session_apply_online"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputOnlineApplyRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 || len(request.Document) == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, err := registry.ApplyOnline(request.Session, request.Generation, msimeengine.OnlineKind(request.Kind), request.Document)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_clear_online"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputOnlineClearRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, err := registry.ClearOnline(request.Session, msimeengine.OnlineKind(request.Kind))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return inputResult(result), nil
	})
	core.Handle(wire.Method{Name: "input_session_set_ai_credential"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputAICredentialRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		if err := registry.SetAICredential(request.Session, []byte(request.Token)); err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return nil, nil
	})
	core.Handle(wire.Method{Name: "input_session_settled_start", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_settled_start", err.Error())
		}
		result, err := registry.StartSettled(args[0].(uint64))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return settledResult(registry, args[0].(uint64), result)
	})
	core.Handle(wire.Method{Name: "input_session_settled_poll"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputSettledPollRequest
		if sjson.Unmarshal(params, &request) != nil || request.Session == 0 || request.Token == 0 {
			return nil, wire.Fail("input_invalid", nil)
		}
		result, err := registry.PollSettled(request.Session, request.Token, request.Accept)
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return settledResult(registry, request.Session, result)
	})
	core.Handle(wire.Method{Name: "input_session_settled_rerank", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_settled_rerank", err.Error())
		}
		result, err := registry.RerankSettled(args[0].(uint64))
		if err != nil {
			return nil, wire.Fail("input_error", map[string]any{"detail": err.Error()})
		}
		return settledResult(registry, args[0].(uint64), result)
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
	core.Handle(wire.Method{Name: "input_session_glide", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "session", Enc: wire.EncU64}, {Name: "request", Enc: wire.EncJSON}}}, func(_ context.Context, params json.RawMessage) (any, error) {
		args, err := svc.DecodeRow(wire.ShapeMulti, []svc.RowArg{{Name: "session", Kind: svc.KindU64}, {Name: "request", Kind: svc.KindJSON}}, params)
		if err != nil {
			return nil, wire.InvalidParams("input_session_glide", err.Error())
		}
		result, err := registry.Glide(args[0].(uint64), args[1].([]byte))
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

func smartPunctuationSettings(preferences prefs.Preferences) input.SmartPunctuationSettings {
	return input.SmartPunctuationSettings{
		Enabled:             preferences.SmartPunctuation,
		RepeatEnabled:       preferences.SmartPunctuationRepeat,
		SpaceConvertEnabled: preferences.SmartPunctuationSpaceConvert,
		CommaBackslash:      preferences.EnumerationCommaBackslash,
		CommaSlash:          preferences.EnumerationCommaSlash,
	}
}

func inputAddAIConfig(registry *input.Registry, session uint64, raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return raw
	}
	var query map[string]json.RawMessage
	if json.Unmarshal(raw, &query) != nil {
		return raw
	}
	var eligible bool
	if value, ok := query["ai_eligible"]; !ok || json.Unmarshal(value, &eligible) != nil || !eligible {
		return raw
	}
	preferences, err := inputPreferences(registry, session)
	if err != nil || !preferences.AiAssistant.Enabled {
		return raw
	}
	config := inputAIConfigFrom(preferences.AiAssistant)
	encoded, err := json.Marshal(config)
	if err != nil {
		return raw
	}
	query["ai_assistant"] = encoded
	encoded, err = json.Marshal(query)
	if err != nil {
		return raw
	}
	return encoded
}

func inputAIRequest(registry *input.Registry, session uint64, raw json.RawMessage) (any, string) {
	var query inputOnlineQuery
	if json.Unmarshal(raw, &query) != nil {
		return nil, "invalid AI query document"
	}
	if !query.AIEligible || query.AIAssistant == nil || !query.AIAssistant.Enabled {
		return nil, ""
	}
	preferences, err := inputPreferences(registry, session)
	if err != nil {
		return nil, "input session preferences unavailable"
	}
	config := preferences.AiAssistant
	if !inputAIConfigMatches(query.AIAssistant, config) {
		return nil, "AI provider configuration is stale"
	}
	inputText := ""
	if query.Mode == "english" {
		inputText = query.QueryText
	}
	descriptor, failure := ai.BuildHTTPDescriptor(config, ai.SuggestionRequest{
		Mode: query.Mode, Input: inputText, SegmentedPinyin: query.PinyinSegments,
		Context: query.AIContext, CandidateLimit: config.CandidateLimit,
	})
	return descriptor, failure
}

func inputPreferences(registry *input.Registry, session uint64) (prefs.Preferences, error) {
	host, err := registry.HostJSON(session)
	if err != nil {
		return prefs.Preferences{}, err
	}
	var document inputHostDocument
	if sjson.Unmarshal(host, &document) != nil {
		return prefs.Preferences{}, fmt.Errorf("invalid input host document")
	}
	var source inputPreferencesSource
	if sjson.Unmarshal(document.Preferences, &source) == nil && source.Dir != "" {
		runtime, loadErr := prefs.NewPreferencesStore(source.Dir).LoadForRuntimeWithoutWriting()
		if loadErr != nil {
			return prefs.Preferences{}, loadErr
		}
		return runtime.Snapshot.Preferences, nil
	}
	if len(source.Doc) != 0 {
		var snapshot inputPreferencesDocument
		if sjson.Unmarshal(source.Doc, &snapshot) == nil {
			var direct prefs.Preferences
			if err := sjson.Unmarshal(snapshot.Preferences, &direct); err == nil {
				return direct, nil
			}
		}
	}
	var direct prefs.Preferences
	if err := sjson.Unmarshal(document.Preferences, &direct); err != nil {
		return prefs.Preferences{}, err
	}
	return direct, nil
}

func inputAIConfigFrom(config prefs.AiAssistantPreferences) inputAIConfig {
	return inputAIConfig{Enabled: config.Enabled, Provider: config.Provider, Model: config.Model,
		Endpoint: config.Endpoint, CandidateLimit: config.CandidateLimit, Thinking: config.Thinking,
		PromptID: config.PromptID, PromptCustom1: config.PromptCustom1, PromptCustom2: config.PromptCustom2,
		PromptCustom3: config.PromptCustom3}
}

func inputAIConfigMatches(value *inputAIConfig, config prefs.AiAssistantPreferences) bool {
	want := inputAIConfigFrom(config)
	return *value == want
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

func settledResult(registry *input.Registry, session uint64, result msimeengine.SettledResult) (map[string]any, error) {
	status := "done"
	if result.Status == msimeengine.SettledPending {
		status = "pending"
	} else if result.Status == msimeengine.SettledContinue {
		status = "continue"
	}
	answer := map[string]any{
		"status": status, "token": result.Token, "moved": result.Moved,
		"current": result.Current,
	}
	if result.ViewChanged {
		view, err := registry.ViewJSON(session)
		if err != nil {
			return nil, err
		}
		answer["view"] = view
	}
	return answer, nil
}
