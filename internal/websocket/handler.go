package websocket

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	"hilander/internal/terminal"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// Allow all origins for development
		// In production, you should validate the origin
		return true
	},
}

// Handler handles WebSocket connections for terminal sessions
type Handler struct {
	shellPath string
}

// NewHandler creates a new WebSocket handler
func NewHandler(shellPath string) *Handler {
	return &Handler{
		shellPath: shellPath,
	}
}

// HandleWebSocket upgrades HTTP connection to WebSocket and starts a terminal session
func (h *Handler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Failed to upgrade connection: %v", err)
		return
	}

	// Create a new terminal session
	termSession, err := terminal.NewSession(h.shellPath)
	if err != nil {
		log.Printf("Failed to create terminal session: %v", err)
		conn.Close()
		return
	}

	// Create WebSocket session and start I/O relay
	session := NewSession(conn, termSession)
	session.Start()
}
