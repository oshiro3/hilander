package terminal

import (
	"io"
	"os"
	"testing"
	"time"
)

func TestNewSession(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	session, err := NewSession(shell)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}
	defer session.Close()

	if session.ID == "" {
		t.Error("Session ID should not be empty")
	}

	if session.PTY == nil {
		t.Error("PTY should not be nil")
	}

	if session.Cmd == nil {
		t.Error("Cmd should not be nil")
	}

	if session.Created.IsZero() {
		t.Error("Created timestamp should be set")
	}
}

func TestNewSession_InvalidShell(t *testing.T) {
	_, err := NewSession("/nonexistent/shell")
	if err == nil {
		t.Error("Expected error when creating session with invalid shell")
	}
}

func TestSessionReadWrite(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	session, err := NewSession(shell)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}
	defer session.Close()

	// Write a simple command
	command := "echo hello\n"
	n, err := session.PTY.Write([]byte(command))
	if err != nil {
		t.Fatalf("Failed to write to PTY: %v", err)
	}
	if n != len(command) {
		t.Errorf("Expected to write %d bytes, wrote %d", len(command), n)
	}

	// Read output
	buf := make([]byte, 1024)
	session.PTY.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err = session.PTY.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatalf("Failed to read from PTY: %v", err)
	}

	if n == 0 {
		t.Error("Expected to read some output from PTY")
	}

	output := string(buf[:n])
	if output == "" {
		t.Error("Expected non-empty output")
	}
}

func TestSessionResize(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	session, err := NewSession(shell)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}
	defer session.Close()

	// Test resizing
	err = session.Resize(50, 100)
	if err != nil {
		t.Errorf("Failed to resize terminal: %v", err)
	}

	// Test with zero values
	err = session.Resize(0, 0)
	if err != nil {
		t.Errorf("Failed to resize terminal with zero values: %v", err)
	}
}

func TestSessionClose(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	session, err := NewSession(shell)
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	// Close the session
	err = session.Close()
	if err != nil {
		t.Errorf("Failed to close session: %v", err)
	}

	// Verify PTY is closed by attempting to write
	_, err = session.PTY.Write([]byte("test\n"))
	if err == nil {
		t.Error("Expected error writing to closed PTY")
	}
}

func TestMultipleSessions(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	// Create multiple sessions
	sessions := make([]*Session, 3)
	for i := 0; i < 3; i++ {
		session, err := NewSession(shell)
		if err != nil {
			t.Fatalf("Failed to create session %d: %v", i, err)
		}
		sessions[i] = session
	}

	// Verify each session has unique ID
	ids := make(map[string]bool)
	for _, session := range sessions {
		if ids[session.ID] {
			t.Errorf("Duplicate session ID: %s", session.ID)
		}
		ids[session.ID] = true
	}

	// Close all sessions
	for _, session := range sessions {
		session.Close()
	}
}
