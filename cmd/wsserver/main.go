package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/sidpo/nba-live/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", "localhost:8080"), "listen address (env ADDR)")
	redisAddr := flag.String("redis", envOr("REDIS_ADDR", store.DefaultRedisAddr), "Redis address (env REDIS_ADDR)")
	static := flag.String("static", "web/dist", "directory with the built dashboard ('' to disable)")
	origins := flag.String("origins", "localhost:*,127.0.0.1:*", "comma-separated allowed WebSocket origin host patterns")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cache, err := store.OpenRedis(ctx, *redisAddr)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer cache.Close()

	hub := NewHub(cache.Snapshots, strings.Split(*origins, ","))

	sub := cache.Subscribe(ctx)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		log.Fatalf("redis subscribe: %v", err)
	}
	go func() {
		for msg := range sub.Channel(redis.WithChannelSize(1000)) {
			hub.Broadcast(json.RawMessage(msg.Payload))
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("GET /ws", hub)
	mux.HandleFunc("GET /api/games", func(w http.ResponseWriter, r *http.Request) {
		games, err := cache.Snapshots(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		if games == nil {
			games = []json.RawMessage{}
		}
		writeJSON(w, games)
	})
	mux.HandleFunc("GET /api/games/{id}", func(w http.ResponseWriter, r *http.Request) {
		g, err := cache.Snapshot(r.Context(), r.PathValue("id"))
		switch {
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case g == nil:
			http.NotFound(w, r)
		default:
			writeJSON(w, g)
		}
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "ok clients=%d\n", hub.Clients())
	})
	if *static != "" {
		mux.Handle("GET /", spa(*static))
	}

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()
	log.Printf("listening on http://%s", *addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func spa(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(dir, filepath.Clean(r.URL.Path))); err != nil {
			if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
				http.Error(w, "dashboard not built: run `npm run build` in web/", http.StatusNotFound)
				return
			}
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
