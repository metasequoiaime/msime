//go:build linux && !android

package linux

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/dictionary/quiesce"
)

func DataDirMoveHoldingHosts(plan *DataDirMovePlan, hold func() (io.Closer, error), restart func() bool) (DataDirMoveOutcome, bool, error) {
	if plan == nil {
		return DataDirMoveOutcome{}, true, nil
	}
	held, err := hold()
	if err != nil {
		return DataDirMoveOutcome{}, false, err
	}
	if held != nil {
		defer held.Close()
	}
	outcome, err := plan.Execute()
	if err != nil {
		return DataDirMoveOutcome{}, false, err
	}
	return outcome, restart(), nil
}

type datadirHeldOff struct {
	once   sync.Once
	access io.Closer
	lease  *quiesce.Lease
	err    error
}

func (held *datadirHeldOff) Close() error {
	held.once.Do(func() {
		if held.access != nil {
			held.err = held.access.Close()
		}
		held.lease.Release()
	})
	return held.err
}

func datadirHoldWith(userData string, budget time.Duration, tryExclusive func() (io.Closer, error)) (io.Closer, error) {
	if !pathtrust.IsAbs(userData) {
		return nil, DataDirInvalidSource
	}
	if _, err := os.Lstat(userData); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, DataDirInvalidSource
	}
	if tryExclusive == nil {
		return nil, DataDirInvalidSource
	}
	lease, err := quiesce.Acquire(userData)
	if err != nil {
		return nil, DataDirInvalidSource
	}
	deadline := time.Now().Add(budget)
	for {
		access, err := tryExclusive()
		if err == nil {
			return &datadirHeldOff{access: access, lease: lease}, nil
		}
		if !errors.Is(err, DataDirLeaseBusy) {
			lease.Release()
			return nil, DataDirInvalidSource
		}
		if !time.Now().Before(deadline) {
			lease.Release()
			return nil, DataDirBusy
		}
		time.Sleep(quiesce.RetryInterval)
	}
}

func DataDirHoldHostsForMove(userData, dictionaries string, acquire DataDirAcquireMaintenance) (io.Closer, error) {
	var attempt func() (io.Closer, error)
	if acquire != nil {
		attempt = func() (io.Closer, error) { return acquire(userData, dictionaries, 0) }
	}
	return datadirHoldWith(userData, quiesce.RetryBudget, attempt)
}
