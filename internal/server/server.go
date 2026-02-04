package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"hilander/internal/websocket"
	"hilander/pkg/config"
)

// Server represents the HTTP server
type Server struct {
	httpServer *http.Server
	config     *config.Config
	router     *mux.Router
}

// New creates a new Server instance
func New(cfg *config.Config) *Server {
	router := mux.NewRouter()

	s := &Server{
		config: cfg,
		router: router,
	}

	// Setup routes
	s.setupRoutes()

	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return s
}

// setupRoutes configures all the routes for the server
func (s *Server) setupRoutes() {
	// WebSocket endpoint
	wsHandler := websocket.NewHandler(s.config.Shell)
	s.router.HandleFunc("/ws", wsHandler.HandleWebSocket)

	// Static files
	s.router.PathPrefix("/static/").Handler(
		http.StripPrefix("/static/", http.FileServer(http.Dir(s.config.StaticDir))),
	)

	// Serve index.html for the root path
	s.router.HandleFunc("/", s.handleIndex)

	// Add logging middleware
	s.router.Use(loggingMiddleware)
}

// handleIndex serves the index.html file
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, s.config.StaticDir+"/index.html")
}

// loggingMiddleware logs HTTP requests
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
		log.Printf("Completed in %v", time.Since(start))
	})
}

// Start starts the HTTP server
func (s *Server) Start() error {
	log.Printf("Starting server on http://%s:%d", s.config.Host, s.config.Port)
	log.Printf("Using shell: %s", s.config.Shell)
	log.Printf("Static files: %s", s.config.StaticDir)

	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}

	return nil
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("Shutting down server...")
	return s.httpServer.Shutdown(ctx)
}
