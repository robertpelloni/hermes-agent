package lspclient

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteReadMessageFraming(t *testing.T) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	payload := []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if err := writeMessage(w, payload); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), "Content-Length: 40\r\n\r\n") {
		t.Fatalf("wire = %q, want Content-Length framed prefix", buf.String())
	}
	got, err := readMessage(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %s, want %s", got, payload)
	}
}

type fakeServer struct {
	methods chan string
	respond bool
}

// startFakeServer runs a framed LSP server on the other end of the
// pipes. It answers initialize (preceded by a notification, which the
// client must skip) and, when respond is set, any later request.
func startFakeServer(t *testing.T, respond bool) (*Client, *fakeServer) {
	t.Helper()
	clientInR, clientInW := io.Pipe()   // client -> server
	serverOutR, serverOutW := io.Pipe() // server -> client
	fs := &fakeServer{methods: make(chan string, 16), respond: respond}
	go func() {
		r := bufio.NewReader(clientInR)
		w := bufio.NewWriter(serverOutW)
		for {
			payload, err := readMessage(r)
			if err != nil {
				return
			}
			var req struct {
				ID     *int   `json:"id"`
				Method string `json:"method"`
			}
			if err := json.Unmarshal(payload, &req); err != nil {
				return
			}
			fs.methods <- req.Method
			switch {
			case req.Method == "initialize":
				note, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0", "method": "window/logMessage",
					"params": map[string]any{"type": 3, "message": "ready"},
				})
				if err := writeMessage(w, note); err != nil {
					return
				}
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0", "id": *req.ID,
					"result": map[string]any{"capabilities": map[string]any{}},
				})
				if err := writeMessage(w, resp); err != nil {
					return
				}
			case req.ID == nil:
				// Notification (initialized, didOpen): no response.
			case !fs.respond:
				// Stay silent so the client timeout can fire.
			default:
				resp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0", "id": *req.ID,
					"result": map[string]any{"echo": req.Method},
				})
				if err := writeMessage(w, resp); err != nil {
					return
				}
			}
		}
	}()
	c := &Client{nextID: 1, opened: map[string]bool{}}
	c.attach(clientInW, serverOutR)
	t.Cleanup(func() { _ = c.Close() })
	return c, fs
}

func expectMethods(t *testing.T, fs *fakeServer, want ...string) {
	t.Helper()
	for _, w := range want {
		select {
		case got := <-fs.methods:
			if got != w {
				t.Fatalf("server method = %q, want %q", got, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("server never received %q", w)
		}
	}
}

func TestCallPerformsHandshakeThenRequest(t *testing.T) {
	c, fs := startFakeServer(t, true)
	result, err := c.Call("workspace/symbol", map[string]any{"query": "Foo"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(result), `"echo":"workspace/symbol"`) {
		t.Fatalf("result = %s", result)
	}
	expectMethods(t, fs, "initialize", "initialized", "workspace/symbol")
}

func TestCallTimesOutWhenServerSilent(t *testing.T) {
	old := responseTimeout
	responseTimeout = 100 * time.Millisecond
	defer func() { responseTimeout = old }()
	c, _ := startFakeServer(t, false)
	if _, err := c.Call("workspace/symbol", map[string]any{"query": "Foo"}); err == nil ||
		!strings.Contains(err.Error(), "timeout") {
		t.Fatalf("err = %v, want timeout", err)
	}
}

func TestOpenDocumentSendsDidOpenOnce(t *testing.T) {
	c, fs := startFakeServer(t, true)
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := "file://" + filepath.ToSlash(path)
	if !strings.HasPrefix(uri, "file:///") {
		uri = "file:///" + strings.TrimPrefix(filepath.ToSlash(path), "/")
	}
	if err := c.OpenDocument(uri); err != nil {
		t.Fatal(err)
	}
	if err := c.OpenDocument(uri); err != nil {
		t.Fatal(err)
	}
	expectMethods(t, fs, "initialize", "initialized", "textDocument/didOpen")
	select {
	case extra := <-fs.methods:
		t.Fatalf("unexpected second server method %q", extra)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestURIToPathRejectsNonFile(t *testing.T) {
	if _, err := uriToPath("https://example.com/x.go"); err == nil {
		t.Fatal("want error for non-file URI")
	}
}
