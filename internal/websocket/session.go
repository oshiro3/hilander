package websocket

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"sync"

	"github.com/gorilla/websocket"
	"hilander/internal/terminal"
)

// ResizeMessage represents a terminal resize message from the client
type ResizeMessage struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// Session manages a WebSocket connection and its associated terminal session
type Session struct {
	conn        *websocket.Conn
	terminal    *terminal.Session
	ctx         context.Context
	cancel      context.CancelFunc
	once        sync.Once
}

// NewSession creates a new WebSocket session
func NewSession(conn *websocket.Conn, termSession *terminal.Session) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{
		conn:     conn,
		terminal: termSession,
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Start begins the bidirectional I/O relay between WebSocket and PTY
func (s *Session) Start() {
	var wg sync.WaitGroup
	wg.Add(2)

	// Goroutine 1: Read from WebSocket and write to PTY (user input)
	go func() {
		defer wg.Done()
		s.readFromClient()
	}()

	// Goroutine 2: Read from PTY and write to WebSocket (shell output)
	go func() {
		defer wg.Done()
		s.writeToClient()
	}()

	// Wait for both goroutines to finish
	wg.Wait()

	// Cleanup
	s.Close()
}

// readFromClient reads messages from the WebSocket and writes to the PTY
func (s *Session) readFromClient() {
	defer s.cancel()

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		messageType, message, err := s.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("[Session %s] WebSocket read error: %v", s.terminal.ID, err)
			}
			return
		}

		// Handle text messages (could be resize commands or regular input)
		if messageType == websocket.TextMessage {
			// Try to parse as resize message
			var resizeMsg ResizeMessage
			if err := json.Unmarshal(message, &resizeMsg); err == nil && resizeMsg.Type == "resize" {
				if err := s.terminal.Resize(resizeMsg.Rows, resizeMsg.Cols); err != nil {
					log.Printf("[Session %s] Failed to resize terminal: %v", s.terminal.ID, err)
				}
				continue
			}
		}

		// Write input to PTY
		if _, err := s.terminal.PTY.Write(message); err != nil {
			log.Printf("[Session %s] Failed to write to PTY: %v", s.terminal.ID, err)
			return
		}
	}
}

// writeToClient reads from the PTY and writes to the WebSocket
func (s *Session) writeToClient() {
	defer s.cancel()

	buf := make([]byte, 4096)
	for {
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		n, err := s.terminal.PTY.Read(buf)
		if err != nil {
			if err != io.EOF {
				log.Printf("[Session %s] Failed to read from PTY: %v", s.terminal.ID, err)
			}
			return
		}

		if n > 0 {
			if err := s.conn.WriteMessage(websocket.TextMessage, buf[:n]); err != nil {
				log.Printf("[Session %s] Failed to write to WebSocket: %v", s.terminal.ID, err)
				return
			}
		}
	}
}

// Close cleans up the session resources
func (s *Session) Close() {
	s.once.Do(func() {
		log.Printf("[Session %s] Cleaning up session", s.terminal.ID)

		// Cancel context
		s.cancel()

		// Close WebSocket connection
		if s.conn != nil {
			s.conn.Close()
		}

		// Close terminal session
		if s.terminal != nil {
			s.terminal.Close()
		}
	})
}
