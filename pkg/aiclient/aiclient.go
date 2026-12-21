package aiclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

// Client is a multi-provider AI client that streams responses.
type Client struct {
	provider string
	apiKey   string
	baseURL  string
}

// maxAPIErrorBytes caps how much of a provider error body is read into
// memory and embedded in an error message, so a large error page cannot
// grow memory without bound (same pattern as the Ollama tool error cap).
const maxAPIErrorBytes = 8192

// readAPIErrorBody reads at most maxAPIErrorBytes from r.
func readAPIErrorBody(r io.Reader) string {
	body, _ := io.ReadAll(io.LimitReader(r, maxAPIErrorBytes+1))
	if len(body) > maxAPIErrorBytes {
		body = body[:maxAPIErrorBytes]
	}
	return string(body)
}

// normalizeProvider canonicalizes a provider name for routing and
// default-URL lookup. Without it, "Anthropic" or " anthropic " missed
// every exact-match case below and silently fell through to the
// OpenAI-compatible path and the OpenAI default URL, so the request
// went to the wrong provider with that provider's credentials.
func normalizeProvider(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider))
}

// NewClient creates a new AI client for the specified provider.
func NewClient(provider, apiKey, baseURL string) *Client {
	provider = normalizeProvider(provider)
	if baseURL == "" {
		baseURL = getDefaultBaseURL(provider)
	}
	return &Client{
		provider: provider,
		apiKey:   apiKey,
		baseURL:  baseURL,
	}
}

func getDefaultBaseURL(provider string) string {
	switch normalizeProvider(provider) {
	case "openai", "openai-compatible":
		return "https://api.openai.com/v1"
	case "anthropic":
		return "https://api.anthropic.com"
	case "google":
		return "https://generativelanguage.googleapis.com/v1beta"
	case "groq":
		return "https://api.groq.com/openai/v1"
	case "xai":
		return "https://api.x.ai/v1"
	case "mistral":
		return "https://api.mistral.ai/v1"
	case "openrouter":
		return "https://openrouter.ai/api/v1"
	case "deepseek":
		return "https://api.deepseek.com"
	case "local-llm":
		return "http://127.0.0.1:4000/v1"
	default:
		return "https://api.openai.com/v1"
	}
}

// StreamOptions holds streaming configuration.
type StreamOptions struct {
	Temperature float32 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"maxTokens,omitempty"`
	TopP        float32 `json:"topP,omitempty"`
	Tools       []ai.ToolDefinition `json:"tools,omitempty"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
}

// StreamEvent represents a streaming event from the AI client.
type StreamEvent struct {
	Type       string          // "start", "text_delta", "thinking_delta", "tool_call_delta", "tool_call_complete", "usage", "done", "error"
	Text       string          `json:"text,omitempty"`
	Thinking   string          `json:"thinking,omitempty"`
	ToolCall   *ai.ToolCallData `json:"toolCall,omitempty"`
	Usage      *ai.Usage       `json:"usage,omitempty"`
	Error      error           `json:"error"`
	IsComplete bool            `json:"isComplete"`
	StopReason string          `json:"stopReason,omitempty"`
}

// Stream starts a streaming conversation with the AI.
func (c *Client) Stream(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions) (<-chan StreamEvent, error) {
	eventChan := make(chan StreamEvent, 100)

	// Route to provider-specific implementation
	switch c.provider {
	case "openai", "openrouter", "groq", "xai", "minimax", "deepseek", "local-llm", "openai-compatible":
		go c.streamOpenAICompatible(ctx, modelID, messages, opts, eventChan)
	case "anthropic":
		go c.streamAnthropic(ctx, modelID, messages, opts, eventChan)
	case "google":
		go c.streamGoogle(ctx, modelID, messages, opts, eventChan)
	case "mistral":
		go c.streamMistral(ctx, modelID, messages, opts, eventChan)
	default:
		go c.streamOpenAICompatible(ctx, modelID, messages, opts, eventChan)
	}

	return eventChan, nil
}

