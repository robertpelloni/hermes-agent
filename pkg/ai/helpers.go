package ai

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// NewTextMessage creates a simple text message.
func NewTextMessage(role MessageRole, text string) Message {
	return Message{
		Role:    role,
		Content: []Content{{Type: ContentTypeText, Text: text}},
	}
}

// NewToolCallMessage creates an assistant message with tool calls.
func NewToolCallMessage(toolCalls []ToolCallData) Message {
	content := make([]Content, 0, len(toolCalls))
	for _, tc := range toolCalls {
		content = append(content, Content{
			Type:       ContentTypeToolCall,
			ToolCallID: tc.ID,
			Name:       tc.Name,
			Arguments:  tc.Arguments,
		})
	}
	return Message{
		Role:    RoleAssistant,
		Content: content,
	}
}

// NewToolResultMessage creates a tool result message.
func NewToolResultMessage(toolCallID, toolName string, result any, isError bool) Message {
	var text string
	if isError {
		if err, ok := result.(error); ok {
			text = "Error: " + err.Error()
		} else {
			text = "Error: " + fmt.Sprintf("%v", result)
		}
	} else {
		switch v := result.(type) {
		case string:
			text = v
		case []byte:
			text = string(v)
		case fmt.Stringer:
			text = v.String()
		default:
			text = fmt.Sprintf("%+v", v)
		}
	}
	return Message{
		Role:       RoleTool,
		ToolCallID: toolCallID,
		ToolName:   toolName,
		IsError:    isError,
		Content:    []Content{{Type: ContentTypeText, Text: text}},
	}
}

// TruncateText shortens text to at most maxBytes bytes, cutting on a
// rune boundary and adding an ellipsis when it truncates. A plain
// byte slice can split a multi-byte rune, and the invalid UTF-8 that
// produces is corrupted or replaced when the summary is sent to a
// provider.
func TruncateText(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	if maxBytes <= 0 {
		return "..."
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}

// EstimateTokenCount provides a rough estimate of tokens in a message list.
// It counts tool-call arguments and thinking blocks as well as plain
// text: a tool-heavy history (for example a large write_file call) can
// carry most of its payload in arguments, and counting text alone let
// such histories grow past the compaction threshold without ever
// triggering it. Characters are summed across every content block
// before converting to tokens: dividing per block discarded the
// remainder of each block, so a history of many short messages (the
// normal shape of a long chat) counted as near zero and never reached
// either compaction gate (pkg/agent maybeCompact and
// pkg/compaction ShouldCompact, both gated solely on this estimate).
func EstimateTokenCount(messages []Message) int {
	chars := 0
	for _, msg := range messages {
		for _, c := range msg.Content {
			chars += len(c.Text) + len(c.Thinking) + len(c.Name) + len(c.ToolCallID)
			if len(c.Arguments) > 0 {
				if argsJSON, err := json.Marshal(c.Arguments); err == nil {
					chars += len(argsJSON)
				}
			}
			if c.Image != "" {
				// Base64 image data is not text tokens; count a
				// flat per-image allowance instead of its length.
				chars += 1024
			}
		}
		chars += len(msg.ToolName)
	}
	return chars / 4 // approx 1 token per 4 chars
}
