package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOllamaRunWrapper(t *testing.T) {
	mockBin := buildMockBinary(t, "ollama")
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", filepath.Dir(mockBin)+string(os.PathListSeparator)+oldPath)
	defer os.Setenv("PATH", oldPath)

	args := map[string]any{
		"model":  "llama3",
		"prompt": "write a poem",
		"json":   false,
	}
	out, err := ollamaRunHandler(args, nil)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var captured []string
	if err := json.Unmarshal([]byte(out.(string)), &captured); err != nil {
		t.Fatalf("failed to parse mock output: %v", out)
	}
	// Expected: ["run","llama3","write a poem"]
	expectedCmd := []string{"run", "llama3", "write a poem"}
	if len(captured) != len(expectedCmd) {
		t.Fatalf("unexpected args length: got %d, want %d (captured: %v)", len(captured), len(expectedCmd), captured)
	}
	for i := range expectedCmd {
		if captured[i] != expectedCmd[i] {
			t.Errorf("arg[%d]: got %q, want %q", i, captured[i], expectedCmd[i])
		}
	}
}

func TestOllamaListWrapper(t *testing.T) {
	mockBin := buildMockBinary(t, "ollama")
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", filepath.Dir(mockBin)+string(os.PathListSeparator)+oldPath)
	defer os.Setenv("PATH", oldPath)

	args := map[string]any{}
	out, err := ollamaListHandler(args, nil)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var captured []string
	if err := json.Unmarshal([]byte(out.(string)), &captured); err != nil {
		t.Fatalf("failed to parse mock output: %v", out)
	}
	// Expected: ["list"]
	expectedCmd := []string{"list"}
	if len(captured) != len(expectedCmd) {
		t.Fatalf("unexpected args length: got %d, want %d (captured: %v)", len(captured), len(expectedCmd), captured)
	}
	for i := range expectedCmd {
		if captured[i] != expectedCmd[i] {
			t.Errorf("arg[%d]: got %q, want %q", i, captured[i], expectedCmd[i])
		}
	}
}

func TestOllamaRunMissingModel(t *testing.T) {
	args := map[string]any{"prompt": "hello"}
	_, err := ollamaRunHandler(args, nil)
	if err == nil {
		t.Fatalf("expected error for missing model, got nil")
	}
}

func TestOllamaRunRejectsBlankModelAndPrompt(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"blank model", map[string]any{"model": "   ", "prompt": "hi"}, "'model'"},
		{"empty prompt", map[string]any{"model": "llama3", "prompt": ""}, "'prompt'"},
		{"blank prompt", map[string]any{"model": "llama3", "prompt": " \t\n"}, "'prompt'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ollamaRunHandler(tc.args, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want error containing %s", err, tc.want)
			}
		})
	}
}

func TestOllamaRunTrimsModelAndPrompt(t *testing.T) {
	mockBin := buildMockBinary(t, "ollama")
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", filepath.Dir(mockBin)+string(os.PathListSeparator)+oldPath)
	defer os.Setenv("PATH", oldPath)
	out, err := ollamaRunHandler(map[string]any{"model": " llama3 ", "prompt": "  hi  "}, nil)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var captured []string
	if err := json.Unmarshal([]byte(out.(string)), &captured); err != nil {
		t.Fatalf("failed to parse mock output: %v", out)
	}
	want := []string{"run", "llama3", "hi"}
	if len(captured) != len(want) {
		t.Fatalf("captured = %v, want %v", captured, want)
	}
	for i := range want {
		if captured[i] != want[i] {
			t.Errorf("arg[%d]: got %q, want %q", i, captured[i], want[i])
		}
	}
}