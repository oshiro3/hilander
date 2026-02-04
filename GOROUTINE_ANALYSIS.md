# Goroutine Lifecycle Analysis Report

## Executive Summary

Analysis of the Hilander codebase reveals **one confirmed goroutine leak** under abrupt disconnection scenarios, along with several areas for improvement in goroutine lifecycle management.

## Test Results

### ✅ PASS: Normal Disconnections
- Baseline: 3 goroutines
- Final: 3 goroutines
- **No leak detected**

### ❌ FAIL: Abrupt Disconnections
- Baseline: 3 goroutines
- Final: 9 goroutines
- **Leak: 6 goroutines (3 sessions × 2 goroutines each)**

### ✅ PASS: Server Shutdown
- Baseline: 6 goroutines
- Final: 2 goroutines
- **No leak detected** (cleanup works correctly)

---

## Root Cause Analysis

### Issue: Blocking I/O with Ineffective Context Checking

**Location**: `internal/websocket/session.go`

**Lines 69-76 (readFromClient)**:
```go
for {
    select {
    case <-s.ctx.Done():
        return
    default:
    }

    // PROBLEM: This blocks indefinitely
    _, message, err := s.conn.ReadMessage()
    // ...
}
```

**Lines 110-116 (writeToClient)**:
```go
for {
    select {
    case <-s.ctx.Done():
        return
    default:
    }

    // PROBLEM: This blocks indefinitely
    n, err := s.terminal.PTY.Read(buf)
    // ...
}
```

**Why This Causes Leaks**:

1. The `select` statement checks `ctx.Done()` but immediately falls through to `default`
2. After the `select`, the code performs blocking I/O operations:
   - `s.conn.ReadMessage()` - blocks waiting for WebSocket data
   - `s.terminal.PTY.Read(buf)` - blocks waiting for PTY output
3. When the context is canceled, these goroutines will NOT exit until:
   - The blocking operation completes naturally
   - The underlying connection/PTY is closed
4. **In abrupt disconnect scenarios**, the PTY remains open while the WebSocket closes, leaving the `writeToClient` goroutine stuck in `PTY.Read()`

---

## Detailed Findings

### 1. Goroutine Creation Points

| Location | Goroutines | Purpose | Cleanup |
|----------|-----------|---------|---------|
| `main.go:26` | 1 | Server listener | ✅ Proper (server.Start returns) |
| `websocket/session.go:47` | 1 per session | WebSocket → PTY relay | ⚠️ **Problematic** |
| `websocket/session.go:53` | 1 per session | PTY → WebSocket relay | ⚠️ **Problematic** |

**Total per session**: 2 goroutines

### 2. Cleanup Mechanisms

#### Good Practices Observed:
- ✅ Context cancellation with `context.WithCancel()`
- ✅ `sync.WaitGroup` for goroutine coordination
- ✅ `sync.Once` for single cleanup execution
- ✅ Graceful signal handling in main

#### Issues Identified:
- ❌ Blocking I/O not interruptible by context
- ❌ No read/write deadlines set
- ❌ PTY remains open after WebSocket closes in abrupt scenarios

### 3. Leak Scenarios

#### Scenario A: Normal Disconnect ✅
```
User closes browser tab
→ WebSocket receives close frame
→ ReadMessage returns error
→ Both goroutines exit
→ Context canceled
→ Resources cleaned up
→ No leak
```

#### Scenario B: Abrupt Disconnect ❌
```
Network interruption or force-close
→ WebSocket connection broken (no close frame)
→ readFromClient: ReadMessage returns error → exits
→ writeToClient: STUCK in PTY.Read() → LEAKS
→ Context canceled but goroutine can't respond
→ Goroutine remains blocked until PTY closes
→ PTY stays open (shell still running)
→ PERMANENT LEAK until shell exits
```

#### Scenario C: Server Shutdown ✅
```
Server.Shutdown called
→ HTTP server stops accepting connections
→ Existing HTTP connections forcibly closed
→ WebSocket ReadMessage/WriteMessage return errors
→ Both goroutines exit on I/O error
→ No leak (cleanup happens via I/O errors)
```

---

## Impact Assessment

### Severity: MEDIUM-HIGH

**Impact on Production**:
- Network interruptions cause permanent goroutine leaks
- Each leaked goroutine holds:
  - ~8KB stack memory (Go default)
  - References to WebSocket connection
  - References to PTY and shell process
- Under high disconnection rates (poor network), memory usage grows unbounded
- Server restart required to reclaim resources

**Likelihood**:
- **High** in production environments:
  - Mobile users with unstable connections
  - Browser crashes
  - Network timeouts
  - Kubernetes pod restarts mid-connection

