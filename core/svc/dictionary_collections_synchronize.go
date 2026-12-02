package svc

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"msime/core/dictionary/collections"
	"msime/core/dictionary/personal"
)

const dictionaryCollectionsSynchronizeDefaultBudget = 2000

type dictionaryCollectionsSynchronizeAction struct {
	_            Serde  `serde:"DictionaryCollectionsSynchronize,deny_unknown_fields"`
	Operation    string `json:"operation" serde:"operation"`
	BudgetMillis uint16 `json:"budget_millis" serde:"budget_millis,default"`
}

func dictionaryCollectionsSynchronize(r *Request, d *Deps, options dictionaryHostOptions, directory string, action dictionaryCollectionsSynchronizeAction) []byte {
	budget := action.BudgetMillis
	if budget == 0 {
		budget = dictionaryCollectionsSynchronizeDefaultBudget
	}
	if budget > dictionaryCollectionsSynchronizeDefaultBudget {
		return Err("collections_invalid", nil)
	}
	if d.PersonalDictionaryEngine == nil || d.AcquireMaintenanceLease == nil {
		return Err("dictionary access unavailable", nil)
	}
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	started := time.Now()
	if d.Now != nil {
		started = d.Now()
	}
	deadline := started.Add(time.Duration(budget) * time.Millisecond)
	previousPending := int(^uint(0) >> 1)
	appliedTotal := 0
	sentTotal := 0
	for {
		view, err := collections.Flush(directory)
		if err != nil {
			return Err(dictionaryCollectionsSynchronizeError(err), nil)
		}
		sent := 0
		if view.Sent != nil {
			sent = *view.Sent
			sentTotal += sent
		}
		lease, err := d.AcquireMaintenanceLease(options.UserData, options.Dictionaries, 0)
		if err != nil {
			if errors.Is(err, personal.ErrBusy) || leaseErrorBusy(err) {
				return Err("dictionary maintenance busy", nil)
			}
			return Err("dictionary access unavailable", nil)
		}
		if lease == nil {
			return Err("dictionary maintenance busy", nil)
		}
		before, readErr := store.Read()
		if readErr != nil {
			lease.Close()
			if errors.Is(readErr, personal.ErrBusy) {
				return Err("dictionary maintenance busy", nil)
			}
			return Err("dictionary access unavailable", nil)
		}
		state, applied, syncErr := store.Synchronize(
			personalDictionaryApplyBatch(options, d.PersonalDictionaryEngine),
			func(offset, limit uint32) ([]personal.Word, bool, error) {
				return personalDictionarySyncPage(options, d.PersonalDictionaryEngine, offset, limit, before.RequestedKind, before.RequestedQuery)
			},
		)
		closeErr := lease.Close()
		if syncErr != nil {
			if errors.Is(syncErr, personal.ErrBusy) {
				return Err("dictionary maintenance busy", nil)
			}
			return Err("dictionary access unavailable", nil)
		}
		if closeErr != nil {
			return Err("dictionary access unavailable", nil)
		}
		appliedTotal += applied
		pending := state.PendingCount() + view.OutboxPending
		failed := 0
		for _, request := range state.Requests {
			if request.Status == "failed" {
				failed++
			}
		}
		var snapshotError any
		if state.SnapshotError != "" {
			snapshotError = state.SnapshotError
		}
		value := map[string]any{
			"synchronized":   true,
			"applied_count":  appliedTotal,
			"pending_count":  pending,
			"failed_count":   failed,
			"snapshot_error": snapshotError,
			"sent":           sentTotal,
		}
		if pending == 0 || time.Now().After(deadline) || sent == 0 && pending >= previousPending {
			return OK(value)
		}
		previousPending = pending
	}
}

func dictionaryCollectionsSynchronizeError(err error) string {
	if errors.Is(err, collections.ErrPersonalBusy) || errors.Is(err, personal.ErrBusy) {
		return "dictionary maintenance busy"
	}
	if errors.Is(err, collections.ErrPersonalFailed) {
		return "dictionary access unavailable"
	}
	return err.Error()
}

func leaseErrorBusy(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "busy")
}
