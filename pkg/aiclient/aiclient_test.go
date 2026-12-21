package aiclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

func TestReadAPIErrorBodyCapsLargeBody(t *testing.T) {
	got := readAPIErrorBody(strings.NewReader(strings.Repeat("x", maxAPIErrorBytes+5000)))
	if len(got) != maxAPIErrorBytes {
		t.Fatalf("len = %d, want %d", len(got), maxAPIErrorBytes)
	}
}

func TestReadAPIErrorBodyKeepsSmallBody(t *testing.T) {
	if got := readAPIErrorBody(strings.NewReader("boom")); got != "boom" {
		t.Fatalf("got = %q, want %q", got, "boom")
	}
}

func TestStreamOpenAICompatibleCapsErrorBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("x", 20000)))
	}))
	defer srv.Close()

	client := NewClient("openai", "", srv.URL)
	messages := []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "hi"}}},
	}
	stream, err := client.Stream(context.Background(), "test-model", messages, StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var errEvent *StreamEvent
	for ev := range stream {
		if ev.Type == "error" {
			e := ev
			errEvent = &e
		}
	}
	if errEvent == nil || errEvent.Error == nil {
		t.Fatal("expected an error event, got none")
	}
	wantMax := len("API error 500: ") + maxAPIErrorBytes
	if len(errEvent.Error.Error()) > wantMax {
		t.Fatalf("error length = %d, want <= %d", len(errEvent.Error.Error()), wantMax)
	}
}

func anthropicMessages() []ai.Message {
	return []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "hi"}}},
	}
}

func TestStreamAnthropicParsesTextStream(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\n" +
				"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hel\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n" +
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}\n\n" +
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var text string
	var done *StreamEvent
	var usage *ai.Usage
	for ev := range stream {
		switch ev.Type {
		case "error":
			t.Fatalf("unexpected error event: %v", ev.Error)
		case "text_delta":
			text += ev.Text
		case "usage":
			usage = ev.Usage
		case "done":
			e := ev
			done = &e
		}
	}
	if text != "Hello" {
		t.Fatalf("text = %q, want %q", text, "Hello")
	}
	if done == nil || !done.IsComplete || done.StopReason != "end_turn" {
		t.Fatalf("done = %+v, want complete with stop_reason end_turn", done)
	}
	if usage == nil || usage.Input != 10 || usage.Output != 5 || usage.TotalTokens != 15 {
		t.Fatalf("usage = %+v, want 10 in / 5 out / 15 total", usage)
	}
	if gotPath != "/messages" {
		t.Fatalf("path = %q, want /messages", gotPath)
	}
	if gotBody["max_tokens"] != float64(1024) {
		t.Fatalf("max_tokens = %v, want default 1024", gotBody["max_tokens"])
	}
}

func TestStreamAnthropicSendsTemperatureAndTopP(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{Temperature: 0.25, TopP: 0.5})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	if gotBody["temperature"] != float64(0.25) {
		t.Fatalf("temperature = %v, want 0.25", gotBody["temperature"])
	}
	if gotBody["top_p"] != float64(0.5) {
		t.Fatalf("top_p = %v, want 0.5", gotBody["top_p"])
	}
}

func TestStreamAnthropicReportsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "bad-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var errEvent *StreamEvent
	sawDone := false
	for ev := range stream {
		if ev.Type == "error" {
			e := ev
			errEvent = &e
		}
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if errEvent == nil || errEvent.Error == nil || !strings.Contains(errEvent.Error.Error(), "API error 401") {
		t.Fatalf("errEvent = %+v, want API error 401", errEvent)
	}
	if sawDone {
		t.Fatal("done event emitted after an HTTP error")
	}
}

func TestStreamAnthropicParsesToolUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_1\",\"name\":\"get_weather\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"city\\\":\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"\\\"Detroit\\\"}\"}}\n\n" +
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"}}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var complete *StreamEvent
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "tool_call_complete" {
			e := ev
			complete = &e
		}
	}
	if complete == nil || complete.ToolCall == nil {
		t.Fatal("expected a tool_call_complete event, got none")
	}
	if complete.ToolCall.ID != "toolu_1" || complete.ToolCall.Name != "get_weather" {
		t.Fatalf("tool call = %+v, want toolu_1/get_weather", complete.ToolCall)
	}
	if complete.ToolCall.Arguments["city"] != "Detroit" {
		t.Fatalf("arguments = %v, want city=Detroit", complete.ToolCall.Arguments)
	}
}

