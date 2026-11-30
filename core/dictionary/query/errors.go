// Package query 保存词库读取业务的公开错误，不暴露引擎路径或原始请求。
package query

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrAccess Error = "dictionary access unavailable"
	ErrBusy   Error = "dictionary maintenance busy"
	ErrRead   Error = "dictionary read rejected"
	ErrKind   Error = "unsupported dictionary kind"
	ErrPage   Error = "invalid dictionary page"
	ErrExport Error = "invalid dictionary export"
)
