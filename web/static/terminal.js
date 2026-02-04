// Tab management state
const tabs = [];
let activeTabId = null;
let tabCounter = 0;

// Terminal configuration
const terminalConfig = {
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
};

// Get terminal dimensions based on container size
function getTerminalDimensions() {
    const container = document.getElementById('terminal-container');
    return {
        cols: Math.floor(container.offsetWidth / 9),  // Approximate character width
        rows: Math.floor(container.offsetHeight / 17) // Approximate character height
    };
}

// Create WebSocket connection for a tab with auto-reconnect
function createWebSocket(tab, isReconnect = false) {
    const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${protocol}//${location.host}/ws`);

    // Initialize reconnection state if not exists
    if (!tab.reconnectAttempts) {
        tab.reconnectAttempts = 0;
        tab.maxReconnectAttempts = 5;
        tab.reconnectDelay = 1000; // Start with 1 second
        tab.manuallyDisconnected = false;
    }

    ws.onopen = () => {
        console.log(`WebSocket connected for ${tab.title}`);

        // Reset reconnection state on successful connection
        tab.reconnectAttempts = 0;
        tab.reconnectDelay = 1000;

        if (isReconnect) {
            tab.terminal.write('\r\n\x1b[32mConnection restored\x1b[0m\r\n');
        }

        // Send initial terminal size
        const dims = getTerminalDimensions();
        ws.send(JSON.stringify({
            type: 'resize',
            cols: dims.cols,
            rows: dims.rows
        }));

        // Focus terminal if this is the active tab
        if (tab.id === activeTabId) {
            tab.terminal.focus();
        }
    };

    ws.onmessage = (event) => {
        // Try to parse as JSON message
        try {
            const msg = JSON.parse(event.data);
            if (msg.type === 'shell_exited') {
                // Shell has exited - close tab without reconnecting
                console.log(`Shell exited for ${tab.title}, closing tab`);
                tab.shellExited = true;
                tab.manuallyDisconnected = true;

                // Show exit message
                tab.terminal.write('\r\n\x1b[33mShell exited. Tab will close.\x1b[0m\r\n');

                // Close tab after a short delay
                setTimeout(() => {
                    closeTab(tab.id);
                }, 1000);
                return;
            }
        } catch (e) {
            // Not JSON, treat as regular terminal output
        }

        tab.terminal.write(event.data);
    };

    ws.onerror = (error) => {
        console.error(`WebSocket error for ${tab.title}:`, error);
        tab.terminal.write('\r\n\x1b[31mConnection error\x1b[0m\r\n');
    };

    ws.onclose = (event) => {
        console.log(`WebSocket disconnected for ${tab.title} (code: ${event.code})`);

        // Don't reconnect if manually disconnected or tab is being closed
        if (tab.manuallyDisconnected) {
            tab.terminal.write('\r\n\x1b[33mConnection closed\x1b[0m\r\n');
            return;
        }

        // Check if tab still exists in tabs array
        if (!tabs.find(t => t.id === tab.id)) {
            console.log(`Tab ${tab.title} was removed, not reconnecting`);
            return;
        }

        // Attempt to reconnect
        if (tab.reconnectAttempts < tab.maxReconnectAttempts) {
            tab.reconnectAttempts++;
            const delay = Math.min(tab.reconnectDelay * tab.reconnectAttempts, 10000);

            tab.terminal.write(`\r\n\x1b[33mConnection closed. Reconnecting in ${delay/1000}s... (${tab.reconnectAttempts}/${tab.maxReconnectAttempts})\x1b[0m\r\n`);

            tab.reconnectTimeout = setTimeout(() => {
                console.log(`Attempting to reconnect ${tab.title} (attempt ${tab.reconnectAttempts})`);
                tab.ws = createWebSocket(tab, true);
            }, delay);
        } else {
            tab.terminal.write('\r\n\x1b[31mConnection lost. Maximum reconnection attempts reached.\x1b[0m\r\n');
            tab.terminal.write('\x1b[33mClose this tab and open a new one to reconnect.\x1b[0m\r\n');
        }
    };

    return ws;
}

