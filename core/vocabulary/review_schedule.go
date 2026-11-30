package vocabulary

import (
	"errors"
	"math"
	"time"
)

var errInvalidVocabularySchedule = errors.New("invalid vocabulary review schedule")

func scheduleVocabularyCard(state vocabularyCardState, known bool, day string) (vocabularyCardState, error) {
	if !vocabularyValidDay(day) {
		return vocabularyCardState{}, errInvalidVocabularySchedule
	}
	state.LastReviewed = day
	if !known {
		state.Lapses++
		if state.EasePermille > vocabularyMinEasePermille {
			if state.EasePermille-vocabularyMinEasePermille > 200 {
				state.EasePermille -= 200
			} else {
				state.EasePermille = vocabularyMinEasePermille
			}
		}
		state.Reviews = 0
		state.IntervalDays = 0
		state.Due = day
		return state, nil
	}
	state.Reviews++
	switch state.Reviews {
	case 1:
		state.IntervalDays = 1
	case 2:
		state.IntervalDays = 6
	default:
		grown := uint64(state.IntervalDays) * uint64(state.EasePermille)
		interval := (grown + 999) / 1000
		if interval > math.MaxUint32 {
			interval = math.MaxUint32
		}
		if interval < uint64(state.IntervalDays)+1 {
			interval = uint64(state.IntervalDays) + 1
		}
		if interval > vocabularyMaxIntervalDays {
			interval = vocabularyMaxIntervalDays
		}
		state.IntervalDays = uint32(interval)
	}
	due, ok := shiftVocabularyDay(day, int64(state.IntervalDays))
	if !ok {
		return vocabularyCardState{}, errInvalidVocabularySchedule
	}
	state.Due = due
	return state, nil
}

func shiftVocabularyDay(day string, delta int64) (string, bool) {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "", false
	}
	shifted := parsed.AddDate(0, 0, int(delta))
	return shifted.Format("2006-01-02"), true
}
