package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/robertpelloni/hermes-agent/pkg/agent"
	"github.com/robertpelloni/hermes-agent/pkg/adapters"
	"github.com/robertpelloni/hermes-agent/pkg/assimilation"
	"github.com/robertpelloni/hermes-agent/pkg/compat"
	"github.com/robertpelloni/hermes-agent/pkg/gateway"
	"github.com/robertpelloni/hermes-agent/pkg/mcp"
	"github.com/robertpelloni/hermes-agent/pkg/memory"
	"github.com/robertpelloni/hermes-agent/pkg/modelregistry"
	"github.com/robertpelloni/hermes-agent/pkg/orchestration"
	"github.com/robertpelloni/hermes-agent/pkg/plugin"
	"github.com/robertpelloni/hermes-agent/pkg/repomap"
)

func findPython() (string, error) {
	root := findProjectRoot()
	candidates := []string{
		filepath.Join(root, ".venv", "Scripts", "python.exe"),
		filepath.Join(root, "venv", "Scripts", "python.exe"),
		filepath.Join(root, ".venv", "bin", "python"),
		filepath.Join(root, "venv", "bin", "python"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return exec.LookPath("python")
}

func findProjectRoot() string {
	d, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(d, "hermes_cli")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

// dashboardProbeClient bounds every dashboard readiness probe, so a
// listener that accepts a connection but never responds cannot hang
// the launcher forever (the previous http.Get had no timeout).
var dashboardProbeClient = &http.Client{Timeout: 2 * time.Second}

func dashboardBaseURL(port string) string {
	return fmt.Sprintf("http://127.0.0.1:%s", port)
}

// dashboardReadyAt reports whether the dashboard at baseURL answers
// with HTTP 200. Any error or non-200 status means not ready.
func dashboardReadyAt(baseURL string) bool {
	resp, err := dashboardProbeClient.Get(baseURL)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// maxAgentLineBytes caps one interactive agent input line. The
// default Scanner limit (64 KiB) silently ended the REPL on a long
// pasted prompt, because Scan returned false and Err was never read.
const maxAgentLineBytes = 1024 * 1024

func newStdinScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxAgentLineBytes)
	return scanner
}

// dashboardArgs builds the Python dashboard invocation. The Python
// CLI renamed its web-UI subcommand from "web" to "dashboard" and
// dropped the "--tui" flag; spawning "web" exits instantly with
// "'web' is not a `hermes` command" and the dashboard never binds, so
// the launcher timed out waiting for a server that never started.
// --no-open keeps browser opening with the launcher (openBrowser).
func dashboardArgs(port string) []string {
	return []string{"-m", "hermes_cli.main", "dashboard", "--port", port, "--no-open"}
}

// waitForDashboard probes baseURL up to attempts times and reports
// whether it ever became ready, so the caller can fail instead of
// claiming readiness for a server that never came up.
func waitForDashboard(baseURL string, attempts int, interval time.Duration) bool {
	for i := 0; i < attempts; i++ {
		if dashboardReadyAt(baseURL) {
			return true
		}
		if i+1 < attempts {
			fmt.Print(".")
			time.Sleep(interval)
		}
	}
	return false
}

// dashboardReadyTimeout bounds the launcher's wait for a dashboard it
// spawned. First run builds the web UI (Node deps + vite) before the
// server binds, which takes minutes; the previous 60s window timed
// out even though the process was healthy and still starting.
const dashboardReadyTimeout = 5 * time.Minute

// waitForDashboardProcess probes until the dashboard is ready, the
// spawned process exits, or timeout elapses. A process that died
// (bad args, missing deps) fails fast instead of burning the whole
// window waiting for a server that will never come up.
func waitForDashboardProcess(baseURL string, exited <-chan error, timeout, interval time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if dashboardReadyAt(baseURL) {
			return true
		}
		select {
		case <-exited:
			// One last probe: the server may have bound just
			// before exiting (e.g. port conflict handoff).
			return dashboardReadyAt(baseURL)
		default:
		}
		if time.Now().After(deadline) {
			return false
		}
		fmt.Print(".")
		time.Sleep(interval)
	}
}

// browserCommandFor returns the OS opener command for url. The
// previous form keyed off the OS environment variable and fell back
// to xdg-open everywhere else, so on macOS (no xdg-open, and OS is
// usually unset) the browser never opened and the discarded Start
// error hid the failure; the same fallback could fire on Windows
// when OS was unset. runtime.GOOS is the reliable source.
func browserCommandFor(goos, url string) *exec.Cmd {
	switch goos {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		return exec.Command("open", url)
	default:
		return exec.Command("xdg-open", url)
	}
}

// modeNeedsProjectRoot reports whether a launcher mode uses the
// Python project checkout. Agent and gateway modes are pure Go: they
// never read root, so requiring it made the launcher exit with
// "could not find project root" when run outside a checkout (for
// example a copied desktop binary) even though the requested mode
// could have run.
func modeNeedsProjectRoot(mode string) bool {
	switch mode {
	case "dashboard", "cli", "foundation":
		return true
	}
	return false
}

// modeNeedsPython reports whether a launcher mode launches a Python
// entry point. Only the dashboard and CLI modes do; the pure-Go agent,
// gateway, and foundation modes must not fail on a machine (or
// directory) with no Python interpreter or venv.
func modeNeedsPython(mode string) bool {
	switch mode {
	case "dashboard", "cli":
		return true
	}
	return false
}

// parseMode resolves the launcher mode from the first command-line
// argument (args excludes the program name). No argument means the
// default agent mode. An unrecognized argument is an error: the
// previous form silently fell back to agent mode, so a typo such as
// --dashbord started the interactive agent instead of the dashboard
// the user asked for, with no hint that the flag was ignored.
func parseMode(args []string) (mode string, help bool, err error) {
	if len(args) == 0 {
		return "agent", false, nil
	}
	switch args[0] {
	case "--dashboard", "--tui":
		return "dashboard", false, nil
	case "--gateway":
		return "gateway", false, nil
	case "--cli":
		return "cli", false, nil
	case "--foundation":
		return "foundation", false, nil
	case "--help", "-h":
		return "", true, nil
	default:
		return "", false, fmt.Errorf("unknown mode %q", args[0])
	}
}

// printUsage writes the launcher usage text to w.
func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: hermes-desktop [mode]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Modes (default: agent):")
	fmt.Fprintln(w, "  (no flags)     Agent mode – run the Go agent interactively")
	fmt.Fprintln(w, "  --dashboard    Start the Python web dashboard with embedded TUI")
	fmt.Fprintln(w, "  --tui          Start the Python TUI (same as --dashboard)")
	fmt.Fprintln(w, "  --gateway      Gateway-only mode (no dashboard)")
	fmt.Fprintln(w, "  --cli          Launch the Python CLI")
	fmt.Fprintln(w, "  --foundation   Show integrated feature inventory")
	fmt.Fprintln(w, "  --help         Show this help")
}