func TestStreamAnthropicFlushesToolUseWithoutBlockStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_9\",\"name\":\"get_weather\"}}\n\n" +
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"city\\\":\\\"Detroit\\\"}\"}}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var complete *StreamEvent
	sawDone := false
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "tool_call_complete" {
			e := ev
			complete = &e
		}
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if complete == nil || complete.ToolCall == nil {
		t.Fatal("expected a tool_call_complete flushed at EOF without content_block_stop, got none")
	}
	if complete.ToolCall.ID != "toolu_9" || complete.ToolCall.Arguments["city"] != "Detroit" {
		t.Fatalf("tool call = %+v, want toolu_9 city=Detroit", complete.ToolCall)
	}
	if !sawDone {
		t.Fatal("expected done after flush")
	}
}

func TestStreamAnthropicMergesParallelToolResults(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL)
	messages := []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "weather and time?"}}},
		ai.NewToolCallMessage([]ai.ToolCallData{
			{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}},
			{ID: "call_2", Name: "get_time", Arguments: map[string]any{}},
		}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewToolResultMessage("call_2", "get_time", "boom", true),
	}
	stream, err := client.Stream(context.Background(), "claude-test", messages, StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	sent, _ := gotBody["messages"].([]any)
	if len(sent) != 3 {
		t.Fatalf("messages = %v, want 3 entries (user, assistant, merged user)", gotBody["messages"])
	}
	merged, _ := sent[2].(map[string]any)
	if merged["role"] != "user" {
		t.Fatalf("merged message = %v, want role user", merged)
	}
	blocks, _ := merged["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("tool_result blocks = %v, want 2 in one user message", merged["content"])
	}
	second, _ := blocks[1].(map[string]any)
	if second["tool_use_id"] != "call_2" || second["is_error"] != true {
		t.Fatalf("second block = %v, want tool_use_id call_2 with is_error true", second)
	}
}

func googleMessages() []ai.Message {
	return []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "hi"}}},
	}
}

func TestStreamGoogleParsesTextStream(t *testing.T) {
	var gotPath, gotAlt, gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAlt = r.URL.Query().Get("alt")
		gotKey = r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hel\"}]}}]}\n\n" +
				"data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"lo\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":10,\"candidatesTokenCount\":5,\"totalTokenCount\":15}}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("google", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "gemini-test", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var text string
	var done *StreamEvent
	var usage *ai.Usage
	for ev := range stream {
		switch ev.Type {
		case "error":
			t.Fatalf("unexpected error event: %v", ev.Error)
		case "text_delta":
			text += ev.Text
		case "usage":
			usage = ev.Usage
		case "done":
			e := ev
			done = &e
		}
	}
	if text != "Hello" {
		t.Fatalf("text = %q, want %q", text, "Hello")
	}
	if done == nil || !done.IsComplete || done.StopReason != "STOP" {
		t.Fatalf("done = %+v, want complete with stop_reason STOP", done)
	}
	if usage == nil || usage.Input != 10 || usage.Output != 5 || usage.TotalTokens != 15 {
		t.Fatalf("usage = %+v, want 10 in / 5 out / 15 total", usage)
	}
	if gotPath != "/models/gemini-test:streamGenerateContent" {
		t.Fatalf("path = %q, want /models/gemini-test:streamGenerateContent", gotPath)
	}
	if gotAlt != "sse" {
		t.Fatalf("alt = %q, want sse", gotAlt)
	}
	if gotKey != "test-key" {
		t.Fatalf("x-goog-api-key = %q, want test-key", gotKey)
	}
	contents, _ := gotBody["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("contents = %v, want 1 entry", gotBody["contents"])
	}
}

func TestStreamGoogleReportsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()

	client := NewClient("google", "bad-key", srv.URL)
	stream, err := client.Stream(context.Background(), "gemini-test", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var errEvent *StreamEvent
	sawDone := false
	for ev := range stream {
		if ev.Type == "error" {
			e := ev
			errEvent = &e
		}
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if errEvent == nil || errEvent.Error == nil || !strings.Contains(errEvent.Error.Error(), "API error 401") {
		t.Fatalf("errEvent = %+v, want API error 401", errEvent)
	}
	if sawDone {
		t.Fatal("done event emitted after an HTTP error")
	}
}

func TestStreamOpenAICompatibleSendsToolCallHistory(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"sunny\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL)
	messages := []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "weather?"}}},
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
	}
	stream, err := client.Stream(context.Background(), "test-model", messages, StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	sent, _ := gotBody["messages"].([]any)
	if len(sent) != 3 {
		t.Fatalf("messages = %v, want 3 entries", gotBody["messages"])
	}
	assistant, _ := sent[1].(map[string]any)
	calls, _ := assistant["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Fatalf("tool_calls = %v, want 1 entry in %v", assistant["tool_calls"], assistant)
	}
	call, _ := calls[0].(map[string]any)
	if call["id"] != "call_1" || call["type"] != "function" {
		t.Fatalf("tool call = %v, want id call_1 type function", call)
	}
	fn, _ := call["function"].(map[string]any)
	if fn["name"] != "get_weather" || fn["arguments"] != `{"city":"Detroit"}` {
		t.Fatalf("function = %v, want get_weather with JSON-string arguments", fn)
	}
	toolMsg, _ := sent[2].(map[string]any)
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] != "call_1" {
		t.Fatalf("tool message = %v, want role tool with tool_call_id call_1", toolMsg)
	}
}

func TestStreamAnthropicRejectsBadBaseURLWithoutPanic(t *testing.T) {
	client := NewClient("anthropic", "test-key", "://bad-url")
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var errEvent *StreamEvent
	sawDone := false
	for ev := range stream {
		if ev.Type == "error" {
			e := ev
			errEvent = &e
		}
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if errEvent == nil || errEvent.Error == nil {
		t.Fatal("expected an error event for a bad base URL, got none")
	}
	if sawDone {
		t.Fatal("done event emitted after a request-creation error")
	}
}

func TestStreamOpenAICompatibleFlushesToolCallsWithoutFinishReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{\\\"city\\\":\"}}]},\"finish_reason\":null}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"Detroit\\\"}\"}}]},\"finish_reason\":null}]}\n\n" +
				"data: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "test-model", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var complete *StreamEvent
	sawDone := false
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "tool_call_complete" {
			e := ev
			complete = &e
		}
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if complete == nil || complete.ToolCall == nil {
		t.Fatal("expected a tool_call_complete flushed on [DONE] without finish_reason, got none")
	}
	if complete.ToolCall.ID != "call_1" || complete.ToolCall.Name != "get_weather" {
		t.Fatalf("tool call = %+v, want call_1/get_weather", complete.ToolCall)
	}
	if complete.ToolCall.Arguments["city"] != "Detroit" {
		t.Fatalf("arguments = %v, want city=Detroit", complete.ToolCall.Arguments)
	}
	if !sawDone {
		t.Fatal("expected done after flush")
	}
}

func TestStreamGoogleParsesFunctionCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"functionCall\":{\"name\":\"get_weather\",\"args\":{\"city\":\"Detroit\"}}}]},\"finishReason\":\"STOP\"}]}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("google", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "gemini-test", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var complete *StreamEvent
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "tool_call_complete" {
			e := ev
			complete = &e
		}
	}
	if complete == nil || complete.ToolCall == nil {
		t.Fatal("expected a tool_call_complete event, got none")
	}
	if complete.ToolCall.ID == "" || complete.ToolCall.Name != "get_weather" {
		t.Fatalf("tool call = %+v, want non-empty ID and get_weather", complete.ToolCall)
	}
	if complete.ToolCall.Arguments["city"] != "Detroit" {
		t.Fatalf("arguments = %v, want city=Detroit", complete.ToolCall.Arguments)
	}
}