// streamOpenAICompatible handles OpenAI-compatible providers with SSE streaming.
func (c *Client) streamOpenAICompatible(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions, eventChan chan<- StreamEvent) {
	defer close(eventChan)

	// Convert messages to OpenAI format. System text is collected
	// and sent as one leading system message, mirroring the Anthropic
	// and Google paths: opts.SystemPrompt was previously dropped here,
	// so a caller that set it (instead of a system message) silently
	// lost its instructions on every OpenAI-compatible provider.
	systemPrompt := ""
	appendSystem := func(text string) {
		if text == "" {
			return
		}
		if systemPrompt != "" {
			systemPrompt += "\n"
		}
		systemPrompt += text
	}
	openAIMsgs := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "system" {
			appendSystem(textOf(msg))
			continue
		}
		openAIMsg := map[string]any{"role": string(msg.Role)}
		if msg.Role == ai.RoleTool {
			// Tool result messages use content as string, not array
			content := ""
			for _, c := range msg.Content {
				content += c.Text
			}
			openAIMsg["content"] = content
			openAIMsg["tool_call_id"] = msg.ToolCallID
		} else {
			content := make([]map[string]any, 0, len(msg.Content))
			toolCalls := make([]map[string]any, 0)
			text := ""
			for _, c := range msg.Content {
				if c.Type == ai.ContentTypeToolCall {
					// OpenAI wire format: tool calls live in a top-level
					// tool_calls array, not in content parts, and the
					// function arguments are a JSON string.
					args := c.Arguments
					if args == nil {
						args = map[string]any{}
					}
					argsJSON, err := json.Marshal(args)
					if err != nil {
						argsJSON = []byte("{}")
					}
					toolCalls = append(toolCalls, map[string]any{
						"id":   c.ToolCallID,
						"type": "function",
						"function": map[string]any{
							"name":      c.Name,
							"arguments": string(argsJSON),
						},
					})
					continue
				}
				item := map[string]any{"type": string(c.Type)}
				switch c.Type {
				case ai.ContentTypeText:
					item["text"] = c.Text
					text += c.Text
				case ai.ContentTypeImage:
					item["image_url"] = c.Image
					item["mime_type"] = c.MimeType
				case ai.ContentTypeThinking:
					item["thinking"] = c.Thinking
				}
				content = append(content, item)
			}
			if len(toolCalls) > 0 {
				openAIMsg["tool_calls"] = toolCalls
				openAIMsg["content"] = text
			} else {
				openAIMsg["content"] = content
			}
		}
		openAIMsgs = append(openAIMsgs, openAIMsg)
	}
	appendSystem(opts.SystemPrompt)
	if systemPrompt != "" {
		openAIMsgs = append([]map[string]any{{"role": "system", "content": systemPrompt}}, openAIMsgs...)
	}

	// Build request body
	body := map[string]any{
		"model":    modelID,
		"messages": openAIMsgs,
		"stream":   true,
	}

	if opts.Temperature != 0 {
		body["temperature"] = opts.Temperature
	}
	if opts.MaxTokens > 0 {
		body["max_tokens"] = opts.MaxTokens
	}
	if opts.TopP > 0 {
		body["top_p"] = opts.TopP
	}
	if len(opts.Tools) > 0 {
		tools := make([]map[string]any, 0, len(opts.Tools))
		for _, t := range opts.Tools {
			toolDef := map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
				},
			}
			if len(t.Parameters) > 0 {
				props := make(map[string]any)
				required := make([]string, 0)
				for _, p := range t.Parameters {
					props[p.Name] = map[string]string{"type": p.Type, "description": p.Description}
					if p.Required {
						required = append(required, p.Name)
					}
				}
				toolDef["function"].(map[string]any)["parameters"] = map[string]any{
					"type":       "object",
					"properties": props,
					"required":   required,
				}
			}
			tools = append(tools, toolDef)
		}
		body["tools"] = tools
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to marshal request: %w", err)}
		return
	}

	// Build and send request. Trim a trailing slash from the base
	// URL first (the Google path already does this): a configured
	// base URL such as "http://host/v1/" would otherwise produce
	// "//chat/completions", which many servers reject. The previous
	// conditional could never fire, because the endpoint built on
	// the line above always contains "/chat/completions".
	endpoint := strings.TrimRight(c.baseURL, "/") + "/chat/completions"

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to create request: %w", err)}
		return
	}

	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("request failed: %w", err)}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("API error %d: %s", resp.StatusCode, readAPIErrorBody(resp.Body))}
		return
	}

	// Parse SSE stream
	eventChan <- StreamEvent{Type: "start"}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	// Accumulate tool calls by index
	type partialToolCall struct {
		ID        string
		Name      string
		Arguments string
	}
	pendingCalls := make(map[int]*partialToolCall)
	stopReason := ""

	emitToolCalls := func() {
		if len(pendingCalls) == 0 {
			return
		}
		idxs := make([]int, 0, len(pendingCalls))
		for idx := range pendingCalls {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)
		for _, idx := range idxs {
			ptc := pendingCalls[idx]
			args := make(map[string]any)
			if ptc.Arguments != "" {
				if err := json.Unmarshal([]byte(ptc.Arguments), &args); err != nil {
					args["raw"] = ptc.Arguments
				}
			}
			eventChan <- StreamEvent{
				Type: "tool_call_complete",
				ToolCall: &ai.ToolCallData{
					ID:        ptc.ID,
					Name:      ptc.Name,
					Arguments: args,
				},
			}
		}
		pendingCalls = make(map[int]*partialToolCall)
	}

	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		// Parse the chunk
		var chunk struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			Created int64  `json:"created"`
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content   *string `json:"content"`
					Role      *string `json:"role"`
					ToolCalls []struct {
						Index    int     `json:"index"`
						ID       *string `json:"id"`
						Type     *string `json:"type"`
						Function *struct {
							Name      *string `json:"name"`
							Arguments *string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
				Index        int     `json:"index"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}

		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue // skip malformed chunks
		}

		if len(chunk.Choices) == 0 {
			// Providers that report usage in a trailing chunk send it
			// with an empty choices array; do not drop it.
			if chunk.Usage != nil {
				eventChan <- StreamEvent{
					Type: "usage",
					Usage: &ai.Usage{
						Input:       chunk.Usage.PromptTokens,
						Output:      chunk.Usage.CompletionTokens,
						TotalTokens: chunk.Usage.TotalTokens,
					},
				}
			}
			continue
		}

		choice := chunk.Choices[0]
		delta := choice.Delta

		// Text content
		if delta.Content != nil && *delta.Content != "" {
			eventChan <- StreamEvent{Type: "text_delta", Text: *delta.Content}
		}

		// Tool calls
		for _, tc := range delta.ToolCalls {
			idx := tc.Index
			if _, exists := pendingCalls[idx]; !exists {
				tcID := ""
				if tc.ID != nil {
					tcID = *tc.ID
				}
				name := ""
				if tc.Function != nil && tc.Function.Name != nil {
					name = *tc.Function.Name
				}
				pendingCalls[idx] = &partialToolCall{
					ID:   tcID,
					Name: name,
				}
				if tcID != "" {
					eventChan <- StreamEvent{
						Type: "tool_call_delta",
						ToolCall: &ai.ToolCallData{
							ID:   tcID,
							Name: name,
						},
					}
				}
			}

			ptc := pendingCalls[idx]
			if tc.ID != nil && *tc.ID != "" {
				ptc.ID = *tc.ID
			}
			if tc.Function != nil && tc.Function.Name != nil {
				ptc.Name = *tc.Function.Name
			}
			if tc.Function != nil && tc.Function.Arguments != nil {
				ptc.Arguments += *tc.Function.Arguments
			}
		}

		// Check finish reason. Do not return yet: a provider may send
		// a trailing usage-only chunk after the finish chunk, and the
		// shared done path below must remain the only done event.
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			stopReason = *choice.FinishReason
			emitToolCalls()

			if chunk.Usage != nil {
				eventChan <- StreamEvent{
					Type: "usage",
					Usage: &ai.Usage{
						Input:       chunk.Usage.PromptTokens,
						Output:      chunk.Usage.CompletionTokens,
						TotalTokens: chunk.Usage.TotalTokens,
					},
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("stream read error: %w", err)}
		return
	}

	// Flush any tool calls the provider streamed without a
	// finish_reason (for example a bare [DONE] or a clean EOF), so
	// the agent does not silently drop them and return empty text.
	emitToolCalls()

	// If we fell through (no finish reason), send done anyway
	eventChan <- StreamEvent{Type: "done", IsComplete: true, StopReason: stopReason}
}

// streamAnthropic handles Anthropic's streaming API.
func (c *Client) streamAnthropic(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions, eventChan chan<- StreamEvent) {
	defer close(eventChan)
	eventChan <- StreamEvent{Type: "start"}

	// Convert messages to Anthropic format
	anthropicMsgs := make([]map[string]any, 0, len(messages))
	systemPrompt := ""
	for _, msg := range messages {
		if msg.Role == ai.RoleAssistant {
			content := make([]map[string]any, 0, len(msg.Content))
			for _, c := range msg.Content {
				switch c.Type {
				case ai.ContentTypeText:
					content = append(content, map[string]any{"type": "text", "text": c.Text})
				case ai.ContentTypeThinking:
					content = append(content, map[string]any{"type": "thinking", "thinking": c.Thinking})
				case ai.ContentTypeToolCall:
					input := c.Arguments
					if input == nil {
						input = map[string]any{}
					}
					content = append(content, map[string]any{
						"type": "tool_use",
						"id":   c.ToolCallID,
						"name": c.Name,
						"input": input,
					})
				}
			}
			anthropicMsgs = append(anthropicMsgs, map[string]any{"role": "assistant", "content": content})
		} else if msg.Role == ai.RoleUser {
			content := make([]map[string]any, 0, len(msg.Content))
			for _, c := range msg.Content {
				item := map[string]any{"type": "text", "text": c.Text}
				content = append(content, item)
			}
			anthropicMsgs = append(anthropicMsgs, map[string]any{"role": "user", "content": content})
		} else if msg.Role == ai.RoleTool {
			// Parallel tool results form one user message; separate
			// user messages in a row break role alternation.
			block := map[string]any{"type": "tool_result", "tool_use_id": msg.ToolCallID, "content": textOf(msg)}
			if msg.IsError {
				block["is_error"] = true
			}
			if n := len(anthropicMsgs); n > 0 {
				if prev, ok := anthropicMsgs[n-1]["content"].([]map[string]any); ok && anthropicMsgs[n-1]["role"] == "user" && len(prev) > 0 && prev[0]["type"] == "tool_result" {
					anthropicMsgs[n-1]["content"] = append(prev, block)
					continue
				}
			}
			anthropicMsgs = append(anthropicMsgs, map[string]any{
				"role":    "user",
				"content": []map[string]any{block},
			})
		} else if msg.Role == "system" {
			systemPrompt += textOf(msg) + "\n"
		}
	}

	if opts.SystemPrompt != "" {
		if systemPrompt != "" {
			systemPrompt += "\n"
		}
		systemPrompt += opts.SystemPrompt
	}

	// Anthropic requires max_tokens; default when the caller left it unset.
	maxTokens := opts.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1024
	}

	body := map[string]any{
		"model":      modelID,
		"messages":   anthropicMsgs,
		"max_tokens": maxTokens,
		"stream":     true,
	}
	if opts.Temperature != 0 {
		body["temperature"] = opts.Temperature
	}
	if opts.TopP > 0 {
		body["top_p"] = opts.TopP
	}
	if systemPrompt != "" {
		body["system"] = systemPrompt
	}
	if len(opts.Tools) > 0 {
		tools := make([]map[string]any, 0, len(opts.Tools))
		for _, t := range opts.Tools {
			props := make(map[string]any)
			required := make([]string, 0)
			for _, p := range t.Parameters {
				props[p.Name] = map[string]string{"type": p.Type, "description": p.Description}
				if p.Required {
					required = append(required, p.Name)
				}
			}
			tools = append(tools, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"input_schema": map[string]any{
					"type":       "object",
					"properties": props,
					"required":   required,
				},
			})
		}
		body["tools"] = tools
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to marshal request: %w", err)}
		return
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/messages"
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to create request: %w", err)}
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	if c.apiKey != "" {
		req.Header.Set("x-api-key", c.apiKey)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("request failed: %w", err)}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("API error %d: %s", resp.StatusCode, readAPIErrorBody(resp.Body))}
		return
	}

	// Parse the Anthropic SSE stream (event/data line pairs).
	type anthropicUsage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	}
	type anthropicEvent struct {
		Type  string `json:"type"`
		Index int    `json:"index"`
		Delta *struct {
			Type         string `json:"type"`
			Text         string `json:"text"`
			Thinking     string `json:"thinking"`
			PartialJSON  string `json:"partial_json"`
			StopReason   string `json:"stop_reason"`
		} `json:"delta"`
		ContentBlock *struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"content_block"`
		Message *struct {
			Usage *anthropicUsage `json:"usage"`
		} `json:"message"`
		Usage *anthropicUsage `json:"usage"`
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}

	type partialBlock struct {
		ID   string
		Name string
		Args string
	}
	blocks := make(map[int]*partialBlock)
	inputTokens := 0
	stopReason := ""

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var ev anthropicEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue // skip malformed events
		}

		switch ev.Type {
		case "error":
			msg := "unknown error"
			if ev.Error != nil && ev.Error.Message != "" {
				msg = ev.Error.Message
			}
			eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("API error: %s", msg)}
			return
		case "message_start":
			if ev.Message != nil && ev.Message.Usage != nil {
				inputTokens = ev.Message.Usage.InputTokens
				eventChan <- StreamEvent{Type: "usage", Usage: &ai.Usage{
					Input: inputTokens, Output: ev.Message.Usage.OutputTokens,
					TotalTokens: inputTokens + ev.Message.Usage.OutputTokens,
				}}
			}
		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				blocks[ev.Index] = &partialBlock{ID: ev.ContentBlock.ID, Name: ev.ContentBlock.Name}
				if ev.ContentBlock.ID != "" {
					eventChan <- StreamEvent{Type: "tool_call_delta", ToolCall: &ai.ToolCallData{
						ID: ev.ContentBlock.ID, Name: ev.ContentBlock.Name,
					}}
				}
			}
		case "content_block_delta":
			if ev.Delta == nil {
				continue
			}
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					eventChan <- StreamEvent{Type: "text_delta", Text: ev.Delta.Text}
				}
			case "thinking_delta":
				if ev.Delta.Thinking != "" {
					eventChan <- StreamEvent{Type: "thinking_delta", Thinking: ev.Delta.Thinking}
				}
			case "input_json_delta":
				if b, ok := blocks[ev.Index]; ok {
					b.Args += ev.Delta.PartialJSON
				}
			}
		case "content_block_stop":
			if b, ok := blocks[ev.Index]; ok {
				args := make(map[string]any)
				if b.Args != "" {
					if err := json.Unmarshal([]byte(b.Args), &args); err != nil {
						args["raw"] = b.Args
					}
				}
				eventChan <- StreamEvent{Type: "tool_call_complete", ToolCall: &ai.ToolCallData{
					ID: b.ID, Name: b.Name, Arguments: args,
				}}
				delete(blocks, ev.Index)
			}
		case "message_delta":
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				stopReason = ev.Delta.StopReason
			}
			if ev.Usage != nil {
				eventChan <- StreamEvent{Type: "usage", Usage: &ai.Usage{
					Input: inputTokens, Output: ev.Usage.OutputTokens,
					TotalTokens: inputTokens + ev.Usage.OutputTokens,
				}}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("stream read error: %w", err)}
		return
	}

	// Flush tool_use blocks whose content_block_stop never arrived
	// (clean EOF or truncated stream), in index order.
	if len(blocks) > 0 {
		idxs := make([]int, 0, len(blocks))
		for idx := range blocks {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)
		for _, idx := range idxs {
			b := blocks[idx]
			args := make(map[string]any)
			if b.Args != "" {
				if err := json.Unmarshal([]byte(b.Args), &args); err != nil {
					args["raw"] = b.Args
				}
			}
			eventChan <- StreamEvent{Type: "tool_call_complete", ToolCall: &ai.ToolCallData{
				ID: b.ID, Name: b.Name, Arguments: args,
			}}
		}
	}

	eventChan <- StreamEvent{Type: "done", IsComplete: true, StopReason: stopReason}
}

