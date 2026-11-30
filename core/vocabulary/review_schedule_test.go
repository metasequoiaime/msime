package vocabulary

import "testing"

func TestScheduleVocabularyCardMatchesReviewIntervals(t *testing.T) {
	state := vocabularyCardState{EasePermille: 2500, Due: "2026-09-23"}
	var err error
	state, err = scheduleVocabularyCard(state, true, "2026-09-23")
	if err != nil || state.IntervalDays != 1 || state.Due != "2026-09-24" {
		t.Fatalf("first answer = %+v, err=%v", state, err)
	}
	state, err = scheduleVocabularyCard(state, true, "2026-09-24")
	if err != nil || state.IntervalDays != 6 || state.Due != "2026-09-30" {
		t.Fatalf("second answer = %+v, err=%v", state, err)
	}
	state, err = scheduleVocabularyCard(state, false, "2026-09-30")
	if err != nil || state.Reviews != 0 || state.IntervalDays != 0 || state.Due != "2026-09-30" || state.EasePermille != 2300 {
		t.Fatalf("lapse = %+v, err=%v", state, err)
	}
}
