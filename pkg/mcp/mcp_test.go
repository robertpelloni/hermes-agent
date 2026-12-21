package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServeHTTPToolsListSmallRequest(t *testing.T) {
	s := NewServer("test", "1")
	s.RegisterToolWithDefinition(ToolDefinition{Name: "echo", Description: "echo"}, func(params map[string]interface{}) (interface{}, error) {
		return params, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/list","id":1}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"echo"`) {
		t.Fatalf("body missing tool name: %s", rec.Body.String())
	}
}

func TestServeHTTPRejectsOversizedBody(t *testing.T) {
	s := NewServer("test", "1")
	called := false
	s.RegisterTool("echo", func(params map[string]interface{}) (interface{}, error) {
		called = true
		return params, nil
	})
	big := strings.Repeat("a", MaxRequestBytes+1)
	body := `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"echo","arguments":{"x":"` + big + `"}},"id":1}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("handler was called for oversized request")
	}
}

func TestCallToolRecoversHandlerPanic(t *testing.T) {
	s := NewServer("test", "1")
	s.RegisterTool("boom", func(map[string]interface{}) (interface{}, error) {
		panic("bad tool input")
	})
	got, err := s.CallTool("boom", map[string]interface{}{})
	if err == nil || !strings.Contains(err.Error(), "boom panicked") {
		t.Fatalf("err = %v, want boom panicked error", err)
	}
	if got != nil {
		t.Fatalf("result = %v, want nil", got)
	}
}

func TestServeHTTPToolsCallPanicReturnsRPCError(t *testing.T) {
	s := NewServer("test", "1")
	s.RegisterTool("boom", func(map[string]interface{}) (interface{}, error) {
		panic("bad tool input")
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"boom","arguments":{}},"id":7}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "boom panicked") {
		t.Fatalf("body missing panic error: %s", rec.Body.String())
	}
}

func TestRegisterToolWithDefinitionCopiesCallerParameters(t *testing.T) {
	s := NewServer("test", "1")
	params := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"x": map[string]interface{}{"type": "string"},
		},
		"required": []interface{}{"x"},
	}
	s.RegisterToolWithDefinition(ToolDefinition{Name: "echo", Description: "echo", Parameters: params}, func(params map[string]interface{}) (interface{}, error) {
		return params, nil
	})
	// Mutate the caller's handle in every shared layer.
	params["type"] = "mutated"
	params["properties"].(map[string]interface{})["x"].(map[string]interface{})["type"] = "mutated"
	params["required"].([]interface{})[0] = "mutated"

	got := s.ListTools()
	if len(got) != 1 {
		t.Fatalf("ListTools len = %d, want 1", len(got))
	}
	p, ok := got[0].Parameters.(map[string]interface{})
	if !ok {
		t.Fatalf("Parameters type = %T, want map[string]interface{}", got[0].Parameters)
	}
	if p["type"] != "object" {
		t.Fatalf("stored type = %v, want object (caller mutation leaked)", p["type"])
	}
	if p["properties"].(map[string]interface{})["x"].(map[string]interface{})["type"] != "string" {
		t.Fatal("stored nested property type was rewritten by caller mutation")
	}
	if p["required"].([]interface{})[0] != "x" {
		t.Fatal("stored required slice was rewritten by caller mutation")
	}
}

func TestListToolsReturnsCopies(t *testing.T) {
	s := NewServer("test", "1")
	s.RegisterToolWithDefinition(ToolDefinition{Name: "echo", Parameters: map[string]interface{}{"type": "object"}}, func(params map[string]interface{}) (interface{}, error) {
		return params, nil
	})
	first := s.ListTools()
	first[0].Parameters.(map[string]interface{})["type"] = "mutated"
	second := s.ListTools()
	if second[0].Parameters.(map[string]interface{})["type"] != "object" {
		t.Fatal("ListTools returned a handle that rewrites the stored definition")
	}
}

func TestListToolsSortedByName(t *testing.T) {
	s := NewServer("test", "1")
	handler := func(params map[string]interface{}) (interface{}, error) { return params, nil }
	s.RegisterToolWithDefinition(ToolDefinition{Name: "zeta"}, handler)
	s.RegisterToolWithDefinition(ToolDefinition{Name: "alpha"}, handler)
	got := s.ListTools()
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "zeta" {
		t.Fatalf("ListTools order = %v, want [alpha zeta]", got)
	}
}

func TestReusedListHandleReRegisteredStaysIsolated(t *testing.T) {
	s1 := NewServer("test", "1")
	handler := func(params map[string]interface{}) (interface{}, error) { return params, nil }
	s1.RegisterToolWithDefinition(ToolDefinition{Name: "echo", Parameters: map[string]interface{}{"type": "object"}}, handler)
	fetched := s1.ListTools()[0]

	s2 := NewServer("test", "1")
	s2.RegisterToolWithDefinition(fetched, handler)
	// Mutate the reused handle after re-registering it under its own name.
	fetched.Parameters.(map[string]interface{})["type"] = "mutated"
	fetched.Description = "mutated"

	for _, srv := range []*Server{s1, s2} {
		got := srv.ListTools()[0]
		if got.Parameters.(map[string]interface{})["type"] != "object" {
			t.Fatal("reused handle mutation rewrote a stored definition")
		}
	}
	if s2.ListTools()[0].Description == "mutated" {
		t.Fatal("reused handle description mutation rewrote stored definition")
	}
}

func TestRegisterToolIsListed(t *testing.T) {
	s := NewServer("test", "1")
	handler := func(params map[string]interface{}) (interface{}, error) { return params, nil }
	s.RegisterTool("plain", handler)
	got := s.ListTools()
	if len(got) != 1 || got[0].Name != "plain" {
		t.Fatalf("ListTools = %v, want the plain-registered tool listed", got)
	}
	// A definition registered afterwards must not be erased by RegisterTool.
	s.RegisterToolWithDefinition(ToolDefinition{Name: "described", Description: "kept"}, handler)
	s.RegisterTool("described", handler)
	for _, def := range s.ListTools() {
		if def.Name == "described" && def.Description != "kept" {
			t.Fatal("RegisterTool erased an existing definition")
		}
	}
}

func TestServeHTTPToolsCallRejectsInvalidParams(t *testing.T) {
	s := NewServer("test", "1")
	called := false
	s.RegisterTool("echo", func(params map[string]interface{}) (interface{}, error) {
		called = true
		return params, nil
	})
	cases := map[string]string{
		"wrong-typed name": `{"jsonrpc":"2.0","method":"tools/call","params":{"name":123,"arguments":{}},"id":3}`,
		"missing name":     `{"jsonrpc":"2.0","method":"tools/call","params":{"arguments":{}},"id":3}`,
		"params not object": `{"jsonrpc":"2.0","method":"tools/call","params":[1,2],"id":3}`,
	}
	for label, body := range cases {
		called = false
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200; body=%s", label, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Invalid params") {
			t.Fatalf("%s: body = %s, want Invalid params error", label, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "tool not found") {
			t.Fatalf("%s: body = %s, must not report tool not found for bad params", label, rec.Body.String())
		}
		if called {
			t.Fatalf("%s: handler was called for invalid params", label)
		}
	}
}

func TestServeHTTPInitializeHandshake(t *testing.T) {
	s := NewServer("test", "1")
	body := `{"jsonrpc":"2.0","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}},"id":1}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"protocolVersion":"2025-06-18"`, `"name":"test"`, `"version":"1"`, `"tools":{}`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("initialize body = %s, want it to contain %s", rec.Body.String(), want)
		}
	}
	// No requested version falls back to the server's default.
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"initialize","id":2}`))
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"protocolVersion":"2025-03-26"`) {
		t.Fatalf("initialize without version body = %s, want default protocolVersion", rec.Body.String())
	}
}

