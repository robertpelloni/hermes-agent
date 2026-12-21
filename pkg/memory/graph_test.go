package memory

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "testing"
)

func TestGraphStoreBasicOperations(t *testing.T) {
    // Use a temporary HOME directory to isolate SQLite DB.
    tmpHome := t.TempDir()
    // Set HOME env var for initSQLite to use our temp directory.
    // USERPROFILE is what os.UserHomeDir reads on Windows.
    t.Setenv("HOME", tmpHome)
    t.Setenv("USERPROFILE", tmpHome)

    // Ensure the .hermes directory path is created.
    hermesDir := filepath.Join(tmpHome, ".hermes")
    if err := os.MkdirAll(hermesDir, 0o755); err != nil {
        t.Fatalf("failed to create hermes dir: %v", err)
    }

    // Create a new graph store.
    gs := NewGraphStore()
    if gs == nil {
        t.Fatalf("NewGraphStore returned nil")
    }

    defer gs.Close()
    // Add two nodes.
    payloadA := map[string]any{"type": "module", "name": "A"}
    if err := gs.AddNode("A", payloadA); err != nil {
        t.Fatalf("AddNode A error: %v", err)
    }
    payloadB := map[string]any{"type": "module", "name": "B"}
    if err := gs.AddNode("B", payloadB); err != nil {
        t.Fatalf("AddNode B error: %v", err)
    }

    // Add an edge A -> B with relationship "depends".
    if err := gs.AddEdge("A", "B", "depends"); err != nil {
        t.Fatalf("AddEdge error: %v", err)
    }

    // Query all nodes.
    nodes, err := gs.Query("MATCH (n) RETURN n")
    if err != nil {
        t.Fatalf("Query all nodes error: %v", err)
    }
    if len(nodes) != 2 {
        t.Fatalf("expected 2 nodes, got %d", len(nodes))
    }
    // Verify node IDs present.
    foundA, foundB := false, false
    for _, n := range nodes {
        if n.ID == "A" {
            foundA = true
        }
        if n.ID == "B" {
            foundB = true
        }
    }
    if !foundA || !foundB {
        t.Fatalf("expected both A and B in node list, got %+v", nodes)
    }

    // Query outgoing edges from A using the mini DSL.
    q := "MATCH (n)-[:depends]->(m) WHERE n.id = \"A\" RETURN m"
    related, err := gs.Query(q)
    if err != nil {
        t.Fatalf("Query edge error: %v", err)
    }
    if len(related) != 1 || related[0].ID != "B" {
        t.Fatalf("expected B as related node, got %+v", related)
    }

    // Test FindRelated depth 1 returns B.
    relNodes, err := gs.FindRelated("A", 1)
    if err != nil {
        t.Fatalf("FindRelated error: %v", err)
    }
    // Should contain A and B (depth includes start node).
    if len(relNodes) != 2 {
        t.Fatalf("FindRelated depth 1 expected 2 nodes (A and B), got %d", len(relNodes))
    }
    // Ensure B is included.
    bFound := false
    for _, n := range relNodes {
        if n.ID == "B" {
            bFound = true
            break
        }
    }
    if !bFound {
        t.Fatalf("FindRelated did not include B: %+v", relNodes)
    }

    // Verify JSON payload round‑trip.
    var payloadCheck map[string]any
    raw, err := json.Marshal(payloadA)
    if err != nil {
        t.Fatalf("marshal payloadA failed: %v", err)
    }
    if err := json.Unmarshal(raw, &payloadCheck); err != nil {
        t.Fatalf("unmarshal payloadA failed: %v", err)
    }
    if payloadCheck["name"] != "A" {
        t.Fatalf("payload round‑trip mismatch: %+v", payloadCheck)
    }
}

func TestGraphQueryCapsAllNodes(t *testing.T) {
    tmpHome := t.TempDir()
    t.Setenv("HOME", tmpHome)
    t.Setenv("USERPROFILE", tmpHome)
    _ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
    gs := NewGraphStore()
    if gs == nil {
        t.Fatalf("NewGraphStore returned nil")
    }
    defer gs.Close()
    total := MaxGraphQueryNodes + 5
    for i := 0; i < total; i++ {
        id := fmt.Sprintf("n%04d", i)
        if err := gs.AddNode(id, map[string]any{"i": i}); err != nil {
            t.Fatalf("AddNode %s: %v", id, err)
        }
    }
    nodes, err := gs.Query("MATCH (n) RETURN n")
    if err != nil {
        t.Fatalf("Query error: %v", err)
    }
    if len(nodes) != MaxGraphQueryNodes {
        t.Fatalf("Query returned %d nodes, want cap %d", len(nodes), MaxGraphQueryNodes)
    }
}

