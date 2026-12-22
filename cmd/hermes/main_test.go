package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDashboardReadyAtReportsOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if !dashboardReadyAt(srv.URL) {
		t.Fatal("expected ready for 200 response")
	}
}

func TestDashboardReadyAtRejectsNon200AndClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	if dashboardReadyAt(srv.URL) {
		t.Fatal("expected not ready for 500 response")
	}
	srv.Close()
	if dashboardReadyAt(srv.URL) {
		t.Fatal("expected not ready for closed server")
	}
}

func TestWaitForDashboardSucceedsAfterRetries(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if !waitForDashboard(srv.URL, 5, time.Millisecond) {
		t.Fatal("expected wait to succeed once server returns 200")
	}
}

func TestWaitForDashboardProcessFailsFastOnExit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	exited := make(chan error, 1)
	exited <- nil // process already gone, server never ready
	start := time.Now()
	if waitForDashboardProcess(srv.URL, exited, time.Minute, time.Millisecond) {
		t.Fatal("expected not ready when process exited without serving 200")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("expected fast fail on process exit, waited %s", elapsed)
	}
}

func TestWaitForDashboardProcessSucceedsWhenReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	exited := make(chan error, 1) // process still running
	if !waitForDashboardProcess(srv.URL, exited, time.Minute, time.Millisecond) {
		t.Fatal("expected ready when server returns 200")
	}
}

func TestNewStdinScannerReadsLongLine(t *testing.T) {
	long := strings.Repeat("a", 100*1024)
	scanner := newStdinScanner(strings.NewReader(long + "\n"))
	if !scanner.Scan() {
		t.Fatalf("expected long line to scan, err=%v", scanner.Err())
	}
	if scanner.Text() != long {
		t.Fatalf("long line length = %d, want %d", len(scanner.Text()), len(long))
	}
}

func TestNewStdinScannerReportsTooLongLine(t *testing.T) {
	scanner := newStdinScanner(strings.NewReader(strings.Repeat("a", maxAgentLineBytes+1) + "\n"))
	if scanner.Scan() {
		t.Fatal("expected oversized line to fail scanning")
	}
	if scanner.Err() == nil {
		t.Fatal("expected scanner error for oversized line, got nil")
	}
}

func TestBrowserCommandForPlatform(t *testing.T) {
	const url = "http://127.0.0.1:9120"
	cases := []struct {
		goos string
		want string
	}{
		{"windows", "rundll32"},
		{"darwin", "open"},
		{"linux", "xdg-open"},
		{"freebsd", "xdg-open"},
	}
	for _, tc := range cases {
		cmd := browserCommandFor(tc.goos, url)
		if len(cmd.Args) == 0 || cmd.Args[0] != tc.want {
			t.Fatalf("goos %s: opener = %v, want %q", tc.goos, cmd.Args, tc.want)
		}
		found := false
		for _, a := range cmd.Args {
			if a == url {
				found = true
			}
		}
		if !found {
			t.Fatalf("goos %s: opener args %v do not contain url", tc.goos, cmd.Args)
		}
	}
	win := browserCommandFor("windows", url)
	if len(win.Args) < 2 || win.Args[1] != "url.dll,FileProtocolHandler" {
		t.Fatalf("windows opener args = %v, want rundll32 url.dll handler", win.Args)
	}
}

func TestModeNeedsProjectRootAndPython(t *testing.T) {
	cases := []struct {
		mode       string
		wantRoot   bool
		wantPython bool
	}{
		{"agent", false, false},
		{"gateway", false, false},
		{"dashboard", true, true},
		{"cli", true, true},
		{"foundation", true, false},
		{"help", false, false},
		{"", false, false},
		{"unknown", false, false},
	}
	for _, tc := range cases {
		if got := modeNeedsProjectRoot(tc.mode); got != tc.wantRoot {
			t.Errorf("modeNeedsProjectRoot(%q) = %v, want %v", tc.mode, got, tc.wantRoot)
		}
		if got := modeNeedsPython(tc.mode); got != tc.wantPython {
			t.Errorf("modeNeedsPython(%q) = %v, want %v", tc.mode, got, tc.wantPython)
		}
	}
}

func TestParseModeDefaultsToAgent(t *testing.T) {
	mode, help, err := parseMode(nil)
	if err != nil || help || mode != "agent" {
		t.Fatalf("parseMode(nil) = (%q, %v, %v), want (agent, false, nil)", mode, help, err)
	}
}

func TestParseModeKnownModes(t *testing.T) {
	cases := []struct {
		arg  string
		want string
	}{
		{"--dashboard", "dashboard"},
		{"--tui", "dashboard"},
		{"--gateway", "gateway"},
		{"--cli", "cli"},
		{"--foundation", "foundation"},
	}
	for _, tc := range cases {
		mode, help, err := parseMode([]string{tc.arg})
		if err != nil || help || mode != tc.want {
			t.Errorf("parseMode(%q) = (%q, %v, %v), want (%q, false, nil)", tc.arg, mode, help, err, tc.want)
		}
	}
}

func TestParseModeHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		_, help, err := parseMode([]string{arg})
		if err != nil || !help {
			t.Errorf("parseMode(%q) help = %v, err = %v, want help with no error", arg, help, err)
		}
	}
}

func TestParseModeRejectsUnknownMode(t *testing.T) {
	for _, arg := range []string{"--dashbord", "--bogus", "dashboard", "-x"} {
		mode, help, err := parseMode([]string{arg})
		if err == nil {
			t.Errorf("parseMode(%q) = (%q, %v, nil), want unknown-mode error", arg, mode, help)
		}
	}
}

func TestPrintUsageListsModes(t *testing.T) {
	var b strings.Builder
	printUsage(&b)
	out := b.String()
	for _, want := range []string{"Usage: hermes-desktop", "--dashboard", "--gateway", "--cli", "--foundation", "--help"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage output missing %q:\n%s", want, out)
		}
	}
}

func TestDashboardArgsUsesCurrentSubcommand(t *testing.T) {
	got := dashboardArgs("9120")
	want := []string{"-m", "hermes_cli.main", "dashboard", "--port", "9120", "--no-open"}
	if len(got) != len(want) {
		t.Fatalf("dashboardArgs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dashboardArgs = %v, want %v", got, want)
		}
	}
	for _, a := range got {
		if a == "web" || a == "--tui" {
			t.Fatalf("dashboardArgs %v contains retired token %q (Python CLI rejects it)", got, a)
		}
	}
}

func TestWaitForDashboardReturnsFalseWhenNeverReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if waitForDashboard(srv.URL, 3, time.Millisecond) {
		t.Fatal("expected wait to report not ready")
	}
}
