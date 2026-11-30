package prefs

// WithNetworkInstaller 返回使用指定网络安装器的 Store 副本，不修改原 Store。安装器属于同一 core 的 HTTP 服务，必须只更新内存、可并发调用、不读写文件、不重入偏好库；安装点可能已持有 preferences.lock。nil 表示没有网络拥有者。
func (s *PreferencesStore) WithNetworkInstaller(install func(NetworkPreferences)) *PreferencesStore {
	bound := *s
	bound.installNetwork = install
	return &bound
}

// 安装读取或成功写入的原始网络值；有效代理解析属于 HTTP 服务，不能在这里归一化而合并不同的客户端代次。
func (s *PreferencesStore) installNetworkPreferences(preferences NetworkPreferences) {
	if s.installNetwork != nil {
		s.installNetwork(preferences)
	}
}
