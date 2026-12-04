package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	clientBuffer = 256
	writeTimeout = 10 * time.Second
	pingInterval = 30 * time.Second
)

type SnapshotFunc func(ctx context.Context) ([]json.RawMessage, error)

type Hub struct {
	snapshots SnapshotFunc
	origins   []string

	mu      sync.Mutex
	clients map[*client]struct{}
}

type client struct {
	send chan []byte

	kick     chan struct{}
	kickOnce sync.Once
}

func NewHub(snapshots SnapshotFunc, origins []string) *Hub {
	return &Hub{snapshots: snapshots, origins: origins, clients: map[*client]struct{}{}}
}

func (h *Hub) Broadcast(game json.RawMessage) {
	msg := make([]byte, 0, len(game)+32)
	msg = append(msg, `{"type":"update","game":`...)
	msg = append(msg, game...)
	msg = append(msg, '}')

	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			c.kickOnce.Do(func() { close(c.kick) })
			delete(h.clients, c)
		}
	}
}

func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  h.origins,
		CompressionMode: websocket.CompressionContextTakeover,
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	c := &client{send: make(chan []byte, clientBuffer), kick: make(chan struct{})}

	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()

	ctx := conn.CloseRead(r.Context())

	games, err := h.snapshots(ctx)
	if err != nil {
		log.Printf("ws: snapshot: %v", err)
		conn.Close(websocket.StatusInternalError, "snapshot unavailable")
		return
	}
	if games == nil {
		games = []json.RawMessage{}
	}
	snap, _ := json.Marshal(struct {
		Type  string            `json:"type"`
		Games []json.RawMessage `json:"games"`
	}{"snapshot", games})
	if err := write(ctx, conn, snap); err != nil {
		return
	}

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
			conn.Close(websocket.StatusTryAgainLater, "client too slow")
			return
		case msg := <-c.send:
			if err := write(ctx, conn, msg); err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func write(ctx context.Context, conn *websocket.Conn, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, msg)
}
