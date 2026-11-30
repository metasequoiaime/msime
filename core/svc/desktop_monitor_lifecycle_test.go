package svc

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/wire"
)

func desktopMonitorLifecycleCore(t *testing.T, manager *desktopMonitorManager) *wire.Core {
	return desktopMonitorLifecycleCoreWithSources(t, manager, func(bool, *Deps) desktopMonitorSources {
		return desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait}
	})
}

func desktopMonitorLifecycleCoreWithSources(t *testing.T, manager *desktopMonitorManager, sources func(bool, *Deps) desktopMonitorSources) *wire.Core {
	t.Helper()
	core := wire.New(wire.Options{})
	deps := &Deps{}
	deps.fill()
	desktopMonitorHandle(core, deps, manager, sources)
	t.Cleanup(func() { _ = core.Close() })
	return core
}

func TestDesktopMonitorSameDirectoryTransfersEventsAndOwnershipWithoutDuplicatingWorker(t *testing.T) {
	manager := &desktopMonitorManager{}
	ticks := make(chan struct{}, 1)
	sources := func(bool, *Deps) desktopMonitorSources {
		return desktopMonitorSources{interval: time.Millisecond, wait: func(stop <-chan struct{}, _ string, _ time.Duration) {
			select {
			case <-stop:
			case <-ticks:
			}
		}}
	}
	first := desktopMonitorLifecycleCoreWithSources(t, manager, sources)
	second := desktopMonitorLifecycleCoreWithSources(t, manager, sources)
	params := map[string]string{"preferences_directory": t.TempDir()}
	desktopMonitorTestCall(t, first, "desktop.monitor_start", params)
	previous := manager.running
	if answer := desktopMonitorTestCall(t, second, "desktop.monitor_start", params); !strings.Contains(answer, `"ok":true`) {
		t.Fatal(answer)
	}
	if manager.running != previous {
		t.Fatal("same directory started another worker")
	}
	_ = first.Close()
	select {
	case <-previous.done:
		t.Fatal("previous owner stopped adopted monitor")
	default:
	}
	ticks <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	answer, err := second.Call(ctx, "events.poll", []byte(`{"after":0,"max":10,"wait_ms":2000}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool      `json:"ok"`
		Value wire.Poll `json:"value"`
	}
	if err := json.Unmarshal(answer, &envelope); err != nil || !envelope.OK || len(envelope.Value.Events) != 1 || envelope.Value.Events[0].Type != "clipboard_history.changed" {
		t.Fatalf("new owner missed event: %s (%v)", answer, err)
	}
	_ = second.Close()
	select {
	case <-previous.done:
	default:
		t.Fatal("adopted worker survived owner close")
	}
}

func TestDesktopMonitorCloseRejectsItsInflightStart(t *testing.T) {
	manager := &desktopMonitorManager{}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	core := desktopMonitorLifecycleCoreWithSources(t, manager, func(bool, *Deps) desktopMonitorSources {
		once.Do(func() { close(entered) })
		<-release
		return desktopMonitorSources{interval: time.Millisecond, wait: desktopMonitorTimerWait}
	})
	params, _ := json.Marshal(map[string]string{"preferences_directory": t.TempDir()})
	answer := make(chan []byte, 1)
	go func() { raw, _ := core.Call(context.Background(), "desktop.monitor_start", params); answer <- raw }()
	<-entered
	_ = core.Close()
	close(release)
	if got := <-answer; !strings.Contains(string(got), `"error":"monitor_unavailable"`) {
		t.Fatalf("closed owner started worker: %s", got)
	}
	if manager.running != nil {
		t.Fatal("inflight start leaked worker")
	}
}

func TestDesktopMonitorNewCoreCanStartAfterPreviousCoreClosed(t *testing.T) {
	manager := &desktopMonitorManager{}
	first := desktopMonitorLifecycleCore(t, manager)
	params := map[string]string{"preferences_directory": t.TempDir()}
	if answer := desktopMonitorTestCall(t, first, "desktop.monitor_start", params); !strings.Contains(answer, `"ok":true`) {
		t.Fatal(answer)
	}
	previous := manager.running
	_ = first.Close()
	select {
	case <-previous.done:
	default:
		t.Fatal("close returned before its monitor ended")
	}
	second := desktopMonitorLifecycleCore(t, manager)
	if answer := desktopMonitorTestCall(t, second, "desktop.monitor_start", params); !strings.Contains(answer, `"ok":true`) {
		t.Fatalf("new core rejected by closed previous core: %s", answer)
	}
}

func TestDesktopMonitorOldCoreCloseCannotStopReplacementOwner(t *testing.T) {
	manager := &desktopMonitorManager{}
	first := desktopMonitorLifecycleCore(t, manager)
	second := desktopMonitorLifecycleCore(t, manager)
	desktopMonitorTestCall(t, first, "desktop.monitor_start", map[string]string{"preferences_directory": t.TempDir()})
	previous := manager.running
	if answer := desktopMonitorTestCall(t, second, "desktop.monitor_start", map[string]string{"preferences_directory": t.TempDir()}); !strings.Contains(answer, `"ok":true`) {
		t.Fatal(answer)
	}
	select {
	case <-previous.done:
	default:
		t.Fatal("replacement overlapped the previous monitor")
	}
	current := manager.running
	_ = first.Close()
	select {
	case <-current.done:
		t.Fatal("old core stopped another core's monitor")
	default:
	}
	_ = second.Close()
	select {
	case <-current.done:
	default:
		t.Fatal("owner close returned before monitor ended")
	}
}
