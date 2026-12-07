// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"math"

	msimeengine "msime/engine-go"
)

type sessionCandidateSnapshot struct {
	Generation uint64                        `json:"generation"`
	Candidates []sessionCandidateSnapshotRow `json:"candidates"`
}

type sessionCandidateSnapshotRow struct {
	ID struct {
		Index uint64 `json:"index"`
	} `json:"id"`
	Text                string `json:"text"`
	Code                string `json:"code"`
	Annotation          string `json:"annotation"`
	Source              uint8  `json:"source"`
	Corrected           bool   `json:"corrected"`
	ConfidentCorrection bool   `json:"confident_correction"`
	FixedPosition       uint32 `json:"fixed_position"`
	Highlighted         bool   `json:"highlighted"`
	TranslationReserved bool   `json:"translation_reserved"`
	Translation         string `json:"translation"`
	ScriptAnnotation    string `json:"script_annotation"`
}

func readSessionCandidate(raw []byte, generation uint64, row uint32) (msimeengine.InputCandidate, bool) {
	var snapshot sessionCandidateSnapshot
	if json.Unmarshal(raw, &snapshot) != nil || snapshot.Generation != generation || int(row) >= len(snapshot.Candidates) {
		return msimeengine.InputCandidate{}, false
	}
	entry := snapshot.Candidates[row]
	if entry.ID.Index > math.MaxUint32 {
		return msimeengine.InputCandidate{}, false
	}
	var flags msimeengine.InputCandidateFlags
	if entry.Highlighted {
		flags |= msimeengine.InputCandidateHighlighted
	}
	if entry.Corrected {
		flags |= msimeengine.InputCandidateCorrected
	}
	if entry.ConfidentCorrection {
		flags |= msimeengine.InputCandidateConfidentCorrection
	}
	if entry.TranslationReserved {
		flags |= msimeengine.InputCandidateTranslationReserved
	}
	return msimeengine.InputCandidate{
		Flags:            flags,
		Generation:       generation,
		Row:              row,
		Seat:             uint32(entry.ID.Index),
		Source:           msimeengine.Source(entry.Source),
		FixedPosition:    entry.FixedPosition,
		Text:             entry.Text,
		Code:             entry.Code,
		Annotation:       entry.Annotation,
		Translation:      entry.Translation,
		ScriptAnnotation: entry.ScriptAnnotation,
	}, true
}
