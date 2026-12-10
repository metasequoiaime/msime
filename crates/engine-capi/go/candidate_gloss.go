// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type candidateGlossFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var candidateGlossGroup = registerGroup(&group{
	name:  "candidate_gloss",
	minor: 28,
	table: func() (any, []groupSymbol) {
		table := new(candidateGlossFunctions)
		return table, []groupSymbol{{"msime_engine_candidate_gloss", &table.query}}
	},
})

// CandidateGloss 查询 Engine 所有者持有的候选释义词典。
func (l *Library) CandidateGloss(request []byte, resources string) ([]byte, error) {
	table, err := groupTable[*candidateGlossFunctions](l, candidateGlossGroup, "msime_engine_candidate_gloss")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var output *byte
	err = l.call("msime_engine_candidate_gloss", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &output)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(output)), nil
}
