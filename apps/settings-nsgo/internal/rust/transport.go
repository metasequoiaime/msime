package rust

import "context"

// Transport carries one msime_client_call: a method name and its JSON params in, the envelope bytes out. Implementations must be safe for concurrent use; the client issues calls from many goroutines at once, and the event pump keeps one long poll outstanding at all times.
//
// params is nil when the call has no params, which the contract treats as JSON null.
type Transport interface {
	Call(ctx context.Context, method string, params []byte) ([]byte, error)
	Close() error
}

// initializer is implemented by transports whose host library needs msime_settings_host_init before the first dispatch call (the desktop purego transport).
type initializer interface {
	Init(ctx context.Context, params []byte) ([]byte, error)
}
