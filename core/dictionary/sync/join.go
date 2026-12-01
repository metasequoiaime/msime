package sync

// JoinLocal 将第一次读到的本机词库接入共享状态。本机已有、共享没有的词条会进入 outbox，已有共享值的词条只登记为 applied。
func JoinLocal(state *CaptureState, words map[WordKey]struct{}, nowMS uint64) (captured int, changed bool) {
	if state.Joined {
		return 0, false
	}
	if state.Outbox == nil {
		state.Outbox = make(map[WordKey]Pending)
	}
	applied := make(map[WordKey]struct{}, len(words))
	live := state.Replica.LiveCount()
	for key := range words {
		if state.Replica.Entries[key].Live {
			applied[key] = struct{}{}
			continue
		}
		if len(state.Outbox) >= MaxOutbox || live >= MaxLiveWords {
			continue
		}
		hlc, ok := state.Clock.Tick(nowMS)
		if !ok {
			break
		}
		state.Outbox[key] = Pending{Live: true, HLC: hlc}
		applied[key] = struct{}{}
		live++
		captured++
	}
	state.Applied = applied
	state.Joined = true
	return captured, true
}

// RestoreLocal 放弃批量删除保护，并将当前仍在本机词库中的词条保留为 applied。
func RestoreLocal(state *CaptureState, words map[WordKey]struct{}) bool {
	if state.Guard == nil || state.Applied == nil {
		return false
	}
	for key := range state.Applied {
		if _, present := words[key]; !present {
			delete(state.Applied, key)
		}
	}
	state.Guard = nil
	return true
}
