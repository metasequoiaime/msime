// SPDX-License-Identifier: GPL-3.0-only

package engine

// CandidateGloss 查询 Engine 所有者持有的候选释义词典。
func (engine *Engine) CandidateGloss(request []byte, resources string) ([]byte, error) {
	return engine.library.CandidateGloss(request, resources)
}
