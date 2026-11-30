package difftest

import "context"

// Client is one running backend for a caller outside this package that scripts its own calls, such as the P2 corpus driver (core/internal/difftest/p2corpus), which talks to cmd/msime-core-bridge in recorder mode.
type Client struct {
	p *proc
}

// StartClient starts backend b with env in dir.
func StartClient(b Backend, env []string, dir string) (*Client, error) {
	p, err := startProc(b, env, dir)
	if err != nil {
		return nil, err
	}
	return &Client{p: p}, nil
}

// Call sends one call and waits for its envelope; empty params are null.
func (c *Client) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	return c.p.Call(ctx, method, params)
}

// Close ends the backend's input and waits for it to exit, as the replay does, and returns the exit error.
func (c *Client) Close() error { return c.p.Close() }

// Stderr is the tail of what the backend wrote to its standard error.
func (c *Client) Stderr() string { return c.p.stderr.String() }
