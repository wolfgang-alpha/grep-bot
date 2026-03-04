package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"grep-bot/pkg/logger"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for now
	},
}

type WSMessage struct {
	Type    string      `json:"type"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
	Message string      `json:"message,omitempty"`
}

type WSHub struct {
	connections map[string][]*websocket.Conn
	mu          sync.RWMutex
}

func NewWSHub() *WSHub {
	return &WSHub{
		connections: make(map[string][]*websocket.Conn),
	}
}

func (h *WSHub) Register(sessionID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.connections[sessionID]; !exists {
		h.connections[sessionID] = make([]*websocket.Conn, 0)
	}

	h.connections[sessionID] = append(h.connections[sessionID], conn)

	logger.Info().
		Str("session_id", sessionID).
		Int("total_connections", len(h.connections[sessionID])).
		Msg("WebSocket connection registered")
}

func (h *WSHub) Unregister(sessionID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()

	connections, exists := h.connections[sessionID]
	if !exists {
		return
	}

	// Remove connection
	for i, c := range connections {
		if c == conn {
			h.connections[sessionID] = append(connections[:i], connections[i+1:]...)
			break
		}
	}

	// Clean up empty session entries
	if len(h.connections[sessionID]) == 0 {
		delete(h.connections, sessionID)
	}

	conn.Close()

	logger.Info().
		Str("session_id", sessionID).
		Msg("WebSocket connection unregistered")
}

func (h *WSHub) HasConnections(sessionID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	conns, exists := h.connections[sessionID]
	return exists && len(conns) > 0
}

func (h *WSHub) Broadcast(sessionID string, message WSMessage) error {
	h.mu.RLock()
	connections, exists := h.connections[sessionID]
	h.mu.RUnlock()

	if !exists || len(connections) == 0 {
		return nil
	}

	data, err := json.Marshal(message)
	if err != nil {
		return err
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, conn := range connections {
		if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
			logger.Error().
				Err(err).
				Str("session_id", sessionID).
				Msg("Failed to send WebSocket message")
		}
	}

	return nil
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session")
	if sessionID == "" {
		http.Error(w, "session parameter required", http.StatusBadRequest)
		return
	}

	// Verify session exists
	_, err := s.sessionMgr.Get(sessionID)
	if err != nil {
		http.Error(w, "invalid session", http.StatusNotFound)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Error().Err(err).Msg("Failed to upgrade WebSocket connection")
		return
	}

	// Register connection and cancel any pending cleanup
	s.wsHub.Register(sessionID, conn)
	s.cancelCleanupTimer(sessionID)

	// Send welcome message
	s.wsHub.Broadcast(sessionID, WSMessage{
		Type:    "connected",
		Message: "WebSocket connection established",
	})

	// Ping the client every 30s to keep the connection alive
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}()

	// Handle incoming messages; schedule container cleanup when last client disconnects
	go func() {
		defer func() {
			s.wsHub.Unregister(sessionID, conn)
			if !s.wsHub.HasConnections(sessionID) {
				s.scheduleCleanup(sessionID)
			}
		}()

		// Reset read deadline on every pong
		conn.SetPongHandler(func(string) error {
			conn.SetReadDeadline(time.Now().Add(90 * time.Second))
			return nil
		})
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))

		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					logger.Error().Err(err).Msg("WebSocket error")
				}
				break
			}
			// Reset deadline on any incoming message too
			conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		}
	}()
}

// scheduleCleanup removes the session container after a 10s grace period.
// The delay allows page refreshes to reconnect without losing the container.
func (s *Server) scheduleCleanup(sessionID string) {
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()

	if t, ok := s.cleanupTimers[sessionID]; ok {
		t.Stop()
	}

	s.cleanupTimers[sessionID] = time.AfterFunc(60*time.Second, func() {
		s.cleanupSessionContainer(sessionID)
	})

	logger.Info().Str("session_id", sessionID).Msg("Container cleanup scheduled (60s grace period)")
}

// cancelCleanupTimer aborts a pending cleanup when the client reconnects.
func (s *Server) cancelCleanupTimer(sessionID string) {
	s.cleanupMu.Lock()
	defer s.cleanupMu.Unlock()

	if t, ok := s.cleanupTimers[sessionID]; ok {
		t.Stop()
		delete(s.cleanupTimers, sessionID)
		logger.Info().Str("session_id", sessionID).Msg("Container cleanup cancelled (client reconnected)")
	}
}

// cleanupSessionContainer stops and removes the Docker container for a session.
func (s *Server) cleanupSessionContainer(sessionID string) {
	s.cleanupMu.Lock()
	delete(s.cleanupTimers, sessionID)
	s.cleanupMu.Unlock()

	sess, err := s.sessionMgr.Get(sessionID)
	if err != nil {
		return // Session already gone
	}

	if sess.ContainerID != "" {
		if err := s.dockerCli.CleanupContainer(sessionID, sess.ContainerID); err != nil {
			logger.Error().Err(err).Str("session_id", sessionID).Msg("Failed to cleanup container on disconnect")
		} else {
			logger.Info().
				Str("session_id", sessionID).
				Str("container_id", sess.ContainerID).
				Msg("Container removed after session disconnect")
		}
		sess.SetContainerID("")
	}
}

