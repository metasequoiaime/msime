package difftest

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// envFake makes the test binary act as a backend (fakeBackend) instead of running the tests, so the replay can be checked end to end without a Rust build.
const envFake = "DIFFTEST_FAKE_BACKEND"

func TestMain(m *testing.M) {
	if variant, ok := os.LookupEnv(envFake); ok {
		fakeBackend(variant)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeBackend 通过 stdio 提供文件读写、进程相关 job id、随机样式插件 id 及空事件轮询，用来验收真实 Replay 流程。drift 变体修改写入字节及响应字段，recorded: 变体对非轮询请求返回指定信封。
func fakeBackend(variant string) {
	backendCtx, cancelBackend := context.WithCancel(context.Background())
	defer cancelBackend()
	hostRequested, hostReplied := make(chan struct{}), make(chan struct{})
	var requestOnce, replyOnce sync.Once
	var recordedEnvelope any
	if strings.HasPrefix(variant, "recorded:") {
		if err := json.Unmarshal([]byte(strings.TrimPrefix(variant, "recorded:")), &recordedEnvelope); err != nil {
			panic(err)
		}
	}
	var mu sync.Mutex
	out := bufio.NewWriter(os.Stdout)
	answer := func(id json.RawMessage, env any) {
		b, _ := json.Marshal(map[string]any{"id": id, "envelope": env})
		mu.Lock()
		_, _ = out.Write(append(b, '\n'))
		_ = out.Flush()
		mu.Unlock()
	}
	base := uint64(os.Getpid()%1000) + 1
	var wg sync.WaitGroup
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var p map[string]any
			_ = json.Unmarshal(req.Params, &p)
			if recordedEnvelope != nil && req.Method != "events.poll" {
				answer(req.ID, recordedEnvelope)
				return
			}
			switch req.Method {
			case "events.poll":
				if variant == "ordered" {
					select {
					case <-hostRequested:
						if after, _ := p["after"].(float64); after < 1 {
							answer(req.ID, map[string]any{"ok": true, "value": map[string]any{"events": []any{map[string]any{"seq": 1, "type": "host.call", "data": map[string]any{"call": base, "op": "synthetic", "data": nil}}}, "next": 1, "dropped": false}})
							return
						}
					case <-time.After(20 * time.Millisecond):
					}
				}
				time.Sleep(20 * time.Millisecond)
				answer(req.ID, map[string]any{"ok": true, "value": map[string]any{"events": []any{}, "next": 0, "dropped": false}})
			case "write":
				path, _ := p["path"].(string)
				text, _ := p["text"].(string)
				value := map[string]any{"path": path}
				if variant == "drift" {
					text = strings.Replace(text, "a", "b", 1)
					value["extra"] = true
				}
				_ = os.MkdirAll(filepath.Dir(path), 0o700)
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					answer(req.ID, map[string]any{"ok": false, "error": err.Error()})
					return
				}
				answer(req.ID, map[string]any{"ok": true, "value": value})
			case "job.start":
				answer(req.ID, map[string]any{"ok": true, "value": map[string]any{"job": base, "cancellable": false}})
			case "job.result":
				ok := fmt.Sprint(p["job"]) == fmt.Sprint(base)
				answer(req.ID, map[string]any{"ok": ok, "value": map[string]any{"steps": 1}})
			case "mint":
				answer(req.ID, map[string]any{"ok": true, "value": fmt.Sprintf("my-%08x", base*2654435761%(1<<32))})
			case "use":
				answer(req.ID, map[string]any{"ok": true, "value": p["id"]})
			case "read":
				path, _ := p["path"].(string)
				data, err := os.ReadFile(path)
				if err != nil {
					answer(req.ID, map[string]any{"ok": false, "error": "missing"})
					return
				}
				answer(req.ID, map[string]any{"ok": true, "value": string(data)})
			case "slow.read":
				if marker, _ := p["started"].(string); marker != "" {
					_ = os.WriteFile(marker, []byte("started"), 0o600)
				}
				delay, _ := p["delay_ms"].(float64)
				select {
				case <-time.After(time.Duration(delay) * time.Millisecond):
				case <-backendCtx.Done():
					return
				}
				path, _ := p["path"].(string)
				data, err := os.ReadFile(path)
				if err != nil {
					answer(req.ID, map[string]any{"ok": false, "error": "missing"})
					return
				}
				answer(req.ID, map[string]any{"ok": true, "value": string(data)})
			case "needs_reply":
				requestOnce.Do(func() { close(hostRequested) })
				select {
				case <-hostReplied:
					answer(req.ID, map[string]any{"ok": true, "value": nil})
				case <-backendCtx.Done():
				}
			case "host.reply":
				replyOnce.Do(func() { close(hostReplied) })
				answer(req.ID, map[string]any{"ok": true, "value": nil})
			default:
				answer(req.ID, map[string]any{"ok": false, "error": "dispatch_unknown_method", "method": req.Method})
			}
		}()
	}
	cancelBackend()
	wg.Wait()
}

