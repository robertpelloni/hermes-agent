package toolregistry

import (
	"errors"
	"strings"
	"testing"
)

func TestCallReturnsHandlerResult(t *testing.T) {
	r := New()
	if err := r.Register(&Tool{Name: "echo", Handler: func(args map[string]any, _ map[string]any) (any, error) {
		return args["x"], nil
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Call("echo", map[string]any{"x": "hi"}, nil)
	if err != nil || got != "hi" {
		t.Fatalf("Call = (%v, %v), want (hi, nil)", got, err)
	}
}

func TestCallReturnsHandlerError(t *testing.T) {
	r := New()
	want := errors.New("boom")
	if err := r.Register(&Tool{Name: "fail", Handler: func(map[string]any, map[string]any) (any, error) {
		return nil, want
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Call("fail", nil, nil); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestCallRecoversHandlerPanic(t *testing.T) {
	r := New()
	if err := r.Register(&Tool{Name: "panic_tool", Handler: func(map[string]any, map[string]any) (any, error) {
		panic("bad model input")
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Call("panic_tool", map[string]any{}, nil)
	if err == nil || !strings.Contains(err.Error(), "panic_tool panicked") || !strings.Contains(err.Error(), "bad model input") {
		t.Fatalf("err = %v, want panic_tool panicked error", err)
	}
	if got != nil {
		t.Fatalf("result = %v, want nil", got)
	}
	// The registry must still work after a recovered panic.
	if _, err := r.Call("missing", nil, nil); err == nil {
		t.Fatal("missing tool should still error")
	}
}

func TestCallUnknownTool(t *testing.T) {
	r := New()
	if _, err := r.Call("nope", nil, nil); err == nil || !strings.Contains(err.Error(), "tool not found: nope") {
		t.Fatalf("err = %v, want tool not found", err)
	}
}

func TestRegisterCopiesCallerTool(t *testing.T) {
	r := New()
	orig := &Tool{
		Name:        "echo",
		Description: "original",
		Parameters: map[string]any{
			"x": map[string]string{"type": "string", "description": "input"},
		},
		Handler: func(args map[string]any, _ map[string]any) (any, error) { return "orig", nil },
	}
	if err := r.Register(orig); err != nil {
		t.Fatal(err)
	}
	// Mutate every mutable part of the caller handle, including the
	// nested parameter map the provider schema is built from.
	orig.Description = "mutated"
	orig.Parameters["x"].(map[string]string)["type"] = "integer"
	orig.Parameters["y"] = map[string]string{"type": "string"}
	orig.Handler = func(map[string]any, map[string]any) (any, error) { return "swapped", nil }

	got, ok := r.Get("echo")
	if !ok {
		t.Fatal("echo not found")
	}
	if got.Description != "original" {
		t.Fatalf("Description = %q, want original", got.Description)
	}
	if len(got.Parameters) != 1 {
		t.Fatalf("Parameters = %v, want only x", got.Parameters)
	}
	if typ := got.Parameters["x"].(map[string]string)["type"]; typ != "string" {
		t.Fatalf("param x type = %q, want string", typ)
	}
	out, err := r.Call("echo", nil, nil)
	if err != nil || out != "orig" {
		t.Fatalf("Call = (%v, %v), want (orig, nil)", out, err)
	}
}

func TestGetAndListReturnCopies(t *testing.T) {
	r := New()
	if err := r.Register(&Tool{
		Name:        "echo",
		Description: "original",
		Parameters:  map[string]any{"x": map[string]any{"type": "string"}},
		Handler:     func(map[string]any, map[string]any) (any, error) { return "ok", nil },
	}); err != nil {
		t.Fatal(err)
	}
	handle, ok := r.Get("echo")
	if !ok {
		t.Fatal("echo not found")
	}
	handle.Description = "mutated via Get"
	handle.Parameters["x"].(map[string]any)["type"] = "integer"

	listed := r.List()
	if len(listed) != 1 {
		t.Fatalf("List len = %d, want 1", len(listed))
	}
	listed[0].Description = "mutated via List"
	listed[0].Parameters["x"].(map[string]any)["type"] = "boolean"

	again, ok := r.Get("echo")
	if !ok {
		t.Fatal("echo not found after mutations")
	}
	if again.Description != "original" {
		t.Fatalf("Description = %q, want original", again.Description)
	}
	if typ := again.Parameters["x"].(map[string]any)["type"]; typ != "string" {
		t.Fatalf("param x type = %q, want string", typ)
	}
}

func TestReusedHandleRestoredUnderSameNameStaysIsolated(t *testing.T) {
	r := New()
	if err := r.Register(&Tool{
		Name:       "echo",
		Parameters: map[string]any{"x": map[string]string{"type": "string"}},
		Handler:    func(map[string]any, map[string]any) (any, error) { return "ok", nil },
	}); err != nil {
		t.Fatal(err)
	}
	// Re-store a fetched handle under its own name (the aliasing
	// chain), then mutate that same handle.
	handle, ok := r.Get("echo")
	if !ok {
		t.Fatal("echo not found")
	}
	if err := r.Register(handle); err != nil {
		t.Fatal(err)
	}
	handle.Parameters["x"].(map[string]string)["type"] = "integer"
	handle.Description = "mutated after re-register"

	again, ok := r.Get("echo")
	if !ok {
		t.Fatal("echo not found after re-register")
	}
	if again.Description != "" {
		t.Fatalf("Description = %q, want empty", again.Description)
	}
	if typ := again.Parameters["x"].(map[string]string)["type"]; typ != "string" {
		t.Fatalf("param x type = %q, want string", typ)
	}
}

func TestRegisterRejectsBlankNameAndTrims(t *testing.T) {
	r := New()
	handler := func(map[string]any, map[string]any) (any, error) { return "ok", nil }
	if err := r.Register(&Tool{Name: "   ", Handler: handler}); err == nil {
		t.Fatal("Register(blank name) = nil error, want rejection")
	}
	if err := r.Register(&Tool{Name: "  echo  ", Handler: handler}); err != nil {
		t.Fatalf("Register(padded name): %v", err)
	}
	got, ok := r.Get("echo")
	if !ok || got.Name != "echo" {
		t.Fatalf("Get(echo) = (%+v, %v), want trimmed stored name", got, ok)
	}
	if _, ok := r.Get("  echo  "); !ok {
		t.Fatal("Get(padded) must find the trimmed registration")
	}
	if out, err := r.Call(" echo ", nil, nil); err != nil || out != "ok" {
		t.Fatalf("Call(padded) = (%v, %v), want (ok, nil)", out, err)
	}
	r.Remove(" echo ")
	if _, ok := r.Get("echo"); ok {
		t.Fatal("Remove(padded) must remove the trimmed registration")
	}
}
