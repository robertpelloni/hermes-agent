package tools

import (
	"strings"
	"testing"

	"github.com/robertpelloni/hermes-agent/pkg/memory"
)

func TestGraphQueryHandlerRejectsOversizedJSON(t *testing.T) {
	// Swap the singleton store for a temp HOME-backed store with one
	// oversized payload so the marshaled JSON exceeds the cap.
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	old := graphStore
	graphStore = memory.NewGraphStore()
	if graphStore == nil {
		t.Fatal("NewGraphStore returned nil")
	}
	defer func() { _ = graphStore.Close(); graphStore = old }()

	big := strings.Repeat("a", maxGraphJSONBytes)
	if err := graphStore.AddNode("big", map[string]any{"blob": big}); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if _, err := graphQueryHandler(map[string]any{"query": "MATCH (n) RETURN n"}, nil); err == nil {
		t.Fatal("expected error for oversized graph JSON, got nil")
	}
}

func TestGraphQueryHandlerSmallResult(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	old := graphStore
	graphStore = memory.NewGraphStore()
	if graphStore == nil {
		t.Fatal("NewGraphStore returned nil")
	}
	defer func() { _ = graphStore.Close(); graphStore = old }()

	if err := graphStore.AddNode("src", map[string]any{"name": "src"}); err != nil {
		t.Fatalf("AddNode src: %v", err)
	}
	if err := graphStore.AddNode("only", map[string]any{"name": "only"}); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if err := graphStore.AddEdge("src", "only", "rel"); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}
	// Scope to neighbors of "src" so a leftover oversized node from the
	// prior test (shared DB when HOME does not isolate) cannot pollute it.
	out, err := graphQueryHandler(map[string]any{"query": `MATCH (n)-[:rel]->(m) WHERE n.id = "src" RETURN m`}, nil)
	if err != nil {
		t.Fatalf("graphQueryHandler error: %v", err)
	}
	s, ok := out.(string)
	if !ok {
		t.Fatalf("result type = %T, want string", out)
	}
	if !strings.Contains(s, `"only"`) {
		t.Fatalf("expected node id in result, got %q", s)
	}
}
