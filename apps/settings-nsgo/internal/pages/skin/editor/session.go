package editor

import (
	"sync"

	"msime/settings-nsgo/internal/prefs"
)

// session is what the 制作皮肤 tab keeps while the user switches tabs or pages, as the React section stays mounted so a draft in progress is not lost: the draft, whether it still equals what was loaded, the chosen starting point and the id this edit last saved.
type session struct {
	draft    Draft
	pristine bool
	source   string
	ownID    string
}

// sessions are kept per preferences store, one per app; only the newest few are kept, since each test of the package opens a store of its own.
var sessions struct {
	sync.Mutex
	order []*prefs.Store
	byKey map[*prefs.Store]*session
}

const keptSessions = 4

func sessionFor(st *prefs.Store) *session {
	sessions.Lock()
	defer sessions.Unlock()
	if sessions.byKey == nil {
		sessions.byKey = map[*prefs.Store]*session{}
	}
	if s, ok := sessions.byKey[st]; ok {
		return s
	}
	s := &session{draft: Blank(), pristine: true, source: sourceBlank}
	sessions.byKey[st] = s
	sessions.order = append(sessions.order, st)
	for len(sessions.order) > keptSessions {
		delete(sessions.byKey, sessions.order[0])
		sessions.order = sessions.order[1:]
	}
	return s
}
