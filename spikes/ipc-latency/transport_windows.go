//go:build windows

package ipc

import (
	"errors"
	"net"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// pipeAddr is the net.Addr of a named pipe.
type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

// pipeListener serves one named pipe path. It always keeps one unconnected instance open so a client never finds the name missing between two Accept calls. Instances are opened with FILE_FLAG_OVERLAPPED; once connected, os.NewFile detects that and registers the handle with the runtime's I/O completion port, so reads, writes and Close behave like a socket's.
type pipeListener struct {
	path string
	name *uint16
	sa   *windows.SecurityAttributes

	mu        sync.Mutex
	pending   windows.Handle
	waiting   windows.Handle
	waitingOv *windows.Overlapped
	closed    bool
}

// Listen creates the named pipe path (for example \\.\pipe\MsimeCorePipe-spike) with a protected DACL that grants GENERIC_ALL to the current user's SID only, rejects remote clients, and fails if another process already owns the name.
func Listen(path string) (net.Listener, error) {
	sid, err := CurrentIdentity()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid + ")")
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	l := &pipeListener{
		path: path,
		name: name,
		sa: &windows.SecurityAttributes{
			Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
			SecurityDescriptor: sd,
		},
	}
	first, err := l.create(true)
	if err != nil {
		return nil, err
	}
	l.pending = first
	return l, nil
}

func (l *pipeListener) create(first bool) (windows.Handle, error) {
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	return windows.CreateNamedPipe(l.name, flags, mode, windows.PIPE_UNLIMITED_INSTANCES, 64<<10, 64<<10, 0, l.sa)
}

func (l *pipeListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, net.ErrClosed
	}
	h := l.pending
	l.pending = 0
	if h == 0 {
		var err error
		if h, err = l.create(false); err != nil {
			l.mu.Unlock()
			return nil, err
		}
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		l.mu.Unlock()
		windows.CloseHandle(h)
		return nil, err
	}
	ov := &windows.Overlapped{HEvent: event}
	l.waiting, l.waitingOv = h, ov
	l.mu.Unlock()

	err = windows.ConnectNamedPipe(h, ov)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		var n uint32
		err = windows.GetOverlappedResult(h, ov, &n, true)
	}
	if errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		err = nil
	}
	windows.CloseHandle(event)

	l.mu.Lock()
	l.waiting, l.waitingOv = 0, nil
	closed := l.closed
	if err == nil && !closed {
		// A failure here leaves pending at 0 and the next Accept creates the instance.
		l.pending, _ = l.create(false)
	}
	l.mu.Unlock()
	if closed {
		windows.CloseHandle(h)
		return nil, net.ErrClosed
	}
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return newPipeConn(h, l.path), nil
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.waiting != 0 {
		windows.CancelIoEx(l.waiting, l.waitingOv)
	}
	if l.pending != 0 {
		windows.CloseHandle(l.pending)
		l.pending = 0
	}
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.path) }

// pipeConn is one connected pipe instance.
type pipeConn struct {
	*os.File
	h    windows.Handle
	addr pipeAddr
}

func newPipeConn(h windows.Handle, path string) *pipeConn {
	return &pipeConn{File: os.NewFile(uintptr(h), path), h: h, addr: pipeAddr(path)}
}

func (c *pipeConn) LocalAddr() net.Addr  { return c.addr }
func (c *pipeConn) RemoteAddr() net.Addr { return c.addr }

// Dial opens the pipe at path with SECURITY_IDENTIFICATION, so the server may identify the client but not act as it. A busy pipe is retried for up to two seconds.
func Dial(path string) (net.Conn, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			return newPipeConn(h, path), nil
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || time.Now().After(deadline) {
			return nil, &os.PathError{Op: "dial", Path: path, Err: err}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// CurrentIdentity is the SID string of the user this process runs as.
func CurrentIdentity() (string, error) {
	tok, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer tok.Close()
	user, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

// PeerIdentity is the SID of the user owning the client process at the other end of a server-side pipe instance. It goes through GetNamedPipeClientProcessId, the process that opened the client end; if that process passed its handle on and exited, the id could be reused before this check runs. ImpersonateNamedPipeClient plus OpenThreadToken would not have that gap, but x/sys/windows does not wrap ImpersonateNamedPipeClient.
func PeerIdentity(c net.Conn) (string, error) {
	pc, ok := c.(*pipeConn)
	if !ok {
		return "", errors.New("ipc: not a named pipe connection")
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(pc.h, &pid); err != nil {
		return "", err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(proc)
	var tok windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok); err != nil {
		return "", err
	}
	defer tok.Close()
	user, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}