**Estimated Memory Cost per Leak**:
- 2 goroutines × 8KB stack = 16KB minimum
- Plus connection structs, buffers = ~32KB total per leaked session

**Example**: 100 abrupt disconnects/hour = 3.2MB/hour memory leak

---

## Recommendations

### Priority 1: Fix Blocking I/O (Critical)

Add read/write deadlines and proper context handling.

**Option A: Periodic Deadline Updates** (Recommended for this codebase)
```go
func (s *Session) readFromClient() {
    defer s.wg.Done()
    defer s.cancel()

    for {
        select {
        case <-s.ctx.Done():
            return
        default:
        }

        // Set deadline before each read
        s.conn.SetReadDeadline(time.Now().Add(30 * time.Second))

        _, message, err := s.conn.ReadMessage()
        if err != nil {
            if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
                // Check context and continue if still active
                if s.ctx.Err() != nil {
                    return
                }
                continue
            }
            log.Printf("[Session %s] WebSocket read error: %v", s.terminal.ID, err)
            return
        }

        // Reset deadline on successful read
        s.conn.SetReadDeadline(time.Time{})

        // Process message...
    }
}
```

**Option B: Goroutine Monitoring**
```go
func (s *Session) writeToClient() {
    defer s.wg.Done()
    defer s.cancel()

    buf := make([]byte, 4096)
    ticker := time.NewTicker(time.Second)
    defer ticker.Stop()

    for {
        select {
        case <-s.ctx.Done():
            return
        case <-ticker.C:
            // Check context periodically
            if s.ctx.Err() != nil {
                return
            }
        default:
        }

        // Non-blocking check with short deadline
        deadline := time.Now().Add(100 * time.Millisecond)
        s.terminal.PTY.SetReadDeadline(deadline)

        n, err := s.terminal.PTY.Read(buf)
        // Handle timeout vs real error...
    }
}
```

### Priority 2: Add Session Registry

Track all active sessions for coordinated shutdown.

```go
// In server.go
type Server struct {
    // ...
    sessions sync.Map // sessionID -> *websocket.Session
}

func (s *Server) Shutdown(ctx context.Context) error {
    // Close all sessions before shutting down
    s.sessions.Range(func(key, value interface{}) bool {
        session := value.(*websocket.Session)
        session.Close()
        return true
    })

    return s.httpServer.Shutdown(ctx)
}
```

### Priority 3: Monitor Shell Process

Detect when shell exits and close session proactively.

```go
func (s *Session) monitorProcess() {
    s.Cmd.Wait() // Blocks until process exits
    log.Printf("[Session %s] Shell process exited", s.ID)
    // Trigger session cleanup
}
```

### Priority 4: Add Metrics

Expose goroutine count metrics for monitoring.

```go
import "runtime"

func metricsHandler(w http.ResponseWriter, r *http.Request) {
    fmt.Fprintf(w, "goroutines: %d\n", runtime.NumGoroutine())
}
```

---

## Current State Summary

### ✅ Working Well:
- Normal disconnections clean up properly
- WaitGroup ensures goroutine coordination
- Context cancellation pattern correctly implemented
- Server shutdown forces cleanup via I/O errors

### ⚠️ Needs Improvement:
- **Blocking I/O not interruptible** (confirmed leak)
- No session registry for coordinated shutdown
- Shell process lifecycle not monitored
- No read/write timeouts

### 📊 Test Coverage:
- ✅ Normal disconnect test
- ✅ Abrupt disconnect test (FAILS - leak detected)
- ✅ Server shutdown test
- ✅ Long-running connection test

---

## Action Items

| Priority | Item | Effort | Impact |
|----------|------|--------|--------|
| P0 | Fix blocking I/O in readFromClient | Medium | High |
| P0 | Fix blocking I/O in writeToClient | Medium | High |
| P1 | Add read/write deadlines | Small | High |
| P1 | Implement session registry | Medium | Medium |
| P2 | Add shell process monitoring | Small | Medium |
| P2 | Add goroutine metrics endpoint | Small | Low |
| P3 | Add explicit channel closures | Small | Low |

---

## Conclusion

The codebase demonstrates good understanding of Go concurrency primitives but has a **critical goroutine leak** in the WebSocket relay logic. The leak occurs when connections are abruptly terminated, leaving goroutines stuck in blocking I/O operations.

**Immediate action required**: Implement read/write deadlines or context-aware I/O to allow goroutines to respond to cancellation signals.

**Risk**: Without fixes, production deployments will experience memory leaks proportional to network instability, potentially requiring frequent restarts.

**Good news**: The leak is well-understood and fixable with established Go patterns. Test suite successfully detects the leak, ensuring fixes can be verified.
