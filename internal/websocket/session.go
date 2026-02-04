package websocket

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"sync"
	"time"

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

	// Set up a ticker to periodically check context
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		// Check context before each read
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		// Set read deadline to make ReadMessage interruptible
		s.conn.SetReadDeadline(time.Now().Add(1 * time.Second))

		messageType, message, err := s.conn.ReadMessage()
		if err != nil {
			// Check if it's a timeout error
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				// Timeout is expected - check context and continue
				if s.ctx.Err() != nil {
					return
				}
				continue
			}

			// Real error - log and exit
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("[Session %s] WebSocket read error: %v", s.terminal.ID, err)
			}
			return
		}

		// Clear deadline after successful read
		s.conn.SetReadDeadline(time.Time{})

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
		// Check context before each read
		select {
		case <-s.ctx.Done():
			return
		default:
		}

		// Set read deadline on PTY to make it interruptible
		// Use shorter deadline for more responsive cancellation
		s.terminal.PTY.SetReadDeadline(time.Now().Add(500 * time.Millisecond))

		n, err := s.terminal.PTY.Read(buf)
		if err != nil {
			// Check if it's a timeout error
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				// Timeout is expected - check context and continue
				if s.ctx.Err() != nil {
					return
				}
				continue
			}

			// Real error - log and exit
			if err != io.EOF {
				log.Printf("[Session %s] Failed to read from PTY: %v", s.terminal.ID, err)
			}
			return
		}

		// Clear deadline after successful read
		s.terminal.PTY.SetReadDeadline(time.Time{})

		if n > 0 {
			// Set write deadline for WebSocket
			s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))

			if err := s.conn.WriteMessage(websocket.TextMessage, buf[:n]); err != nil {
				log.Printf("[Session %s] Failed to write to WebSocket: %v", s.terminal.ID, err)
				return
			}

			// Clear write deadline
			s.conn.SetWriteDeadline(time.Time{})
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
