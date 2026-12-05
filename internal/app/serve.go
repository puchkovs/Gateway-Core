package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/execution"
	"github.com/puchkovs/gateway-core/internal/telemetry"
)

// Serve returns the operator exit code and a fixed diagnostic, if any.
func Serve(ctx context.Context, c config.Config, logOutput io.Writer) (int, string) {
	if len(c.Keys) == 0 || len(c.Deployments) == 0 || len(c.Aliases) == 0 {
		return 2, "configuration: incomplete_runtime"
	}
	ref := config.SecretRef{Env: "GC_KEY_PEPPER"}
	if c.Secrets.ClientKeyPepper != nil {
		ref = *c.Secrets.ClientKeyPepper
	}
	pepper, err := execution.ResolvePepper(ref)
	if err != nil {
		return 2, "configuration: invalid_client_pepper"
	}
	defer clear(pepper)
	for _, key := range c.Keys {
		if key.PepperVersion != 1 {
			return 2, "configuration: unsupported_pepper_version"
		}
	}
	if err = execution.ValidateCredentials(c); err != nil {
		return 2, "configuration: invalid_provider_credentials"
	}
	logger, closeLogger, err := telemetry.NewAsyncLogger(logOutput, c.Logging.Level)
	if err != nil {
		return 2, "configuration: invalid_logging"
	}
	loggerClosed := false
	defer func() {
		if loggerClosed {
			return
		}
		// Startup failures reach this path without any operator records.
		flush, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
		defer cancel()
		_ = closeLogger(flush)
	}()
	runtime, err := BuildExecution(c, map[int][]byte{1: pepper}, logger)
	if err != nil {
		return 2, "configuration: invalid_runtime"
	}
	defer runtime.CloseIdleConnections()

	public, management := runtime.Server(false), runtime.Server(true)
	var lc net.ListenConfig
	front, err := lc.Listen(ctx, "tcp", public.Addr)
	if err != nil {
		return 1, "runtime: public_bind_failed"
	}
	defer front.Close()
	operator, err := lc.Listen(ctx, "tcp", management.Addr)
	if err != nil {
		return 1, "runtime: management_bind_failed"
	}
	defer operator.Close()

	exited := make(chan error, 2)
	go func() { exited <- public.Serve(front) }()
	go func() { exited <- management.Serve(operator) }()
	healthyExit := true
	select {
	case <-ctx.Done():
	case <-exited:
		healthyExit = false
	}
	// Runtime drain immediately disables admission and readiness. The public
	// and management listeners remain available during bounded drain.
	deadline, cancel := context.WithTimeout(context.Background(), time.Duration(c.Shutdown.TotalMs)*time.Millisecond)
	defer cancel()
	stopErr := runtime.Shutdown(deadline)
	if stopErr != nil && deadline.Err() != nil {
		healthyExit = false
	}
	closed := make(chan error, 2)
	for _, server := range []*http.Server{public, management} {
		go func() { closed <- server.Shutdown(deadline) }()
	}
	for range 2 {
		if <-closed != nil {
			healthyExit = false
		}
	}
	_ = public.Close()
	_ = management.Close()
	_ = closeLogger(deadline)
	loggerClosed = true
	if !healthyExit {
		return 1, "runtime: server_or_shutdown_failed"
	}
	return 0, ""
}
