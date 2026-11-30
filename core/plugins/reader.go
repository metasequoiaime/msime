package plugins

// Reader 使用调用方注入的同一 Engine 校验脚本；没有校验器时在写入之前保留原生边界。
type Reader struct {
	ScriptValidator ScriptModuleValidator
}

// ScriptImportPolicy 保留缺少授权页时的构建条件；旧引擎无法报告时 known 为假，不从 Go 编译参数猜测。
type ScriptImportPolicy interface {
	ScriptImportWithoutPage() (allow bool, known bool, err error)
}

func (reader Reader) CanReadKind(kind Kind) bool {
	return CanReadKind(kind) || kind == Script && kind.Supported() && reader.ScriptValidator != nil
}

func (reader Reader) readPackageData(pack *Package) error {
	if pack.Kind != Script {
		return readPackageData(pack)
	}
	if reader.ScriptValidator == nil {
		return ErrNeedsNative
	}
	if err := finishScriptSnapshot(pack); err != nil {
		return err
	}
	name := pack.Summary["module"].(string)
	detail, err := reader.ScriptValidator.ValidateScriptModule(pack.Files[name], pack.Summary["permissions"].([]string), pack.Summary["hooks"].([]string), pack.Summary["memory_pages"].(uint32))
	if err != nil {
		return &Error{Code: "engine_error"}
	}
	if detail != "" {
		return invalid(name + " 不是有效的脚本模块：" + detail)
	}
	return nil
}

func finishScriptSnapshot(pack *Package) error {
	var data [][]byte
	total := 0
	names, _ := pack.Summary["data"].([]string)
	for _, name := range names {
		bytes := pack.Files[name]
		if len(bytes) == 0 || len(bytes) > MaxScriptDataBytes {
			return invalid(name + " 为空或太大")
		}
		total += len(bytes)
		data = append(data, bytes)
	}
	if total > MaxScriptDataTotal {
		return invalid("script.data 的文件加起来太大")
	}
	delete(pack.Summary, "data_bytes")
	if total > 0 {
		pack.Summary["data_bytes"] = uint64(total)
	}
	module := pack.Summary["module"].(string)
	pack.Summary["content_hash"] = ScriptContentHash(pack.Files[ManifestName], pack.Files[module], data)
	return nil
}
