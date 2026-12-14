package api

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// WSEvent is the unified envelope streamed over WS /api/v1/ws/events.
type WSEvent struct {
	Type string `json:"type"` // snapshot | status | traffic | shields_pulse
	Data any    `json:"data"`
}

type wsClient struct {
	conn   *websocket.Conn
	sendCh chan []byte
	closed bool
	mu     sync.Mutex
}

func (c *wsClient) Send(ev WSEvent) {
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.sendCh <- raw:
	default:
		// Drop slow client frames rather than blocking telemetry broadcast
	}
}

func (c *wsClient) Close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.sendCh)
	}
	c.mu.Unlock()
	_ = c.conn.Close()
}

func (c *wsClient) writeLoop() {
	for msg := range c.sendCh {
		_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			c.Close()
			return
		}
	}
}

func (c *wsClient) readDrainLoop(onExit func()) {
	defer func() {
		c.Close()
		if onExit != nil {
			onExit()
		}
	}()
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

type wsHub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
}

func newWSHub() *wsHub {
	return &wsHub{
		clients: make(map[*wsClient]struct{}),
	}
}

func (h *wsHub) Add(conn *websocket.Conn) *wsClient {
	c := &wsClient{
		conn:   conn,
		sendCh: make(chan []byte, 64),
	}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *wsHub) Remove(c *wsClient) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

func (h *wsHub) Broadcast(ev WSEvent) {
	h.mu.RLock()
	targets := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.Send(ev)
	}
}

func (h *wsHub) CloseAll() {
	h.mu.Lock()
	targets := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		targets = append(targets, c)
	}
	h.clients = make(map[*wsClient]struct{})
	h.mu.Unlock()

	for _, c := range targets {
		c.Close()
	}
}
