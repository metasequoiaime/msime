package sync

type NetworkRemote interface {
	EventRemote
	EventCreator
}

type NetworkRunReport struct {
	LocalRunReport
	ReceivedEvents  int
	PublishedOps    int
	PublishedEvents int
	Contended       bool
}

// RunNetwork 执行本地 capture、拉取、远端 apply 和一批 push，并更新当前链位置。
func RunNetwork(state *CaptureState, local LocalDictionary, remote NetworkRemote, nowMS int64, nonce []byte) (NetworkRunReport, error) {
	localReport, err := RunLocal(state, local, LocalRunOptions{NowMS: uint64(nowMS)})
	if err != nil {
		return NetworkRunReport{}, err
	}
	report := NetworkRunReport{LocalRunReport: localReport}
	keyRefs := make(map[string]*DataKey, len(state.Keys))
	for id, value := range state.Keys {
		key := value
		keyRefs[id] = &key
	}
	pulled, err := PullEvents(remote, state.Epoch, state.Seq, state.Head, keyRefs, &state.Replica)
	if err != nil {
		return report, err
	}
	state.Seq, state.Head, state.Sealed = pulled.NextSeq, pulled.NextHead, pulled.Sealed
	report.ReceivedEvents = pulled.Events
	report.Applied, report.Deferred, err = ApplyRemote(state, local)
	if err != nil && !report.Deferred {
		return report, err
	}
	if state.KeyID == "" || state.Sealed {
		return report, nil
	}
	key, ok := state.Keys[state.KeyID]
	if !ok {
		return report, nil
	}
	published, err := PublishNext(remote, state.Epoch, state.Seq, state.Head, state.Device, state.Seq, state.Outbox, key, nowMS/1000, nonce)
	if err != nil {
		return report, err
	}
	report.PublishedOps, report.PublishedEvents, report.Contended = published.PublishedOps, published.PublishedEvents, published.Contended
	if published.PublishedEvents > 0 {
		for _, op := range published.Published {
			delete(state.Outbox, op.Key)
			state.Replica.Merge(op, state.Device, published.NextSeq)
		}
		state.Seq, state.Head = published.NextSeq, published.NextHead
	}
	return report, nil
}
