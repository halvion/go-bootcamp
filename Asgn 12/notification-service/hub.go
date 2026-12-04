package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.uber.org/zap"
)

const (
	pongWait   = 60 * time.Second
	pingPeriod = 50 * time.Second
	writeWait  = 10 * time.Second
)

var (
	upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	activeConns = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ws_active_connections",
		Help: "open notification websockets",
	})
)

type client struct {
	userID string
	send   chan []byte
}

type notifHub struct {
	mu      sync.RWMutex
	clients map[string]map[*client]struct{}
}

func newHub() *notifHub {
	return &notifHub{clients: map[string]map[*client]struct{}{}}
}

func (h *notifHub) add(cl *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[cl.userID] == nil {
		h.clients[cl.userID] = map[*client]struct{}{}
	}
	h.clients[cl.userID][cl] = struct{}{}
	activeConns.Inc()
}

func (h *notifHub) remove(cl *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients[cl.userID], cl)
	if len(h.clients[cl.userID]) == 0 {
		delete(h.clients, cl.userID)
	}
	close(cl.send)
	activeConns.Dec()
}

func (h *notifHub) push(userID string, v any) int {
	msg, err := json.Marshal(v)
	if err != nil {
		return 0
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	sent := 0
	for cl := range h.clients[userID] {
		select {
		case cl.send <- msg:
			sent++
		default:
			log.Warn("websocket buffer full, dropping", zap.String("user_id", userID))
		}
	}
	return sent
}

func wsHandler(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	cl := &client{userID: c.GetString("userID"), send: make(chan []byte, 32)}
	hub.add(cl)
	go writeLoop(conn, cl)

	conn.SetReadLimit(512)
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(pongWait)) })
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
	hub.remove(cl)
}

func writeLoop(conn *websocket.Conn, cl *client) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		conn.Close()
	}()

	for {
		select {
		case msg, ok := <-cl.send:
			conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
