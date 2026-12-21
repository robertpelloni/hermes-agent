package tools

import (
    "fmt"
    "math"

    "github.com/robertpelloni/hermes-agent/pkg/lspclient"
    "github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

func init() {
    toolregistry.Global().Register(&toolregistry.Tool{
        Name:        "lsp",
        Description: "Query a Language Server (gopls) for code intelligence. Supports 'definition', 'diagnostics', and 'symbol' methods.",
        Category:    "code_intelligence",
        Parameters: map[string]any{
            "method":    map[string]string{"type": "string", "description": "Operation: 'definition', 'diagnostics', 'symbol'"},
            "uri":       map[string]string{"type": "string", "description": "File URI (e.g., file:///path/to/file.go)"},
            "line":      map[string]string{"type": "integer", "description": "Line number (0‑based, required for 'definition')"},
            "character": map[string]string{"type": "integer", "description": "Character offset (0‑based, required for 'definition')"},
            "query":     map[string]string{"type": "string", "description": "Search query (required for 'symbol')"},
        },
        Handler: lspHandler,
        Native:  true,
    })
}

const maxIntValue = int(^uint(0) >> 1)

// parseLSPPosition validates one LSP position component (line or
// character). Positions are 0-based non-negative integers, but model
// JSON numbers arrive as float64, and the previous int(f) conversion
// silently truncated 1.9 to 1 and passed -1 through, so gopls answered
// for the wrong location instead of the tool reporting bad input.
func parseLSPPosition(name string, raw any) (int, error) {
    switch v := raw.(type) {
    case int:
        if v < 0 {
            return 0, fmt.Errorf("'%s' must be a non-negative integer", name)
        }
        return v, nil
    case int64:
        if v < 0 || v > int64(maxIntValue) {
            return 0, fmt.Errorf("'%s' must be a non-negative integer", name)
        }
        return int(v), nil
    case float64:
        if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v != math.Trunc(v) || v > float64(maxIntValue) {
            return 0, fmt.Errorf("'%s' must be a non-negative integer", name)
        }
        return int(v), nil
    default:
        return 0, fmt.Errorf("'%s' must be an integer", name)
    }
}

func lspHandler(args map[string]any, ctx map[string]any) (any, error) {
    methodRaw, ok := args["method"]
    if !ok {
        return nil, fmt.Errorf("missing 'method' argument")
    }
    method, ok := methodRaw.(string)
    if !ok {
        return nil, fmt.Errorf("'method' must be a string")
    }

    client := lspclient.Get()

    switch method {
    case "definition":
        uriRaw, ok := args["uri"]
        if !ok {
            return nil, fmt.Errorf("missing 'uri' for definition")
        }
        uri, ok := uriRaw.(string)
        if !ok {
            return nil, fmt.Errorf("'uri' must be a string")
        }
        lineRaw, ok := args["line"]
        if !ok {
            return nil, fmt.Errorf("missing 'line' for definition")
        }
        line, err := parseLSPPosition("line", lineRaw)
        if err != nil {
            return nil, err
        }
        charRaw, ok := args["character"]
        if !ok {
            return nil, fmt.Errorf("missing 'character' for definition")
        }
        character, err := parseLSPPosition("character", charRaw)
        if err != nil {
            return nil, err
        }
        if err := client.OpenDocument(uri); err != nil {
            return nil, err
        }
        params := map[string]any{
            "textDocument": map[string]string{"uri": uri},
            "position":     map[string]int{"line": line, "character": character},
        }
        result, err := client.Call("textDocument/definition", params)
        if err != nil {
            return nil, err
        }
        return string(result), nil

    case "diagnostics":
        uriRaw, ok := args["uri"]
        if !ok {
            return nil, fmt.Errorf("missing 'uri' for diagnostics")
        }
        uri, ok := uriRaw.(string)
        if !ok {
            return nil, fmt.Errorf("'uri' must be a string")
        }
        if err := client.OpenDocument(uri); err != nil {
            return nil, err
        }
        // Request workspace diagnostics (gopls specific) or use textDocument/publishDiagnostics.
        params := map[string]any{
            "textDocument": map[string]string{"uri": uri},
        }
        result, err := client.Call("textDocument/diagnostic", params)
        if err != nil {
            return nil, err
        }
        return string(result), nil

    case "symbol":
        queryRaw, ok := args["query"]
        if !ok {
            return nil, fmt.Errorf("missing 'query' for symbol")
        }
        query, ok := queryRaw.(string)
        if !ok {
            return nil, fmt.Errorf("'query' must be a string")
        }
        params := map[string]any{"query": query}
        result, err := client.Call("workspace/symbol", params)
        if err != nil {
            return nil, err
        }
        return string(result), nil

    default:
        return nil, fmt.Errorf("unsupported LSP method: %s", method)
    }
}