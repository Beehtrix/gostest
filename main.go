// Command gostest runs a shell command on the host and inside several Linux
// distributions in parallel, then reports where the behaviour differs and why.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/emre-tiryaki/gostest/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	// The first signal cancels the run; a second Ctrl-C or SIGTERM must not
	// wait for the shutdown. SIGHUP stays caught: closing a terminal can
	// send it twice.
	context.AfterFunc(ctx, func() { signal.Reset(os.Interrupt, syscall.SIGTERM) })
	code := cli.New(version).Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