func TestStreamGoogleMergesParallelToolResults(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("google", "test-key", srv.URL)
	messages := []ai.Message{
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "weather and time?"}}},
		ai.NewToolCallMessage([]ai.ToolCallData{
			{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}},
			{ID: "call_2", Name: "get_time"},
		}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewToolResultMessage("call_2", "get_time", "noon", false),
	}
	stream, err := client.Stream(context.Background(), "gemini-test", messages, StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	contents, _ := gotBody["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("contents = %v, want 3 entries (user, model, merged user)", gotBody["contents"])
	}
	model, _ := contents[1].(map[string]any)
	modelParts, _ := model["parts"].([]any)
	if len(modelParts) != 2 {
		t.Fatalf("model parts = %v, want 2 functionCall parts", model["parts"])
	}
	secondCall, _ := modelParts[1].(map[string]any)
	fnCall, _ := secondCall["functionCall"].(map[string]any)
	args, _ := fnCall["args"].(map[string]any)
	if args == nil || len(args) != 0 {
		t.Fatalf("second functionCall args = %v, want empty object not null", fnCall["args"])
	}
	merged, _ := contents[2].(map[string]any)
	if merged["role"] != "user" {
		t.Fatalf("merged content = %v, want role user", merged)
	}
	parts, _ := merged["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("functionResponse parts = %v, want 2 in one user content", merged["parts"])
	}
	first, _ := parts[0].(map[string]any)
	resp, _ := first["functionResponse"].(map[string]any)
	if resp["name"] != "get_weather" {
		t.Fatalf("first functionResponse = %v, want name get_weather", resp)
	}
}

func TestStreamGoogleSendsUppercaseSchemaTypes(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("google", "test-key", srv.URL)
	opts := StreamOptions{Tools: []ai.ToolDefinition{{
		Name:        "get_weather",
		Description: "Get weather",
		Parameters: []ai.ToolParameter{
			{Name: "city", Type: "string", Description: "City", Required: true},
			{Name: "days", Type: "integer", Description: "Days"},
			{Name: "metric", Type: "boolean", Description: "Metric"},
		},
	}}}
	stream, err := client.Stream(context.Background(), "gemini-test", googleMessages(), opts)
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	tools, _ := gotBody["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v, want 1 entry", gotBody["tools"])
	}
	group, _ := tools[0].(map[string]any)
	decls, _ := group["functionDeclarations"].([]any)
	if len(decls) != 1 {
		t.Fatalf("functionDeclarations = %v, want 1 entry", group["functionDeclarations"])
	}
	decl, _ := decls[0].(map[string]any)
	params, _ := decl["parameters"].(map[string]any)
	if params["type"] != "OBJECT" {
		t.Fatalf("parameters type = %v, want OBJECT (Google enum form)", params["type"])
	}
	props, _ := params["properties"].(map[string]any)
	want := map[string]string{"city": "STRING", "days": "INTEGER", "metric": "BOOLEAN"}
	for name, wantType := range want {
		prop, _ := props[name].(map[string]any)
		if prop["type"] != wantType {
			t.Fatalf("property %s type = %v, want %s", name, prop["type"], wantType)
		}
	}
}

func TestStreamOpenAICompatibleSendsSystemPrompt(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL)
	messages := []ai.Message{
		ai.NewTextMessage("system", "You are Hermes."),
		{Role: ai.RoleUser, Content: []ai.Content{{Type: ai.ContentTypeText, Text: "hi"}}},
	}
	stream, err := client.Stream(context.Background(), "test-model", messages, StreamOptions{SystemPrompt: "Be concise."})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	sent, _ := gotBody["messages"].([]any)
	if len(sent) != 2 {
		t.Fatalf("messages = %v, want 2 entries (merged system, user)", gotBody["messages"])
	}
	system, _ := sent[0].(map[string]any)
	if system["role"] != "system" {
		t.Fatalf("first message = %v, want role system", system)
	}
	content, _ := system["content"].(string)
	if !strings.Contains(content, "You are Hermes.") || !strings.Contains(content, "Be concise.") {
		t.Fatalf("system content = %q, want both the history system text and opts.SystemPrompt", content)
	}
	user, _ := sent[1].(map[string]any)
	if user["role"] != "user" {
		t.Fatalf("second message = %v, want role user", user)
	}
}