// streamGoogle handles Google's Generative AI streaming API.
func (c *Client) streamGoogle(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions, eventChan chan<- StreamEvent) {
	defer close(eventChan)
	eventChan <- StreamEvent{Type: "start"}

	// Convert messages to Google format: user/model contents, with tool
	// results as functionResponse parts in a user content.
	contents := make([]map[string]any, 0, len(messages))
	systemPrompt := ""
	for _, msg := range messages {
		switch msg.Role {
		case "system":
			systemPrompt += textOf(msg) + "\n"
		case ai.RoleTool:
			name := msg.ToolName
			if name == "" {
				name = msg.ToolCallID
			}
			part := map[string]any{
				"functionResponse": map[string]any{
					"name":     name,
					"response": map[string]any{"result": textOf(msg)},
				},
			}
			// Parallel tool results form one user content; separate
			// user contents in a row break role alternation.
			if n := len(contents); n > 0 {
				if prevParts, ok := contents[n-1]["parts"].([]map[string]any); ok && contents[n-1]["role"] == "user" && len(prevParts) > 0 {
					if _, isResponse := prevParts[0]["functionResponse"]; isResponse {
						contents[n-1]["parts"] = append(prevParts, part)
						continue
					}
				}
			}
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": []map[string]any{part},
			})
		case ai.RoleAssistant, ai.RoleUser:
			role := "user"
			if msg.Role == ai.RoleAssistant {
				role = "model"
			}
			parts := make([]map[string]any, 0, len(msg.Content))
			for _, part := range msg.Content {
				switch part.Type {
				case ai.ContentTypeText:
					if part.Text != "" {
						parts = append(parts, map[string]any{"text": part.Text})
					}
				case ai.ContentTypeToolCall:
					args := part.Arguments
					if args == nil {
						args = map[string]any{}
					}
					parts = append(parts, map[string]any{
						"functionCall": map[string]any{"name": part.Name, "args": args},
					})
				}
			}
			if len(parts) > 0 {
				contents = append(contents, map[string]any{"role": role, "parts": parts})
			}
		}
	}
	if opts.SystemPrompt != "" {
		if systemPrompt != "" && !strings.HasSuffix(systemPrompt, "\n") {
			systemPrompt += "\n"
		}
		systemPrompt += opts.SystemPrompt
	}
	systemPrompt = strings.TrimSpace(systemPrompt)

	body := map[string]any{"contents": contents}
	if systemPrompt != "" {
		body["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": systemPrompt}},
		}
	}
	genConfig := map[string]any{}
	if opts.Temperature != 0 {
		genConfig["temperature"] = opts.Temperature
	}
	if opts.MaxTokens > 0 {
		genConfig["maxOutputTokens"] = opts.MaxTokens
	}
	if opts.TopP > 0 {
		genConfig["topP"] = opts.TopP
	}
	if len(genConfig) > 0 {
		body["generationConfig"] = genConfig
	}
	if len(opts.Tools) > 0 {
		decls := make([]map[string]any, 0, len(opts.Tools))
		for _, t := range opts.Tools {
			decl := map[string]any{"name": t.Name, "description": t.Description}
			if len(t.Parameters) > 0 {
				props := make(map[string]any)
				required := make([]string, 0)
				for _, p := range t.Parameters {
					props[p.Name] = map[string]string{"type": googleSchemaType(p.Type), "description": p.Description}
					if p.Required {
						required = append(required, p.Name)
					}
				}
				decl["parameters"] = map[string]any{
					"type": "OBJECT", "properties": props, "required": required,
				}
			}
			decls = append(decls, decl)
		}
		body["tools"] = []map[string]any{{"functionDeclarations": decls}}
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to marshal request: %w", err)}
		return
	}
	endpoint := strings.TrimRight(c.baseURL, "/") + "/models/" + modelID + ":streamGenerateContent?alt=sse"
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("failed to create request: %w", err)}
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("x-goog-api-key", c.apiKey)
	}

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("request failed: %w", err)}
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("API error %d: %s", resp.StatusCode, readAPIErrorBody(resp.Body))}
		return
	}

	type googleChunk struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text         string `json:"text"`
					FunctionCall *struct {
						Name string         `json:"name"`
						Args map[string]any `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		UsageMetadata *struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
		Error *struct {
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}

	stopReason := ""
	toolSeq := 0
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var chunk googleChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue // skip malformed chunks
		}
		if chunk.Error != nil {
			msg := chunk.Error.Message
			if msg == "" {
				msg = "unknown error"
			}
			eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("API error: %s", msg)}
			return
		}
		if chunk.UsageMetadata != nil {
			eventChan <- StreamEvent{Type: "usage", Usage: &ai.Usage{
				Input: chunk.UsageMetadata.PromptTokenCount, Output: chunk.UsageMetadata.CandidatesTokenCount,
				TotalTokens: chunk.UsageMetadata.TotalTokenCount,
			}}
		}
		if len(chunk.Candidates) == 0 {
			continue
		}
		candidate := chunk.Candidates[0]
		if candidate.FinishReason != "" {
			stopReason = candidate.FinishReason
		}
		for _, part := range candidate.Content.Parts {
			if part.Text != "" {
				eventChan <- StreamEvent{Type: "text_delta", Text: part.Text}
			}
			if part.FunctionCall != nil {
				toolSeq++
				args := part.FunctionCall.Args
				if args == nil {
					args = make(map[string]any)
				}
				eventChan <- StreamEvent{Type: "tool_call_complete", ToolCall: &ai.ToolCallData{
					ID: fmt.Sprintf("call_%s_%d", part.FunctionCall.Name, toolSeq), Name: part.FunctionCall.Name, Arguments: args,
				}}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		eventChan <- StreamEvent{Type: "error", Error: fmt.Errorf("stream read error: %w", err)}
		return
	}
	eventChan <- StreamEvent{Type: "done", IsComplete: true, StopReason: stopReason}
}

// streamMistral handles Mistral AI's streaming API.
func (c *Client) streamMistral(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions, eventChan chan<- StreamEvent) {
	// Mistral uses the OpenAI-compatible API. Do not close the channel or
	// emit start here: streamOpenAICompatible owns both, and closing again
	// would panic when this deferred close ran after it returned.
	c.streamOpenAICompatible(ctx, modelID, messages, opts, eventChan)
}

// Complete is a convenience method that waits for the stream to complete and returns the final response.
func (c *Client) Complete(ctx context.Context, modelID string, messages []ai.Message, opts StreamOptions) (string, *ai.Usage, error) {
	stream, err := c.Stream(ctx, modelID, messages, opts)
	if err != nil {
		return "", nil, err
	}

	var fullResponse string
	var usage *ai.Usage

	for event := range stream {
		switch event.Type {
		case "error":
			return "", usage, event.Error
		case "text_delta":
			fullResponse += event.Text
		case "usage":
			usage = event.Usage
		}
	}

	return fullResponse, usage, nil
}

// googleSchemaType maps a JSON-schema type name to Google's Schema
// type enum. Google rejects the lowercase JSON form ("string",
// "object", ...); its enum values are uppercase ("STRING", "OBJECT").
// Agent tool definitions carry the lowercase JSON form, so the Google
// path must convert, while OpenAI and Anthropic keep the lowercase.
func googleSchemaType(t string) string {
	switch strings.ToLower(t) {
	case "", "string":
		return "STRING"
	case "integer", "int":
		return "INTEGER"
	case "number", "float", "double":
		return "NUMBER"
	case "boolean", "bool":
		return "BOOLEAN"
	case "array":
		return "ARRAY"
	case "object":
		return "OBJECT"
	default:
		return strings.ToUpper(t)
	}
}

// textOf extracts text from a message's content blocks.
func textOf(msg ai.Message) string {
	var text string
	for _, c := range msg.Content {
		if c.Text != "" {
			text += c.Text + " "
		}
	}
	return strings.TrimSpace(text)
}
