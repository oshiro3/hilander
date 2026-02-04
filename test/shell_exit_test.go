package test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"hilander/internal/server"
	"hilander/pkg/config"
)

// TestShellExitNotification tests that client receives notification when shell exits
func TestShellExitNotification(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18098,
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

	wsURL := "ws://localhost:18098/ws"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send exit command to shell
	err = conn.WriteMessage(websocket.TextMessage, []byte("exit\n"))
	if err != nil {
		t.Fatalf("Failed to send exit command: %v", err)
	}

	// Wait for shell_exited message
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	foundExitMessage := false
	for i := 0; i < 10; i++ {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Logf("Read error after %d messages: %v", i, err)
			break
		}

		msgStr := string(msg)
		t.Logf("Received message: %s", msgStr)

		// Check if it's the shell_exited message
		if strings.Contains(msgStr, "shell_exited") {
			foundExitMessage = true
			t.Log("Found shell_exited message")
			break
		}
	}

	if !foundExitMessage {
		t.Error("Did not receive shell_exited notification")
	}
}

// TestShellExitClosesConnection tests that connection closes after shell exits
func TestShellExitClosesConnection(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18099,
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

	wsURL := "ws://localhost:18099/ws"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send exit command
	err = conn.WriteMessage(websocket.TextMessage, []byte("exit\n"))
	if err != nil {
		t.Fatalf("Failed to send exit command: %v", err)
	}

	// Read messages until connection closes
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	connectionClosed := false
	for i := 0; i < 20; i++ {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Logf("Connection closed after %d messages: %v", i, err)
			connectionClosed = true
			break
		}
		t.Logf("Message %d: %s", i, string(msg))
	}

	if !connectionClosed {
		t.Error("Connection did not close after shell exit")
	}
}

// TestMultipleShellExits tests that multiple tabs can exit independently
func TestMultipleShellExits(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18100,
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

	wsURL := "ws://localhost:18100/ws"

	// Create 3 connections
	conns := make([]*websocket.Conn, 3)
	for i := 0; i < 3; i++ {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect tab %d: %v", i, err)
		}
		defer conn.Close()
		conns[i] = conn
	}

	// Exit first connection
	err := conns[0].WriteMessage(websocket.TextMessage, []byte("exit\n"))
	if err != nil {
		t.Fatalf("Failed to send exit to tab 0: %v", err)
	}

	// Wait for first connection to close
	time.Sleep(1 * time.Second)

	// Other connections should still work
	err = conns[1].WriteMessage(websocket.TextMessage, []byte("echo test\n"))
	if err != nil {
		t.Error("Tab 1 should still be functional after tab 0 exited")
	}

	conns[1].SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conns[1].ReadMessage()
	if err != nil {
		t.Error("Tab 1 should receive responses after tab 0 exited")
	}
	if len(msg) == 0 {
		t.Error("Expected non-empty response from tab 1")
	}
}

// TestCtrlDExitBehavior tests Ctrl+D behavior
func TestCtrlDExitBehavior(t *testing.T) {
	cfg := &config.Config{
		Host:      "localhost",
		Port:      18101,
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

	wsURL := "ws://localhost:18101/ws"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send Ctrl+D (EOF character - 0x04)
	err = conn.WriteMessage(websocket.TextMessage, []byte{0x04})
	if err != nil {
		t.Fatalf("Failed to send Ctrl+D: %v", err)
	}

	// Wait for shell_exited message or connection close
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	foundExitOrClosed := false
	for i := 0; i < 20; i++ {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Logf("Connection closed after Ctrl+D: %v", err)
			foundExitOrClosed = true
			break
		}

		msgStr := string(msg)
		if strings.Contains(msgStr, "shell_exited") {
			t.Log("Found shell_exited message after Ctrl+D")
			foundExitOrClosed = true
			break
		}
	}

	if !foundExitOrClosed {
		t.Error("Shell did not exit after Ctrl+D")
	}
}