func TestStreamOpenAICompatibleEmitsUsageAfterFinishReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"total_tokens\":15}}\n\n" +
				"data: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "test-model", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var usage *ai.Usage
	var done *StreamEvent
	doneCount := 0
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "usage" {
			usage = ev.Usage
		}
		if ev.Type == "done" {
			e := ev
			done = &e
			doneCount++
		}
	}
	if usage == nil || usage.Input != 10 || usage.Output != 5 || usage.TotalTokens != 15 {
		t.Fatalf("usage = %+v, want 10 in / 5 out / 15 total from trailing chunk", usage)
	}
	if done == nil || !done.IsComplete || done.StopReason != "stop" || doneCount != 1 {
		t.Fatalf("done = %+v count=%d, want one complete done with stop_reason stop", done, doneCount)
	}
}

func TestStreamOpenAICompatibleUsesLateToolCallID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"get_weather\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_9\",\"function\":{\"arguments\":\"\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n" +
				"data: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "test-model", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	var complete *StreamEvent
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
		if ev.Type == "tool_call_complete" {
			e := ev
			complete = &e
		}
	}
	if complete == nil || complete.ToolCall == nil {
		t.Fatal("expected a tool_call_complete event, got none")
	}
	if complete.ToolCall.ID != "call_9" || complete.ToolCall.Name != "get_weather" {
		t.Fatalf("tool call = %+v, want call_9/get_weather from the late ID delta", complete.ToolCall)
	}
}

func TestStreamOpenAICompatibleTrimsTrailingSlashBaseURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewClient("openai", "test-key", srv.URL+"/v1/")
	stream, err := client.Stream(context.Background(), "test-model", googleMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path = %q, want /v1/chat/completions (no double slash)", gotPath)
	}
}

func TestNewClientNormalizesProvider(t *testing.T) {
	cases := []struct {
		in       string
		wantProv string
		wantURL  string
	}{
		{" Anthropic ", "anthropic", "https://api.anthropic.com"},
		{"OPENAI", "openai", "https://api.openai.com/v1"},
		{"Google", "google", "https://generativelanguage.googleapis.com/v1beta"},
		{" local-llm ", "local-llm", "http://127.0.0.1:4000/v1"},
		{"openai", "openai", "https://api.openai.com/v1"},
	}
	for _, tc := range cases {
		c := NewClient(tc.in, "k", "")
		if c.provider != tc.wantProv {
			t.Fatalf("NewClient(%q).provider = %q, want %q", tc.in, c.provider, tc.wantProv)
		}
		if c.baseURL != tc.wantURL {
			t.Fatalf("NewClient(%q).baseURL = %q, want %q", tc.in, c.baseURL, tc.wantURL)
		}
	}
	if got := getDefaultBaseURL(" Anthropic "); got != "https://api.anthropic.com" {
		t.Fatalf("getDefaultBaseURL( Anthropic ) = %q, want anthropic URL", got)
	}
}

func TestStreamNormalizesProviderCaseAndSpace(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClient(" Anthropic ", "test-key", srv.URL)
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	if gotPath != "/messages" {
		t.Fatalf("path = %q, want /messages (Anthropic route, not OpenAI-compatible)", gotPath)
	}
}

func TestStreamAnthropicTrimsTrailingSlashBaseURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()

	client := NewClient("anthropic", "test-key", srv.URL+"/")
	stream, err := client.Stream(context.Background(), "claude-test", anthropicMessages(), StreamOptions{})
	if err != nil {
		t.Fatalf("Stream error: %v", err)
	}
	for ev := range stream {
		if ev.Type == "error" {
			t.Fatalf("unexpected error event: %v", ev.Error)
		}
	}
	if gotPath != "/messages" {
		t.Fatalf("path = %q, want /messages (no double slash)", gotPath)
	}
}
