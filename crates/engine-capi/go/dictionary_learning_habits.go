// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type dictionaryLearningHabitsFunctions struct {
	stream func(*cPaths, uintptr, uintptr, *uint64) int32
}

var dictionaryLearningHabitsGroup = registerGroup(&group{
	name:  "dictionary_learning_habits",
	minor: 23,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryLearningHabitsFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_learning_habits", &table.stream}}
	},
})

// LearningHabitStream 接收一行 Engine 生成的输入习惯 JSON。返回 false 停止扫描。
type LearningHabitStream func(line []byte) bool

var learningHabitCallbacks struct {
	sync.Mutex
	next  atomic.Uintptr
	items map[uintptr]LearningHabitStream
}

func init() { learningHabitCallbacks.items = make(map[uintptr]LearningHabitStream) }

var learningHabitCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(learningHabitCallbackInvoke)
})

func learningHabitCallbackInvoke(context uintptr, buffer *byte, length uintptr) int32 {
	if buffer == nil || length == 0 || length > uintptr(^uint(0)>>1) {
		return 0
	}
	learningHabitCallbacks.Lock()
	stream := learningHabitCallbacks.items[context]
	learningHabitCallbacks.Unlock()
	if stream == nil {
		return 0
	}
	return boolInt(stream(unsafe.Slice(buffer, int(length))))
}

func boolInt(value bool) int32 {
	if value {
		return 1
	}
	return 0
}

// DictionaryLearningHabits 读取 Engine 的输入习惯，并返回适合写入备份文件的 JSON 行与跳过条数。
func (l *Library) DictionaryLearningHabits(paths Paths, stream LearningHabitStream) (uint64, error) {
	table, err := groupTable[*dictionaryLearningHabitsFunctions](l, dictionaryLearningHabitsGroup, "msime_engine_dictionary_learning_habits")
	if err != nil {
		return 0, err
	}
	if stream == nil {
		return 0, &Error{Function: "msime_engine_dictionary_learning_habits", Status: StatusNull, Message: "stream is nil"}
	}
	context := learningHabitCallbacks.next.Add(1)
	learningHabitCallbacks.Lock()
	learningHabitCallbacks.items[context] = stream
	learningHabitCallbacks.Unlock()
	defer func() {
		learningHabitCallbacks.Lock()
		delete(learningHabitCallbacks.items, context)
		learningHabitCallbacks.Unlock()
	}()
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var skipped uint64
	err = l.call("msime_engine_dictionary_learning_habits", func() int32 {
		return table.stream(&c, learningHabitCallback(), context, &skipped)
	})
	if err != nil {
		return 0, err
	}
	return skipped, nil
}
