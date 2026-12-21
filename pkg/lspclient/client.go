package lspclient

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxMessageBytes  = 16 << 20 // 16 MiB per framed message
	maxDocumentBytes = 2 << 20  // 2 MiB per didOpen document
)

// responseTimeout bounds one request, initialize included. A variable
// so tests can shrink it.
var responseTimeout = 30 * time.Second

// Client wraps a Content-Length framed JSON-RPC connection to an LSP
// server (e.g. gopls). It lazily starts the server and performs the
// initialize/initialized handshake on first use.
type Client struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	stdin       io.Closer
	wr          *bufio.Writer
	msgCh       chan incoming
	nextID      int
	transport   bool
	initialized bool
	opened      map[string]bool
	shutDown    bool
}

var (
	globalClient *Client
	clientOnce   sync.Once
)

// Get returns a singleton LSP client, creating it on first call.
func Get() *Client {
	clientOnce.Do(func() {
		globalClient = &Client{nextID: 1, opened: map[string]bool{}}
	})
	return globalClient
}

type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type incoming struct {
	ID     *int            `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// writeMessage writes one payload with LSP Content-Length framing.
func writeMessage(w *bufio.Writer, payload []byte) error {
	if len(payload) > maxMessageBytes {
		return fmt.Errorf("LSP message exceeds %d bytes", maxMessageBytes)
	}
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(payload)); err != nil {
		return err
	}
	if _, err := w.Write(payload); err != nil {
		return err
	}
	return w.Flush()
}

// readMessage reads one Content-Length framed payload.
func readMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				return nil, fmt.Errorf("invalid Content-Length %q", value)
			}
			length = n
		}
	}
	if length < 0 {
		return nil, errors.New("missing Content-Length header")
	}
	if length > maxMessageBytes {
		return nil, fmt.Errorf("LSP message exceeds %d bytes", maxMessageBytes)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// attach wires a reader/writer pair as the transport and starts the
// reader goroutine. Caller holds mu. Used by ensureRunning and tests.
func (c *Client) attach(stdin io.WriteCloser, stdout io.Reader) {
	c.stdin = stdin
	c.wr = bufio.NewWriter(stdin)
	c.msgCh = make(chan incoming, 32)
	c.transport = true
	if c.opened == nil {
		c.opened = map[string]bool{}
	}
	if c.nextID < 1 {
		c.nextID = 1
	}
	br := bufio.NewReader(stdout)
	go func() {
		defer close(c.msgCh)
		for {
			payload, err := readMessage(br)
			if err != nil {
				return
			}
			var msg incoming
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			c.msgCh <- msg
		}
	}()
}

// ensureRunningLocked starts the server if needed and performs the
// handshake once. Caller holds mu.
func (c *Client) ensureRunningLocked() error {
	if c.shutDown {
		return errors.New("lsp client is shut down")
	}
	if !c.transport {
		path, err := exec.LookPath("gopls")
		var cmd *exec.Cmd
		if err != nil {
			goPath, goErr := exec.LookPath("go")
			if goErr != nil {
				return fmt.Errorf("gopls not found and go tool unavailable: %w", err)
			}
			cmd = exec.Command(goPath, "tool", "gopls")
		} else {
			cmd = exec.Command(path)
		}
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return fmt.Errorf("failed to get stdin pipe: %w", err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return fmt.Errorf("failed to get stdout pipe: %w", err)
		}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to start LSP server: %w", err)
		}
		c.cmd = cmd
		c.attach(stdin, stdout)
	}
	if !c.initialized {
		if err := c.handshakeLocked(); err != nil {
			return err
		}
		c.initialized = true
	}
	return nil
}

func (c *Client) allocIDLocked() int {
	id := c.nextID
	c.nextID++
	return id
}

func (c *Client) sendLocked(payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writeMessage(c.wr, data)
}

// waitResponseLocked waits for the response to id, skipping
// notifications and server-to-client requests. Caller holds mu, so
// calls are serialized and a timeout cannot be masked by a Decode
// blocked in another goroutine.
func (c *Client) waitResponseLocked(id int, method string) (json.RawMessage, error) {
	timer := time.NewTimer(responseTimeout)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return nil, fmt.Errorf("timeout waiting for LSP response to %s", method)
		case msg, ok := <-c.msgCh:
			if !ok {
				return nil, fmt.Errorf("LSP server closed connection")
			}
			if msg.Method != "" || msg.ID == nil || *msg.ID != id {
				continue
			}
			if msg.Error != nil {
				return nil, fmt.Errorf("LSP error %d: %s", msg.Error.Code, msg.Error.Message)
			}
			return msg.Result, nil
		}
	}
}

func (c *Client) handshakeLocked() error {
	id := c.allocIDLocked()
	params := map[string]any{
		"processId": os.Getpid(),
		"rootUri":   nil,
		"capabilities": map[string]any{},
		"clientInfo":   map[string]string{"name": "hermes-agent"},
	}
	if err := c.sendLocked(request{JSONRPC: "2.0", ID: id, Method: "initialize", Params: params}); err != nil {
		return fmt.Errorf("failed to send initialize: %w", err)
	}
	if _, err := c.waitResponseLocked(id, "initialize"); err != nil {
		return err
	}
	if err := c.sendLocked(notification{JSONRPC: "2.0", Method: "initialized", Params: map[string]any{}}); err != nil {
		return fmt.Errorf("failed to send initialized: %w", err)
	}
	return nil
}

// Call sends a request to the LSP server and returns the raw result.
func (c *Client) Call(method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureRunningLocked(); err != nil {
		return nil, err
	}
	id := c.allocIDLocked()
	if err := c.sendLocked(request{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	return c.waitResponseLocked(id, method)
}

// OpenDocument sends textDocument/didOpen for uri once, reading the
// file from disk, so definition and diagnostic queries have content.
func (c *Client) OpenDocument(uri string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureRunningLocked(); err != nil {
		return err
	}
	if c.opened[uri] {
		return nil
	}
	path, err := uriToPath(uri)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("failed to open document: %w", err)
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, maxDocumentBytes+1))
	if err != nil {
		return err
	}
	if len(content) > maxDocumentBytes {
		return fmt.Errorf("document exceeds %d bytes", maxDocumentBytes)
	}
	params := map[string]any{
		"textDocument": map[string]any{
			"uri":        uri,
			"languageId": languageID(path),
			"version":    1,
			"text":       string(content),
		},
	}
	if err := c.sendLocked(notification{JSONRPC: "2.0", Method: "textDocument/didOpen", Params: params}); err != nil {
		return fmt.Errorf("failed to send didOpen: %w", err)
	}
	c.opened[uri] = true
	return nil
}

func uriToPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", fmt.Errorf("'uri' must be a file:// URI")
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		return "", err
	}
	// Windows file URIs look like file:///C:/path.
	if len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	if u.Host != "" && u.Host != "localhost" {
		p = "//" + u.Host + p
	}
	return filepath.FromSlash(p), nil
}

func languageID(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts":
		return "typescript"
	case ".js":
		return "javascript"
	case ".rs":
		return "rust"
	default:
		return "plaintext"
	}
}

// Close terminates the LSP server process.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shutDown {
		return nil
	}
	c.shutDown = true
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_, _ = c.cmd.Process.Wait()
	}
	return nil
}

// Helper to build LSP position parameter.
func buildPosition(line, character int) map[string]int {
	return map[string]int{"line": line, "character": character}
}

// Helper to build TextDocumentIdentifier.
func buildTextDocument(uri string) map[string]string {
	return map[string]string{"uri": uri}
}
