// Command manifold-demo serves a local web page with parametric models built
// by github.com/Sparsh-N/go-manifold. Move a slider and the Go server rebuilds
// the solid with Manifold, then the page draws it with three.js; any model can
// be downloaded as STL.
//
//	go run ./cmd/manifold-demo
//
// then open http://localhost:8080. The page loads three.js from a CDN.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"time"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	concurrency := flag.Int("concurrency", runtime.GOMAXPROCS(0), "maximum builds running at once")
	buildTime := flag.Duration("build-timeout", 20*time.Second, "maximum time for one build")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	s := newServer(models, max(1, *concurrency), *buildTime, log)
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}
	log.Info("manifold-demo ready", "url", "http://"+ln.Addr().String())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		// Stop accepting connections and give in-flight requests a moment
		// to finish. Serve returns as soon as Shutdown starts, so main waits
		// on shutdownDone below.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Warn("shutdown", "err", err)
		}
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
	<-shutdownDone
	log.Info("stopped")
}
