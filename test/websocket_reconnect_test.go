package test

import (
	"context"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"hilander/internal/server"
	"hilander/pkg/config"
)

// TestWebSocketReconnection tests that the client can handle connection drops
// Note: This tests the server's ability to handle reconnections.
// The actual client-side reconnection logic is in JavaScript.
func TestWebSocketReconnection(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18089,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	wsURL := "ws://localhost:18089/ws"

	// First connection
	conn1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect initially: %v", err)
	}

	// Send a command
	err = conn1.WriteMessage(websocket.TextMessage, []byte("echo test1\n"))
	if err != nil {
		t.Fatalf("Failed to send command: %v", err)
	}

	// Read response
	conn1.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn1.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}
	if len(msg) == 0 {
		t.Error("Expected non-empty response")
	}

	// Close first connection (simulating disconnect)
	conn1.Close()
	time.Sleep(100 * time.Millisecond)

	// Reconnect (simulating client reconnection)
	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to reconnect: %v", err)
	}
	defer conn2.Close()

	// Verify new connection works
	err = conn2.WriteMessage(websocket.TextMessage, []byte("echo test2\n"))
	if err != nil {
		t.Errorf("Failed to send command on reconnected session: %v", err)
	}

	conn2.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg2, err := conn2.ReadMessage()
	if err != nil {
		t.Errorf("Failed to read response on reconnected session: %v", err)
	}
	if len(msg2) == 0 {
		t.Error("Expected non-empty response on reconnected session")
	}
}

// TestMultipleReconnections tests handling of multiple reconnection attempts
func TestMultipleReconnections(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18090,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	wsURL := "ws://localhost:18090/ws"

	// Simulate multiple connect/disconnect cycles
	for i := 0; i < 5; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect on iteration %d: %v", i, err)
		}

		// Send a command
		err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
		if err != nil {
			t.Errorf("Failed to send command on iteration %d: %v", i, err)
		}

		// Read response
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("Failed to read response on iteration %d: %v", i, err)
		}
		if len(msg) == 0 {
			t.Errorf("Expected non-empty response on iteration %d", i)
		}

		// Close and wait before next connection
		conn.Close()
		time.Sleep(100 * time.Millisecond)
	}
}

// TestConnectionRecoveryAfterServerIssue tests that new connections work
// after previous connections encountered errors
func TestConnectionRecoveryAfterServerIssue(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18091,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	wsURL := "ws://localhost:18091/ws"

	// Create multiple connections
	conns := make([]*websocket.Conn, 3)
	for i := 0; i < 3; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect %d: %v", i, err)
		}
		conns[i] = conn
	}

	// Close all connections abruptly
	for i, conn := range conns {
		conn.Close()
		t.Logf("Closed connection %d", i)
	}

	// Wait for cleanup
	time.Sleep(200 * time.Millisecond)

	// Verify server can still accept new connections
	newConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal("Server should accept new connections after previous connections closed")
	}
	defer newConn.Close()

	// Verify new connection is functional
	err = newConn.WriteMessage(websocket.TextMessage, []byte("echo recovery_test\n"))
	if err != nil {
		t.Error("New connection should be functional")
	}

	newConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := newConn.ReadMessage()
	if err != nil {
		t.Error("Should receive response on new connection")
	}
	if len(msg) == 0 {
		t.Error("Expected non-empty response on new connection")
	}
}

// TestConcurrentReconnections tests multiple tabs reconnecting simultaneously
func TestConcurrentReconnections(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18092,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	wsURL := "ws://localhost:18092/ws"

	numTabs := 5
	errors := make(chan error, numTabs)

	// Simulate multiple tabs reconnecting at the same time
	for i := 0; i < numTabs; i++ {
		go func(tabNum int) {
			conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
			if err != nil {
				errors <- err
				return
			}
			defer conn.Close()

			// Send command
			err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
			if err != nil {
				errors <- err
				return
			}

			// Read response
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, msg, err := conn.ReadMessage()
			if err != nil {
				errors <- err
				return
			}

			if len(msg) == 0 {
				errors <- err
				return
			}

			errors <- nil
		}(i)
	}

	// Wait for all goroutines to complete
	successCount := 0
	for i := 0; i < numTabs; i++ {
		err := <-errors
		if err == nil {
			successCount++
		} else {
			t.Errorf("Tab %d failed: %v", i, err)
		}
	}

	if successCount != numTabs {
		t.Errorf("Expected %d successful connections, got %d", numTabs, successCount)
	}
}
