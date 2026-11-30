// The Go side of the WP0-F spike: it opens the engine that libmsime_core.so links (engine-go's msime_engine_static variant, as WP0-E built it), prepares the quanpin runtime and answers pings with one engine call, either over an abstract LocalSocket (the :core variant) or in process through JNI (the in-:ime variant).

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"

	msimeengine "msime/engine-go"
)

type startRequest struct {
	// Library is the absolute path of libmsime_core.so, the image the engine is linked into.
	Library   string `json:"library"`
	Resources string `json:"resources"`
	UserData  string `json:"user_data"`
	Cache     string `json:"cache"`
	ContentID string `json:"content_id"`
	// Socket is the abstract socket name to listen on; empty for the in-process variant.
	Socket string `json:"socket"`
}

type core struct {
	lib   *msimeengine.Library
	paths msimeengine.Paths
	pings uint64
	mu    sync.Mutex
}

var (
	current   *core
	currentMu sync.Mutex
)

func start(raw []byte) (map[string]any, error) {
	var request startRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, fmt.Errorf("start request: %w", err)
	}
	currentMu.Lock()
	defer currentMu.Unlock()
	if current != nil {
		return nil, errors.New("already started")
	}
	began := time.Now()
	lib, err := msimeengine.Open(request.Library)
	if err != nil {
		return nil, err
	}
	opened := time.Now()
	paths := msimeengine.Paths{Resources: request.Resources, UserData: request.UserData, Cache: request.Cache}
	paths.Dictionaries, err = lib.PrepareRuntimeFor(paths, request.ContentID, msimeengine.Schemes(msimeengine.SchemeQuanpin))
	if err != nil {
		return nil, err
	}
	prepared := time.Now()
	c := &core{lib: lib, paths: paths}
	if request.Socket != "" {
		listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: "@" + request.Socket, Net: "unix"})
		if err != nil {
			return nil, err
		}
		go c.serve(listener)
	}
	current = c
	return map[string]any{
		"ok":          true,
		"abi":         lib.ABIVersion(),
		"version":     lib.Version(),
		"open_us":     opened.Sub(began).Microseconds(),
		"prepare_us":  prepared.Sub(opened).Microseconds(),
		"go":          runtime.Version(),
		"goos":        runtime.GOOS,
		"goarch":      runtime.GOARCH,
		"pid":         os.Getpid(),
		"socket":      request.Socket,
		"dictionary":  paths.Dictionaries,
		"gomaxprocs":  runtime.GOMAXPROCS(0),
	}, nil
}

// ping is the one engine call a ping costs: a page of the personal dictionary, which opens the user database of the prepared generation. It also reports the Go runtime's own memory so PSS can be attributed.
func (c *core) ping() map[string]any {
	c.mu.Lock()
	c.pings++
	pings := c.pings
	c.mu.Unlock()
	began := time.Now()
	page, err := c.lib.UserDictList(c.paths, 0, 20, 0)
	engineUs := time.Since(began).Microseconds()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	reply := map[string]any{
		"ok":             err == nil,
		"pid":            os.Getpid(),
		"pings":          pings,
		"engine_us":      engineUs,
		"entries":        len(page.Entries),
		"go_sys":         stats.Sys,
		"go_heap_inuse":  stats.HeapInuse,
		"go_stack_inuse": stats.StackInuse,
		"go_num_gc":      stats.NumGC,
		"goroutines":     runtime.NumGoroutine(),
	}
	if err != nil {
		reply["error"] = err.Error()
	}
	return reply
}

type socketRequest struct {
	ID     uint64 `json:"id"`
	Method string `json:"method"`
}

func (c *core) serve(listener *net.UnixListener) {
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		go c.handle(conn)
	}
}

// peerUID reads SO_PEERCRED, the check the design gives :core's socket (design 3.5): only the app's own uid may talk to it.
func peerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}

func (c *core) handle(conn *net.UnixConn) {
	defer conn.Close()
	uid, err := peerUID(conn)
	if err != nil || uid != uint32(os.Getuid()) {
		return
	}
	scanner := bufio.NewScanner(conn)
	writer := bufio.NewWriter(conn)
	encoder := json.NewEncoder(writer)
	for scanner.Scan() {
		var request socketRequest
		var reply map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			reply = map[string]any{"ok": false, "error": err.Error()}
		} else if request.Method == "ping" {
			reply = c.ping()
		} else {
			reply = map[string]any{"ok": false, "error": "unknown method " + request.Method}
		}
		reply["id"] = request.ID
		if err := encoder.Encode(reply); err != nil {
			return
		}
		if err := writer.Flush(); err != nil {
			return
		}
	}
}

func call(raw []byte) (map[string]any, error) {
	var request socketRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	currentMu.Lock()
	c := current
	currentMu.Unlock()
	if c == nil {
		return nil, errors.New("not started")
	}
	if request.Method != "ping" {
		return nil, errors.New("unknown method " + request.Method)
	}
	reply := c.ping()
	reply["id"] = request.ID
	return reply, nil
}
