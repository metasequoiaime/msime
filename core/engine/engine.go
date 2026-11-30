// Package engine 通过既有 C ABI 绑定访问进程内唯一的 Rust 引擎，不直接访问词库文件。
package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	msimeengine "msime/engine-go"
)

// ErrEngineConflict 表示进程已经选择了另一个库文件，必须重新启动进程才能更换。
var ErrEngineConflict = errors.New("engine: another library image was already selected")

// ErrEngineChanged 表示加载期间库路径的身份发生变化或无法再确认；进程选择仍保留，调用方必须重新启动。
var ErrEngineChanged = errors.New("engine: library identity changed during loading")

// Engine 持有进程生命周期内唯一的引擎绑定，不提供卸载操作。
type Engine struct {
	library *msimeengine.Library
}

var engineProcess struct {
	sync.Mutex
	file   os.FileInfo
	path   string
	engine *Engine
	err    error
}

// Open 按文件身份选择唯一引擎；软链接、硬链接和清理后的路径别名复用同一对象。相对路径、缺失文件和目录不占用选择；一旦进入原生加载，即使 ABI 或符号检查失败也不允许再加载其他文件，因为底层绑定不会卸载已映射的库。调用方必须保证部署中的库文件不会被并发替换。
func Open(path string) (*Engine, error) {
	engineProcess.Lock()
	defer engineProcess.Unlock()
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("engine: absolute library path required: %q", path)
	}
	canonical, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("engine: resolve library: %w", err)
	}
	file, err := engineFileIdentity(canonical)
	if err != nil {
		return nil, err
	}
	if engineProcess.file != nil {
		if !os.SameFile(engineProcess.file, file) {
			return nil, fmt.Errorf("%w: selected %q, requested %q", ErrEngineConflict, engineProcess.path, canonical)
		}
		return engineProcess.engine, engineProcess.err
	}
	engineProcess.file, engineProcess.path = file, canonical
	library, err := msimeengine.Open(canonical)
	// dlopen 按路径加载，不能假定它打开的文件就是 preflight 的文件；异常时保留已尝试的选择，不再尝试第二个库。
	if identityErr := engineVerifyIdentity(canonical, file); identityErr != nil {
		engineProcess.err = errors.Join(err, identityErr)
		return nil, engineProcess.err
	}
	if err != nil {
		engineProcess.err = fmt.Errorf("engine: open selected library: %w", err)
		return nil, engineProcess.err
	}
	engineProcess.engine = &Engine{library: library}
	return engineProcess.engine, nil
}

func engineFileIdentity(path string) (os.FileInfo, error) {
	file, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("engine: stat library: %w", err)
	}
	if !file.Mode().IsRegular() {
		return nil, fmt.Errorf("engine: library is not a regular file: %q", path)
	}
	// 从打开的句柄取得身份快照，避免 Windows 的 os.Stat 在稍后的 SameFile 中才按路径读取文件 ID。
	opened, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("engine: inspect library: %w", err)
	}
	file, statErr := opened.Stat()
	closeErr := opened.Close()
	if err := errors.Join(statErr, closeErr); err != nil {
		return nil, fmt.Errorf("engine: snapshot library identity: %w", err)
	}
	if !file.Mode().IsRegular() {
		return nil, fmt.Errorf("engine: library is not a regular file: %q", path)
	}
	return file, nil
}

func engineVerifyIdentity(path string, before os.FileInfo) error {
	after, err := engineFileIdentity(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrEngineChanged, err)
	}
	if !os.SameFile(before, after) {
		return fmt.Errorf("%w: %q", ErrEngineChanged, path)
	}
	return nil
}

// Path 返回第一次加载时解析后的库路径。
func (engine *Engine) Path() string { return engine.library.Path() }

// ABIVersion 返回库的 ABI 主、次版本。
func (engine *Engine) ABIVersion() uint32 { return engine.library.ABIVersion() }

// Version 返回库报告的引擎版本。
func (engine *Engine) Version() string { return engine.library.Version() }
