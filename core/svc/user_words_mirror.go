package svc

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"msime/core/userwords"
)

type userWordsMirrorRequest struct {
	Operation string          `json:"operation"`
	Side      userwords.Side  `json:"side"`
	Options   json.RawMessage `json:"options"`
	Directory string          `json:"directory"`
}

type userWordsLocal struct {
	engine PersonalDictionaryEngine
	paths  userwords.Paths
	lease  func(string, string, time.Duration) (io.Closer, error)
}

func (local *userWordsLocal) Words() (map[userwords.WordKey]int64, error) {
	words := make(map[userwords.WordKey]int64)
	for offset := uint32(0); ; {
		entries, more, err := local.engine.UserDictionaryList(local.paths.Resources, local.paths.UserData, local.paths.Cache, local.paths.Dictionaries, offset, 1000)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			key, ok := userwords.Canonical(entry.Kind, entry.Key, entry.Value)
			if ok {
				words[key] = entry.Weight
			}
		}
		if !more || len(entries) == 0 {
			return words, nil
		}
		offset += uint32(len(entries))
		if offset > 1_000_000 {
			return nil, errors.New("user words list too large")
		}
	}
}

func (local *userWordsLocal) Apply(changes []userwords.Change) ([]userwords.Outcome, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	if local.lease == nil {
		return nil, errors.New("engine maintenance unavailable")
	}
	guard, err := local.lease(local.paths.UserData, local.paths.Dictionaries, 0)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "busy") {
			return nil, userwords.ErrBusy
		}
		return nil, userwords.ErrUnavailable
	}
	defer guard.Close()
	outcomes := make([]userwords.Outcome, len(changes))
	for index, change := range changes {
		var previous, replacement *PersonalDictionaryEntry
		if change.Add {
			replacement = &PersonalDictionaryEntry{Kind: change.Key.Kind, Key: change.Key.Code, Value: change.Key.Word, Weight: change.Weight}
		} else {
			previous = &PersonalDictionaryEntry{Kind: change.Key.Kind, Key: change.Key.Code, Value: change.Key.Word, Weight: change.Weight}
		}
		err := local.engine.UserDictionaryEdit(local.paths.Resources, local.paths.UserData, local.paths.Cache, local.paths.Dictionaries, previous, replacement, change.RequestID)
		if err == nil {
			outcomes[index] = userwords.Applied
			continue
		}
		if strings.Contains(strings.ToLower(err.Error()), "busy") {
			return nil, userwords.ErrBusy
		}
		outcomes[index] = userwords.Rejected
	}
	return outcomes, nil
}

func (local *userWordsLocal) Release() {}

func userWordsMirrorCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > userWordsMirrorRequestLimit {
		return Err("invalid_user_words_mirror", nil)
	}
	if d.UserWordsMirrorEngine != nil {
		answer, err := d.UserWordsMirrorEngine.UserWordsMirror(r.Params)
		if err != nil {
			return Err("engine_unavailable", nil)
		}
		return answer
	}
	var request userWordsMirrorRequest
	if json.Unmarshal(r.Params, &request) != nil || request.Operation == "" || request.Directory == "" {
		return Err("invalid_user_words_mirror", nil)
	}
	paths, err := userwords.ParsePaths(request.Options)
	if err != nil {
		return Err("invalid_user_words_mirror", nil)
	}
	if d.PersonalDictionaryEngine == nil {
		return Err("engine_unavailable", nil)
	}
	local := &userWordsLocal{engine: d.PersonalDictionaryEngine, paths: paths, lease: d.AcquireMaintenanceLease}
	runner := userwords.Runner{Local: local}
	report, err := runner.Execute(r.Params)
	if err != nil {
		if errors.Is(err, userwords.ErrInvalid) {
			return Err("invalid_user_words_mirror", nil)
		}
		return Err(err.Error(), nil)
	}
	return OK(map[string]any{"captured": report.Captured, "applied": report.Applied, "rejected": report.Rejected, "deferred": report.Deferred, "held_deletions": report.HeldDeletions, "words": report.Words, "theirs": report.Theirs, "published": report.Published})
}
