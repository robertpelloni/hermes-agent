package tools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaRunNativeUsesGenerateEndpoint(t *testing.T) {
	var gotPath string
	var gotReq ollamaGenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"response\":\"hel\",\"done\":false}\n"))
		_, _ = w.Write([]byte("{\"response\":\"lo\",\"done\":true}\n"))
	}))
	defer srv.Close()

	t.Setenv("OLLAMA_HOST", srv.URL)

	out, err := ollamaRunNativeHandler(map[string]any{"model": "llama3", "prompt": "hi"}, nil)
	if err != nil {
		t.Fatalf("ollamaRunNativeHandler error: %v", err)
	}
	if out != "hello" {
		t.Fatalf("out = %v, want %q", out, "hello")
	}
	if gotPath != "/api/generate" {
		t.Fatalf("path = %q, want /api/generate", gotPath)
	}
	if gotReq.Model != "llama3" || gotReq.Prompt != "hi" || !gotReq.Stream {
		t.Fatalf("unexpected request payload: %+v", gotReq)
	}
}

func TestOllamaRunNativeCapsErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("x", 10000)))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	_, err := ollamaRunNativeHandler(map[string]any{"model": "m", "prompt": "hi"}, nil)
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
	wantMax := len("ollama returned 500: ") + maxOllamaErrorBytes
	if len(err.Error()) > wantMax {
		t.Fatalf("error length = %d, want <= %d", len(err.Error()), wantMax)
	}
}

func TestOllamaRunNativeLongStreamLine(t *testing.T) {
	long := strings.Repeat("a", 100000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "{\"response\":%q,\"done\":true}\n", long)
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	out, err := ollamaRunNativeHandler(map[string]any{"model": "m", "prompt": "hi"}, nil)
	if err != nil {
		t.Fatalf("ollamaRunNativeHandler error: %v", err)
	}
	if out != long {
		t.Fatalf("out length = %d, want %d", len(fmt.Sprint(out)), len(long))
	}
}

func TestOllamaRunNativeRejectsOversizedStream(t *testing.T) {
	chunk := strings.Repeat("a", 64*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 40; i++ {
			_, _ = fmt.Fprintf(w, "{\"response\":%q,\"done\":false}\n", chunk)
		}
		_, _ = w.Write([]byte("{\"response\":\"\",\"done\":true}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	if _, err := ollamaRunNativeHandler(map[string]any{"model": "m", "prompt": "hi"}, nil); err == nil {
		t.Fatal("expected error for streamed response over the cap, got nil")
	}
}

func TestOllamaRunNativeInStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"error\":\"model not found\"}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	if _, err := ollamaRunNativeHandler(map[string]any{"model": "m", "prompt": "hi"}, nil); err == nil {
		t.Fatal("expected error for in-stream ollama error, got nil")
	}
}

func TestOllamaRunNativeStreamWithoutDone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"response\":\"partial\",\"done\":false}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	if _, err := ollamaRunNativeHandler(map[string]any{"model": "m", "prompt": "hi"}, nil); err == nil {
		t.Fatal("expected error for stream ending without done, got nil (partial returned as success)")
	}
}

func TestOllamaRunNativeRejectsBlankModelAndPromptWithoutNetwork(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"response\":\"x\",\"done\":true}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"blank model", map[string]any{"model": "   ", "prompt": "hi"}, "'model'"},
		{"empty prompt", map[string]any{"model": "m", "prompt": ""}, "'prompt'"},
		{"blank prompt", map[string]any{"model": "m", "prompt": " \n"}, "'prompt'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ollamaRunNativeHandler(tc.args, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want error containing %s", err, tc.want)
			}
		})
	}
	if calls != 0 {
		t.Fatalf("server calls = %d, want 0 (validation must precede network)", calls)
	}
}

func TestOllamaRunNativeTrimsModelAndPrompt(t *testing.T) {
	var gotReq ollamaGenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotReq)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"response\":\"ok\",\"done\":true}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_HOST", srv.URL)
	if _, err := ollamaRunNativeHandler(map[string]any{"model": " llama3 ", "prompt": "  hi  "}, nil); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if gotReq.Model != "llama3" || gotReq.Prompt != "hi" {
		t.Fatalf("request = %+v, want trimmed model/prompt", gotReq)
	}
}

func TestOllamaBaseURL(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "")
	if got := ollamaBaseURL(); got != "http://127.0.0.1:11434" {
		t.Fatalf("default = %q", got)
	}
	t.Setenv("OLLAMA_HOST", "127.0.0.1:9999/")
	if got := ollamaBaseURL(); got != "http://127.0.0.1:9999" {
		t.Fatalf("host without scheme = %q", got)
	}
}
