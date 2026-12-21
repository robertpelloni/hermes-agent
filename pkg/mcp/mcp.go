package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// MaxRequestBytes caps an MCP JSON-RPC request body. Without a cap a
// network client can force the server to buffer an unbounded body.
const MaxRequestBytes = 2 << 20 // 2 MiB

// ToolHandler processes an MCP tool call.
type ToolHandler func(params map[string]interface{}) (interface{}, error)

// ToolDefinition describes a tool for the MCP list endpoint.
type ToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parameters  interface{} `json:"parameters"`
}

// Server implements an MCP (Model Context Protocol) server.
type Server struct {
	mu          sync.RWMutex
	name        string
	version     string
	tools       map[string]ToolHandler
	definitions map[string]ToolDefinition
}

// NewServer creates a new MCP server.
func NewServer(name, version string) *Server {
	return &Server{
		name:        name,
		version:     version,
		tools:       make(map[string]ToolHandler),
		definitions: make(map[string]ToolDefinition),
	}
}

// RegisterTool adds a tool to the server. It also records a bare
// definition so the tool appears in tools/list: without one, a tool
// registered here was callable via tools/call but undiscoverable,
// so MCP clients could never find it. An existing definition (from
// RegisterToolWithDefinition) is kept, not erased. The name is
// trimmed, and a blank name or nil handler is ignored (this
// signature has no error channel, matching the model registry's
// blank handling): storing either made a tool that listed under a
// name no normal lookup could address, or that only failed when
// called.
func (s *Server) RegisterTool(name string, handler ToolHandler) {
	name = strings.TrimSpace(name)
	if name == "" || handler == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools[name] = handler
	if _, ok := s.definitions[name]; !ok {
		s.definitions[name] = ToolDefinition{Name: name}
	}
	fmt.Printf("[hermes:mcp] Tool registered: %s\n", name)
}

// cloneDefinition returns a copy whose Parameters value is independent
// of the original, so a caller handle cannot rewrite the stored
// definition (served to network clients via tools/list) without the lock.
func cloneDefinition(def ToolDefinition) ToolDefinition {
	out := def
	out.Parameters = cloneParameterValue(def.Parameters)
	return out
}

func cloneParameterValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(val))
		for k, inner := range val {
			out[k] = cloneParameterValue(inner)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(val))
		for k, inner := range val {
			out[k] = inner
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(val))
		for i, inner := range val {
			out[i] = cloneParameterValue(inner)
		}
		return out
	case []string:
		out := make([]string, len(val))
		copy(out, val)
		return out
	case []byte:
		out := make([]byte, len(val))
		copy(out, val)
		return out
	default:
		return v
	}
}

// RegisterToolWithDefinition adds a tool with a full JSON description.
// The definition is copied on the way in, so later mutation of the
// caller's Parameters cannot rewrite the stored definition. The
// name is trimmed, and a blank name or nil handler is ignored, as
// in RegisterTool.
func (s *Server) RegisterToolWithDefinition(def ToolDefinition, handler ToolHandler) {
	def.Name = strings.TrimSpace(def.Name)
	if def.Name == "" || handler == nil {
		return
	}
	stored := cloneDefinition(def)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools[stored.Name] = handler
	s.definitions[stored.Name] = stored
	fmt.Printf("[hermes:mcp] Tool registered: %s (%s)\n", stored.Name, stored.Description)
}

// ListTools returns all registered tool definitions as copies, sorted by name.
func (s *Server) ListTools() []ToolDefinition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]ToolDefinition, 0, len(s.definitions))
	for _, def := range s.definitions {
		result = append(result, cloneDefinition(def))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// CallTool executes a tool by name. A panicking handler is recovered
// and returned as an error so ServeHTTP can answer with a JSON-RPC
// error instead of dropping the connection on a network client.
func (s *Server) CallTool(name string, params map[string]interface{}) (result interface{}, err error) {
	name = strings.TrimSpace(name)
	s.mu.RLock()
	handler, ok := s.tools[name]
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("tool not found: %s", name)
	}

	defer func() {
		if rec := recover(); rec != nil {
			result = nil
			err = fmt.Errorf("tool %s panicked: %v", name, rec)
		}
	}()
	return handler(params)
}

// ServeHTTP serves MCP tools over HTTP as a JSON-RPC endpoint.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
		ID      interface{}     `json:"id"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"error":   map[string]interface{}{"code": -32700, "message": "Parse error"},
			"id":      nil,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")

	// Notifications (methods prefixed "notifications/") never get a
	// JSON-RPC response: replying to one -- previously every
	// notification fell through to "Method not found" with a null id --
	// violates the protocol and confuses spec-following clients.
	if strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		// MCP lifecycle: a client must complete this handshake before
		// it will discover or call tools, so answering "Method not
		// found" made the server unusable to spec-following clients
		// even though tools/list and tools/call worked.
		protocolVersion := "2025-03-26"
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(req.Params, &initParams); err == nil && initParams.ProtocolVersion != "" {
			protocolVersion = initParams.ProtocolVersion
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"result": map[string]interface{}{
				"protocolVersion": protocolVersion,
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": s.name, "version": s.version},
			},
			"id": req.ID,
		})

	case "ping":
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"result":  map[string]interface{}{},
			"id":      req.ID,
		})

	case "tools/list":
		tools := s.ListTools()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"result":  map[string]interface{}{"tools": tools},
			"id":      req.ID,
		})

	case "tools/call":
		var callParams struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &callParams); err != nil || strings.TrimSpace(callParams.Name) == "" {
			// A malformed or nameless call must not fall through to
			// CallTool(""), which reported a misleading "tool not
			// found" for what is really a bad-params request.
			json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0",
				"error":   map[string]interface{}{"code": -32602, "message": "Invalid params"},
				"id":      req.ID,
			})
			return
		}

		result, err := s.CallTool(callParams.Name, callParams.Arguments)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"jsonrpc": "2.0",
				"error":   map[string]interface{}{"code": -32000, "message": err.Error()},
				"id":      req.ID,
			})
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"result":  map[string]interface{}{"content": result},
			"id":      req.ID,
		})

	default:
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"error":   map[string]interface{}{"code": -32601, "message": "Method not found"},
			"id":      req.ID,
		})
	}
}

// Start begins serving MCP requests on a given address.
func (s *Server) Start(address string) error {
	if address == "" {
		address = ":9090"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.ServeHTTP)

	fmt.Printf("[hermes:mcp] Server %s v%s listening on %s\n", s.name, s.version, address)
	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return server.ListenAndServe()
}
