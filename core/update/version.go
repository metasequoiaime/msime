// Package update 提供更新检查和待处理记录共用的版本规则。
package update

import (
	"strings"
)

// Version 保存发布版本的展示文本和点分数字段。
type Version struct {
	Display string   `json:"display"`
	Parts   []uint64 `json:"parts"`
}

// ParseVersion 接受 v1.2、1.2.0-beta 和 1.2.0+build，只保留开头的数字版本。
func ParseVersion(value string) (Version, bool) {
	value = strings.TrimSpace(value)
	if len(value) > 0 && (value[0] == 'v' || value[0] == 'V') {
		value = value[1:]
	}
	if index := strings.IndexAny(value, "-+"); index >= 0 {
		value = value[:index]
	}
	if value == "" {
		return Version{}, false
	}
	partsText := strings.Split(value, ".")
	parts := make([]uint64, len(partsText))
	for i, part := range partsText {
		if part == "" {
			return Version{}, false
		}
		var number uint64
		for j := range len(part) {
			if part[j] < '0' || part[j] > '9' {
				return Version{}, false
			}
			digit := uint64(part[j] - '0')
			if number > (^uint64(0)-digit)/10 {
				return Version{}, false
			}
			number = number*10 + digit
		}
		parts[i] = number
	}
	return Version{Display: value, Parts: parts}, true
}

// CompareVersions 比较版本，缺失的数字字段按零处理。
func CompareVersions(left, right Version) int {
	length := max(len(left.Parts), len(right.Parts))
	for i := 0; i < length; i++ {
		var leftPart, rightPart uint64
		if i < len(left.Parts) {
			leftPart = left.Parts[i]
		}
		if i < len(right.Parts) {
			rightPart = right.Parts[i]
		}
		if leftPart < rightPart {
			return -1
		}
		if leftPart > rightPart {
			return 1
		}
	}
	return 0
}

// IsNewerBuild 先比较版本，版本相同时仅在两边都有构建号时比较构建号。
func IsNewerBuild(release Version, releaseRun *uint64, current Version, currentRun *uint64) bool {
	switch CompareVersions(release, current) {
	case 1:
		return true
	case -1:
		return false
	default:
		return releaseRun != nil && currentRun != nil && *releaseRun > *currentRun
	}
}

// ParseBuildRun 解析发布正文和本机构建使用的运行编号。只接受一到十九位、且不为零的十进制数字。
func ParseBuildRun(value string) *uint64 {
	if value == "" || len(value) > 19 {
		return nil
	}
	var run uint64
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return nil
		}
		run = run*10 + uint64(value[i]-'0')
	}
	if run == 0 {
		return nil
	}
	return &run
}
