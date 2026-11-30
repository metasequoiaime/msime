//go:build bridge

package difftest

import (
	"runtime"
	"strings"
	"testing"
)

// dictionarySnapshotDiffMethods 是 core/svc 的词库快照与输入习惯区服务的方法（core/svc/dictionary_snapshot.go），经 `dictionary` 方法按动作分派。P2 语料的 dictionary_snapshot 家庭（p2corpus/family_dictionary_snapshot.go）在合成文件上调用它的四项操作：完整的快照与输入习惯、条数为零的两份文件、不带末尾换行的最后一行、缺失的文件、各种坏文档，以及每种被拒绝的选项、过滤和动作形状。
var dictionarySnapshotDiffMethods = []string{"dictionary"}

// dictionarySnapshotFamilySessions 返回这平台上 dictionary_snapshot 家庭录制的会话。录制语料里还有调用整张方法表的会话（fuzz.describe），它们也会走到本区之外的方法；这里只回放本家庭自己的会话，让比较留在本区的边界内，整表会话由各自区域的测试负责。
func dictionarySnapshotFamilySessions(t *testing.T) []*Session {
	t.Helper()
	var out []*Session
	for _, s := range RequireSessions(t, dictionarySnapshotDiffMethods...) {
		if strings.HasPrefix(s.Name, "dictionary_snapshot.") {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no dictionary_snapshot session is recorded on this platform: record it with go run ./core/internal/difftest/p2corpus -goos %s", runtime.GOOS)
	}
	return out
}

// TestRustVsGoDictionarySnapshot 回放本平台上 dictionary_snapshot 家庭的每个会话，一侧是 crates/host-bridge，另一侧是它前面的 cmd/msime-core-bridge 且这个方法被强制交给 Go，并要求信封与状态树没有差异。
func TestRustVsGoDictionarySnapshot(t *testing.T) {
	sessions := dictionarySnapshotFamilySessions(t)
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), dictionarySnapshotDiffMethods...), sessions)
}
