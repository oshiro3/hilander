package websocket

import (
	"context"
	"encoding/json"
	"io"
	"log"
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
	wg.Add(3)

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

	// Goroutine 3: Monitor shell process exit
	go func() {
		defer wg.Done()
		s.monitorShellExit()
	}()

	// Wait for any goroutine to finish (which triggers others via context)
	wg.Wait()

	// Cleanup
	s.Close()
}

// readFromClient reads messages from the WebSocket and writes to the PTY
func (s *Session) readFromClient() {
	defer s.cancel()

	// Create a channel for WebSocket reads
	readChan := make(chan wsReadResult)

	// Start goroutine to read from WebSocket
	go func() {
		for {
			messageType, message, err := s.conn.ReadMessage()
			select {
			case readChan <- wsReadResult{messageType: messageType, message: message, err: err}:
			case <-s.ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			// Periodic context check
			continue
		case result := <-readChan:
			if result.err != nil {
				// Any read error - log and exit
				if websocket.IsUnexpectedCloseError(result.err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					log.Printf("[Session %s] WebSocket read error: %v", s.terminal.ID, result.err)
				}
				return
			}

			// Handle text messages (could be resize commands or regular input)
			if result.messageType == websocket.TextMessage {
				// Try to parse as resize message
				var resizeMsg ResizeMessage
				if err := json.Unmarshal(result.message, &resizeMsg); err == nil && resizeMsg.Type == "resize" {
					if err := s.terminal.Resize(resizeMsg.Rows, resizeMsg.Cols); err != nil {
						log.Printf("[Session %s] Failed to resize terminal: %v", s.terminal.ID, err)
					}
					continue
				}
			}

			// Write input to PTY
			if _, err := s.terminal.PTY.Write(result.message); err != nil {
				log.Printf("[Session %s] Failed to write to PTY: %v", s.terminal.ID, err)
				return
			}
		}
	}
}

// wsReadResult holds the result of a WebSocket read operation
type wsReadResult struct {
	messageType int
	message     []byte
	err         error
}

// writeToClient reads from the PTY and writes to the WebSocket
func (s *Session) writeToClient() {
	defer s.cancel()

	buf := make([]byte, 4096)

	// Create a channel for PTY reads
	readChan := make(chan readResult)

	// Start goroutine to read from PTY
	go func() {
		for {
			n, err := s.terminal.PTY.Read(buf)
			select {
			case readChan <- readResult{n: n, err: err, data: append([]byte(nil), buf[:n]...)}:
			case <-s.ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			// Periodic context check
			continue
		case result := <-readChan:
			if result.err != nil {
				// If EOF, the shell may have exited - give monitorShellExit time to handle it
				if result.err == io.EOF {
					// Wait a bit to let monitorShellExit send its message first
					time.Sleep(200 * time.Millisecond)
				} else {
					log.Printf("[Session %s] Failed to read from PTY: %v", s.terminal.ID, result.err)
				}
				return
			}

			if result.n > 0 {
				// Set write deadline for WebSocket
				s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))

				if err := s.conn.WriteMessage(websocket.TextMessage, result.data[:result.n]); err != nil {
					log.Printf("[Session %s] Failed to write to WebSocket: %v", s.terminal.ID, err)
					return
				}

				// Clear write deadline
				s.conn.SetWriteDeadline(time.Time{})
			}
		}
	}
}

// readResult holds the result of a PTY read operation
type readResult struct {
	n    int
	err  error
	data []byte
}

// monitorShellExit waits for the shell process to exit and notifies client
func (s *Session) monitorShellExit() {
	select {
	case <-s.terminal.ExitChan:
		// Shell process exited normally
		log.Printf("[Session %s] Shell exited, notifying client", s.terminal.ID)

		// Send shell exit message to client with a deadline
		exitMsg := map[string]string{
			"type":    "shell_exited",
			"message": "Shell process has exited",
		}

		if data, err := json.Marshal(exitMsg); err == nil {
			// Set write deadline to ensure message gets sent
			s.conn.SetWriteDeadline(time.Now().Add(1 * time.Second))
			if err := s.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				log.Printf("[Session %s] Failed to send shell exit message: %v", s.terminal.ID, err)
			} else {
				log.Printf("[Session %s] Shell exit message sent", s.terminal.ID)
			}
			s.conn.SetWriteDeadline(time.Time{})
		}

		// Small delay to ensure message is delivered before closing
		time.Sleep(100 * time.Millisecond)

		// Cancel context to stop other goroutines
		s.cancel()
	case <-s.ctx.Done():
		// Session being closed - exit without notification
		return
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
