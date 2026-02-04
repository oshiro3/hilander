package websocket

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestNewHandler(t *testing.T) {
	shell := "/bin/sh"
	handler := NewHandler(shell)

	if handler == nil {
		t.Fatal("Handler should not be nil")
	}

	if handler.shellPath != shell {
		t.Errorf("Expected shellPath to be '%s', got '%s'", shell, handler.shellPath)
	}
}

func TestHandleWebSocket_UpgradeFailure(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	handler := NewHandler(shell)

	// Create a regular HTTP request (not a WebSocket upgrade request)
	req := httptest.NewRequest("GET", "/ws", nil)
	w := httptest.NewRecorder()

	// This should fail to upgrade
	handler.HandleWebSocket(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestHandleWebSocket_Success(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	handler := NewHandler(shell)

	// Create test server
	server := httptest.NewServer(http.HandlerFunc(handler.HandleWebSocket))
	defer server.Close()

	// Convert http:// to ws://
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	// Connect as WebSocket client
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect to WebSocket: %v", err)
	}
	defer conn.Close()

	// Send a simple command
	err = conn.WriteMessage(websocket.TextMessage, []byte("echo test\n"))
	if err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Read response
	_, message, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read message: %v", err)
	}

	if len(message) == 0 {
		t.Error("Expected non-empty response from terminal")
	}
}

func TestHandleWebSocket_Resize(t *testing.T) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	handler := NewHandler(shell)

	// Create test server
	server := httptest.NewServer(http.HandlerFunc(handler.HandleWebSocket))
	defer server.Close()

	// Convert http:// to ws://
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	// Connect as WebSocket client
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect to WebSocket: %v", err)
	}
	defer conn.Close()

	// Send resize message
	resizeMsg := `{"type":"resize","cols":100,"rows":50}`
	err = conn.WriteMessage(websocket.TextMessage, []byte(resizeMsg))
	if err != nil {
		t.Fatalf("Failed to send resize message: %v", err)
	}

	// The resize should be handled without error
	// We can't easily verify the terminal was resized, but we can verify no error occurs
}
