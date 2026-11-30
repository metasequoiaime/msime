//go:build !linux

package netx

import "net"

func configureTCP(_ *net.Dialer) {}
