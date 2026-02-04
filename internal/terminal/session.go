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
	ID      string
	PTY     *os.File
	Cmd     *exec.Cmd
	Created time.Time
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
		ID:      uuid.New().String(),
		PTY:     ptmx,
		Cmd:     cmd,
		Created: time.Now(),
	}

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

// Close cleans up the session by closing the PTY and killing the shell process
func (s *Session) Close() error {
	log.Printf("[Session %s] Closing session", s.ID)

	// Close the PTY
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

	log.Printf("[Session %s] Session closed", s.ID)
	return nil
}
