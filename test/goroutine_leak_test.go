package test

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"hilander/internal/server"
	"hilander/pkg/config"
)

// getGoroutineCount returns the current number of goroutines
func getGoroutineCount() int {
	return runtime.NumGoroutine()
}

// TestNoGoroutineLeakOnNormalDisconnect verifies that goroutines are cleaned up
// when a WebSocket connection closes normally
func TestNoGoroutineLeakOnNormalDisconnect(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18093,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	go srv.Start()
	time.Sleep(500 * time.Millisecond)

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	// Get baseline goroutine count
	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	baselineCount := getGoroutineCount()
	t.Logf("Baseline goroutine count: %d", baselineCount)

	wsURL := "ws://localhost:18093/ws"

	// Create and close multiple connections
	numConnections := 5
	for i := 0; i < numConnections; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect: %v", err)
		}

		// Send a command
		err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
		if err != nil {
			t.Errorf("Failed to send message: %v", err)
		}

		// Read response
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		conn.ReadMessage()

		// Close connection
		conn.Close()

		// Give time for cleanup
		time.Sleep(100 * time.Millisecond)
	}

	// Force garbage collection and wait for cleanup
	runtime.GC()
	time.Sleep(500 * time.Millisecond)

	finalCount := getGoroutineCount()
	t.Logf("Final goroutine count: %d", finalCount)

	// Allow some tolerance (server goroutines + test goroutines)
	tolerance := 5
	if finalCount > baselineCount+tolerance {
		t.Errorf("Potential goroutine leak detected. Baseline: %d, Final: %d, Difference: %d",
			baselineCount, finalCount, finalCount-baselineCount)
	}
}

// TestNoGoroutineLeakOnAbruptDisconnect verifies cleanup when connections are abruptly closed
func TestNoGoroutineLeakOnAbruptDisconnect(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18094,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	go srv.Start()
	time.Sleep(500 * time.Millisecond)

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	baselineCount := getGoroutineCount()
	t.Logf("Baseline goroutine count: %d", baselineCount)

	wsURL := "ws://localhost:18094/ws"

	// Create connections and close them abruptly without proper handshake
	numConnections := 5
	for i := 0; i < numConnections; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect: %v", err)
		}

		// Close immediately without proper WebSocket close handshake
		conn.Close()

		time.Sleep(50 * time.Millisecond)
	}

	// Force cleanup and wait longer for goroutines to exit
	// The timeout-based approach needs time for deadlines to trigger and goroutines to cleanup
	runtime.GC()
	time.Sleep(2 * time.Second)

	finalCount := getGoroutineCount()
	t.Logf("Final goroutine count: %d", finalCount)

	tolerance := 5
	if finalCount > baselineCount+tolerance {
		t.Errorf("Potential goroutine leak on abrupt disconnect. Baseline: %d, Final: %d, Difference: %d",
			baselineCount, finalCount, finalCount-baselineCount)
	}
}

// TestNoGoroutineLeakOnServerShutdown verifies cleanup during graceful server shutdown
func TestNoGoroutineLeakOnServerShutdown(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18095,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	baselineCount := getGoroutineCount()
	t.Logf("Baseline goroutine count: %d", baselineCount)

	srv := server.New(cfg)

	go srv.Start()
	time.Sleep(500 * time.Millisecond)

	wsURL := "ws://localhost:18095/ws"

	// Create multiple active connections
	connections := make([]*websocket.Conn, 3)
	for i := 0; i < len(connections); i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect: %v", err)
		}
		connections[i] = conn

		// Send a command to ensure session is active
		conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
	}

	// Shutdown server while connections are active
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := srv.Shutdown(ctx)
	if err != nil {
		t.Errorf("Server shutdown failed: %v", err)
	}

	// Close client connections
	for _, conn := range connections {
		conn.Close()
	}

	// Force cleanup
	runtime.GC()
	time.Sleep(1 * time.Second)

	finalCount := getGoroutineCount()
	t.Logf("Final goroutine count after shutdown: %d", finalCount)

	// Server should clean up all goroutines
	tolerance := 3
	if finalCount > baselineCount+tolerance {
		t.Errorf("Goroutine leak after server shutdown. Baseline: %d, Final: %d, Difference: %d",
			baselineCount, finalCount, finalCount-baselineCount)
	}
}

// TestLongRunningConnectionCleanup verifies that long-running connections clean up properly
func TestLongRunningConnectionCleanup(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping long-running test in short mode")
	}

	cfg := &config.Config{
		Host:      "localhost",
		Port:      18096,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	go srv.Start()
	time.Sleep(500 * time.Millisecond)

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	baselineCount := getGoroutineCount()
	t.Logf("Baseline goroutine count: %d", baselineCount)

	wsURL := "ws://localhost:18096/ws"

	// Create connection and keep it alive for a while
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	// Send periodic commands
	for i := 0; i < 5; i++ {
		err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
		if err != nil {
			t.Errorf("Failed to send message: %v", err)
		}

		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		conn.ReadMessage()

		time.Sleep(200 * time.Millisecond)
	}

	// Close connection
	conn.Close()

	// Force cleanup
	runtime.GC()
	time.Sleep(500 * time.Millisecond)

	finalCount := getGoroutineCount()
	t.Logf("Final goroutine count: %d", finalCount)

	tolerance := 5
	if finalCount > baselineCount+tolerance {
		t.Errorf("Goroutine leak after long-running connection. Baseline: %d, Final: %d, Difference: %d",
			baselineCount, finalCount, finalCount-baselineCount)
	}
}

// BenchmarkGoroutineCreation measures goroutine overhead for each connection
func BenchmarkGoroutineCreation(b *testing.B) {
	if testing.Short() {
		b.Skip("Skipping benchmark in short mode")
	}

	cfg := &config.Config{
		Host:      "localhost",
		Port:      18097,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	go srv.Start()
	time.Sleep(500 * time.Millisecond)

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	wsURL := "ws://localhost:18097/ws"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			b.Fatalf("Failed to connect: %v", err)
		}
		conn.Close()
		time.Sleep(10 * time.Millisecond)
	}
}
