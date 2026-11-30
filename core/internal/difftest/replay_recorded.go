package difftest

import (
	"maps"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// replayRecordedEqual 只放宽录制环境与当前 Rust A 的对照；A-B、事件和文件比较仍使用完整值，原始对象也不被修改。
func replayRecordedEqual(platform, method string, recorded, current any) bool {
	if reflect.DeepEqual(recorded, current) {
		return true
	}
	a, aok := recorded.(map[string]any)
	b, bok := current.(map[string]any)
	if !aok || !bok || a["ok"] != true || b["ok"] != true {
		return false
	}
	left, right := maps.Clone(a), maps.Clone(b)
	switch method {
	case "settings.oobe_status":
		if platform != "linux" {
			return false
		}
		av, aok := a["value"].(map[string]any)
		bv, bok := b["value"].(map[string]any)
		if !aok || !bok {
			return false
		}
		// --status 探针的可用性和系统输入源状态随主机变化；未知是 null，已知必须是布尔值，字段不能缺失。
		for _, value := range []map[string]any{av, bv} {
			for _, field := range []string{"system_enabled", "system_current"} {
				probe, present := value[field]
				if !present {
					return false
				}
				if _, ok := probe.(bool); probe != nil && !ok {
					return false
				}
			}
		}
		av, bv = maps.Clone(av), maps.Clone(bv)
		for _, field := range []string{"system_enabled", "system_current"} {
			delete(av, field)
			delete(bv, field)
		}
		left["value"], right["value"] = av, bv
	case "settings.host_capabilities":
		av, aok := a["value"].(map[string]any)
		bv, bok := b["value"].(map[string]any)
		if !aok || !bok {
			return false
		}
		// 按实际 session 判定宿主系统。Linux 宿主即使被问到其它平台，也会填写本机信息。
		if platform == "linux" {
			if !replayRecordedLinuxMachine(av) || !replayRecordedLinuxMachine(bv) {
				return false
			}
			for _, value := range []map[string]any{av, bv} {
				readAloud, present := value["read_aloud"]
				if !present {
					return false
				}
				if _, ok := readAloud.(bool); !ok {
					return false
				}
			}
			av, bv = maps.Clone(av), maps.Clone(bv)
			for _, field := range []string{"arch", "os_version", "kernel_version", "device_model", "read_aloud"} {
				delete(av, field)
				delete(bv, field)
			}
			left["value"], right["value"] = av, bv
			return reflect.DeepEqual(left, right)
		}
		if platform != "darwin" || !replayRecordedMacosMachine(av) || !replayRecordedMacosMachine(bv) {
			return false
		}
		// macOS 当前只观测到系统版本字符串随录制机器变化，其余能力字段仍逐项比较。
		av, bv = maps.Clone(av), maps.Clone(bv)
		for _, field := range []string{"os_version"} {
			delete(av, field)
			delete(bv, field)
		}
		left["value"], right["value"] = av, bv
	case "support.app_info":
		av, aok := a["value"].(map[string]any)
		bv, bok := b["value"].(map[string]any)
		if !aok || !bok || !replayRecordedDate(av) || !replayRecordedDate(bv) {
			return false
		}
		version, vok := av["version"].(string)
		if !vok || version == "" || bv["version"] != version {
			return false
		}
		av, bv = maps.Clone(av), maps.Clone(bv)
		av["release_date"], bv["release_date"] = nil, nil
		left["value"], right["value"] = av, bv
	case "desktop.voice_capture_devices":
		if platform != "darwin" || !replayRecordedMacosDevices(a["value"]) || !replayRecordedMacosDevices(b["value"]) {
			return false
		}
		left["value"], right["value"] = nil, nil
	case "macos.application_info":
		if platform != "darwin" {
			return false
		}
		av, aok := a["value"].(map[string]any)
		bv, bok := b["value"].(map[string]any)
		if !aok || !bok {
			return false
		}
		bundle, ok := av["bundle_identifier"].(string)
		if !ok || bundle == "" || bv["bundle_identifier"] != bundle {
			return false
		}
		an, aok := av["display_name"].(string)
		bn, bok := bv["display_name"].(string)
		if !aok || !bok || !replayRecordedText(an) || !replayRecordedText(bn) || strings.TrimSuffix(an, ".app") != strings.TrimSuffix(bn, ".app") {
			return false
		}
		av, bv = maps.Clone(av), maps.Clone(bv)
		av["display_name"], bv["display_name"] = strings.TrimSuffix(an, ".app"), strings.TrimSuffix(bn, ".app")
		left["value"], right["value"] = av, bv
	default:
		return false
	}
	return reflect.DeepEqual(left, right)
}

func replayRecordedLinuxMachine(value map[string]any) bool {
	if !replayRecordedArch(value) {
		return false
	}
	// 录制与本轮查询都报告了发行版和内核；缺失仍是变化，只有实测新增的设备型号允许缺席。
	osVersion, osOK := value["os_version"].(string)
	kernel, kernelOK := value["kernel_version"].(string)
	if !osOK || !replayRecordedLinuxLabel(osVersion) || !kernelOK || len(kernel) == 0 || len(kernel) > 64 {
		return false
	}
	for i := range len(kernel) {
		if kernel[i] < '!' || kernel[i] > '~' {
			return false
		}
	}
	if model, present := value["device_model"]; present {
		label, ok := model.(string)
		if !ok || !replayRecordedLinuxLabel(label) {
			return false
		}
	}
	return true
}

func replayRecordedMacosMachine(value map[string]any) bool {
	if !replayRecordedArch(value) {
		return false
	}
	version, ok := value["os_version"].(string)
	if !ok || version == "" || len(version) > 32 {
		return false
	}
	for i := range len(version) {
		if (version[i] < '0' || version[i] > '9') && version[i] != '.' {
			return false
		}
	}
	return true
}

func replayRecordedArch(value map[string]any) bool {
	arch, ok := value["arch"].(string)
	if !ok {
		return false
	}
	// 与 settingsCapabilitiesArch 已支持的 Rust 架构名称相同，不接受 Go 别名或任意标识。
	switch arch {
	case "x86_64", "aarch64", "x86", "arm", "riscv64", "loongarch64", "powerpc64", "s390x", "mips", "mips64", "wasm32":
	default:
		return false
	}
	return true
}

// Rust environment::clean_label 输出去掉首尾空白、最多 80 个字符且不含控制字符的标签。
func replayRecordedLinuxLabel(text string) bool {
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 80 || strings.TrimSpace(text) != text {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func replayRecordedDate(value map[string]any) bool {
	date, present := value["release_date"]
	if !present {
		return false
	}
	if date == nil {
		return true
	}
	text, ok := date.(string)
	if !ok {
		return false
	}
	parsed, err := time.Parse("2006-01-02", text)
	return err == nil && parsed.Format("2006-01-02") == text
}

func replayRecordedText(text string) bool {
	if text == "" || len(text) > 512 || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func replayRecordedMacosDevices(value any) bool {
	devices, ok := value.([]any)
	if !ok {
		return false
	}
	for _, device := range devices {
		fields, ok := device.(map[string]any)
		if !ok || len(fields) != 3 || fields["backend"] != "macos" {
			return false
		}
		id, iok := fields["id"].(string)
		label, lok := fields["label"].(string)
		if !iok || !lok || !replayRecordedText(id) || !replayRecordedText(label) {
			return false
		}
	}
	return true
}
