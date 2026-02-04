# Hilander

A web-based terminal emulator that runs in your browser. Access your local shell through a clean web interface powered by xterm.js.

## Features

- Full terminal emulation in the browser using xterm.js
- Real-time bidirectional communication via WebSocket
- Runs your default shell (from `$SHELL` environment variable)
- Terminal resize support
- Clean, responsive UI
- No tab splitting (simple, focused design)

## Getting Started

### Prerequisites

- Go 1.24.5 or higher
- A modern web browser with WebSocket support

### Installation

1. Clone the repository (or you're already here)
2. Install dependencies:

```bash
go mod download
```

### Running

Start the server:

```bash
go run main.go
```

Or with custom settings:

```bash
# Custom port
PORT=3000 go run main.go

# Custom host and port
HOST=0.0.0.0 PORT=8080 go run main.go
```

Then open your browser and navigate to `http://localhost:8080` (or your custom host/port).

### Building

Build the binary:

```bash
go build -o hilander
```

Run the built binary:

```bash
./hilander
```

Or with custom settings:

```bash
PORT=3000 ./hilander
```

## Configuration

Hilander can be configured using environment variables:

- `HOST` - Server host (default: `localhost`)
- `PORT` - Server port (default: `8080`)
- `SHELL` - Shell to use (default: value of `$SHELL` environment variable, fallback: `/bin/sh`)
- `STATIC_DIR` - Directory for static files (default: `web/static`)

## Project Structure

```
hilander/
├── cmd/hilander/           # Application entry point (alternative to main.go)
├── internal/
│   ├── server/            # HTTP server and routing
│   ├── websocket/         # WebSocket handling and session management
│   └── terminal/          # PTY and shell management
├── pkg/config/            # Configuration management
├── web/static/            # Frontend assets (HTML, JS, CSS)
└── main.go                # Main entry point
```

## Technology Stack

- **Backend**: Go
  - [creack/pty](https://github.com/creack/pty) - PTY creation and management
  - [gorilla/websocket](https://github.com/gorilla/websocket) - WebSocket implementation
  - [gorilla/mux](https://github.com/gorilla/mux) - HTTP routing
- **Frontend**:
  - [xterm.js](https://xtermjs.org/) - Terminal emulation
  - Vanilla JavaScript
  - CSS3

## How It Works

1. The Go server starts and listens for HTTP connections
2. When you open the browser, it loads the HTML page with xterm.js
3. JavaScript establishes a WebSocket connection to the server
4. The server creates a PTY (pseudo-terminal) and spawns your shell
5. Input from the browser is sent via WebSocket to the PTY
6. Output from the shell is read from the PTY and sent to the browser
7. xterm.js renders everything in a terminal-like interface

## Security Note

This application is designed for local development use. It does not include authentication or authorization. Do not expose it to the public internet without adding proper security measures.

## License

This project is provided as-is for educational and development purposes.
