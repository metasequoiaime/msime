// Command ipc-server is the spike's core-ipc/v1 echo server. It prints "ready" once it is listening and exits on SIGINT or SIGTERM.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	ipc "msime-spike/ipc"
)

func main() {
	endpoint := flag.String("endpoint", "", `Unix socket path, or a pipe path such as \\.\pipe\MsimeCorePipe-spike on Windows`)
	allow := flag.String("allow", "", "peer identity to serve (decimal uid or SID); defaults to this process's")
	flag.Parse()
	if *endpoint == "" {
		log.Fatal("ipc-server: -endpoint is required")
	}
	allowed := *allow
	if allowed == "" {
		id, err := ipc.CurrentIdentity()
		if err != nil {
			log.Fatal(err)
		}
		allowed = id
	}
	l, err := ipc.Listen(*endpoint)
	if err != nil {
		log.Fatal(err)
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		l.Close()
	}()
	fmt.Println("ready")
	s := &ipc.Server{Allowed: allowed}
	if err := s.Serve(l); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "ipc-server: stopped, %d connections rejected\n", s.Rejected())
}
