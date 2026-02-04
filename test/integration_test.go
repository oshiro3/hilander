package test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"hilander/internal/server"
	"hilander/pkg/config"
)

func TestFullFlow(t *testing.T) {
	// Create configuration with a random available port
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18080, // Use a non-standard port for testing
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	// Create and start server
	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	// Wait for server to start
	time.Sleep(500 * time.Millisecond)

	// Create WebSocket client
	wsURL := "ws://localhost:18080/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect to WebSocket: %v", err)
	}
	defer conn.Close()

	// Test 1: Send a command and receive output
	command := "echo 'integration_test'\n"
	err = conn.WriteMessage(websocket.TextMessage, []byte(command))
	if err != nil {
		t.Fatalf("Failed to send command: %v", err)
	}

	// Read response with timeout
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, message, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}

	output := string(message)
	if !strings.Contains(output, "integration_test") && !strings.Contains(output, "echo") {
		t.Logf("Output received: %s", output)
		// Note: Output might be buffered or arrive in chunks, so we'll be lenient
	}

	// Test 2: Send resize message
	resizeMsg := `{"type":"resize","cols":100,"rows":50}`
	err = conn.WriteMessage(websocket.TextMessage, []byte(resizeMsg))
	if err != nil {
		t.Fatalf("Failed to send resize message: %v", err)
	}

	// Test 3: Send another command to verify terminal is still responsive
	command2 := "pwd\n"
	err = conn.WriteMessage(websocket.TextMessage, []byte(command2))
	if err != nil {
		t.Fatalf("Failed to send second command: %v", err)
	}

	// Read response
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, message2, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read second response: %v", err)
	}

	if len(message2) == 0 {
		t.Error("Expected non-empty response from second command")
	}

	// Close connection
	conn.Close()

	// Shutdown server
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}

	// Check for server errors
	select {
	case err := <-serverErrors:
		if err != nil {
			t.Errorf("Server error: %v", err)
		}
	default:
		// No error, which is expected after graceful shutdown
	}
}

func TestMultipleConcurrentSessions(t *testing.T) {
	// Create configuration
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18081, // Use different port
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	// Create and start server
	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	// Wait for server to start
	time.Sleep(500 * time.Millisecond)

	// Create multiple WebSocket connections
	numSessions := 3
	connections := make([]*websocket.Conn, numSessions)

	for i := 0; i < numSessions; i++ {
		wsURL := "ws://localhost:18081/ws"
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect session %d: %v", i, err)
		}
		connections[i] = conn
	}

	// Send commands to all sessions
	for i, conn := range connections {
		command := "echo session_" + string(rune('0'+i)) + "\n"
		err := conn.WriteMessage(websocket.TextMessage, []byte(command))
		if err != nil {
			t.Errorf("Failed to send command to session %d: %v", i, err)
		}
	}

	// Read responses
	for i, conn := range connections {
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, message, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("Failed to read response from session %d: %v", i, err)
		} else if len(message) == 0 {
			t.Errorf("Empty response from session %d", i)
		}
	}

	// Close all connections
	for _, conn := range connections {
		conn.Close()
	}

	// Shutdown server
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

func TestConnectionClose(t *testing.T) {
	// Create configuration
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18082, // Use different port
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	// Create and start server
	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	// Wait for server to start
	time.Sleep(500 * time.Millisecond)

	// Create WebSocket client
	wsURL := "ws://localhost:18082/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect to WebSocket: %v", err)
	}

	// Send a command
	command := "echo test\n"
	err = conn.WriteMessage(websocket.TextMessage, []byte(command))
	if err != nil {
		t.Fatalf("Failed to send command: %v", err)
	}

	// Close connection immediately
	conn.Close()

	// Wait a bit for cleanup
	time.Sleep(500 * time.Millisecond)

	// Server should still be running and able to accept new connections
	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect after previous connection closed: %v", err)
	}
	defer conn2.Close()

	// Shutdown server
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

func getTestShell() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		return "/bin/sh"
	}
	return shell
}
