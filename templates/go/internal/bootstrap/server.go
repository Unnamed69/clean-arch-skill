// server.go — Server builds an *http.Server from a Container and runs it.
//
// Boot is two phases (CA-15): ContainerBuilder.Wire() constructs the graph — a plain func that
// touches no socket — and then Container.Start opens every provider. The container is built
// BEFORE the mux exists, so there is no package-level mux and no service locator: handler structs
// get real use cases in their constructors, and Server.buildMux just mounts them.
package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"example.com/app/internal/infrastructure"
)

// Server owns the process lifecycle: wire, start, listen, and on shutdown close in reverse.
type Server struct {
	settings infrastructure.Settings
	builder  *ContainerBuilder
}

// NewServer is the constructor (CA-05): takes settings and the builder, constructs nothing.
func NewServer(settings infrastructure.Settings, builder *ContainerBuilder) *Server {
	return &Server{settings: settings, builder: builder}
}

func (s *Server) buildMux(container *Container) *http.ServeMux {
	mux := http.NewServeMux()
	for _, h := range container.Handlers {
		h.Register(mux)
	}
	return mux
}

// Run wires the container, starts it, serves until ctx is cancelled, then closes the container
// in reverse boot order — the finally-equivalent that exists before anything is open.
func (s *Server) Run(ctx context.Context) error {
	container := s.builder.Wire()
	if err := container.Start(ctx); err != nil {
		return fmt.Errorf("container start: %w", err)
	}
	defer container.Close(ctx)

	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.settings.Port),
		Handler: s.buildMux(container),
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}
