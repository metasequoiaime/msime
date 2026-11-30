//go:build darwin

package macos

import (
	"context"
	"errors"
	"msime/core/edition"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const globalvoiceAgent = "Contents/Library/LaunchAgents/app.msime.global-voice.plist"

// GlobalVoiceBundle 按用户、系统的顺序定位安装包，拒绝任意重定向的目录及伪装成目录的文件。
func GlobalVoiceBundle(user, system string, identity *edition.MacosIdentity) (string, error) {
	for _, root := range []string{user, system} {
		if err := CheckDirectoryAncestors(root); err != nil {
			return "", err
		}
		bundle := filepath.Join(root, identity.InputMethodBundleName())
		info, err := os.Lstat(bundle)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", errors.New("invalid_bundle")
		}
		return bundle, nil
	}
	return filepath.Join(user, identity.InputMethodBundleName()), nil
}

// ConfigureGlobalVoiceAt 仅允许已确认拥有安装宿主的调用方使用；子进程预算与 Rust helper 相同，并移除开发环境覆盖项。
func ConfigureGlobalVoiceAt(bundle, executable string, enabled bool, budget time.Duration) error {
	if info, err := os.Stat(filepath.Join(bundle, globalvoiceAgent)); err != nil || !info.Mode().IsRegular() {
		return errors.New("input_method_update_required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	mode := "disable"
	if enabled {
		mode = "enable"
	}
	cmd := exec.CommandContext(ctx, filepath.Join(bundle, "Contents/MacOS", executable), "--configure-global-voice", mode)
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if key != "MSIME_CLIENT_HOST_OPTIONS" && key != "MSIME_IBUS_OPTIONS" && key != "MSIME_CLIENT_STATE_DIR" {
			cmd.Env = append(cmd.Env, value)
		}
	}
	if err := cmd.Start(); err != nil {
		return errors.New("input_method_start_failed")
	}
	err := cmd.Wait()
	if ctx.Err() != nil {
		return errors.New("background_setup_timeout")
	}
	if err != nil {
		return errors.New("background_setup_failed")
	}
	return nil
}
