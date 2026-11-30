//go:build bridge

package difftest

import (
	"runtime"
	"strings"
	"testing"
)

// dictionaryCollectionsDiffMethods 是 core/svc 的第三方词库区服务的方法（core/svc/dictionary_collections.go）。P2 语料的 dictionary_collections 家庭（p2corpus/family_dictionary_collections.go）在合成请求上调用它的导入路径：每种文本格式与换列重读、重复与坏行、细胞词库的成功与拒绝形状、导入到已有集合、停用的集合，以及名称与 id 先于文本的检查。
var dictionaryCollectionsDiffMethods = []string{"dictionary_collections"}

// dictionaryCollectionsFamilySessions 返回这平台上 dictionary_collections 家庭录制的会话。
func dictionaryCollectionsFamilySessions(t *testing.T) []*Session {
	t.Helper()
	var out []*Session
	for _, s := range RequireSessions(t, dictionaryCollectionsDiffMethods...) {
		if strings.HasPrefix(s.Name, "dictionary_collections.") {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no dictionary_collections session is recorded on this platform: record it with go run ./core/internal/difftest/p2corpus -goos %s -family dictionary_collections", runtime.GOOS)
	}
	return out
}

// TestRustVsGoDictionaryCollections 回放本平台上 dictionary_collections 家庭的每个会话，一侧是 crates/host-bridge，另一侧是它前面的 cmd/msime-core-bridge 且这个方法被强制交给 Go，并要求信封与状态树没有差异。
func TestRustVsGoDictionaryCollections(t *testing.T) {
	sessions := dictionaryCollectionsFamilySessions(t)
	rust := rustBridge(t)
	GoRouteReplay(t, rust, GoRouted(buildCoreBridge(t, rust), dictionaryCollectionsDiffMethods...), sessions)
}
