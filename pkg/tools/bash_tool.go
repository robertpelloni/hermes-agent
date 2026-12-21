package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

func init() {
	// Register bash
	toolregistry.Global().Register(&toolregistry.Tool{
		Name:        "bash",
		Description: "Execute a bash command. Returns stdout, stderr, and exit code.",
		Category:    "terminal",
		Parameters: map[string]any{
			"command":   map[string]string{"type": "string", "description": "The bash command to execute"},
			"timeout":   map[string]string{"type": "string", "description": "Timeout (e.g. '30s', '5m'), optional"},
			"workdir":   map[string]string{"type": "string", "description": "Working directory, optional"},
			"background": map[string]string{"type": "string", "description": "Run in background ('true'), optional"},
		},
		Handler: bashHandler,
		Native:  true,
	})
}

type BashResult struct {
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exitCode"`
}

const (
	defaultBashTimeout = 30 * time.Second
	maxBashTimeout     = 10 * time.Minute
	maxBashOutputBytes = 1 << 20 // 1 MiB per stream (stdout, stderr)
)

// cappedOutputBuffer retains at most limit bytes so a noisy command
// cannot grow memory without bound. Write always reports len(p) so
// exec.Cmd does not surface a short-write error when discarding.
type cappedOutputBuffer struct {
	limit     int
	buf       []byte
	truncated bool
}

func (b *cappedOutputBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - len(b.buf)
	if remaining <= 0 {
		b.truncated = b.truncated || len(p) > 0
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

func (b *cappedOutputBuffer) String() string {
	if b.truncated {
		return string(b.buf) + "\n[output truncated]"
	}
	return string(b.buf)
}

// shellCommandFor returns the shell invocation for goos. Windows has
// no bash by default, so it keeps using cmd; every other platform
// uses sh, which is present on Linux and macOS. Hardcoding cmd made
// the bash tool return exit code -1 with no output off Windows.
func shellCommandFor(goos, command string) (string, []string) {
	if goos == "windows" {
		return "cmd", []string{"/c", command}
	}
	return "sh", []string{"-c", command}
}

func shellCommand(command string) (string, []string) {
	return shellCommandFor(runtime.GOOS, command)
}

// parseBashTimeout parses the model-supplied timeout, falling back to the
// default on invalid or non-positive values and clamping to the maximum.
func parseBashTimeout(timeoutStr string) time.Duration {
	duration, err := time.ParseDuration(timeoutStr)
	if err != nil || duration <= 0 {
		return defaultBashTimeout
	}
	if duration > maxBashTimeout {
		return maxBashTimeout
	}
	return duration
}

func bashHandler(args map[string]any, ctxParams map[string]any) (any, error) {
	cmdRaw, ok := args["command"]
	if !ok {
		return nil, fmt.Errorf("missing 'command' argument")
	}
	command, ok := cmdRaw.(string)
	if !ok {
		return nil, fmt.Errorf("'command' must be a string")
	}
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("'command' must be a non-empty string")
	}

	timeoutStr := "30s"
	if tRaw, ok := args["timeout"]; ok {
		if t, ok := tRaw.(string); ok {
			timeoutStr = t
		}
	}

	duration := parseBashTimeout(timeoutStr)

	workdir := ""
	if wRaw, ok := args["workdir"]; ok {
		if w, ok := wRaw.(string); ok {
			workdir = w
		}
	}

	// Background mode: run under the timeout and reap the child.
	// Start is called synchronously so a start failure (for example a
	// missing workdir or shell) is reported to the caller instead of
	// returning "started" for a command that never launched.
	if bgRaw, ok := args["background"]; ok {
		if bg, ok := bgRaw.(string); ok && strings.ToLower(bg) == "true" {
			ctx, cancel := context.WithTimeout(context.Background(), duration)
			shell, shellArgs := shellCommand(command)
			cmd := exec.CommandContext(ctx, shell, shellArgs...)
			if workdir != "" {
				cmd.Dir = workdir
			}
			cmd.Env = os.Environ()
			if err := cmd.Start(); err != nil {
				cancel()
				return nil, fmt.Errorf("failed to start background command: %w", err)
			}
			go func() {
				defer cancel()
				_ = cmd.Wait()
			}()
			return map[string]string{"status": "started", "message": "Command started in background"}, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()

	stdout := &cappedOutputBuffer{limit: maxBashOutputBytes}
	stderr := &cappedOutputBuffer{limit: maxBashOutputBytes}
	shell, shellArgs := shellCommand(command)
	cmd := exec.CommandContext(ctx, shell, shellArgs...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Env = os.Environ()

	exitCode := 0
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	return BashResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	}, nil
}

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
