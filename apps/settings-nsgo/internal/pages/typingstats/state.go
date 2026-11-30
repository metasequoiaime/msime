package typingstats

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/typingstats/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
)

// MethodStatistics is the typing statistics export: load, set_enabled, set_retention and reset with status:true answer the page's status (msime_client.h msime_client_typing_statistics).
const MethodStatistics = "typing_statistics"

const (
	// pollEvery is how often the page reads the statistics again while it shows, which is how the keyboard's typing appears.
	pollEvery = 5 * time.Second
	// pollMinimum is the least time between two reads, so a window coming back right after a poll reads once.
	pollMinimum = time.Second
	// readStale is how long a read may be outstanding before another may replace it; a write is never replaced.
	readStale = 15 * time.Second
)

// stats is the statistics while the page shows (use-typing-statistics-state.ts): read on entering, every five seconds and whenever the app comes back, written one operation at a time, and today's date followed even when nothing changes.
type stats struct {
	cx        *core.Scope
	client    *rust.Client
	directory string

	status *core.Signal[*Status]
	today  *core.Signal[string]
	busy   *core.Signal[bool]
	err    *core.Signal[string]

	// signature is the last status as Rust wrote it, so an unchanged poll leaves the page alone.
	signature string
	requests  uint64
	inFlight  bool
	writing   bool
	startedAt time.Time
	lastRead  time.Time
}

func newStats(cx *core.Scope, client *rust.Client, directory string) *stats {
	s := &stats{cx: cx, client: client, directory: directory,
		status: core.NewSignal[*Status](cx, nil), today: core.NewSignal(cx, DayKey(cx.WallTime())),
		busy: core.NewSignal(cx, false), err: core.NewSignal(cx, "")}
	lifecycle := core.NewMemo(cx, func() core.Lifecycle { return cx.Env().Lifecycle() })
	cx.Effect(func() {
		if lifecycle.Get() == core.LifecycleActive {
			core.Untracked(cx, func() bool { s.read(); return true })
		}
	})
	var tick func()
	tick = func() {
		s.read()
		cx.AfterFunc(pollEvery, tick)
	}
	cx.AfterFunc(pollEvery, tick)
	return s
}

// refreshDay moves today on after midnight even when no statistic changed.
func (s *stats) refreshDay() {
	if key := DayKey(s.cx.WallTime()); key != s.today.GetUntracked() {
		s.today.Set(key)
	}
}

func (s *stats) request(operation string, extra map[string]any) map[string]any {
	action := map[string]any{"operation": operation}
	for k, v := range extra {
		action[k] = v
	}
	return map[string]any{"directory": s.directory, "status": true, "action": action}
}

// read loads the statistics unless the app is in the background, a write is outstanding, a read began less than fifteen seconds ago or the last read began less than a second ago.
func (s *stats) read() {
	if core.Untracked(s.cx, func() core.Lifecycle { return s.cx.Env().Lifecycle() }) == core.LifecycleBackground {
		return
	}
	s.refreshDay()
	now := s.cx.Now()
	if (s.inFlight && (s.writing || now.Sub(s.startedAt) <= readStale)) || (!s.lastRead.IsZero() && now.Sub(s.lastRead) < pollMinimum) {
		return
	}
	s.lastRead = now
	s.err.Set("")
	s.start(now, false)
	gen := s.requests
	var raw json.RawMessage
	rust.Do(s.cx, func(ctx context.Context) error {
		return s.client.Call(ctx, MethodStatistics, s.request("load", nil), &raw)
	}, func(err error) { s.finish(gen, raw, err) })
}

func (s *stats) start(now time.Time, writing bool) {
	s.requests++
	s.inFlight, s.writing, s.startedAt = true, writing, now
}

// finish applies the answer of request gen unless a newer one replaced it.
func (s *stats) finish(gen uint64, raw json.RawMessage, err error) {
	if gen != s.requests {
		return
	}
	s.inFlight, s.writing = false, false
	s.busy.Set(false)
	if err != nil {
		s.err.Set(locales.LoadFailed(s.cx))
		return
	}
	if string(raw) == s.signature {
		return
	}
	st, decodeErr := decodeStatus(raw)
	if decodeErr != nil {
		s.err.Set(locales.LoadFailed(s.cx))
		return
	}
	s.signature = string(raw)
	s.status.Set(&st)
}

// update runs one operation (set_enabled, set_retention, reset, or load for 刷新统计) unless another request is outstanding, as the React page drops a press made while a read is on its way.
func (s *stats) update(operation string, extra map[string]any) {
	if s.inFlight {
		return
	}
	s.refreshDay()
	now := s.cx.Now()
	refresh := operation == "load"
	s.busy.Set(true)
	s.err.Set("")
	s.start(now, !refresh)
	if refresh {
		s.lastRead = now
	}
	gen := s.requests
	var raw json.RawMessage
	rust.Do(s.cx, func(ctx context.Context) error {
		return s.client.Call(ctx, MethodStatistics, s.request(operation, extra), &raw)
	}, func(err error) { s.finish(gen, raw, err) })
}

// setEnabled writes the switch; on macOS the settings host then tells the running input method (crates/settings-host/src/macos_typing_statistics.rs), as the Tauri command did.
func (s *stats) setEnabled(enabled bool) { s.update("set_enabled", map[string]any{"enabled": enabled}) }

// setRetention counts the window back from the user's day, which only this process knows.
func (s *stats) setRetention(r Retention) {
	s.update("set_retention", map[string]any{"retention": string(r), "day": DayKey(s.cx.WallTime())})
}

func (s *stats) reset() { s.update("reset", nil) }

func (s *stats) refresh() { s.update("load", nil) }

// openDirectory reveals the statistics folder, which is how the page's claim that nothing leaves the machine can be checked.
func (s *stats) openDirectory() {
	shell := platform.Use(s.cx)
	if shell == nil {
		return
	}
	s.err.Set("")
	rust.Do(s.cx, func(ctx context.Context) error { return shell.OpenDirectory(ctx, s.directory) }, func(err error) {
		if err != nil {
			s.err.Set(locales.OpenDirectoryFailed(s.cx))
		}
	})
}

// Specs are the page's Rust methods as dispatch.describe must report them.
func Specs() []rust.Spec {
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	return []rust.Spec{
		{Name: MethodStatistics, Args: request, Job: rust.JobNever},
		{Name: MethodAccount, Args: request, Job: rust.JobAllowed},
	}
}
