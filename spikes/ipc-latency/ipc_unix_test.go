//go:build darwin || linux

package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// testEndpoint is <short temp dir>/run/core.sock; Listen creates run/ itself. os.MkdirTemp keeps the path well under macOS's 103 bytes, which t.TempDir's test-named directories can exceed.
func testEndpoint(t testing.TB) string {
	dir, err := os.MkdirTemp("", "ipc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "run", "core.sock")
}

func otherIdentity(t *testing.T) string {
	return strconv.Itoa(os.Geteuid() + 1)
}

func TestEchoSocketPermissions(t *testing.T) {
	self, _ := CurrentIdentity()
	_, endpoint := startServer(t, self)
	for path, want := range map[string]os.FileMode{filepath.Dir(endpoint): 0o700, endpoint: 0o600} {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s mode %v, want %v", path, info.Mode().Perm(), want)
		}
	}

	// A directory with loose permissions is tightened, and a symlink in place of the directory is refused.
	base := filepath.Dir(filepath.Dir(endpoint))
	loose := filepath.Join(base, "loose")
	if err := os.Mkdir(loose, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0o777); err != nil {
		t.Fatal(err)
	}
	l, err := Listen(filepath.Join(loose, "core.sock"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if info, _ := os.Lstat(loose); info.Mode().Perm() != 0o700 {
		t.Errorf("loose dir mode %v after Listen, want 0700", info.Mode().Perm())
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(loose, link); err != nil {
		t.Fatal(err)
	}
	if l, err := Listen(filepath.Join(link, "core.sock")); err == nil {
		l.Close()
		t.Fatal("Listen accepted a symlinked socket directory")
	}
}

// Paths up to maxSunPath bind; one byte more is refused with an explicit error instead of the kernel's EINVAL.
func TestEchoPathLimit(t *testing.T) {
	dir, err := os.MkdirTemp("", "ipc")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sub := filepath.Join(dir, "d")
	name := func(total int) string { return filepath.Join(sub, strings.Repeat("s", total-len(sub)-1)) }
	if len(sub)+2 > maxSunPath {
		t.Fatalf("temp dir %s is already %d bytes", sub, len(sub))
	}
	l, err := Listen(name(maxSunPath))
	if err != nil {
		t.Fatalf("Listen at %d bytes: %v", maxSunPath, err)
	}
	l.Close()
	if _, err := Listen(name(maxSunPath + 1)); err == nil || !strings.Contains(err.Error(), "the limit on this platform") {
		t.Fatalf("Listen at %d bytes: %v", maxSunPath+1, err)
	}
}

// buildClient compiles client/ipc_client.cpp with $CXX (default c++) into a directory any uid can read.
func buildClient(t *testing.T) string {
	t.Helper()
	cxx := os.Getenv("CXX")
	if cxx == "" {
		cxx = "c++"
	}
	dir, err := os.MkdirTemp("", "ipc-client")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "ipc_client")
	out, err := exec.Command(cxx, "-std=c++17", "-O2", "-Wall", "-Wextra", "-Werror", "-o", bin, filepath.Join("client", "ipc_client.cpp")).CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", cxx, err, out)
	}
	return bin
}

func runClient(t *testing.T, cmd *exec.Cmd) (string, int) {
	t.Helper()
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return string(out), 0
	case errors.As(err, &exit):
		return string(out) + string(exit.Stderr), exit.ExitCode()
	default:
		t.Fatalf("%v: %v", cmd.Args, err)
		return "", -1
	}
}

func TestEchoCppClient(t *testing.T) {
	bin := buildClient(t)
	self, _ := CurrentIdentity()
	_, endpoint := startServer(t, self)

	for _, size := range []string{"256", "4096", "65536"} {
		out, code := runClient(t, exec.Command(bin, "--endpoint", endpoint, "--size", size, "--iterations", "300", "--warmup", "20", "--label", "test"))
		if code != 0 {
			t.Fatalf("size %s: exit %d: %s", size, code, out)
		}
		var result struct {
			Size       int     `json:"size"`
			Iterations int     `json:"iterations"`
			P99        float64 `json:"p99_us"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil || strconv.Itoa(result.Size) != size || result.Iterations != 300 || result.P99 <= 0 {
			t.Fatalf("size %s: %q %+v %v", size, out, result, err)
		}
	}

	s, otherEndpoint := startServer(t, otherIdentity(t))
	if out, code := runClient(t, exec.Command(bin, "--endpoint", otherEndpoint, "--once")); code != 3 || s.Rejected() != 1 {
		t.Fatalf("client against a server allowing another uid: exit %d, rejected %d: %s", code, s.Rejected(), out)
	}

	// Run as root (the Linux container), the client can also be started as a genuinely different uid.
	if os.Geteuid() == 0 {
		t.Run("uid 65534", func(t *testing.T) {
			nobody := func() *exec.Cmd {
				cmd := exec.Command(bin, "--endpoint", endpoint, "--once")
				cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
				return cmd
			}
			// testEndpoint's own temp directory is 0700 too; open it so only Listen's directory and socket modes stand in the way.
			if err := os.Chmod(filepath.Dir(filepath.Dir(endpoint)), 0o711); err != nil {
				t.Fatal(err)
			}
			// The 0700 directory Listen made stops the other uid at connect(2).
			if out, code := runClient(t, nobody()); code != 2 || !strings.Contains(out, "Permission denied") {
				t.Fatalf("other uid through the 0700 directory: exit %d: %s", code, out)
			}
			// With the file permissions opened up, the peer check alone turns it away.
			if err := os.Chmod(filepath.Dir(endpoint), 0o711); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(endpoint, 0o666); err != nil {
				t.Fatal(err)
			}
			if out, code := runClient(t, nobody()); code != 3 {
				t.Fatalf("other uid with open file permissions: exit %d: %s", code, out)
			}
			if out, code := runClient(t, exec.Command(bin, "--endpoint", endpoint, "--once")); code != 0 {
				t.Fatalf("root after the rejections: exit %d: %s", code, out)
			}
		})
	}
}

func TestEchoReplyBytes(t *testing.T) {
	// The C++ client compares replies byte for byte, so the server's encoding of an echo reply must stay {"id":N,"envelope":{"ok":true,"value":{"data":...}}}, and like serde_json it must not escape <, > or &.
	self, _ := CurrentIdentity()
	_, endpoint := startServer(t, self)
	c, err := Dial(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	frame, _ := AppendFrame(nil, []byte(`{"id":3,"method":"echo","params":{"data":"水杉<x>"}}`))
	if _, err := c.Write(frame); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadFrame(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":3,"envelope":{"ok":true,"value":{"data":"水杉<x>"}}}`; string(raw) != want {
		t.Fatalf("reply %s, want %s", raw, want)
	}
}
