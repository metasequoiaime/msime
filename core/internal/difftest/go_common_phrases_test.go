//go:build bridge

package difftest

import (
	"runtime"
	"strings"
	"testing"
)

// commonPhrasesDiffMethods 是 core/svc 的 common_phrases 区服务的方法（core/svc/common_phrases.go）。P2 语料的 common_phrases 家庭（p2corpus/family_common_phrases.go）在合成文档上调用它：种子文件里的编辑、分类与短语包动作、add 生成的 id、损坏与超大的文件，以及每种被拒绝的形状。
var commonPhrasesDiffMethods = []string{"common_phrases"}

// commonPhrasesFamilySessions 返回这平台上 common_phrases 家庭录制的会话。录制语料里还有调用整张方法表的会话（fuzz.describe），它们也会走到本区之外的方法；这里只回放本家庭自己的会话，让比较留在本区的边界内，整表会话由各自区域的测试负责。
func commonPhrasesFamilySessions(t *testing.T) []*Session {
	t.Helper()
	var out []*Session
	for _, s := range RequireSessions(t, commonPhrasesDiffMethods...) {
		if strings.HasPrefix(s.Name, "common_phrases.") {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no common_phrases session is recorded on this platform: record it with go run ./core/internal/difftest/p2corpus -goos %s", runtime.GOOS)
	}
	return out
}

// TestRustVsGoCommonPhrases 回放本平台上 common_phrases 家庭的每个会话，一侧是 crates/host-bridge，另一侧是它前面的 cmd/msime-core-bridge 且这个方法被强制交给 Go，并要求信封与状态树没有差异。
func TestRustVsGoCommonPhrases(t *testing.T) {
	sessions := commonPhrasesFamilySessions(t)
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), commonPhrasesDiffMethods...), sessions)
}
