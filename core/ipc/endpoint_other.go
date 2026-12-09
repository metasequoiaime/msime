//go:build !((darwin && !ios) || (linux && !android) || (linux && android))

package ipc

import "context"

func ListenUnix(string) (*Listener, error)              { return nil, ErrUnsupported }
func DialUnix(context.Context, string) (*Client, error) { return nil, ErrUnsupported }
