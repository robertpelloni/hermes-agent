package agent

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

func TestCompactMessagesKeepsValidUTF8(t *testing.T) {
	// 99 é (198 bytes) + one 4-byte emoji crosses the 200-byte
	// truncation point inside the emoji; a byte slice would split it.
	long := strings.Repeat("é", 99) + "😀" + strings.Repeat("x", 100)
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, long),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
		ai.NewTextMessage(ai.RoleUser, "kept1"),
		ai.NewTextMessage(ai.RoleAssistant, "reply1"),
		ai.NewTextMessage(ai.RoleUser, "kept2"),
		ai.NewTextMessage(ai.RoleAssistant, "reply2"),
		ai.NewTextMessage(ai.RoleUser, "kept3"),
		ai.NewTextMessage(ai.RoleAssistant, "final"),
	}
	got := compactMessages(messages)
	for _, msg := range got {
		for _, part := range msg.Content {
			if !utf8.ValidString(part.Text) || strings.Contains(part.Text, "�") {
				t.Fatalf("compacted text is invalid UTF-8: %q", part.Text)
			}
		}
	}
}

func TestCompactMessagesDoesNotOrphanToolResult(t *testing.T) {
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
		ai.NewTextMessage(ai.RoleUser, "next"),
		ai.NewTextMessage(ai.RoleAssistant, "reply"),
		ai.NewTextMessage(ai.RoleUser, "more"),
		ai.NewTextMessage(ai.RoleAssistant, "final"),
	}
	// compactMessages keeps 6 recent messages, so without the fix
	// the kept window starts at index 6, the tool result.
	got := compactMessages(messages)
	if len(got) < 4 {
		t.Fatalf("compacted = %v, want system, summary, tool call and result", got)
	}
	if got[2].Role == ai.RoleTool {
		t.Fatalf("kept window starts with an orphan tool result: %+v", got[2])
	}
	foundCall := false
	for i, msg := range got {
		if msg.Role == ai.RoleTool && !foundCall {
			t.Fatalf("tool result at index %d has no preceding tool call in %v", i, got)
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

func TestCompactMessagesMergesSummaryWithFollowingUser(t *testing.T) {
	messages := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old1"),
		ai.NewTextMessage(ai.RoleAssistant, "old2"),
		ai.NewTextMessage(ai.RoleUser, "old3"),
		ai.NewTextMessage(ai.RoleAssistant, "old4"),
		ai.NewTextMessage(ai.RoleUser, "kept1"),
		ai.NewTextMessage(ai.RoleAssistant, "reply1"),
		ai.NewTextMessage(ai.RoleUser, "kept2"),
		ai.NewTextMessage(ai.RoleAssistant, "reply2"),
		ai.NewTextMessage(ai.RoleUser, "kept3"),
		ai.NewTextMessage(ai.RoleAssistant, "final"),
	}
	// keepRecent is 6, so the kept window starts at index 5, a user
	// message. A separate user summary would create two user turns
	// in a row.
	got := compactMessages(messages)
	for i := 1; i < len(got); i++ {
		if got[i].Role == ai.RoleUser && got[i-1].Role == ai.RoleUser {
			t.Fatalf("consecutive user messages at %d-%d in %v", i-1, i, got)
		}
	}
	if len(got) != 7 || got[1].Role != ai.RoleUser || len(got[1].Content) != 2 {
		t.Fatalf("compacted = %v, want system plus merged user and 5 kept messages", got)
	}
	if !strings.Contains(got[1].Content[0].Text, "[Compressed history:") || got[1].Content[1].Text != "kept1" {
		t.Fatalf("merged user content = %v, want summary then kept1", got[1].Content)
	}
	if len(messages[5].Content) != 1 {
		t.Fatalf("original kept message mutated: %v", messages[5].Content)
	}
}
