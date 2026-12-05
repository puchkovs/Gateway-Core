package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/puchkovs/gateway-core/internal/cli"
)

func main() {
	// A closed log pipe is an I/O failure, not a process shutdown signal.
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.RunContext(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
