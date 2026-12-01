package sync

// EmptyStatus 返回未初始化同步状态的稳定响应字段。
func EmptyStatus() map[string]any {
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false, "joined": false,
		"words": 0, "pending_upload": 0, "pending_apply": 0, "held_deletions": nil,
		"clock_skew": false, "last_success_ms": nil, "last_error": nil, "budget_wait_until": nil,
	}
}