func openBrowser(url string) {
	if err := browserCommandFor(runtime.GOOS, url).Start(); err != nil {
		log.Printf("could not open browser at %s: %v (open it manually)", url, err)
	}
}

func main() {
	fmt.Println("hermes desktop -- the self-improving ai agent")
	fmt.Println()

	// ----- mode handling ---------------------------------------------------
	// default mode runs the Go agent interactively (see parseMode).
	// optional flags allow launching only specific harnesses.
	mode, help, err := parseMode(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "hermes-desktop: %v\n\n", err)
		printUsage(os.Stderr)
		os.Exit(2)
	}
	if help {
		printUsage(os.Stdout)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Resolve the checkout and Python only for modes that use them.
	// Agent and gateway modes are pure Go and return or run without
	// either, so resolving them unconditionally made those modes fail
	// outside a checkout or without Python for no benefit.
	var root, py string
	if modeNeedsProjectRoot(mode) {
		root = findProjectRoot()
		if root == "" {
			log.Fatal("could not find project root (hermes_cli/ not found)")
		}
		fmt.Printf("  project: %s\n", root)
	}
	if modeNeedsPython(mode) {
		var err error
		py, err = findPython()
		if err != nil {
			log.Fatalf("could not locate python: %v", err)
		}
		fmt.Printf("  python:  %s\n", py)
	}
	if root != "" || py != "" {
		fmt.Println()
	}

	port := os.Getenv("HERMES_PORT")
	if port == "" {
		port = "9120"
	}

	// --------- harness specific branches ---------------------------------
	switch mode {
	case "dashboard", "tui":
		// Dashboard (or TUI) mode – same launch path, the Python web server
		// always serves the TUI when `--tui` flag is passed.
		url := dashboardBaseURL(port)
		dashRunning := dashboardReadyAt(url)
		if dashRunning {
			fmt.Printf("  dashboard already running on %s\n", url)
		}

		var dashboardCmd *exec.Cmd
		if !dashRunning {
			args := dashboardArgs(port)
			fmt.Printf("  starting dashboard on %s ...\n", url)

			dashboardCmd = exec.CommandContext(ctx, py, args...)
			dashboardCmd.Dir = root
			dashboardCmd.Stdout = os.Stdout
			dashboardCmd.Stderr = os.Stderr
			dashboardCmd.Env = os.Environ()

			if err := dashboardCmd.Start(); err != nil {
				log.Fatalf("failed to start dashboard: %v", err)
			}

			exited := make(chan error, 1)
			go func() { exited <- dashboardCmd.Wait() }()

			fmt.Print("  waiting for server")
			if !waitForDashboardProcess(url, exited, dashboardReadyTimeout, 1*time.Second) {
				fmt.Println()
				log.Fatalf("dashboard did not become ready at %s within %s; not opening browser", url, dashboardReadyTimeout)
			}
			fmt.Println()
		}
		fmt.Printf("\n  dashboard ready at %s\n", url)
		fmt.Println()

		openBrowser(url)

	case "gateway":
		// Gateway‑only mode – do **not** start the Python dashboard.
		fmt.Println("starting in gateway‑only mode (no Python dashboard)")

	case "cli":
		// Direct Python CLI mode – runs `hermes_cli.main cli`.
		fmt.Println("launching hermes CLI (python) …")
		cliCmd := exec.CommandContext(ctx, py, "-m", "hermes_cli.main", "cli")
		cliCmd.Dir = root
		cliCmd.Stdout = os.Stdout
		cliCmd.Stderr = os.Stderr
		cliCmd.Env = os.Environ()
		if err := cliCmd.Start(); err != nil {
			log.Fatalf("failed to start hermes CLI: %v", err)
		}
		defer cliCmd.Process.Kill()

	case "agent":
		// Agent mode – run the Go agent interactively via stdin/stdout.
		fmt.Println("running Go agent interactively. type '/quit' or '/exit' to stop.")
		ag := agent.New(agent.DefaultConfig())
		if err := ag.Run(ctx); err != nil {
			log.Printf("agent run error: %v", err)
		}
		scanner := newStdinScanner(os.Stdin)
		for {
			fmt.Print("\n> ")
			if !scanner.Scan() {
				break
			}
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			if line == "/quit" || line == "/exit" {
				fmt.Println("exiting agent")
				break
			}
			resp, err := ag.HandleMessage(ctx, "cli", "local", line)
			if err != nil {
				fmt.Printf("Error: %v\n", err)
			} else {
				fmt.Println(resp)
			}
		}
		if err := scanner.Err(); err != nil {
			fmt.Printf("input error: %v\n", err)
		}
		return

	case "foundation":
		// Foundation mode – exposes integrated features from pi-mono and hyperharness.
		fmt.Println("foundation mode – integrated features from pi-mono and hyperharness")
		fmt.Println()
		
		// Show tool parity catalog
		catalog := compat.DefaultCatalog()
		fmt.Println(catalog.Summary())
		
		// Show provider routing info
		fmt.Println("\nProvider Routing:")
		fmt.Println(adapters.FormatProviderInfo())
		
		// Show repo map if possible
		fmt.Println("\nRepo Map (top 10 files):")
		result, err := repomap.Generate(repomap.Options{
			BaseDir:  root,
			MaxFiles: 10,
		})
		if err != nil {
			fmt.Printf("  (error generating: %v)\n", err)
		} else {
			for _, f := range result.Files {
				fmt.Printf("  %s (%d lines) – %s\n", f.Path, f.Lines, f.Reason)
			}
		}
		
		// Show model registry status
		fmt.Println("\nModel Registry:")
		mr := modelregistry.NewModelRegistry()
		fmt.Println(mr.FormatProviderStatus())
		
		// Show assimilation inventory
		fmt.Println("\nAssimilation Inventory:")
		fmt.Println(assimilation.FormatInventory())
		
		// Demo plan generation
		fmt.Println("\nSample Execution Plan:")
		planReq := orchestration.PlanRequest{
			Prompt:       "List all Go files in this repository and summarize their purpose.",
			IncludeRepo:  true,
			MaxRepoFiles: 8,
		}
		plan, err := orchestration.BuildPlan(planReq)
		if err != nil {
			fmt.Printf("  (error generating plan: %v)\n", err)
		} else {
			fmt.Println(plan.FormatPlan())
		}
		
	}

	// ----- common subsystem initialization -----------------------------------
	memStore := memory.NewStore()
	mcpServer := mcp.NewServer("hermes-agent-go", "0.1.0")
	pluginMgr := plugin.NewManager()
	if discovered, err := pluginMgr.Discover(); err == nil && len(discovered) > 0 {
		fmt.Printf("  plugins discovered: %v\n", discovered)
	}

	ag := agent.New(agent.DefaultConfig())

	// Start MCP server in background
	go func() {
		mcpAddr := os.Getenv("HERMES_MCP_PORT")
		if mcpAddr == "" {
			mcpAddr = ":9090"
		}
		fmt.Printf("  MCP server starting on %s...\n", mcpAddr)
		if err := mcpServer.Start(mcpAddr); err != nil {
			log.Printf("MCP server error: %v", err)
		}
	}()

	gw := gateway.New(ag)
	if err := gw.Start(ctx); err != nil {
		log.Printf("gateway warning: %v", err)
	}

	fmt.Println("press ctrl+c to stop")
	fmt.Println()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	fmt.Println()
	fmt.Println("shutting down...")
	cancel()
	memStore.Close()
	gw.Stop()
	fmt.Println("done.")
}
