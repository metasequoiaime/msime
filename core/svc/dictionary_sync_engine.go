package svc

import (
	"errors"
	"io"
	"strings"
	"time"

	dictionarysync "msime/core/dictionary/sync"
)

type dictionarySyncLocal struct {
	options dictionaryHostOptions
	engine  PersonalDictionaryEngine
	lease   func(string, string, time.Duration) (io.Closer, error)
	weights map[dictionarysync.WordKey]int64
}

func newDictionarySyncLocal(options dictionaryHostOptions, engine PersonalDictionaryEngine, lease func(string, string, time.Duration) (io.Closer, error)) *dictionarySyncLocal {
	return &dictionarySyncLocal{options: options, engine: engine, lease: lease}
}

func (local *dictionarySyncLocal) words() (map[dictionarysync.WordKey]struct{}, error) {
	words := make(map[dictionarysync.WordKey]struct{})
	local.weights = make(map[dictionarysync.WordKey]int64)
	for offset := uint32(0); ; {
		entries, more, err := local.engine.UserDictionaryList(local.options.Resources, local.options.UserData, local.options.Cache, local.options.Dictionaries, offset, 1000)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			key := dictionarysync.WordKey{Kind: entry.Kind, Code: entry.Key, Word: entry.Value}
			if !dictionarysync.ValidWordKey(key) || !dictionarysync.IsSyncedKind(key.Kind) {
				continue
			}
			words[key] = struct{}{}
			local.weights[key] = entry.Weight
		}
		if !more || len(entries) == 0 {
			return words, nil
		}
		offset += uint32(len(entries))
		if offset > 1_000_000 {
			return nil, errors.New("dictionary list too large")
		}
	}
}

func (local *dictionarySyncLocal) Words() (map[dictionarysync.WordKey]struct{}, error) {
	return local.words()
}

func (local *dictionarySyncLocal) apply(changes []dictionarysync.LocalChange) ([]dictionarysync.LocalOutcome, error) {
	if local.lease == nil {
		return nil, dictionarysync.LocalErrorUnavailable
	}
	lock, err := local.lease(local.options.UserData, local.options.Dictionaries, 0)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "busy") {
			return nil, dictionarysync.LocalErrorBusy
		}
		return nil, dictionarysync.LocalErrorUnavailable
	}
	defer lock.Close()
	if local.weights == nil {
		if _, err := local.words(); err != nil {
			return nil, dictionarysync.LocalErrorUnavailable
		}
	}
	outcomes := make([]dictionarysync.LocalOutcome, len(changes))
	for index, change := range changes {
		weight, exists := local.weights[change.Key]
		if !change.Live && !exists {
			outcomes[index] = dictionarysync.LocalOutcomeApplied
			continue
		}
		var previous, replacement *PersonalDictionaryEntry
		if change.Live {
			replacement = &PersonalDictionaryEntry{Kind: change.Key.Kind, Key: change.Key.Code, Value: change.Key.Word, Weight: 0}
		} else {
			previous = &PersonalDictionaryEntry{Kind: change.Key.Kind, Key: change.Key.Code, Value: change.Key.Word, Weight: weight}
		}
		if err := local.engine.UserDictionaryEdit(local.options.Resources, local.options.UserData, local.options.Cache, local.options.Dictionaries, previous, replacement, change.RequestID); err != nil {
			outcomes[index] = dictionarysync.LocalOutcomeRejected
			continue
		}
		outcomes[index] = dictionarysync.LocalOutcomeApplied
		if change.Live {
			local.weights[change.Key] = 0
		} else {
			delete(local.weights, change.Key)
		}
	}
	return outcomes, nil
}

func (local *dictionarySyncLocal) Apply(changes []dictionarysync.LocalChange) ([]dictionarysync.LocalOutcome, error) {
	return local.apply(changes)
}

func (local *dictionarySyncLocal) release() {}

func (local *dictionarySyncLocal) Release() { local.release() }