func fakeSession() *Session {
	text := `{"note":"seeded"}`
	return &Session{
		Name:     "fake.TestReplay.1",
		Platform: runtime.GOOS,
		Env:      map[string]string{"HOME": "{{home}}"},
		Seeds:    []Seed{{Path: "{{tmp:0}}", Mode: "0700", Dir: true}, {Path: "{{tmp:0}}/seed.json", Mode: "0600", Text: &text}},
		Steps: []Step{
			{Step: 1, Method: "write", Params: json.RawMessage(`{"path":"{{tmp:0}}/out/preferences.json","text":"{\n  \"name\": \"alpha\"\n}"}`), Envelope: json.RawMessage(`{"ok":true,"value":{"path":"{{tmp:0}}/out/preferences.json"}}`)},
			{Step: 2, Method: "job.start", Params: json.RawMessage(`{"method":"x"}`), Envelope: json.RawMessage(`{"ok":true,"value":{"cancellable":false,"job":"{{job:1}}"}}`)},
			{Step: 3, Method: "job.result", Params: json.RawMessage(`{"job":"{{job@2}}"}`), Envelope: json.RawMessage(`{"ok":true,"value":{"steps":1}}`)},
			{Step: 4, Method: "mint", Params: json.RawMessage(`null`), Envelope: json.RawMessage(`{"ok":true,"value":"my-{{plugin:1}}"}`)},
			{Step: 5, Method: "use", Params: json.RawMessage(`{"id":"my-{{plugin:1}}"}`), Envelope: json.RawMessage(`{"ok":true,"value":"my-{{plugin:1}}"}`)},
		},
	}
}

func fakeBackendOf(t *testing.T, variant string) Backend {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Backend{Path: self, Env: []string{envFake + "=" + variant}}
}

func TestReplayMatchesTwoRunsWhoseIdsAndDirectoriesDiffer(t *testing.T) {
	res, err := Replay(context.Background(), fakeSession(), Options{A: fakeBackendOf(t, ""), B: fakeBackendOf(t, "")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diffs) != 0 {
		t.Fatalf("diffs: %v", res.Diffs)
	}
	// The job.result found each side's own job and use got each side's own plugin id back, so the run-time ids were mapped, not sent as recorded.
	if res.Steps != 5 || res.AsRecorded != 5 || res.Files < 4 {
		t.Errorf("compared %d steps, %d as recorded (not %v), and %d files", res.Steps, res.AsRecorded, res.NotAsRecorded, res.Files)
	}
}

func TestReplayReportsEnvelopesAndFilesThatDiffer(t *testing.T) {
	res, err := Replay(context.Background(), fakeSession(), Options{A: fakeBackendOf(t, ""), B: fakeBackendOf(t, "drift")})
	if err != nil {
		t.Fatal(err)
	}
	var envelope, tree bool
	for _, d := range res.Diffs {
		switch {
		case d.Where == "envelope" && d.Step == 1 && strings.Contains(d.Detail, `"extra":true`):
			envelope = true
		case d.Where == "tree" && strings.Contains(d.Detail, "out/preferences.json: bytes differ"):
			tree = true
		default:
			t.Errorf("unexpected difference: %v", d)
		}
	}
	if !envelope || !tree {
		t.Errorf("want the step 1 envelope and preferences.json reported, got %v", res.Diffs)
	}
}

// TestReplayAppliesWhatTheTestWroteBetweenCalls replays a session whose test wrote a file and removed another between two calls: each side must hold the written file and miss the removed one when the next call reads them, as the recording did.
func TestReplayAppliesWhatTheTestWroteBetweenCalls(t *testing.T) {
	seeded, written := "seeded", "written by the test at {{tmp:0}}/skins"
	s := &Session{
		Name:     "fake.TestDeltas.1",
		Platform: runtime.GOOS,
		Seeds:    []Seed{{Path: "{{tmp:0}}", Mode: "0700", Dir: true}, {Path: "{{tmp:0}}/old.txt", Mode: "0600", Text: &seeded}},
		Deltas: []Delta{
			{Before: 2, Path: "{{tmp:0}}/old.txt", Removed: true},
			{Before: 2, Path: "{{tmp:0}}/skins", Mode: "0700", Dir: true},
			{Before: 2, Path: "{{tmp:0}}/skins/a.toml", Mode: "0600", Text: &written},
		},
		Steps: []Step{
			{Step: 1, Method: "read", Params: json.RawMessage(`{"path":"{{tmp:0}}/old.txt"}`), Envelope: json.RawMessage(`{"ok":true,"value":"seeded"}`)},
			{Step: 2, Method: "read", Params: json.RawMessage(`{"path":"{{tmp:0}}/skins/a.toml"}`), Envelope: json.RawMessage(`{"ok":true,"value":"written by the test at {{tmp:0}}/skins"}`)},
			{Step: 3, Method: "read", Params: json.RawMessage(`{"path":"{{tmp:0}}/old.txt"}`), Envelope: json.RawMessage(`{"ok":false,"error":"missing"}`)},
		},
	}
	data, err := s.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Replay(context.Background(), back, Options{A: fakeBackendOf(t, ""), B: fakeBackendOf(t, "")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diffs) != 0 {
		t.Fatalf("diffs: %v", res.Diffs)
	}
	if res.AsRecorded != 3 {
		t.Errorf("%d steps as recorded, not %v", res.AsRecorded, res.NotAsRecorded)
	}
}
