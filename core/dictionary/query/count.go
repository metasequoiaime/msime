package query

type CountResult struct {
	Complete bool              `json:"complete"`
	Count    uint64            `json:"count"`
	Kinds    map[string]uint64 `json:"kinds"`
}

// Count 沿用全库分页后筛选的口径，扫描预算不按目标种类重新计算。
func Count(engine Engine, paths Paths, kind string, userOnly bool) (CountResult, error) {
	reader, err := engine.OpenDictionaryReader(paths)
	if err != nil {
		return CountResult{}, err
	}
	defer reader.Close()
	result := CountResult{Complete: true, Kinds: make(map[string]uint64)}
	request := ReadRequest{Operation: "personal", Limit: 1000}
	if !userOnly {
		request.Operation = "export_all"
		request.IncludeLearned = kind == "" || kind == "pinyin"
	}
	for {
		page, err := reader.Read(request)
		if err != nil {
			return CountResult{}, err
		}
		for _, entry := range page.Entries {
			if !PersonalKind(entry.Kind) || kind != "" && kind != entry.Kind {
				continue
			}
			result.Count++
			result.Kinds[entry.Kind]++
		}
		request.Offset += uint64(len(page.Entries))
		if !page.HasMore || len(page.Entries) == 0 {
			break
		}
		if request.Offset >= 1_000_000 {
			result.Complete = false
			break
		}
	}
	return result, nil
}
