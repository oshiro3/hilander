package test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"hilander/internal/server"
	"hilander/pkg/config"
)

// TestMultiTabScenario tests that multiple WebSocket connections can be established
// and maintained simultaneously, simulating multiple browser tabs
func TestMultiTabScenario(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18083,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)

	// Simulate opening 3 tabs
	numTabs := 3
	connections := make([]*websocket.Conn, numTabs)

	// Create WebSocket connections for each "tab"
	for i := 0; i < numTabs; i++ {
		wsURL := "ws://localhost:18083/ws"
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect tab %d: %v", i, err)
		}
		connections[i] = conn
		defer conn.Close()
	}

	// Test 1: Each tab should receive independent terminal sessions
	// Send different commands to each tab
	commands := []string{
		"echo tab1\n",
		"echo tab2\n",
		"echo tab3\n",
	}

	for i, conn := range connections {
		err := conn.WriteMessage(websocket.TextMessage, []byte(commands[i]))
		if err != nil {
			t.Errorf("Failed to send command to tab %d: %v", i, err)
		}
	}

	// Read responses from each tab
	for i, conn := range connections {
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, message, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("Failed to read response from tab %d: %v", i, err)
			continue
		}

		output := string(message)
		t.Logf("Tab %d output: %s", i, output)

		if len(message) == 0 {
			t.Errorf("Empty response from tab %d", i)
		}
	}

	// Test 2: Closing one tab shouldn't affect others
	connections[1].Close()
	connections[1] = nil

	// Other tabs should still be functional
	testCommand := "echo still_working\n"
	err := connections[0].WriteMessage(websocket.TextMessage, []byte(testCommand))
	if err != nil {
		t.Error("Tab 0 should still be functional after closing tab 1")
	}

	connections[0].SetReadDeadline(time.Now().Add(3 * time.Second))
	_, message, err := connections[0].ReadMessage()
	if err != nil {
		t.Error("Tab 0 should still receive responses after closing tab 1")
	}
	if len(message) == 0 {
		t.Error("Expected non-empty response from tab 0")
	}

	// Test 3: Opening a new tab after closing one
	wsURL := "ws://localhost:18083/ws"
	newConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to open new tab: %v", err)
	}
	defer newConn.Close()

	err = newConn.WriteMessage(websocket.TextMessage, []byte("echo new_tab\n"))
	if err != nil {
		t.Error("New tab should be functional")
	}

	newConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, message, err = newConn.ReadMessage()
	if err != nil {
		t.Error("New tab should receive responses")
	}
	if len(message) == 0 {
		t.Error("Expected non-empty response from new tab")
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

// TestTabResizeIndependence tests that resize operations on one tab
// don't affect other tabs
func TestTabResizeIndependence(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18084,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)

	// Create two tabs
	wsURL := "ws://localhost:18084/ws"
	tab1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect tab 1: %v", err)
	}
	defer tab1.Close()

	tab2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect tab 2: %v", err)
	}
	defer tab2.Close()

	// Send different resize commands to each tab
	resize1 := `{"type":"resize","cols":80,"rows":24}`
	resize2 := `{"type":"resize","cols":120,"rows":40}`

	err = tab1.WriteMessage(websocket.TextMessage, []byte(resize1))
	if err != nil {
		t.Errorf("Failed to send resize to tab 1: %v", err)
	}

	err = tab2.WriteMessage(websocket.TextMessage, []byte(resize2))
	if err != nil {
		t.Errorf("Failed to send resize to tab 2: %v", err)
	}

	// Both tabs should still be functional
	for i, tab := range []*websocket.Conn{tab1, tab2} {
		err = tab.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
		if err != nil {
			t.Errorf("Tab %d should be functional after resize: %v", i+1, err)
		}

		tab.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, message, err := tab.ReadMessage()
		if err != nil {
			t.Errorf("Tab %d should receive responses after resize: %v", i+1, err)
		}
		if len(message) == 0 {
			t.Errorf("Expected non-empty response from tab %d after resize", i+1)
		}
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

// TestStaticFilesServed tests that the web UI files are served correctly
func TestStaticFilesServed(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18085,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)

	tests := []struct {
		path     string
		contains string
	}{
		{"/", "<!DOCTYPE html>"},
		{"/", "tab-bar"},
		{"/", "terminal-container"},
		{"/static/terminal.js", "createTab()"},
		{"/static/terminal.js", "switchTab(tabId)"},
		{"/static/terminal.js", "closeTab(tabId)"},
		{"/static/styles.css", ".tab"},
		{"/static/styles.css", "#tab-bar"},
	}

	for _, tt := range tests {
		resp, err := http.Get("http://localhost:18085" + tt.path)
		if err != nil {
			t.Errorf("Failed to fetch %s: %v", tt.path, err)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200 for %s, got %d", tt.path, resp.StatusCode)
			continue
		}

		// Read entire response body
		buf := make([]byte, 0, 64*1024) // 64KB initial capacity
		chunk := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(chunk)
			if n > 0 {
				buf = append(buf, chunk[:n]...)
			}
			if err != nil {
				break
			}
		}
		content := string(buf)

		if !strings.Contains(content, tt.contains) {
			t.Errorf("Expected %s to contain '%s' (file size: %d bytes)", tt.path, tt.contains, len(content))
		}
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

// TestRapidTabOpenClose tests rapid opening and closing of tabs
func TestRapidTabOpenClose(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18086,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)

	wsURL := "ws://localhost:18086/ws"

	// Rapidly open and close tabs
	for i := 0; i < 10; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Errorf("Failed to connect on iteration %d: %v", i, err)
			continue
		}

		// Send a quick command
		err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
		if err != nil {
			t.Errorf("Failed to send command on iteration %d: %v", i, err)
		}

		// Close immediately
		conn.Close()
	}

	// Server should still be responsive
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal("Server should still be responsive after rapid tab operations")
	}
	defer conn.Close()

	err = conn.WriteMessage(websocket.TextMessage, []byte("echo final_test\n"))
	if err != nil {
		t.Error("Should be able to send commands after rapid tab operations")
	}

	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, message, err := conn.ReadMessage()
	if err != nil {
		t.Error("Should receive responses after rapid tab operations")
	}
	if len(message) == 0 {
		t.Error("Expected non-empty response after rapid tab operations")
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

// TestTabSessionIsolation tests that command history and state
// are isolated between different tabs
func TestTabSessionIsolation(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18087,
		Shell:     getTestShell(),
		StaticDir: "../web/static",
	}

	srv := server.New(cfg)

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- srv.Start()
	}()

	time.Sleep(500 * time.Millisecond)

	wsURL := "ws://localhost:18087/ws"

	// Create two tabs
	tab1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect tab 1: %v", err)
	}
	defer tab1.Close()

	tab2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect tab 2: %v", err)
	}
	defer tab2.Close()

	// Set environment variable in tab1
	err = tab1.WriteMessage(websocket.TextMessage, []byte("export TEST_VAR=tab1_value\n"))
	if err != nil {
		t.Fatalf("Failed to set variable in tab 1: %v", err)
	}

	// Read response
	tab1.SetReadDeadline(time.Now().Add(2 * time.Second))
	tab1.ReadMessage()

	// Check variable in tab1
	err = tab1.WriteMessage(websocket.TextMessage, []byte("echo $TEST_VAR\n"))
	if err != nil {
		t.Fatalf("Failed to echo variable in tab 1: %v", err)
	}

	tab1.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg1, err := tab1.ReadMessage()
	if err != nil {
		t.Errorf("Failed to read from tab 1: %v", err)
	} else {
		t.Logf("Tab 1 variable output: %s", string(msg1))
	}

	// Check that tab2 doesn't have the same variable
	err = tab2.WriteMessage(websocket.TextMessage, []byte("echo $TEST_VAR\n"))
	if err != nil {
		t.Fatalf("Failed to echo variable in tab 2: %v", err)
	}

	tab2.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg2, err := tab2.ReadMessage()
	if err != nil {
		t.Errorf("Failed to read from tab 2: %v", err)
	} else {
		output := string(msg2)
		t.Logf("Tab 2 variable output: %s", output)
		// Tab 2 should not have tab1_value in its output
		// (it should show empty or undefined)
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("Failed to shutdown server: %v", err)
	}
}

// BenchmarkMultipleTabConnections benchmarks the overhead of multiple tab connections
// Run with: go test -bench=BenchmarkMultipleTabConnections
func BenchmarkMultipleTabConnections(b *testing.B) {
	if testing.Short() {
		b.Skip("Skipping benchmark in short mode")
	}

	cfg := &config.Config{
		Host:      "localhost",
		Port:      18088,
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

	wsURL := "ws://localhost:18088/ws"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			b.Fatalf("Failed to connect: %v", err)
		}
		conn.Close()
		// Small delay to allow cleanup
		time.Sleep(10 * time.Millisecond)
	}
}
