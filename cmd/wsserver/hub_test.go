package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func startHub(t *testing.T) (*Hub, string) {
	t.Helper()
	snap := func(context.Context) ([]json.RawMessage, error) {
		return []json.RawMessage{json.RawMessage(`{"game_id":"g1","last_event_num":5}`)}, nil
	}
	hub := NewHub(snap, []string{"localhost:*", "127.0.0.1:*"})
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	return hub, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, ctx context.Context, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

type message struct {
	Type  string            `json:"type"`
	Games []json.RawMessage `json:"games"`
	Game  json.RawMessage   `json:"game"`
}

func read(t *testing.T, ctx context.Context, conn *websocket.Conn) message {
	t.Helper()
	_, b, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m message
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func waitClients(t *testing.T, hub *Hub, n int) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); hub.Clients() != n; {
		if time.Now().After(deadline) {
			t.Fatalf("clients: %d, want %d", hub.Clients(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSnapshotThenUpdates(t *testing.T) {
	hub, url := startHub(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	a, b := dial(t, ctx, url), dial(t, ctx, url)
	for _, c := range []*websocket.Conn{a, b} {
		if m := read(t, ctx, c); m.Type != "snapshot" || len(m.Games) != 1 {
			t.Fatalf("first message: %+v", m)
		}
	}
	waitClients(t, hub, 2)

	hub.Broadcast(json.RawMessage(`{"game_id":"g1","last_event_num":6}`))
	for _, c := range []*websocket.Conn{a, b} {
		m := read(t, ctx, c)
		if m.Type != "update" || !strings.Contains(string(m.Game), `"last_event_num":6`) {
			t.Fatalf("update: %+v", m)
		}
	}

	a.Close(websocket.StatusNormalClosure, "")
	waitClients(t, hub, 1)
}

func TestSlowClientDropped(t *testing.T) {
	hub, url := startHub(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	slow, fast := dial(t, ctx, url), dial(t, ctx, url)
	read(t, ctx, fast)
	read(t, ctx, slow)
	waitClients(t, hub, 2)

	done := make(chan int)
	go func() {
		n := 0
		for {
			if _, _, err := fast.Read(ctx); err != nil {
				done <- n
				return
			}
			n++
		}
	}()
	big := json.RawMessage(`{"pad":"` + strings.Repeat("x", 64<<10) + `"}`)
	for i := 0; i < clientBuffer*8 && hub.Clients() == 2; i++ {
		hub.Broadcast(big)
		time.Sleep(100 * time.Microsecond)
	}
	waitClients(t, hub, 1)
	fast.Close(websocket.StatusNormalClosure, "")
	if n := <-done; n == 0 {
		t.Fatal("fast client received nothing")
	}
}

func TestRejectsForeignOrigin(t *testing.T) {
	_, url := startHub(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://evil.example"}},
	})
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("want 403, got err=%v resp=%v", err, resp)
	}
}