func TestGraphQueryCorruptPayloadReturnsError(t *testing.T) {
    tmpHome := t.TempDir()
    t.Setenv("HOME", tmpHome)
    t.Setenv("USERPROFILE", tmpHome)
    _ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
    gs := NewGraphStore()
    if gs == nil {
        t.Fatalf("NewGraphStore returned nil")
    }
    defer gs.Close()
    if _, err := gs.db.Exec(`INSERT INTO nodes (id, payload) VALUES (?,?)`, "bad", "not-json"); err != nil {
        t.Fatalf("insert corrupt node: %v", err)
    }
    if _, err := gs.Query("MATCH (n) RETURN n"); err == nil {
        t.Fatalf("Query with corrupt payload returned nil error")
    }
    if _, err := gs.FindRelated("bad", 0); err == nil {
        t.Fatalf("FindRelated with corrupt payload returned nil error")
    }
}

func TestFindRelatedClampsDepth(t *testing.T) {
    tmpHome := t.TempDir()
    t.Setenv("HOME", tmpHome)
    t.Setenv("USERPROFILE", tmpHome)
    _ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
    gs := NewGraphStore()
    if gs == nil {
        t.Fatalf("NewGraphStore returned nil")
    }
    defer gs.Close()
    // Chain c0 -> c1 -> ... -> c15 (16 nodes).
    for i := 0; i < 16; i++ {
        id := fmt.Sprintf("c%d", i)
        if err := gs.AddNode(id, map[string]any{"i": i}); err != nil {
            t.Fatalf("AddNode %s: %v", id, err)
        }
        if i > 0 {
            prev := fmt.Sprintf("c%d", i-1)
            if err := gs.AddEdge(prev, id, "next"); err != nil {
                t.Fatalf("AddEdge %s->%s: %v", prev, id, err)
            }
        }
    }
    nodes, err := gs.FindRelated("c0", 100)
    if err != nil {
        t.Fatalf("FindRelated error: %v", err)
    }
    // Depth clamped to MaxGraphDepth (10): c0..c10 inclusive = 11 nodes.
    if len(nodes) != MaxGraphDepth+1 {
        t.Fatalf("FindRelated depth 100 returned %d nodes, want %d (clamped)", len(nodes), MaxGraphDepth+1)
    }
}

func TestGraphStoreTrimsNodeAndEdgeNames(t *testing.T) {
    tmpHome := t.TempDir()
    t.Setenv("HOME", tmpHome)
    t.Setenv("USERPROFILE", tmpHome)
    _ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
    gs := NewGraphStore()
    if gs == nil {
        t.Fatalf("NewGraphStore returned nil")
    }
    defer gs.Close()
    if err := gs.AddNode("  A  ", map[string]any{"name": "A"}); err != nil {
        t.Fatalf("AddNode padded A: %v", err)
    }
    if err := gs.AddNode(" B ", map[string]any{"name": "B"}); err != nil {
        t.Fatalf("AddNode padded B: %v", err)
    }
    if err := gs.AddEdge("  A  ", " B ", "  depends  "); err != nil {
        t.Fatalf("AddEdge padded: %v", err)
    }
    // Plain lookups must find nodes and edges stored with padded names.
    nodes, err := gs.FindRelated(" A ", 1)
    if err != nil {
        t.Fatalf("FindRelated padded: %v", err)
    }
    if len(nodes) != 2 || nodes[0].ID != "A" || nodes[1].ID != "B" {
        t.Fatalf("FindRelated padded = %+v, want [A B]", nodes)
    }
    related, err := gs.Query("MATCH (n)-[: depends ]->(m) WHERE n.id = \" A \" RETURN m")
    if err != nil {
        t.Fatalf("Query padded: %v", err)
    }
    if len(related) != 1 || related[0].ID != "B" {
        t.Fatalf("Query padded = %+v, want [B]", related)
    }
    // Blank names are still rejected after trimming.
    if err := gs.AddNode("   ", map[string]any{}); err == nil {
        t.Fatal("AddNode blank should fail")
    }
    if err := gs.AddEdge("A", "   ", "depends"); err == nil {
        t.Fatal("AddEdge blank dst should fail")
    }
}
