package sync

type LocalChange struct {
	Key       WordKey
	Live      bool
	HLC       uint64
	RequestID string
}

type LocalOutcome uint8

const (
	LocalOutcomeApplied LocalOutcome = iota
	LocalOutcomeRejected
)

type LocalError string

const (
	LocalErrorBusy        LocalError = "busy"
	LocalErrorUnavailable LocalError = "unavailable"
)

func (err LocalError) Error() string { return string(err) }
