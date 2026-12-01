// Package httpserver gerencia o ciclo de vida HTTP dos serviços Go.
package httpserver

import (
	"context"
	"errors"
	"net/http"
	"time"
)

func Run(ctx context.Context, server *http.Server) error {
	if server.ReadHeaderTimeout == 0 {
		server.ReadHeaderTimeout = 10 * time.Second
	}

	done := make(chan struct{})

	stopped := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := server.Shutdown(shutdown)

			if err != nil {
				_ = server.Close()
			}

			stopped <- err
		case <-done:
			stopped <- nil
		}
	}()

	err := server.ListenAndServe()
	close(done)
	shutdownErr := <-stopped

	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return shutdownErr
}
