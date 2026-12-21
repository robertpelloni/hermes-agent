package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseBashTimeout(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"", defaultBashTimeout},
		{"not-a-duration", defaultBashTimeout},
		{"0s", defaultBashTimeout},
		{"-5s", defaultBashTimeout},
		{"5s", 5 * time.Second},
		{"2m", 2 * time.Minute},
		{"24h", maxBashTimeout},
	}
	for _, tc := range cases {
		if got := parseBashTimeout(tc.in); got != tc.want {
			t.Fatalf("parseBashTimeout(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestShellCommandForPlatform(t *testing.T) {
	bin, args := shellCommandFor("windows", "echo hi")
	if bin != "cmd" || len(args) != 2 || args[0] != "/c" || args[1] != "echo hi" {
		t.Fatalf("windows shell = %q %v, want cmd [/c echo hi]", bin, args)
	}
	for _, goos := range []string{"linux", "darwin", "freebsd", ""} {
		bin, args := shellCommandFor(goos, "echo hi")
		if bin != "sh" || len(args) != 2 || args[0] != "-c" || args[1] != "echo hi" {
			t.Fatalf("shell for %q = %q %v, want sh [-c echo hi]", goos, bin, args)
		}
	}
	// The live helper must agree with the host platform.
	bin, _ = shellCommand("echo hi")
	if bin != "cmd" && bin != "sh" {
		t.Fatalf("shellCommand binary = %q, want cmd or sh", bin)
	}
}

func TestBashHandlerBackgroundBadWorkdirReturnsError(t *testing.T) {
	missing := t.TempDir() + "/does-not-exist"
	_, err := bashHandler(map[string]any{
		"command":    "echo hi",
		"background": "true",
		"workdir":    missing,
	}, nil)
	if err == nil {
		t.Fatalf("bashHandler background with missing workdir returned nil error")
	}
	if !strings.Contains(err.Error(), "failed to start background command") {
		t.Fatalf("bashHandler background error = %q, want start failure", err.Error())
	}
}

func TestBashHandlerBackgroundValidCommandStarts(t *testing.T) {
	workdir := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatalf("create workdir: %v", err)
	}
	out, err := bashHandler(map[string]any{
		"command":    "echo hi",
		"background": "true",
		"workdir":    workdir,
	}, nil)
	if err != nil {
		t.Fatalf("bashHandler background valid command error: %v", err)
	}
	result, ok := out.(map[string]string)
	if !ok || result["status"] != "started" {
		t.Fatalf("bashHandler background result = %#v, want status started", out)
	}
	// Wait until the background child exits and releases the workdir
	// (Windows cannot remove a running process's working directory),
	// so the TempDir cleanup afterwards succeeds.
	deadline := time.Now().Add(15 * time.Second)
	for {
		if err := os.RemoveAll(workdir); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background child did not release workdir within 15s")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestBashHandlerRejectsEmptyCommand(t *testing.T) {
	for _, cmd := range []string{"", "   ", "\t\n"} {
		if _, err := bashHandler(map[string]any{"command": cmd}, nil); err == nil {
			t.Fatalf("bashHandler with command %q returned nil error", cmd)
		}
	}
}

func TestCappedOutputBufferBoundsAndMarksTruncation(t *testing.T) {
	b := &cappedOutputBuffer{limit: 8}
	n, err := b.Write([]byte("1234567890abcdef"))
	if err != nil || n != len("1234567890abcdef") {
		t.Fatalf("Write = (%d, %v), want full length and nil error", n, err)
	}
	if len(b.buf) != 8 {
		t.Fatalf("retained = %d bytes, want 8", len(b.buf))
	}
	if !strings.HasPrefix(b.String(), "12345678") || !strings.Contains(b.String(), "truncated") {
		t.Fatalf("String() = %q, want truncated prefix", b.String())
	}
	small := &cappedOutputBuffer{limit: 8}
	_, _ = small.Write([]byte("hi"))
	if small.String() != "hi" {
		t.Fatalf("small String() = %q, want %q", small.String(), "hi")
	}
}
