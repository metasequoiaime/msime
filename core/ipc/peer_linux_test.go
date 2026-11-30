//go:build linux && !android

package ipc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"msime/core/wire"
)

// 子进程只接收合成路径，不继承开发机凭据或其他环境变量。
func TestPeerCredentialChild(t *testing.T) {
	mode := os.Getenv("IPC_PEER_TEST_MODE")
	if mode == "" {
		return
	}
	path := os.Getenv("IPC_PEER_TEST_SOCKET")
	if mode == "client" {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		raw, _ := encodeRequest(1, "dispatch.describe", nil)
		_ = writeFrame(conn, raw)
		if _, err := readFrame(conn); err == nil {
			t.Fatal("foreign uid obtained RPC response")
		} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
			t.Fatal("server did not reject foreign peer")
		}
		return
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	fmt.Println("ready")
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := readFrame(conn); err == nil {
		t.Fatal("client sent RPC before uid validation")
	}
}

func peerChild(t *testing.T, mode, path string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestPeerCredentialChild$", "-test.timeout=10s")
	command.Env = []string{"IPC_PEER_TEST_MODE=" + mode, "IPC_PEER_TEST_SOCKET=" + path}
	command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	return command
}

func TestUnixKernelRejectsForeignUIDInBothDirections(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to launch a real foreign uid; run the Linux gate container")
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	path, _ := serveTest(t, core)
	// 临时放开合成目录和端点，确保测到内核凭据校验，而非文件权限拒绝。
	if err := os.Chmod(filepath.Dir(path), 0777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if raw, err := peerChild(t, "client", path).CombinedOutput(); err != nil {
		t.Fatal(string(raw), err)
	}

	root := socketDirectory(t)
	if err := os.Chmod(root, 0777); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(root, "foreign.sock")
	command := peerChild(t, "server", foreign)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill() })
	if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatal(line, err)
	}
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(foreign, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(foreign, 0600); err != nil {
		t.Fatal(err)
	}
	client, err := DialUnix(context.Background(), foreign)
	if client != nil {
		_ = client.Close()
	}
	if !errors.Is(err, ErrPeer) {
		t.Fatal("foreign server was trusted", err)
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
}
