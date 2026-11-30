package linux

import (
	"errors"
	"io"
	"time"
)

// DataDirLeaseBusy 由原生启动适配器把引擎 Busy 状态转换而来；平台业务不导入原生绑定。
var DataDirLeaseBusy = errors.New("dictionary maintenance lease busy")

// DataDirAcquireMaintenance 只操作两个绝对目录的引擎维护租约。零预算只试一次，Busy 必须匹配 DataDirLeaseBusy；成功后调用方显式 Close。
type DataDirAcquireMaintenance func(userData, dictionaries string, timeout time.Duration) (io.Closer, error)
