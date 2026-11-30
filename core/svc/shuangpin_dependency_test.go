//go:build !android && !ios

package svc

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// 在有 Go 工具链的测试宿主检查真正的 Android 构建依赖图；不把桌面原生测试标签或加载器带进默认移动客户端。
func TestShuangpinAndroidDependencyBoundary(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "list", "-deps", "-test", "-tags=", "-f", "{{.ImportPath}}", "./core/svc")
	command.Dir = svcTestRepoRoot(t)
	command.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=0")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Android dependency graph: %v\n%s", err, output)
	}
	for dependency := range strings.FieldsSeq(string(output)) {
		for _, native := range []string{"msime/core/engine", "msime/engine-go"} {
			if dependency == native || strings.HasPrefix(dependency, native+"/") {
				t.Fatalf("default Android svc depends on native engine loader %s", dependency)
			}
		}
	}
}
