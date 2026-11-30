package svc

import "msime/core/base/serde"

// 参数解码与偏好文件共用同一份 serde 兼容实现；别名保持现有调用方的类型和错误契约。
type Serde = serde.Serde
type U53 = serde.U53
type Variants = serde.Variants
type SerdeError = serde.SerdeError

func Parse(data []byte, v any) error            { return serde.Parse(data, v) }
func ParseValue(data []byte) (any, error)       { return serde.ParseValue(data) }
func TakesNoParams(data []byte) bool            { return serde.TakesNoParams(data) }
func CanonicalJSON(data []byte) ([]byte, error) { return serde.CanonicalJSON(data) }
func rustDebug(s string) string                 { return serde.DebugString(s) }
