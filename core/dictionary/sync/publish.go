package sync

import "errors"

type EventCreator interface {
	Create(path string, body []byte) (bool, error)
}

type PublishResult struct {
	PublishedOps    int
	PublishedEvents int
	NextSeq         uint64
	NextHead        string
	Contended       bool
	Published       []Op
}

// PublishNext 尝试把 outbox 的第一批操作独占写入当前 epoch。抢不到序号时返回 Contended，让调用方先 pull 再重试。
func PublishNext(remote EventCreator, epoch, seq uint64, head string, device string, ack uint64, pending map[WordKey]Pending, key DataKey, at int64, nonce []byte) (PublishResult, error) {
	if len(pending) == 0 {
		return PublishResult{NextSeq: seq, NextHead: head}, nil
	}
	ops := make([]Op, 0, min(len(pending), MaxOpsPerEvent))
	for _, key := range sortedWordKeys(pending) {
		value := pending[key]
		ops = append(ops, Op{Key: key, Live: value.Live, HLC: value.HLC})
		if len(ops) >= MaxOpsPerEvent {
			break
		}
	}
	nextSeq := seq + 1
	body, err := EncodeOpsEvent(epoch, nextSeq, head, at, key, EventDraft{Device: device, Ack: ack, Ops: ops}, nonce)
	if err != nil {
		return PublishResult{}, err
	}
	created, err := remote.Create(EventPath(epoch, nextSeq), body)
	if err != nil {
		return PublishResult{}, err
	}
	if !created {
		return PublishResult{NextSeq: seq, NextHead: head, Contended: true}, nil
	}
	return PublishResult{PublishedOps: len(ops), PublishedEvents: 1, NextSeq: nextSeq, NextHead: HashHex(body), Published: ops}, nil
}

func ValidatePublishResult(result PublishResult) error {
	if result.Contended && result.PublishedEvents != 0 {
		return errors.New("invalid contended publish result")
	}
	return nil
}
