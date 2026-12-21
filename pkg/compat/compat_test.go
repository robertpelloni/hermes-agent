package compat

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestSummaryIncludesRegisteredContracts(t *testing.T) {
	c := NewCatalog()
	if err := c.Register(ToolContract{Source: "hermes", Name: "read_file", ResultFormat: "text", ExactName: true, Status: ParityNative}); err != nil {
		t.Fatal(err)
	}
	summary := c.Summary()
	if !strings.Contains(summary, "Source: hermes (1 tools)") {
		t.Fatalf("summary missing source line:\n%s", summary)
	}
	if !strings.Contains(summary, "read_file (exact)") {
		t.Fatalf("summary missing contract:\n%s", summary)
	}
	if !strings.Contains(summary, "Total: 1 tools across 1 harnesses") {
		t.Fatalf("summary missing total:\n%s", summary)
	}
}

func TestRegisterCopiesCallerSlices(t *testing.T) {
	c := NewCatalog()
	params := json.RawMessage(`{"type":"object"}`)
	notes := []string{"original"}
	if err := c.Register(ToolContract{Source: "s", Name: "tool", Parameters: params, Notes: notes}); err != nil {
		t.Fatal(err)
	}
	params[0] = 'X'
	notes[0] = "mutated"
	got := c.Lookup("tool")
	if len(got) != 1 {
		t.Fatalf("lookup = %d contracts, want 1", len(got))
	}
	if string(got[0].Parameters) != `{"type":"object"}` {
		t.Fatalf("stored parameters mutated via caller: %s", got[0].Parameters)
	}
	if len(got[0].Notes) != 1 || got[0].Notes[0] != "original" {
		t.Fatalf("stored notes mutated via caller: %v", got[0].Notes)
	}
}

func TestLookupReturnsCopies(t *testing.T) {
	c := NewCatalog()
	if err := c.Register(ToolContract{Source: "s", Name: "tool", Parameters: json.RawMessage(`{}`), Notes: []string{"n"}}); err != nil {
		t.Fatal(err)
	}
	first := c.Lookup("tool")
	first[0].Parameters[0] = 'X'
	first[0].Notes[0] = "mutated"
	second := c.Lookup("tool")
	if string(second[0].Parameters) != `{}` || second[0].Notes[0] != "n" {
		t.Fatalf("stored contract mutated via returned handle: %s %v", second[0].Parameters, second[0].Notes)
	}
	// A returned handle re-registered under its own name must stay isolated.
	other := NewCatalog()
	if err := other.Register(second[0]); err != nil {
		t.Fatal(err)
	}
	second[0].Notes[0] = "mutated-again"
	again := other.Lookup("tool")
	if again[0].Notes[0] != "n" {
		t.Fatalf("re-registered contract mutated via reused handle: %v", again[0].Notes)
	}
}

func TestSummaryConcurrentWithRegister(t *testing.T) {
	c := DefaultCatalog()
	done := make(chan struct{})
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = c.Register(ToolContract{Source: fmt.Sprintf("src-%d", w), Name: fmt.Sprintf("tool-%d", i)})
			}
		}(w)
	}
	go func() {
		for {
			select {
			case <-done:
				return
			default:
				_ = c.Summary()
			}
		}
	}()
	wg.Wait()
	close(done)
	if c.Count() < 200 {
		t.Fatalf("count = %d, want at least 200 registered plus defaults", c.Count())
	}
	if summary := c.Summary(); !strings.Contains(summary, "Total:") {
		t.Fatalf("summary after concurrent register missing total:\n%s", summary)
	}
}
