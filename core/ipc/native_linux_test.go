//go:build linux && !android

package ipc

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeUnixClientKernelRejectsForeignServer(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root in the Linux gate container")
	}
	if os.Getenv("MSIME_NATIVE_CORE_PROBE") == "" {
		t.Skip("requires the native Core probe")
	}
	root := socketDirectory(t)
	if err := os.Chmod(root, 0777); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "foreign.sock")
	command := peerChild(t, "server", path)
	// go test 的临时构建父目录可为 0700；子进程只执行复制到合成目录的测试镜像。
	program, err := os.Open(command.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer program.Close()
	copyPath := filepath.Join(root, "peer-test")
	copy, err := os.OpenFile(copyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(copy, program)
	closeErr := copy.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatal(copyErr, closeErr)
	}
	command.Path, command.Args[0] = copyPath, copyPath
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	})
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatal("peer did not start", err)
	}
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(path, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	// 元数据看似属于本用户，实际监听进程仍是 uid 65534；必须在 RPC 前由内核凭据拒绝。
	nativeProbe(t, "peer", path, nil)
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
}
