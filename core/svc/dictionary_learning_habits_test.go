package svc

import "testing"

type dictionaryLearningHabitsEngineFake struct{}

func (dictionaryLearningHabitsEngineFake) DictionaryLearningHabits(_ string, _ string, _ string, _ string, emit func([]byte) bool) (uint64, error) {
	emit([]byte(`{"type":"pin","context":"synthetic","word":"合成","updated_at":1}`))
	return 0, nil
}

func TestDictionaryLearningHabitsEngineInterfaceIsPresent(t *testing.T) {
	var _ DictionaryLearningHabitsEngine = dictionaryLearningHabitsEngineFake{}
}
