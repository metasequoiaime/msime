package engine

import msimeengine "msime/engine-go"

// SnapshotStagePaths 是 Engine 暂存代次返回的四个根目录。
type SnapshotStagePaths struct {
	Resources    string `json:"resources"`
	UserData     string `json:"user_data"`
	Cache        string `json:"cache"`
	Dictionaries string `json:"dictionaries"`
}

// SnapshotRecordStream 向 Engine 交付一行已经转换的状态记录。
type SnapshotRecordStream = msimeengine.SnapshotRecordStream

// SnapshotStage 在 Engine 中创建一代新的词库状态。记录流由 Engine 负责校验和写入。
func (engine *Engine) SnapshotStage(paths SnapshotStagePaths, generation, contentID string, maximumRecords, schemes uint32, stream SnapshotRecordStream) (SnapshotStagePaths, error) {
	staged, err := engine.library.SnapshotStage(msimeengine.Paths{
		Resources: paths.Resources, UserData: paths.UserData, Cache: paths.Cache, Dictionaries: paths.Dictionaries,
	}, generation, contentID, maximumRecords, msimeengine.SchemeSet(schemes), stream)
	if err != nil {
		return SnapshotStagePaths{}, err
	}
	return SnapshotStagePaths{Resources: staged.Resources, UserData: staged.UserData, Cache: staged.Cache, Dictionaries: staged.Dictionaries}, nil
}

// SnapshotActivate 由 Engine 携带学习数据并持有换入期间的维护租约。
func (engine *Engine) SnapshotActivate(active, staged SnapshotStagePaths, expected string, schemes uint32, keepLocalLearning bool, publish func([]byte) error) error {
	return engine.library.SnapshotActivate(msimeengine.Paths(active), msimeengine.Paths(staged), expected, msimeengine.SchemeSet(schemes), keepLocalLearning, publish)
}
