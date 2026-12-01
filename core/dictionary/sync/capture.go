package sync

const (
	MaxLiveWords  = 100_000
	MaxOutbox     = 20_000
	MassDeleteMin = 50
)

type DeletionGuard struct{ Deletions int }

type CaptureState struct {
	Joined      bool
	Epoch       uint64
	Seq         uint64
	Head        string
	KeyID       string
	Sealed      bool
	Replica     Replica
	Device      string
	Clock       Clock
	Outbox      map[WordKey]Pending
	Applied     map[WordKey]struct{}
	Guard       *DeletionGuard
	Unappliable map[WordKey]SharedVersion
	Keys        map[string]DataKey
}

// CaptureLocal 将本机词库相对 applied 的变化记录到 outbox。
func CaptureLocal(state *CaptureState, words map[WordKey]struct{}, nowMS uint64, confirmDeletions bool) (captured int, changed bool) {
	if !state.Joined || state.Applied == nil {
		return 0, false
	}
	if state.Outbox == nil {
		state.Outbox = make(map[WordKey]Pending)
	}
	appliedBefore := len(state.Applied)
	additions := make([]WordKey, 0)
	deletions := make([]WordKey, 0)
	for key := range words {
		if _, applied := state.Applied[key]; applied {
			continue
		}
		if effectiveLive(state, key) {
			state.Applied[key] = struct{}{}
			changed = true
		} else {
			additions = append(additions, key)
		}
	}
	for key := range state.Applied {
		if _, present := words[key]; present {
			continue
		}
		if effectiveLive(state, key) {
			deletions = append(deletions, key)
		} else {
			delete(state.Applied, key)
			changed = true
		}
	}
	if !confirmDeletions && len(deletions) >= MassDeleteMin && len(deletions)*2 >= appliedBefore {
		state.Guard = &DeletionGuard{Deletions: len(deletions)}
		deletions = nil
		changed = true
	} else if state.Guard != nil {
		state.Guard = nil
		changed = true
	}
	live := state.Replica.LiveCount()
	for _, pending := range state.Outbox {
		if pending.Live {
			live++
		}
	}
	for _, item := range append(additions, deletions...) {
		add := containsWord(words, item)
		if _, exists := state.Outbox[item]; !exists && len(state.Outbox) >= MaxOutbox {
			break
		}
		if add && live >= MaxLiveWords {
			continue
		}
		hlc, ok := state.Clock.Tick(nowMS)
		if !ok {
			break
		}
		state.Outbox[item] = Pending{Live: add, HLC: hlc}
		if add {
			state.Applied[item] = struct{}{}
			live++
		} else {
			delete(state.Applied, item)
		}
		captured++
		changed = true
	}
	return captured, changed
}

func effectiveLive(state *CaptureState, key WordKey) bool {
	record, hasRecord := state.Replica.Entries[key]
	pending, hasPending := state.Outbox[key]
	return EffectiveLive(record, hasRecord, pending, hasPending, state.Device)
}

func containsWord(words map[WordKey]struct{}, key WordKey) bool {
	_, ok := words[key]
	return ok
}
