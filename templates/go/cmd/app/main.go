// Command app is the entry point: load settings once, hand them to Server, run.
//
// main is the one free function CA-06 allow-lists outside internal/utils/ by name — the entry
// point has no constructor to sit on.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"example.com/app/internal/bootstrap"
	"example.com/app/internal/infrastructure"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	settings := infrastructure.NewSettingsFromEnv()
	server := bootstrap.NewServer(settings, bootstrap.NewContainerBuilder(settings))
	if err := server.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
