package wire

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestJobOfTagsAPlainMethodsEventsWithItsJob 验证 job.start 启动的普通方法能从上下文取得任务并发送带任务标记的事件，默认按 detached 处理取消，直接调用时取不到任务。
func TestJobOfTagsAPlainMethodsEventsWithItsJob(t *testing.T) {
	c := New(Options{})
	ended := make(chan bool, 1)
	c.Handle(Method{Name: "plain", Job: JobAllowed}, func(ctx context.Context, _ json.RawMessage) (any, error) {
		job := JobOf(ctx)
		if job == nil {
			return "direct", nil
		}
		job.Emit("plain.event", map[string]int{"n": 1})
		<-ctx.Done()
		ended <- true
		return "job", nil
	})
	if got := value[string](t, c, "plain", nil); got != "direct" {
		t.Fatalf("direct call = %q", got)
	}
	s := value[started](t, c, "job.start", map[string]any{"method": "plain"})
	if s.Cancellable {
		t.Fatal("a plain method's job reports cancellable")
	}
	deadline := time.Now().Add(5 * time.Second)
	var tagged bool
	for !tagged && time.Now().Before(deadline) {
		for _, ev := range poll(t, c, 0, 64, 100).Events {
			if ev.Type == "plain.event" {
				if ev.Job != s.Job || string(ev.Data) != `{"n":1}` {
					t.Fatalf("event = %+v, want job %d", ev, s.Job)
				}
				tagged = true
			}
		}
	}
	if !tagged {
		t.Fatal("no tagged event")
	}
	if got := value[map[string]bool](t, c, "job.cancel", map[string]uint64{"job": s.Job}); got["cancelled"] || !got["detached"] {
		t.Fatalf("cancel = %v", got)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the context did not end at job.cancel")
	}
}
