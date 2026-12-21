package ai

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateTextShortTextUnchanged(t *testing.T) {
	if got := TruncateText("hello", 300); got != "hello" {
		t.Fatalf("TruncateText = %q, want hello", got)
	}
}

func TestTruncateTextCutsOnRuneBoundary(t *testing.T) {
	// 150 copies of the 2-byte rune é = 300 bytes; a 200-byte
	// cut lands exactly on a boundary, a 201-byte cut must back
	// off to 200 rather than split the rune.
	text := strings.Repeat("é", 150)
	for _, limit := range []int{200, 201} {
		got := TruncateText(text, limit)
		if !utf8.ValidString(got) {
			t.Fatalf("limit %d: TruncateText produced invalid UTF-8: %q", limit, got)
		}
		if !strings.HasSuffix(got, "...") {
			t.Fatalf("limit %d: TruncateText = %q, want ellipsis suffix", limit, got)
		}
		body := strings.TrimSuffix(got, "...")
		if len(body) != 200 {
			t.Fatalf("limit %d: truncated body = %d bytes, want 200", limit, len(body))
		}
	}
	// A 4-byte emoji straddling the limit must be dropped whole.
	got := TruncateText(strings.Repeat("a", 199)+"😀more", 201)
	if !utf8.ValidString(got) || strings.Contains(got, "😀") {
		t.Fatalf("TruncateText split or kept a straddling emoji: %q", got)
	}
}

func TestEstimateTokenCountCountsText(t *testing.T) {
	msgs := []Message{NewTextMessage(RoleUser, strings.Repeat("a", 400))}
	if got := EstimateTokenCount(msgs); got != 100 {
		t.Fatalf("EstimateTokenCount = %d, want 100", got)
	}
}

func TestEstimateTokenCountCountsToolCallArguments(t *testing.T) {
	// A tool call with no text but a large argument payload (for
	// example write_file content) must still count toward the
	// compaction threshold; before the fix it counted as zero.
	big := strings.Repeat("x", 4000)
	msgs := []Message{NewToolCallMessage([]ToolCallData{
		{ID: "call_1", Name: "write_file", Arguments: map[string]any{"content": big}},
	})}
	got := EstimateTokenCount(msgs)
	if got < 1000 {
		t.Fatalf("EstimateTokenCount = %d, want at least 1000 for 4000-char argument", got)
	}
}

func TestEstimateTokenCountCountsThinking(t *testing.T) {
	msgs := []Message{{
		Role:    RoleAssistant,
		Content: []Content{{Type: ContentTypeThinking, Thinking: strings.Repeat("t", 400)}},
	}}
	if got := EstimateTokenCount(msgs); got != 100 {
		t.Fatalf("EstimateTokenCount = %d, want 100", got)
	}
}

func TestEstimateTokenCountCountsManyShortMessages(t *testing.T) {
	// 40 messages of 3 chars each carry 120 chars (~30 tokens), but
	// per-block division counted each block as 3/4 = 0, so a long
	// chat of short turns estimated as zero and never triggered
	// compaction in either gate that uses this estimator.
	msgs := make([]Message, 0, 40)
	for i := 0; i < 40; i++ {
		msgs = append(msgs, NewTextMessage(RoleUser, "abc"))
	}
	if got := EstimateTokenCount(msgs); got != 30 {
		t.Fatalf("EstimateTokenCount = %d, want 30 for 40x3 chars", got)
	}
}

func TestEstimateTokenCountCountsFragmentsWithinOneMessage(t *testing.T) {
	// The same remainder loss applied inside one message: four
	// 3-char content blocks are 12 chars (~3 tokens), not 0.
	msgs := []Message{{
		Role: RoleAssistant,
		Content: []Content{
			{Type: ContentTypeText, Text: "abc"},
			{Type: ContentTypeText, Text: "abc"},
			{Type: ContentTypeText, Text: "abc"},
			{Type: ContentTypeText, Text: "abc"},
		},
	}}
	if got := EstimateTokenCount(msgs); got != 3 {
		t.Fatalf("EstimateTokenCount = %d, want 3 for 4x3 chars", got)
	}
}

func TestEstimateTokenCountEmpty(t *testing.T) {
	if got := EstimateTokenCount(nil); got != 0 {
		t.Fatalf("EstimateTokenCount(nil) = %d, want 0", got)
	}
}
