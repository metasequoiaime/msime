// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type dictionaryStateStreamFunctions struct {
	stream func(*cPaths, uintptr, uintptr) int32
}

var dictionaryStateStreamGroup = registerGroup(&group{
	name:  "dictionary_state_stream",
	minor: 24,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryStateStreamFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_state_stream", &table.stream}}
	},
})

type DictionaryStateStream func(line []byte) bool

var dictionaryStateStreams struct {
	sync.Mutex
	next  atomic.Uintptr
	items map[uintptr]DictionaryStateStream
}

func init() { dictionaryStateStreams.items = make(map[uintptr]DictionaryStateStream) }

var dictionaryStateCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(func(context uintptr, buffer *byte, length uintptr) int32 {
		if buffer == nil || length == 0 || length > uintptr(^uint(0)>>1) {
			return 0
		}
		dictionaryStateStreams.Lock()
		stream := dictionaryStateStreams.items[context]
		dictionaryStateStreams.Unlock()
		if stream == nil || !stream(unsafe.Slice(buffer, int(length))) {
			return 0
		}
		return 1
	})
})

func (l *Library) DictionaryStateStream(paths Paths, stream DictionaryStateStream) error {
	table, err := groupTable[*dictionaryStateStreamFunctions](l, dictionaryStateStreamGroup, "msime_engine_dictionary_state_stream")
	if err != nil {
		return err
	}
	if stream == nil {
		return &Error{Function: "msime_engine_dictionary_state_stream", Status: StatusNull, Message: "stream is nil"}
	}
	context := dictionaryStateStreams.next.Add(1)
	dictionaryStateStreams.Lock()
	dictionaryStateStreams.items[context] = stream
	dictionaryStateStreams.Unlock()
	defer func() {
		dictionaryStateStreams.Lock()
		delete(dictionaryStateStreams.items, context)
		dictionaryStateStreams.Unlock()
	}()
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	return l.call("msime_engine_dictionary_state_stream", func() int32 {
		return table.stream(&c, dictionaryStateCallback(), context)
	})
}
