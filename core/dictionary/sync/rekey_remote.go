package sync

import (
	"errors"
)

type RekeyRemote interface {
	EventRemote
	EventCreator
	Mkcol(path string) error
}

var ErrRekeyContended = errors.New("dictionary sync rekey contended")

type RekeyResult struct {
	Epoch uint64
	Seq   uint64
	Head  string
}

// SealAndWriteCheckpoint 关闭当前 epoch，并以新密钥建立下一 epoch 的检查点。
func SealAndWriteCheckpoint(remote RekeyRemote, state CaptureState, newKey DataKey, generation uint64, lineage string, at int64, sealNonce, checkpointNonce []byte) (RekeyResult, error) {
	if remote == nil || state.Epoch == ^uint64(0) || state.Seq == ^uint64(0) || !ValidLowerHex(state.Head, 64) || !ValidLowerHex(lineage, 32) {
		return RekeyResult{}, ErrCheckpointInvalid
	}
	sealSeq := state.Seq + 1
	seal, err := EncodeSealEvent(sealSeq, state.Head, at, state.Epoch+1)
	if err != nil {
		return RekeyResult{}, err
	}
	created, err := remote.Create(EventPath(state.Epoch, sealSeq), seal)
	if err != nil {
		return RekeyResult{}, err
	}
	if !created {
		return RekeyResult{}, ErrRekeyContended
	}
	sealHead := HashHex(seal)
	nextEpoch := state.Epoch + 1
	if err := remote.Mkcol(EpochDir(nextEpoch)); err != nil {
		return RekeyResult{}, err
	}
	checkpoint, err := EncodeReplicaCheckpoint(CheckpointState{
		Epoch: nextEpoch, Seq: sealSeq, Head: sealHead, Generation: generation, Lineage: lineage, Key: newKey, Replica: state.Replica,
	}, checkpointNonce)
	if err != nil {
		return RekeyResult{}, err
	}
	created, err = remote.Create(CheckpointPath(nextEpoch), checkpoint)
	if err != nil {
		return RekeyResult{}, err
	}
	if !created {
		return RekeyResult{}, ErrRekeyContended
	}
	return RekeyResult{Epoch: nextEpoch, Seq: sealSeq, Head: sealHead}, nil
}
