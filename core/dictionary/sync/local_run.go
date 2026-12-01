package sync

type LocalRunOptions struct {
	NowMS            uint64
	ConfirmDeletions bool
	RestoreDeletions bool
}

type LocalRunReport struct {
	Captured int
	Applied  int
	Deferred bool
}

// RunLocal 执行一轮不联网的本地同步步骤，供完整 run 在网络前后复用。
func RunLocal(state *CaptureState, local LocalDictionary, options LocalRunOptions) (LocalRunReport, error) {
	words, err := local.Words()
	if err != nil {
		return LocalRunReport{}, err
	}
	if options.RestoreDeletions {
		RestoreLocal(state, words)
	}
	var report LocalRunReport
	if !state.Joined {
		report.Captured, _ = JoinLocal(state, words, options.NowMS)
	} else {
		report.Captured, _ = CaptureLocal(state, words, options.NowMS, options.ConfirmDeletions)
	}
	var applyErr error
	report.Applied, report.Deferred, applyErr = ApplyRemote(state, local)
	if applyErr != nil && !report.Deferred {
		return report, applyErr
	}
	return report, nil
}
