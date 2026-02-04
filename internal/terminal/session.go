package terminal

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"

	"github.com/creack/pty"
	"github.com/google/uuid"
)

// Session represents a terminal session with a PTY and shell process
type Session struct {
	ID       string
	PTY      *os.File
	Cmd      *exec.Cmd
	Created  time.Time
	ExitChan chan struct{} // Signals when shell process exits
}

// NewSession creates a new terminal session with the specified shell
func NewSession(shellPath string) (*Session, error) {
	// Create command for the shell with login flag
	// -l flag makes it a login shell, which sources profile files like ~/.bash_profile, ~/.zshrc, etc.
	cmd := exec.Command(shellPath, "-l")
	cmd.Env = os.Environ()

	// Start the command with a PTY
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to start PTY: %w", err)
	}

	// Set initial terminal size
	if err := pty.Setsize(ptmx, &pty.Winsize{
		Rows: 24,
		Cols: 80,
	}); err != nil {
		ptmx.Close()
		return nil, fmt.Errorf("failed to set PTY size: %w", err)
	}

	session := &Session{
		ID:       uuid.New().String(),
		PTY:      ptmx,
		Cmd:      cmd,
		Created:  time.Now(),
		ExitChan: make(chan struct{}),
	}

	// Monitor process exit in background
	go session.monitorProcess()

	log.Printf("[Session %s] Created with shell: %s", session.ID, shellPath)

	return session, nil
}

// Resize changes the terminal window size
func (s *Session) Resize(rows, cols uint16) error {
	return pty.Setsize(s.PTY, &pty.Winsize{
		Rows: rows,
		Cols: cols,
	})
}

// monitorProcess waits for the shell process to exit and signals via ExitChan
func (s *Session) monitorProcess() {
	if s.Cmd == nil || s.Cmd.Process == nil {
		return
	}

	// Wait for process to exit
	err := s.Cmd.Wait()
	if err != nil {
		log.Printf("[Session %s] Shell process exited with error: %v", s.ID, err)
	} else {
		log.Printf("[Session %s] Shell process exited normally", s.ID)
	}

	// Signal that process has exited
	close(s.ExitChan)
}

// Close cleans up the session by closing the PTY and killing the shell process
func (s *Session) Close() error {
	log.Printf("[Session %s] Closing session", s.ID)

	// Close the PTY first to unblock any reads
	if s.PTY != nil {
		if err := s.PTY.Close(); err != nil {
			log.Printf("[Session %s] Error closing PTY: %v", s.ID, err)
		}
	}

	// Kill the process if it's still running
	if s.Cmd != nil && s.Cmd.Process != nil {
		if err := s.Cmd.Process.Kill(); err != nil {
			log.Printf("[Session %s] Error killing process: %v", s.ID, err)
		}
	}

	// Wait for monitorProcess goroutine to complete with timeout
	select {
	case <-s.ExitChan:
		// Process exited cleanly
	case <-time.After(500 * time.Millisecond):
		// Timeout waiting for process exit
		log.Printf("[Session %s] Timeout waiting for process exit", s.ID)
	}

	log.Printf("[Session %s] Session closed", s.ID)
	return nil
}