// Create a new tab
function createTab() {
    const tabId = `tab-${++tabCounter}`;
    const title = `Terminal ${tabCounter}`;

    // Create tab UI element
    const tabElement = document.createElement('div');
    tabElement.className = 'tab';
    tabElement.dataset.tabId = tabId;

    const tabTitle = document.createElement('span');
    tabTitle.className = 'tab-title';
    tabTitle.textContent = title;

    const tabClose = document.createElement('button');
    tabClose.className = 'tab-close';
    tabClose.textContent = '×';
    tabClose.onclick = (e) => {
        e.stopPropagation();
        closeTab(tabId);
    };

    tabElement.appendChild(tabTitle);
    tabElement.appendChild(tabClose);
    tabElement.onclick = () => switchTab(tabId);

    document.getElementById('tab-list').appendChild(tabElement);

    // Create terminal container
    const container = document.createElement('div');
    container.className = 'terminal-wrapper';
    container.dataset.tabId = tabId;
    document.getElementById('terminal-container').appendChild(container);

    // Create terminal instance
    const term = new Terminal(terminalConfig);
    term.open(container);

    // Fit terminal to container size
    const dims = getTerminalDimensions();
    term.resize(dims.cols, dims.rows);

    // Handle terminal input
    term.onData((data) => {
        const tab = tabs.find(t => t.id === tabId);
        if (tab && tab.ws && tab.ws.readyState === WebSocket.OPEN) {
            tab.ws.send(data);
        }
    });

    // Handle terminal resize events
    term.onResize(({ cols, rows }) => {
        const tab = tabs.find(t => t.id === tabId);
        if (tab && tab.ws && tab.ws.readyState === WebSocket.OPEN) {
            tab.ws.send(JSON.stringify({
                type: 'resize',
                cols: cols,
                rows: rows
            }));
        }
    });

    // Create tab object
    const tab = {
        id: tabId,
        title: title,
        element: tabElement,
        terminal: term,
        container: container,
        ws: null
    };

    tabs.push(tab);

    // Create WebSocket connection
    tab.ws = createWebSocket(tab);

    // Switch to the new tab
    switchTab(tabId);

    return tab;
}

// Switch to a tab
function switchTab(tabId) {
    const tab = tabs.find(t => t.id === tabId);
    if (!tab) return;

    // Update active tab ID
    activeTabId = tabId;

    // Update tab UI
    tabs.forEach(t => {
        if (t.id === tabId) {
            t.element.classList.add('active');
            t.container.classList.add('active');
        } else {
            t.element.classList.remove('active');
            t.container.classList.remove('active');
        }
    });

    // Fit and focus the terminal
    const dims = getTerminalDimensions();
    tab.terminal.resize(dims.cols, dims.rows);
    tab.terminal.focus();

    // Send resize to server
    if (tab.ws && tab.ws.readyState === WebSocket.OPEN) {
        tab.ws.send(JSON.stringify({
            type: 'resize',
            cols: dims.cols,
            rows: dims.rows
        }));
    }
}

// Close a tab
function closeTab(tabId) {
    const tabIndex = tabs.findIndex(t => t.id === tabId);
    if (tabIndex === -1) return;

    // Prevent closing the last tab - create a new one instead
    if (tabs.length === 1) {
        console.log('Creating new tab before closing the last one');
        createTab();
    }

    const tab = tabs[tabIndex];

    // Mark as manually disconnected to prevent reconnection
    tab.manuallyDisconnected = true;

    // Clear any pending reconnection timeout
    if (tab.reconnectTimeout) {
        clearTimeout(tab.reconnectTimeout);
        tab.reconnectTimeout = null;
    }

    // Close WebSocket
    if (tab.ws) {
        tab.ws.close();
    }

    // Dispose terminal
    if (tab.terminal) {
        tab.terminal.dispose();
    }

    // Remove DOM elements
    if (tab.element) {
        tab.element.remove();
    }
    if (tab.container) {
        tab.container.remove();
    }

    // Remove from tabs array
    tabs.splice(tabIndex, 1);

    // If we closed the active tab, switch to another
    if (activeTabId === tabId && tabs.length > 0) {
        const newActiveTab = tabs[Math.min(tabIndex, tabs.length - 1)];
        switchTab(newActiveTab.id);
    }
}

// Update tab title
function updateTabTitle(tabId, title) {
    const tab = tabs.find(t => t.id === tabId);
    if (!tab) return;

    tab.title = title;
    const titleElement = tab.element.querySelector('.tab-title');
    if (titleElement) {
        titleElement.textContent = title;
    }
}

// Handle window resize
let resizeTimeout;
window.addEventListener('resize', () => {
    clearTimeout(resizeTimeout);
    resizeTimeout = setTimeout(() => {
        const activeTab = tabs.find(t => t.id === activeTabId);
        if (!activeTab) return;

        const dims = getTerminalDimensions();
        activeTab.terminal.resize(dims.cols, dims.rows);

        if (activeTab.ws && activeTab.ws.readyState === WebSocket.OPEN) {
            activeTab.ws.send(JSON.stringify({
                type: 'resize',
                cols: dims.cols,
                rows: dims.rows
            }));
        }
    }, 250);
});

// New tab button handler
document.getElementById('new-tab-btn').addEventListener('click', () => {
    createTab();
});

// Initialize: Create first tab on load
window.addEventListener('load', () => {
    createTab();
});
