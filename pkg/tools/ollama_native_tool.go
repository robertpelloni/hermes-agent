package tools

import (
    "bufio"
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "os"
    "strings"
    "time"

    "github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

// OllamaRunNative sends a prompt directly to a local Ollama server via its HTTP API.
// It streams the response and returns the full concatenated text.
func init() {
    toolregistry.Global().Register(&toolregistry.Tool{
        Name:        "ollama_run_native",
        Description: "Run a prompt against a local Ollama model without invoking the external binary.",
        Category:    "llm",
        Parameters: map[string]any{
            "model":  map[string]string{"type": "string", "description": "Name of the Ollama model (e.g. llama3)"},
            "prompt": map[string]string{"type": "string", "description": "User prompt"},
        },
        Handler: ollamaRunNativeHandler,
        Native:  true,
    })
}

// Request payload for Ollama's /api/generate endpoint. The prompt/stream
// fields and the streamed response field belong to /api/generate; /api/chat
// takes a messages array and returns message.content instead.
type ollamaGenerateRequest struct {
    Model  string `json:"model"`
    Prompt string `json:"prompt"`
    Stream bool   `json:"stream"`
}

type ollamaGenerateChunk struct {
    Response string `json:"response"`
    Done     bool   `json:"done"`
    Error    string `json:"error"`
}

const maxOllamaErrorBytes = 4096

const maxOllamaOutputBytes = 2 << 20 // 2 MiB of streamed response text

func ollamaBaseURL() string {
    host := strings.TrimSpace(os.Getenv("OLLAMA_HOST"))
    if host == "" {
        return "http://127.0.0.1:11434"
    }
    if !strings.Contains(host, "://") {
        host = "http://" + host
    }
    return strings.TrimRight(host, "/")
}

func ollamaRunNativeHandler(args map[string]any, ctx map[string]any) (any, error) {
    modelRaw, ok := args["model"]
    if !ok {
        return nil, fmt.Errorf("missing 'model'")
    }
    model, ok := modelRaw.(string)
    if !ok || strings.TrimSpace(model) == "" {
        return nil, fmt.Errorf("'model' must be a non‑empty string")
    }
    model = strings.TrimSpace(model)
    promptRaw, ok := args["prompt"]
    if !ok {
        return nil, fmt.Errorf("missing 'prompt'")
    }
    prompt, ok := promptRaw.(string)
    if !ok {
        return nil, fmt.Errorf("'prompt' must be a string")
    }
    prompt = strings.TrimSpace(prompt)
    if prompt == "" {
        return nil, fmt.Errorf("'prompt' must be a non-empty string")
    }

    // Build request JSON
    reqBody, err := json.Marshal(ollamaGenerateRequest{Model: model, Prompt: prompt, Stream: true})
    if err != nil {
        return nil, fmt.Errorf("json marshal: %w", err)
    }

    // Use a short‑lived context with timeout (30s default)
    cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    endpoint := fmt.Sprintf("%s/api/generate", ollamaBaseURL())
    request, err := http.NewRequestWithContext(cctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
    if err != nil {
        return nil, fmt.Errorf("create request: %w", err)
    }
    request.Header.Set("Content-Type", "application/json")

    resp, err := http.DefaultClient.Do(request)
    if err != nil {
        return nil, fmt.Errorf("ollama request failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        // Read a capped body for a more helpful error message.
        b, _ := io.ReadAll(io.LimitReader(resp.Body, maxOllamaErrorBytes+1))
        if len(b) > maxOllamaErrorBytes {
            b = b[:maxOllamaErrorBytes]
        }
        return nil, fmt.Errorf("ollama returned %d: %s", resp.StatusCode, string(b))
    }

    // Stream response line‑by‑line. Each line is a JSON object.
    scanner := bufio.NewScanner(resp.Body)
    scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
    var buf bytes.Buffer
    sawDone := false
    for scanner.Scan() {
        line := scanner.Bytes()
        if len(line) == 0 {
            continue
        }
        var chunk ollamaGenerateChunk
        if err := json.Unmarshal(line, &chunk); err != nil {
            // If we cannot unmarshal we treat it as raw text fallback.
            if buf.Len()+len(line) > maxOllamaOutputBytes {
                return nil, fmt.Errorf("ollama response exceeds %d bytes", maxOllamaOutputBytes)
            }
            buf.Write(line)
            continue
        }
        // Ollama reports failures in-stream as {"error": "..."} with
        // HTTP 200; ignoring that field returned empty success.
        if chunk.Error != "" {
            return nil, fmt.Errorf("ollama error: %s", chunk.Error)
        }
        if buf.Len()+len(chunk.Response) > maxOllamaOutputBytes {
            return nil, fmt.Errorf("ollama response exceeds %d bytes", maxOllamaOutputBytes)
        }
        buf.WriteString(chunk.Response)
        if chunk.Done {
            sawDone = true
            break
        }
    }
    if err := scanner.Err(); err != nil {
        return nil, fmt.Errorf("reading stream: %w", err)
    }
    if !sawDone {
        return nil, fmt.Errorf("ollama stream ended without done (partial response: %d bytes)", buf.Len())
    }
    return buf.String(), nil
}
