// Long-Lewis Ops: one place to see the network, security and the service desk.
//
// It runs beside the current dashboard and reads from it. It never writes to
// the current dashboard, to SentinelOne, or to Jira.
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
	_ "time/tzdata" // the image is empty, so the time zones travel in the binary
)

func main() {
	// The image has no shell or curl, so the health check is this program.
	if len(os.Args) > 1 && os.Args[1] == "health" {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1" + loadConfig().Listen + "/health")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	cfg := loadConfig()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	eng := newEngine(cfg.EngineURL, cfg.Timezone)
	s1 := newS1Reader(cfg, eng.changed)
	builder := newBuilder(cfg, eng, s1)
	hub := newHub()
	hub.publish(builder.build(time.Now()))

	eng.run(ctx)
	s1.run(ctx)
	go buildLoop(ctx, eng, builder, hub)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           (&Server{hub, builder, s1}).handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       nil,
	}
	go func() {
		<-ctx.Done()
		// Live streams never finish by themselves, so give them a moment and
		// then close.
		closing, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if srv.Shutdown(closing) != nil {
			_ = srv.Close()
		}
	}()
	log.Printf("ops %s listening on %s, reading %s", cfg.Version, cfg.Listen, cfg.EngineURL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// buildLoop rebuilds the state when something new arrives, at most every two
// seconds, and every 20 seconds regardless: "stale" and "due soon" happen by
// the clock, with no new data to announce them.
func buildLoop(ctx context.Context, eng *Engine, b *Builder, hub *Hub) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-eng.dirty:
		case <-tick.C:
		}
		hub.publish(b.build(time.Now()))
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
