//go:build (darwin && !ios) || (linux && !android) || windows

package instance

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"msime/settings-nsgo/internal/hostenv"
)

// SocketName is the socket's file name in the state directory.
const SocketName = "settings-nsgo.sock"

// maxSocketPath stays under the smallest sun_path (104 bytes on macOS, with its terminator).
const maxSocketPath = 100

// Exchange limits: a request is one short JSON line, and a peer that sends nothing must not hold the listener.
const (
	ioDeadline  = 2 * time.Second
	dialTimeout = time.Second
	maxLine     = 4 << 10
)

// SocketPath is where the instance in dir listens: dir/settings-nsgo.sock, or, when that is too long for a Unix socket address, a name in the temporary directory derived from dir.
func SocketPath(dir string) string {
	p := filepath.Join(dir, SocketName)
	if len(p) <= maxSocketPath {
		return p
	}
	sum := sha256.Sum256([]byte(dir))
	return filepath.Join(os.TempDir(), "msime-settings-"+hex.EncodeToString(sum[:8])+".sock")
}

// Acquire makes this process the settings instance of dir, or hands route to the one already running. primary is true when this process should go on to show the window; false means route was delivered, the first instance was allowed to take the foreground, and this process should exit.
func Acquire(dir, route string) (inst *Instance, primary bool, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, fmt.Errorf("instance: %w", err)
	}
	path := SocketPath(dir)
	for attempt := 0; attempt < 2; attempt++ {
		if forward(path, route) == nil {
			return nil, false, nil
		}
		// Nobody answered: a socket file left by a process that died is stale.
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, false, fmt.Errorf("instance: remove stale socket: %w", err)
		}
		ln, err := net.Listen("unix", path)
		if err != nil {
			// Another process started at the same moment and listens now: hand it the route instead.
			continue
		}
		_ = os.Chmod(path, 0o600)
		return serve(ln, path), true, nil
	}
	return nil, false, fmt.Errorf("instance: cannot listen on or reach %s", path)
}

// forward sends route to the instance listening on path and waits for its answer.
func forward(path, route string) error {
	conn, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(ioDeadline))
	line, err := json.Marshal(Request{Route: route, PID: os.Getpid()})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return err
	}
	var r reply
	if err := json.NewDecoder(io.LimitReader(conn, maxLine)).Decode(&r); err != nil {
		return fmt.Errorf("instance: no answer from the running instance: %w", err)
	}
	allowForeground(r.PID)
	return nil
}

// serve accepts requests on ln until the instance is closed.
func serve(ln net.Listener, path string) *Instance {
	i := &Instance{}
	var once sync.Once
	var closeErr error
	i.closeFn = func() error {
		once.Do(func() {
			closeErr = ln.Close()
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && closeErr == nil {
				closeErr = err
			}
		})
		return closeErr
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(10 * time.Millisecond)
				continue
			}
			go i.handle(conn)
		}
	}()
	return i
}

// handle answers one request: a valid route is delivered, a malformed one becomes the default settings route, as a launch with a bad --route= would.
func (i *Instance) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(ioDeadline))
	sc := bufio.NewScanner(io.LimitReader(conn, maxLine))
	if !sc.Scan() {
		return
	}
	var r Request
	if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
		return
	}
	if _, err := hostenv.ParseRoute(r.Route); err != nil {
		r.Route = ""
	}
	line, _ := json.Marshal(reply{PID: os.Getpid()})
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return
	}
	i.deliver(r)
}
