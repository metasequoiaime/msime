package wire

// OnClose 注册同步清理函数；关闭开始后注册则立即执行。回调在锁外执行，可调用其他 Core 方法，但不可递归调用 Close 等待自身结束。
func (c *Core) OnClose(fn func()) {
	c.mu.Lock()
	if !c.closed {
		c.closeHooks = append(c.closeHooks, fn)
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	fn()
}
