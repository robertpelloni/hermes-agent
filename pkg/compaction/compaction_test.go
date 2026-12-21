package compaction

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

func TestSummarizeMessagesKeepsValidUTF8(t *testing.T) {
	c := &Compactor{ThresholdTokens: 8000, KeepRecent: 3}
	// 149 é (298 bytes) + one 4-byte emoji crosses the 300-byte
	// truncation point inside the emoji; a byte slice would split it.
	long := strings.Repeat("é", 149) + "😀" + strings.Repeat("x", 100)
	got := c.summarizeMessages([]ai.Message{ai.NewTextMessage(ai.RoleUser, long)})
	if !utf8.ValidString(got) {
		t.Fatalf("summary is invalid UTF-8: %q", got)
	}
	if strings.Contains(got, "�") {
		t.Fatalf("summary contains a replacement character: %q", got)
	}
}

func TestCompactDoesNotOrphanToolResult(t *testing.T) {
	c := &Compactor{ThresholdTokens: 8000, KeepRecent: 3}
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
		ai.NewTextMessage(ai.RoleUser, "latest"),
	}
	// Without the boundary fix the kept window starts at index 6,
	// the tool result, because KeepRecent is 3.
	got := c.Compact(messages)
	if len(got) < 4 {
		t.Fatalf("compacted = %v, want system, summary, tool call and result", got)
	}
	if got[2].Role == ai.RoleTool {
		t.Fatalf("kept window starts with an orphan tool result: %+v", got[2])
	}
	foundCall := false
	for i, msg := range got {
		if msg.Role == ai.RoleTool {
			if !foundCall {
				t.Fatalf("tool result at index %d has no preceding tool call in %v", i, got)
			}
			if msg.ToolCallID != "call_1" {
				t.Fatalf("tool result id = %q, want call_1", msg.ToolCallID)
			}
		}
		for _, part := range msg.Content {
			if part.Type == ai.ContentTypeToolCall && part.ToolCallID == "call_1" {
				foundCall = true
			}
		}
	}
	if !foundCall {
		t.Fatalf("tool call call_1 was summarized away in %v", got)
	}
}

func TestCompactDoesNotOrphanSecondToolResult(t *testing.T) {
	c := &Compactor{ThresholdTokens: 8000, KeepRecent: 3}
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewToolCallMessage([]ai.ToolCallData{
			{ID: "call_1", Name: "a", Arguments: map[string]any{}},
			{ID: "call_2", Name: "b", Arguments: map[string]any{}},
		}),
		ai.NewToolResultMessage("call_1", "a", "one", false),
		ai.NewToolResultMessage("call_2", "b", "two", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
		ai.NewTextMessage(ai.RoleUser, "latest"),
	}
	// KeepRecent 3 would start the window at the second tool result;
	// the fix must walk back over both results to their call.
	got := c.Compact(messages)
	for i, msg := range got {
		if msg.Role == ai.RoleTool && i > 0 {
			prev := got[i-1]
			if prev.Role != ai.RoleTool && prev.Role != ai.RoleAssistant {
				t.Fatalf("tool result at index %d follows %q, want its tool call or a sibling result", i, prev.Role)
			}
		}
	}
	if got[2].Role == ai.RoleTool {
		t.Fatalf("kept window starts with an orphan tool result: %+v", got[2])
	}
}

func TestCompactNonPositiveKeepRecentDoesNotPanic(t *testing.T) {
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
	}
	for _, keep := range []int{0, -1, -100} {
		c := &Compactor{ThresholdTokens: 8000, KeepRecent: keep}
		got := c.Compact(messages)
		if len(got) == 0 || got[0].Role != "system" {
			t.Fatalf("KeepRecent=%d compacted = %+v, want system first", keep, got)
		}
		for i, msg := range got {
			if msg.Role == ai.RoleTool {
				t.Fatalf("KeepRecent=%d kept an orphan tool result at %d: %+v", keep, i, got)
			}
		}
	}
}

func TestCompactMergesSummaryWithFollowingUser(t *testing.T) {
	c := &Compactor{ThresholdTokens: 8000, KeepRecent: 3}
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
		ai.NewTextMessage(ai.RoleUser, "old5"),
		ai.NewTextMessage(ai.RoleAssistant, "old6"),
		ai.NewTextMessage(ai.RoleUser, "kept"),
		ai.NewTextMessage(ai.RoleAssistant, "reply"),
		ai.NewTextMessage(ai.RoleUser, "latest"),
	}
	// KeepRecent is 3, so the kept window starts at index 7, a user
	// message. A separate user summary would create two user turns
	// in a row.
	got := c.Compact(messages)
	for i := 1; i < len(got); i++ {
		if got[i].Role == ai.RoleUser && got[i-1].Role == ai.RoleUser {
			t.Fatalf("consecutive user messages at %d-%d in %v", i-1, i, got)
		}
	}
	if len(got) != 4 || got[1].Role != ai.RoleUser || len(got[1].Content) != 2 {
		t.Fatalf("compacted = %v, want system plus merged user and 2 kept messages", got)
	}
	if !strings.Contains(got[1].Content[0].Text, "[Compressed history:") || got[1].Content[1].Text != "kept" {
		t.Fatalf("merged user content = %v, want summary then kept", got[1].Content)
	}
	if len(messages[7].Content) != 1 {
		t.Fatalf("original kept message mutated: %v", messages[7].Content)
	}
}
