package svc

import (
	"sync"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/desktopmonitor"
	"msime/core/prefs"
	"msime/core/wire"
)

func init() { addArea("desktop_monitor", desktopMonitorRegister) }

type desktopMonitorSources struct {
	installNetwork func(prefs.NetworkPreferences)
	interval       time.Duration
	pasteboard     func(bool) (desktopmonitor.ClipboardSnapshot, bool)
	configure      desktopmonitor.ConfigureGlobalVoice
	wait           func(<-chan struct{}, string, time.Duration)
}

type desktopMonitorRunning struct {
	directory      string
	globalVoice    bool
	stop           chan struct{}
	done           chan struct{}
	owner          *desktopMonitorOwner
	emitMu         sync.RWMutex
	emit           func(string, any)
	installNetwork func(prefs.NetworkPreferences)
}

// desktopMonitorOwner 的关闭状态只属于一次 Core 注册，不会关闭进程级 manager。
type desktopMonitorOwner struct{ closed bool }

func (r *desktopMonitorRunning) publish(name string, data any) {
	r.emitMu.RLock()
	defer r.emitMu.RUnlock()
	r.emit(name, data)
}

// 与事件接收方共用转交锁；转交返回后，已有 Store 的下一次读取也只安装到新拥有者。
func (r *desktopMonitorRunning) install(preferences prefs.NetworkPreferences) {
	r.emitMu.RLock()
	defer r.emitMu.RUnlock()
	if r.installNetwork != nil {
		r.installNetwork(preferences)
	}
}

func (r *desktopMonitorRunning) answer() []byte {
	return OK(map[string]any{"global_voice": r.globalVoice, "preferences_directory": r.directory})
}
func (r *desktopMonitorRunning) end() { close(r.stop); <-r.done }

type desktopMonitorManager struct {
	mu      sync.Mutex
	running *desktopMonitorRunning
}

var desktopMonitorProcess desktopMonitorManager

func (m *desktopMonitorManager) stop() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *desktopMonitorManager) close(owner *desktopMonitorOwner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	owner.closed = true
	if m.running != nil && m.running.owner == owner {
		m.stopLocked()
	}
}

func (m *desktopMonitorManager) stopLocked() bool {
	r := m.running
	m.running = nil
	if r != nil {
		r.end()
	}
	return r != nil
}

func (m *desktopMonitorManager) start(owner *desktopMonitorOwner, directory string, sources desktopMonitorSources, emit func(string, any)) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if owner.closed {
		return Err("monitor_unavailable", map[string]string{"detail": "the monitor thread cannot be started"})
	}
	if r := m.running; r != nil {
		select {
		case <-r.done:
		default:
			if pathtrust.Same(r.directory, directory) && r.globalVoice == (sources.configure != nil) {
				// 同目录保留唯一轮询任务；生命周期、事件接收方和网络安装器一起转交给最近一次成功启动的 Core。
				r.emitMu.Lock()
				r.owner, r.emit = owner, emit
				r.installNetwork = sources.installNetwork
				r.emitMu.Unlock()
				return r.answer()
			}
		}
		r.end()
	}
	r := &desktopMonitorRunning{directory: directory, globalVoice: sources.configure != nil, stop: make(chan struct{}), done: make(chan struct{}), owner: owner, emit: emit, installNetwork: sources.installNetwork}
	sources.installNetwork = r.install
	m.running = r
	go func() { defer close(r.done); desktopMonitorRun(directory, sources, r.stop, r.publish) }()
	return r.answer()
}

func desktopMonitorRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	desktopMonitorHandle(c, d, &desktopMonitorProcess, desktopMonitorNativeSources)
}