func TestServeHTTPPing(t *testing.T) {
	s := NewServer("test", "1")
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"ping","id":9}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"result":{}`) || !strings.Contains(rec.Body.String(), `"id":9`) {
		t.Fatalf("ping body = %s, want empty result with id 9", rec.Body.String())
	}
}

func TestServeHTTPNotificationGetsNoRPCResponse(t *testing.T) {
	s := NewServer("test", "1")
	for _, method := range []string{"notifications/initialized", "notifications/cancelled"} {
		body := `{"jsonrpc":"2.0","method":"` + method + `"}`
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: status = %d, want 202; body=%s", method, rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != "" {
			t.Fatalf("%s: body = %q, want no JSON-RPC response to a notification", method, rec.Body.String())
		}
	}
}

func TestRegisterToolTrimsNameAndIgnoresBlankAndNil(t *testing.T) {
	s := NewServer("test", "1")
	handler := func(params map[string]interface{}) (interface{}, error) { return "ok", nil }
	s.RegisterTool("  echo  ", handler)
	s.RegisterTool("   ", handler)
	s.RegisterTool("ghost", nil)

	got := s.ListTools()
	if len(got) != 1 || got[0].Name != "echo" {
		t.Fatalf("ListTools = %v, want only the trimmed echo tool", got)
	}
	if _, err := s.CallTool(" echo ", nil); err != nil {
		t.Fatalf("CallTool with padded name err = %v, want nil", err)
	}
	if _, err := s.CallTool("ghost", nil); err == nil || !strings.Contains(err.Error(), "tool not found") {
		t.Fatalf("CallTool(ghost) err = %v, want tool not found (nil handler must not register)", err)
	}
}

func TestRegisterToolWithDefinitionTrimsNameAndIgnoresBlankAndNil(t *testing.T) {
	s := NewServer("test", "1")
	handler := func(params map[string]interface{}) (interface{}, error) { return "ok", nil }
	s.RegisterToolWithDefinition(ToolDefinition{Name: "  echo  ", Description: "kept"}, handler)
	s.RegisterToolWithDefinition(ToolDefinition{Name: "   "}, handler)
	s.RegisterToolWithDefinition(ToolDefinition{Name: "ghost"}, nil)

	got := s.ListTools()
	if len(got) != 1 || got[0].Name != "echo" || got[0].Description != "kept" {
		t.Fatalf("ListTools = %v, want only the trimmed echo definition", got)
	}
	if _, err := s.CallTool("echo", nil); err != nil {
		t.Fatalf("CallTool(echo) err = %v, want nil", err)
	}
}

func TestServeHTTPToolsCallRejectsBlankName(t *testing.T) {
	s := NewServer("test", "1")
	called := false
	s.RegisterTool("echo", func(params map[string]interface{}) (interface{}, error) {
		called = true
		return params, nil
	})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"   ","arguments":{}},"id":3}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "Invalid params") {
		t.Fatalf("body = %s, want Invalid params for a blank name", rec.Body.String())
	}
	if called {
		t.Fatal("handler was called for a blank name")
	}
}

func TestServeHTTPRejectsNonPOST(t *testing.T) {
	s := NewServer("test", "1")
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
