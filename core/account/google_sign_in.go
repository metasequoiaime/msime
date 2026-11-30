package account

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/net/netutil"
)

type googleSignIn struct{ cancel context.CancelFunc }

func (s *Session) SignInGoogleWithBrowser(ctx context.Context, openBrowser func(string) error) (User, error) {
	return s.signInGoogleWithTimeout(ctx, openBrowser, GoogleSignInTimeout)
}

func (s *Session) signInGoogleWithTimeout(parent context.Context, openBrowser func(string) error, timeout time.Duration) (User, error) {
	ctx, cancel := context.WithCancel(parent)
	flight := &googleSignIn{cancel: cancel}
	s.googleMu.Lock()
	previous := s.google
	s.google = flight
	s.googleMu.Unlock()
	if previous != nil {
		previous.cancel()
	}
	defer func() {
		s.googleMu.Lock()
		if s.google == flight {
			s.google = nil
		}
		s.googleMu.Unlock()
		cancel()
	}()
	user, err := s.runGoogleSignIn(ctx, openBrowser, timeout)
	if err != nil && ctx.Err() != nil {
		return User{}, Cancelled
	}
	return user, err
}

func (s *Session) CancelGoogleSignIn() {
	s.googleMu.Lock()
	flight := s.google
	s.googleMu.Unlock()
	if flight != nil {
		flight.cancel()
	}
}

func (s *Session) runGoogleSignIn(ctx context.Context, openBrowser func(string) error, timeout time.Duration) (User, error) {
	requested := time.Now()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return User{}, Unavailable
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	target := "http://127.0.0.1:" + strconv.Itoa(port) + "/callback"
	challenge, err := s.GoogleLoopbackChallenge(ctx, target)
	if err != nil {
		return User{}, err
	}
	state, err := googleAuthorizationState(*challenge.AuthorizationURL, target)
	if err != nil {
		return User{}, err
	}
	window, err := googleCallbackWindow(challenge.ExpiresIn, timeout)
	if err != nil {
		return User{}, err
	}
	code, err := receiveGoogleCallback(ctx, listener, state, requested.Add(window), func() error { return openBrowser(*challenge.AuthorizationURL) })
	if err != nil {
		return User{}, err
	}
	if ctx.Err() != nil {
		return User{}, Cancelled
	}
	return s.SignInGoogle(ctx, challenge.ChallengeID, code)
}

// HTTP 解析交给标准库；连接包装只限定原始读入字节数，避免 Server 的 bufio 余量扩大 8 KiB 合同。
type googleReadBudgetListener struct{ net.Listener }

func (listener googleReadBudgetListener) Accept() (net.Conn, error) {
	connection, err := listener.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &googleReadBudgetConn{Conn: connection, reader: io.LimitReader(connection, googleCallbackMaxBytes)}, nil
}

type googleReadBudgetConn struct {
	net.Conn
	reader io.Reader
}

func (connection *googleReadBudgetConn) Read(data []byte) (int, error) {
	return connection.reader.Read(data)
}

func receiveGoogleCallback(parent context.Context, listener net.Listener, state string, deadline time.Time, openBrowser func() error) (string, error) {
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	if ctx.Err() != nil {
		return "", Cancelled
	}
	outcomes := make(chan googleCallback, 1)
	var connections sync.WaitGroup
	server := &http.Server{
		ReadHeaderTimeout:   googleCallbackIOTimeout,
		WriteTimeout:        googleCallbackIOTimeout,
		MaxHeaderBytes:      googleCallbackMaxBytes,
		MaxHeaderValueCount: googleCallbackMaxBytes,
		BaseContext:         func(net.Listener) context.Context { return ctx },
		ConnState: func(_ net.Conn, state http.ConnState) {
			switch state {
			case http.StateNew:
				connections.Add(1)
			case http.StateClosed, http.StateHijacked:
				connections.Done()
			}
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			outcome := googleCallbackRequest(request, state)
			status, body := googleCallbackPage(outcome)
			header := w.Header()
			header["Date"] = nil
			header.Set("Content-Type", "text/html; charset=utf-8")
			header.Set("Content-Length", strconv.Itoa(len(body)))
			header.Set("Cache-Control", "no-store")
			header.Set("Referrer-Policy", "no-referrer")
			header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			header.Set("X-Content-Type-Options", "nosniff")
			header.Set("Connection", "close")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
			// 页面只负责告知用户，连接已断开也不撤销已经收到的授权码。
			_ = http.NewResponseController(w).Flush()
			if outcome.code != "" || outcome.err != nil {
				select {
				case outcomes <- outcome:
				default:
				}
			}
		}),
	}
	// 原监听一次只处理一个连接；复用成熟限流监听器，连接关闭才释放名额。
	limited := netutil.LimitListener(googleReadBudgetListener{listener}, 1)
	served := make(chan struct{})
	go func() { _ = server.Serve(limited); close(served) }()
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = server.Close(); close(closed) })
	defer func() {
		if stop() {
			_ = server.Close()
		} else {
			<-closed
		}
		<-served
		connections.Wait()
	}()
	if ctx.Err() != nil {
		return "", Cancelled
	}
	if err := openBrowser(); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", Cancelled
	case <-served:
		if ctx.Err() != nil {
			return "", Cancelled
		}
		return "", Unavailable
	case outcome := <-outcomes:
		if ctx.Err() != nil {
			return "", Cancelled
		}
		return outcome.code, outcome.err
	}
}