func desktopMonitorHandle(c *wire.Core, d *Deps, m *desktopMonitorManager, sources func(bool, *Deps) desktopMonitorSources) {
	owner := &desktopMonitorOwner{}
	c.OnClose(func() { m.close(owner) })
	Handle(c, Spec{Name: "desktop.monitor_start", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "preferences_directory", Enc: wire.EncOptText}}}, func(r *Request) []byte {
		value, err := ParseValue(r.Params)
		if err != nil {
			return InvalidParams(r.Method, err.Error())
		}
		if value != nil {
			if _, ok := value.(map[string]any); !ok {
				return InvalidParams(r.Method, "params must be an object")
			}
		}
		var params struct {
			_         Serde   `serde:"StartParams,deny_unknown_fields"`
			Directory *string `serde:"preferences_directory,default"`
		}
		if value != nil {
			// Rust 先读 Value 再 from_value：对象按键排序、重复键取最后一个，类型错误不带字节位置。
			data, err := sjson.Marshal(value)
			if err != nil {
				return internalFailure()
			}
			if err := Parse(data, &params); err != nil {
				detail := err.Error()
				if serde, ok := err.(*SerdeError); ok {
					detail = serde.Msg
				}
				return InvalidParams(r.Method, detail)
			}
		}
		directory := ""
		if params.Directory != nil {
			directory = *params.Directory
			if len(directory) > 16384 || !pathtrust.IsAbs(directory) {
				return InvalidParams(r.Method, "preferences_directory must be absolute")
			}
		} else {
			p, ok := d.HostParams()
			if !ok {
				return Err("monitor_unavailable", map[string]string{"detail": "the settings host is not initialized"})
			}
			resolve, ok := InstalledHostPathsResolver()
			if !ok {
				resolve = func(p HostParams) (HostPaths, error) { return settingsPathsDefault(p, d.Getenv) }
			}
			paths, err := resolve(p)
			if err != nil {
				return Err("monitor_unavailable", map[string]string{"detail": err.Error()})
			}
			directory = paths.PreferencesDirectory
		}
		monitorSources := sources(params.Directory != nil, d)
		monitorSources.installNetwork = d.InstallNetwork
		return m.start(owner, directory, monitorSources, c.Emit)
	})
	Handle(c, Spec{Name: "desktop.monitor_stop", Shape: wire.ShapeVoid}, func(r *Request) []byte {
		if !TakesNoParams(r.Params) {
			return InvalidParams(r.Method, "monitor_stop takes no params")
		}
		return OK(map[string]bool{"stopped": m.stop()})
	})
}

func desktopMonitorRun(directory string, s desktopMonitorSources, stop <-chan struct{}, emit func(string, any)) {
	store := prefs.NewPreferencesStore(directory).WithNetworkInstaller(s.installNetwork)
	limit := history.DefaultLimit
	if snapshot, err := store.Load(); err == nil {
		limit = int(snapshot.Preferences.ClipboardHistoryLimit)
	}
	hist := history.OpenWithLimit(pathtrust.Join(directory, desktopmonitor.ClipboardHistoryFile), limit)
	_ = hist.Load()
	monitor := desktopmonitor.New(store)
	if s.configure != nil {
		monitor.ManageGlobalVoice(s.configure)
	}
	var last desktopmonitor.LastChangeCount
	enabled := func() bool { p, err := store.Load(); return err == nil && p.Preferences.ClipboardHistory }
	if s.pasteboard != nil {
		if snapshot, ok := s.pasteboard(enabled()); ok {
			last = desktopmonitor.LastChangeCount{Seen: true, Count: snapshot.ChangeCount}
		}
	}
	for {
		s.wait(stop, pathtrust.Join(directory, desktopmonitor.ClipboardHistoryFile), s.interval)
		select {
		case <-stop:
			return
		default:
		}
		if s.pasteboard != nil {
			on := enabled()
			if snapshot, ok := s.pasteboard(on); ok {
				desktopmonitor.RecordClipboardChange(snapshot, &last, on, store, hist)
			}
		}
		if changes, ok := monitor.Poll(store, hist); ok && changes.ClipboardHistoryChanged {
			emit("clipboard_history.changed", map[string]string{"directory": directory})
		}
	}
}

func desktopMonitorTimerWait(stop <-chan struct{}, _ string, interval time.Duration) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-stop:
	}
}
