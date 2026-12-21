package tools

import (
    "math"
    "testing"
)

func TestParseLSPPositionAcceptsIntegralValues(t *testing.T) {
    cases := []struct {
        raw  any
        want int
    }{
        {int(0), 0},
        {int(7), 7},
        {int64(12), 12},
        {float64(0), 0},
        {float64(42), 42},
    }
    for _, tc := range cases {
        got, err := parseLSPPosition("line", tc.raw)
        if err != nil {
            t.Fatalf("parseLSPPosition(%v) error: %v", tc.raw, err)
        }
        if got != tc.want {
            t.Fatalf("parseLSPPosition(%v) = %d, want %d", tc.raw, got, tc.want)
        }
    }
}

func TestParseLSPPositionRejectsFractionalAndNegative(t *testing.T) {
    // A fractional position previously truncated (1.9 -> 1) and a
    // negative one passed straight through, so gopls answered for a
    // different location than the model asked for.
    cases := []any{
        float64(1.9),
        float64(-1),
        float64(-0.5),
        int(-1),
        int64(-2),
        math.NaN(),
        math.Inf(1),
        math.Inf(-1),
    }
    for _, raw := range cases {
        if got, err := parseLSPPosition("character", raw); err == nil {
            t.Fatalf("parseLSPPosition(%v) = %d, want error", raw, got)
        }
    }
}

func TestParseLSPPositionRejectsNonNumbers(t *testing.T) {
    for _, raw := range []any{"3", true, nil, []any{1}} {
        if got, err := parseLSPPosition("line", raw); err == nil {
            t.Fatalf("parseLSPPosition(%v) = %d, want error", raw, got)
        }
    }
}

func TestLSPHandlerRejectsBadPositionWithoutCallingServer(t *testing.T) {
    // Validation happens before OpenDocument, so these fail without
    // needing a running gopls.
    for _, args := range []map[string]any{
        {"method": "definition", "uri": "file:///tmp/x.go", "line": float64(1.5), "character": float64(0)},
        {"method": "definition", "uri": "file:///tmp/x.go", "line": float64(0), "character": float64(-1)},
        {"method": "definition", "uri": "file:///tmp/x.go", "line": "3", "character": float64(0)},
    } {
        if _, err := lspHandler(args, nil); err == nil {
            t.Fatalf("lspHandler(%v) succeeded, want position error", args)
        }
    }
}
