// Initialize xterm.js terminal
const term = new Terminal({
    cursorBlink: true,
    fontSize: 14,
    fontFamily: 'Menlo, Monaco, "Courier New", monospace',
    theme: {
        background: '#1e1e1e',
        foreground: '#d4d4d4',
        cursor: '#aeafad',
        black: '#000000',
        red: '#cd3131',
        green: '#0dbc79',
        yellow: '#e5e510',
        blue: '#2472c8',
        magenta: '#bc3fbc',
        cyan: '#11a8cd',
        white: '#e5e5e5',
        brightBlack: '#666666',
        brightRed: '#f14c4c',
        brightGreen: '#23d18b',
        brightYellow: '#f5f543',
        brightBlue: '#3b8eea',
        brightMagenta: '#d670d6',
        brightCyan: '#29b8db',
        brightWhite: '#e5e5e5'
    },
    cols: 80,
    rows: 24
});

// Attach terminal to DOM
term.open(document.getElementById('terminal'));

// Fit terminal to window size
function fitTerminal() {
    const container = document.getElementById('terminal-container');
    const dims = {
        cols: Math.floor(container.offsetWidth / 9),  // Approximate character width
        rows: Math.floor(container.offsetHeight / 17) // Approximate character height
    };
    term.resize(dims.cols, dims.rows);
    return dims;
}

// Initial fit
const dims = fitTerminal();

// Handle window resize
let resizeTimeout;
window.addEventListener('resize', () => {
    clearTimeout(resizeTimeout);
    resizeTimeout = setTimeout(() => {
        const newDims = fitTerminal();
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({
                type: 'resize',
                cols: newDims.cols,
                rows: newDims.rows
            }));
        }
    }, 250);
});

// WebSocket connection
const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
const ws = new WebSocket(`${protocol}//${location.host}/ws`);

// Connection opened
ws.onopen = () => {
    console.log('WebSocket connected');
    term.focus();

    // Send initial terminal size
    ws.send(JSON.stringify({
        type: 'resize',
        cols: dims.cols,
        rows: dims.rows
    }));
};

// Receive data from server
ws.onmessage = (event) => {
    term.write(event.data);
};

// Send terminal input to server
term.onData((data) => {
    if (ws.readyState === WebSocket.OPEN) {
        ws.send(data);
    }
});

// Handle terminal resize (user-initiated)
term.onResize(({ cols, rows }) => {
    if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({
            type: 'resize',
            cols: cols,
            rows: rows
        }));
    }
});

// Connection error
ws.onerror = (error) => {
    console.error('WebSocket error:', error);
    term.write('\r\n\x1b[31mConnection error\x1b[0m\r\n');
};

// Connection closed
ws.onclose = () => {
    console.log('WebSocket disconnected');
    term.write('\r\n\x1b[33mConnection closed\x1b[0m\r\n');
};

// Focus terminal on page load
window.addEventListener('load', () => {
    term.focus();
});
