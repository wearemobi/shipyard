package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/api"
	"github.com/wearemobi/shipyard/internal/core"
)

const (
	defaultServerAddr = "127.0.0.1:8080"
	serverReadHeader  = 5 * time.Second
	serverRead        = 15 * time.Second
	serverWrite       = 30 * time.Second
	serverIdle        = 60 * time.Second
	serverShutdown    = 5 * time.Second
)

func newServerCmd(rt *runtime) *cobra.Command {
	var addr string
	var insecureActor bool

	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the ShipYard HTTP/JSON API server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(addr) == "" {
				return fmt.Errorf("server: empty --addr: %w", core.ErrInvalidInput)
			}
			if rt.store == nil {
				return errors.New("server: workspace store is not initialized")
			}

			apiServer, err := api.New(
				rt.store,
				api.NoAuth{DefaultActor: rt.actor},
				api.WithInsecureActor(insecureActor),
			)
			if err != nil {
				return fmt.Errorf("build api server: %w", err)
			}

			httpServer := &http.Server{
				Addr:              addr,
				Handler:           apiServer.Handler(),
				ReadHeaderTimeout: serverReadHeader,
				ReadTimeout:       serverRead,
				WriteTimeout:      serverWrite,
				IdleTimeout:       serverIdle,
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			errCh := make(chan error, 1)
			go func() {
				errCh <- httpServer.ListenAndServe()
			}()

			select {
			case <-ctx.Done():
				shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdown)
				defer cancel()
				if err := httpServer.Shutdown(shutdownCtx); err != nil {
					return fmt.Errorf("shutdown api server: %w", err)
				}
				if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
					return fmt.Errorf("serve api: %w", err)
				}
				return nil
			case err := <-errCh:
				if errors.Is(err, http.ErrServerClosed) {
					return nil
				}
				if err != nil {
					return fmt.Errorf("serve api: %w", err)
				}
				return nil
			}
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&addr, "addr", defaultServerAddr, "listen address")
	flags.BoolVar(&insecureActor, "insecure-actor", false, "allow X-Shipyard-User header to override the configured actor (insecure; local dev only)")
	return cmd
}
