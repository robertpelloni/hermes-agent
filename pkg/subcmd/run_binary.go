package subcmd

import (
    "context"
    "os/exec"
    "sync"
    "time"
)

// MaxOutputBytes caps the combined stdout+stderr retained from a child
// process so a noisy binary cannot grow memory without bound.
const MaxOutputBytes = 2 << 20 // 2 MiB

const truncatedMarker = "\n[output truncated]"

// cappedBuffer retains at most limit bytes and reports truncation.
// It is safe for concurrent use: exec.Cmd copies stdout and stderr
// from separate goroutines when both point at this writer.
type cappedBuffer struct {
    mu        sync.Mutex
    limit     int
    buf       []byte
    truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
    b.mu.Lock()
    defer b.mu.Unlock()
    if b.limit <= 0 {
        b.truncated = b.truncated || len(p) > 0
        return len(p), nil
    }
    remaining := b.limit - len(b.buf)
    if remaining <= 0 {
        b.truncated = true
        return len(p), nil
    }
    if len(p) > remaining {
        b.buf = append(b.buf, p[:remaining]...)
        b.truncated = true
        return len(p), nil
    }
    b.buf = append(b.buf, p...)
    return len(p), nil
}

func (b *cappedBuffer) String() string {
    b.mu.Lock()
    defer b.mu.Unlock()
    if b.truncated {
        return string(b.buf) + truncatedMarker
    }
    return string(b.buf)
}

// RunBinary executes an external binary with the given arguments.
// It returns the combined stdout+stderr output (capped at
// MaxOutputBytes, with a truncation marker) and any error.
// The command is canceled if it exceeds the timeout duration.
func RunBinary(ctx context.Context, binary string, args []string, timeout time.Duration) (string, error) {
    ctx, cancel := context.WithTimeout(ctx, timeout)
    defer cancel()
    cmd := exec.CommandContext(ctx, binary, args...)
    out := &cappedBuffer{limit: MaxOutputBytes}
    cmd.Stdout = out
    cmd.Stderr = out
    err := cmd.Run()
    return out.String(), err
}
