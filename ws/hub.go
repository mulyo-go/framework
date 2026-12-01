package ws

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Client represents a connected WebSocket user/room session.
type Client struct {
	UserID int64
	Room   string
	Conn   *websocket.Conn
	Send   chan []byte
}

// Hub manages active WebSocket connections by user ID and room.
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]bool
	byUser  map[int64]map[*Client]bool
	byRoom  map[string]map[*Client]bool

	register   chan *Client
	unregister chan *Client
	stop       chan struct{}
	stopOnce   sync.Once
}

// NewHub creates a new WebSocket Hub.
func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		byUser:     make(map[int64]map[*Client]bool),
		byRoom:     make(map[string]map[*Client]bool),
		register:   make(chan *Client, 64),
		unregister: make(chan *Client, 64),
		stop:       make(chan struct{}),
	}
}

// Run starts the Hub event loop until ctx is canceled or Close() is called.
func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			h.shutdownAll()
			return
		case <-h.stop:
			h.shutdownAll()
			return
		case c := <-h.register:
			h.addClient(c)
		case c := <-h.unregister:
			h.removeClient(c)
		}
	}
}

// Close stops the Hub event loop.
func (h *Hub) Close() {
	h.stopOnce.Do(func() {
		close(h.stop)
	})
}

func (h *Hub) Register(c *Client) {
	if c == nil {
		return
	}
	if c.Send == nil {
		c.Send = make(chan []byte, 64)
	}
	select {
	case h.register <- c:
	case <-h.stop:
	}
}

func (h *Hub) Unregister(c *Client) {
	if c == nil {
		return
	}
	select {
	case h.unregister <- c:
	case <-h.stop:
	}
}

func (h *Hub) addClient(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = true
	if c.UserID > 0 {
		if h.byUser[c.UserID] == nil {
			h.byUser[c.UserID] = make(map[*Client]bool)
		}
		h.byUser[c.UserID][c] = true
	}
	if c.Room != "" {
		if h.byRoom[c.Room] == nil {
			h.byRoom[c.Room] = make(map[*Client]bool)
		}
		h.byRoom[c.Room][c] = true
	}
}

func (h *Hub) removeClient(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.clients[c] {
		return
	}
	delete(h.clients, c)
	if c.UserID > 0 && h.byUser[c.UserID] != nil {
		delete(h.byUser[c.UserID], c)
		if len(h.byUser[c.UserID]) == 0 {
			delete(h.byUser, c.UserID)
		}
	}
	if c.Room != "" && h.byRoom[c.Room] != nil {
		delete(h.byRoom[c.Room], c)
		if len(h.byRoom[c.Room]) == 0 {
			delete(h.byRoom, c.Room)
		}
	}
	close(c.Send)
}

func (h *Hub) shutdownAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		close(c.Send)
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}
	h.clients = make(map[*Client]bool)
	h.byUser = make(map[int64]map[*Client]bool)
	h.byRoom = make(map[string]map[*Client]bool)
}

// SendToUser sends a JSON-encoded payload to all active connections for userID.
func (h *Hub) SendToUser(userID int64, payload interface{}) int {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.byUser[userID]))
	for c := range h.byUser[userID] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	sent := 0
	for _, c := range targets {
		select {
		case c.Send <- raw:
			sent++
		default:
		}
	}
	return sent
}

// BroadcastToRoom sends a JSON-encoded payload to all clients in a room.
func (h *Hub) BroadcastToRoom(room string, payload interface{}) int {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.byRoom[room]))
	for c := range h.byRoom[room] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	sent := 0
	for _, c := range targets {
		select {
		case c.Send <- raw:
			sent++
		default:
		}
	}
	return sent
}

// BroadcastAll sends a JSON-encoded payload to all connected clients.
func (h *Hub) BroadcastAll(payload interface{}) int {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	sent := 0
	for _, c := range targets {
		select {
		case c.Send <- raw:
			sent++
		default:
		}
	}
	return sent
}

// Count returns the number of active connected clients.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// WritePump writes queued messages from c.Send to the underlying WebSocket connection.
func WritePump(c *Client) {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}()
	for {
		select {
		case msg, ok := <-c.Send:
			if c.Conn == nil {
				return
			}
			_ = c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			if c.Conn == nil {
				return
			}
			_ = c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
