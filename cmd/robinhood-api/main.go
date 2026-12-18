// Command robinhood-api serves the Robinhood Gold Card credit API over HTTP.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rajkumaar23/robinhood-gold-card-api/internal/config"
	"github.com/rajkumaar23/robinhood-gold-card-api/internal/robinhood"
	"github.com/rajkumaar23/robinhood-gold-card-api/internal/server"

	_ "time/tzdata" // embed timezone database for scratch containers
)

func main() {
	cfg := config.Load()

	// Explicit timeouts bound every phase of every request so a slow or
	// abusive client can never pin a connection indefinitely.
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.New(robinhood.NewClient(), cfg.CORS).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
		}
	}()

	log.Printf("robinhood-api listening on :%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Print("robinhood-api stopped")
}
