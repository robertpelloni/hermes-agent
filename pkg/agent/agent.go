package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
	"github.com/robertpelloni/hermes-agent/pkg/aiclient"
	"github.com/robertpelloni/hermes-agent/pkg/prompttemplates"
	"github.com/robertpelloni/hermes-agent/pkg/skill"
	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

// Agent is the core Hermes AI agent.
type Agent struct {
	config     Config
	running    bool
	skills     *skill.Repository
	skillErr   error
	skillCount int
}

// Config holds agent configuration.
type Config struct {
	Model         string
	Provider      string
	APIKey        string
	BaseURL       string
	MaxTokens     int
	Temperature   float32
	TopP          float32
	MaxIterations int
	SystemPrompt  string
	SessionTTL    time.Duration
	// SkillsDir is walked for SKILL.md files at construction when
	// non-empty. A missing/unreadable dir is recorded, not fatal:
	// skill discovery must never stop the agent from starting.
	SkillsDir string
}

// DefaultConfig returns a default agent configuration.
func DefaultConfig() Config {
	apiKey := os.Getenv("HERMES_FREE_LLM_API_KEY")
	if apiKey == "" {
		apiKey = "not-needed"
	}

	// Load system prompt from template (configurable via HERMES_PROMPT_TEMPLATE env var)
	promptTemplate := getEnvDefault("HERMES_PROMPT_TEMPLATE", "default")
	systemPrompt := prompttemplates.Default()
	if loaded, err := prompttemplates.Load(promptTemplate); err == nil {
		systemPrompt = loaded
	} else if promptTemplate != "default" {
		fmt.Fprintf(os.Stderr, "[hermes] warning: prompt template %q not found, using default\n", promptTemplate)
	}

	return Config{
		// HERMES_MODEL/HERMES_PROVIDER override the local defaults so the
		// Go agent honours the same env config the launcher documents
		// (HERMES_PORT is already read in cmd/hermes); unset keeps the
		// free local model.
		Model:         getEnvDefault("HERMES_MODEL", "free-llm"),
		Provider:      getEnvDefault("HERMES_PROVIDER", "local-llm"),
		APIKey:        apiKey,
		BaseURL:       fmt.Sprintf("http://127.0.0.1:%s/v1", getEnvDefault("HERMES_FREE_LLM_PORT", "4000")),
		MaxTokens:     4096,
		Temperature:   0.7,
		TopP:          0.9,
		MaxIterations: 10,
		SystemPrompt:  systemPrompt,
		SessionTTL:    24 * time.Hour,
		// HERMES_SKILLS_DIR overrides; the default matches the
		// checkout layout the launcher runs from (repo-root skills/).
		SkillsDir: getEnvDefault("HERMES_SKILLS_DIR", "skills"),
	}
}

func getEnvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvDefaultInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		// Parse the whole value: Sscanf("%d") silently accepted a
		// numeric prefix ("8000abc" became 8000), and a zero or
		// negative threshold made maybeCompact compact every turn.
		// Invalid or non-positive values fall back, matching
		// pkg/compaction.New, which defaults a non-positive threshold.
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

// New creates a new Hermes Agent. When the config names a skills
// directory, discovery runs here so every consumer (CLI platform,
// gateway, agent mode) sees the same loaded set; a load failure is
// kept for inspection via SkillLoadError and never fails construction.
func New(cfg Config) *Agent {
	a := &Agent{config: cfg, running: false, skills: skill.NewRepository()}
	if cfg.SkillsDir != "" {
		if n, err := a.skills.LoadDir(cfg.SkillsDir); err != nil {
			a.skillErr = err
		} else {
			a.skillCount = n
		}
	}
	return a
}

// Skills returns copies of the discovered skills, sorted by name.
func (a *Agent) Skills() []*skill.Skill {
	if a.skills == nil {
		return nil
	}
	return a.skills.List()
}

// SkillCount reports how many skills the last load registered.
func (a *Agent) SkillCount() int { return a.skillCount }

// SkillLoadError returns the last discovery failure, if any.
func (a *Agent) SkillLoadError() error { return a.skillErr }

// LoadSkills (re)loads skills from dir, replacing the recorded
// count/error. It returns how many skills were registered.
func (a *Agent) LoadSkills(dir string) (int, error) {
	if a.skills == nil {
		a.skills = skill.NewRepository()
	}
	n, err := a.skills.LoadDir(dir)
	if err != nil {
		a.skillErr = err
		return 0, err
	}
	a.skillErr = nil
	a.skillCount = n
	a.config.SkillsDir = dir
	return n, nil
}

// Run starts the agent's main loop (no-op for now; the agent is driven per-message).
func (a *Agent) Run(ctx context.Context) error {
	fmt.Printf("[hermes] Agent ready: model=%s provider=%s baseURL=%s\n", a.config.Model, a.config.Provider, a.config.BaseURL)
	if a.skillCount > 0 {
		fmt.Printf("[hermes] Skills loaded: %d from %s\n", a.skillCount, a.config.SkillsDir)
	} else if a.skillErr != nil {
		fmt.Fprintf(os.Stderr, "[hermes] warning: skill discovery failed: %v\n", a.skillErr)
	}
	a.running = true
	return nil
}

// SystemPrompt returns the configured system prompt.
func (a *Agent) SystemPrompt() string {
	return a.config.SystemPrompt
}

// HandleMessage processes an incoming user message through the full agent loop.
func (a *Agent) HandleMessage(ctx context.Context, platform, userID, text string) (string, error) {
	fmt.Printf("[hermes] Message from %s/%s: %s\n", platform, userID, text)
	return a.runConversation(ctx, text)
}

// HandleMessageStream processes a user message and streams events on the returned channel.
// The caller must read from the channel until it is closed.
func (a *Agent) HandleMessageStream(ctx context.Context, platform, userID, text string) <-chan StreamEvent {
	ch := make(chan StreamEvent, 64)
	go func() {
		defer close(ch)
		a.handleMessageStreamImpl(ctx, text, ch)
	}()
	return ch
}

// handleMessageStreamImpl is the goroutine that emits StreamEvents.
func (a *Agent) handleMessageStreamImpl(ctx context.Context, userText string, ch chan<- StreamEvent) {
	messages := a.buildInitialMessages(userText)

	for iter := 0; iter < a.config.MaxIterations; iter++ {
		messages = a.maybeCompact(messages)
		toolDefs := a.buildToolDefinitions()
		client := aiclient.NewClient(a.config.Provider, a.config.APIKey, a.config.BaseURL)

		var assistantText string
		var pendingToolCalls []ai.ToolCallData
		var usage *ai.Usage

		stream, err := client.Stream(ctx, a.config.Model, messages, aiclient.StreamOptions{
			Temperature: a.config.Temperature,
			MaxTokens:   a.config.MaxTokens,
			TopP:        a.config.TopP,
			Tools:       toolDefs,
		})
		if err != nil {
			ch <- StreamEvent{Type: EventError, Error: fmt.Errorf("ai stream error: %w", err)}
			ch <- StreamEvent{Type: EventDone}
			return
		}

		partials := make(map[int]*partialTool)
		toolStartEmitted := make(map[string]bool)

		for event := range stream {
			switch event.Type {
			case "error":
				ch <- StreamEvent{Type: EventError, Error: event.Error}
				ch <- StreamEvent{Type: EventDone}
				return

			case "text_delta":
				assistantText += event.Text
				ch <- StreamEvent{Type: EventText, Text: event.Text}

			case "thinking_delta":
				if event.Thinking != "" {
					// thinking is included in the final response
				}

			case "tool_call_delta":
				if event.ToolCall != nil {
					idx := -1
					if event.ToolCall.ID != "" {
						for i, pt := range partials {
							if pt.ID == event.ToolCall.ID {
								idx = i
								break
							}
						}
					} else if len(partials) == 1 {
						// A fragment with no ID can only belong to
						// the single call seen so far.
						for i := range partials {
							idx = i
						}
					}
					if idx < 0 {
						idx = len(partials)
						partials[idx] = &partialTool{ID: event.ToolCall.ID, Name: event.ToolCall.Name, Arguments: make(map[string]any)}
						// Send tool start event once per call; the
						// execution loop below must not repeat it.
						if shouldEmitToolStart(toolStartEmitted, event.ToolCall.ID) {
							ch <- StreamEvent{
								Type:     EventToolStart,
								ToolName: event.ToolCall.Name,
								ToolID:   event.ToolCall.ID,
								ToolArgs: event.ToolCall.Arguments,
							}
						}
					}
					pt := partials[idx]
					if event.ToolCall.ID != "" {
						pt.ID = event.ToolCall.ID
					}
					if event.ToolCall.Name != "" {
						pt.Name = event.ToolCall.Name
					}
					for k, v := range event.ToolCall.Arguments {
						pt.Arguments[k] = v
					}
				}

			case "tool_call_complete":
				if event.ToolCall != nil {
					pendingToolCalls = appendCompletedToolCall(pendingToolCalls, *event.ToolCall)
				}

			case "usage":
				usage = event.Usage

			case "done":
			}
		}

		if usage != nil {
			fmt.Printf("[hermes] LLM usage: %d in / %d out\n", usage.Input, usage.Output)
		}

		// Detect text-based tool calls before recording history, so
		// the raw JSON/XML text is not also kept as assistant text.
		textIsToolCall := false
		if len(pendingToolCalls) == 0 && assistantText != "" {
			if detected := detectTextToolCall(assistantText); detected != nil {
				textIsToolCall = true
				pendingToolCalls = append(pendingToolCalls, *detected)
				fmt.Printf("[hermes] Detected text-based tool call: %s\n", detected.Name)
			}
		}

		// Build remaining partial tool calls. This must run even
		// when no call arrived as complete, or a delta-only turn
		// would fall through and be treated as the final answer.
		pendingToolCalls = appendPartialToolCalls(pendingToolCalls, partials)
		if len(pendingToolCalls) > 0 {
			// Record text and tool calls as one assistant message
			// before the results, so the next provider request is
			// valid and roles still alternate.
			recordText := assistantText
			if textIsToolCall {
				recordText = ""
			}
			messages = append(messages, assistantTurnMessage(recordText, pendingToolCalls))

			// Execute each tool call, emitting events
			for _, tc := range pendingToolCalls {
				// Emit tool start only if the delta path did not
				// already emit it for this call.
				if shouldEmitToolStart(toolStartEmitted, tc.ID) {
					ch <- StreamEvent{
						Type:     EventToolStart,
						ToolName: tc.Name,
						ToolID:   tc.ID,
						ToolArgs: tc.Arguments,
					}
				}

				result, err := toolregistry.Global().Call(tc.Name, tc.Arguments, map[string]any{})
				if err != nil {
					ch <- StreamEvent{
						Type:       EventToolDone,
						ToolName:   tc.Name,
						ToolID:     tc.ID,
						ToolResult: "",
						ToolError:  err,
					}
					messages = append(messages, ai.NewToolResultMessage(tc.ID, tc.Name, err, true))
				} else {
					// If result is a map or any type, convert to string
					resultStr := fmt.Sprintf("%v", result)
					ch <- StreamEvent{
						Type:       EventToolDone,
						ToolName:   tc.Name,
						ToolID:     tc.ID,
						ToolResult: resultStr,
					}
					messages = append(messages, ai.NewToolResultMessage(tc.ID, tc.Name, result, false))
				}
			}

			continue // next iteration
		}

		// No tool calls – this is the final response
		ch <- StreamEvent{Type: EventOutcome, Outcome: assistantText}
		ch <- StreamEvent{Type: EventDone}
		return
	}

	ch <- StreamEvent{Type: EventError, Error: fmt.Errorf("max iterations reached without final response")}
	ch <- StreamEvent{Type: EventDone}
}


// runConversation runs the full agent loop:
// 1. Manage message history
// 2. Call AI for streaming response
// 3. Handle tool calls
// 4. Repeat until text response
func (a *Agent) runConversation(ctx context.Context, userText string) (string, error) {
	// Build initial message list
	messages := a.buildInitialMessages(userText)

	// Main conversation loop
	var finalResponse string
	foundFinal := false

	for iter := 0; iter < a.config.MaxIterations; iter++ {
		// Check compaction before each LLM call
		messages = a.maybeCompact(messages)

		// Build tool definitions from registry
		toolDefs := a.buildToolDefinitions()

		// Call AI client
		client := aiclient.NewClient(a.config.Provider, a.config.APIKey, a.config.BaseURL)

		var assistantText string
		var pendingToolCalls []ai.ToolCallData
		var usage *ai.Usage

		stream, err := client.Stream(ctx, a.config.Model, messages, aiclient.StreamOptions{
			Temperature: a.config.Temperature,
			MaxTokens:   a.config.MaxTokens,
			TopP:        a.config.TopP,
			Tools:       toolDefs,
		})
		if err != nil {
			return "", fmt.Errorf("ai stream error: %w", err)
		}

		// Accumulate tool call arguments by index
		partials := make(map[int]*partialTool)

		for event := range stream {
			switch event.Type {
			case "error":
				return "", fmt.Errorf("ai streaming error: %w", event.Error)

			case "text_delta":
				assistantText += event.Text

			case "tool_call_delta":
				if event.ToolCall != nil {
					idx := -1
					if event.ToolCall.ID != "" {
						for i, pt := range partials {
							if pt.ID == event.ToolCall.ID {
								idx = i
								break
							}
						}
					} else if len(partials) == 1 {
						// A fragment with no ID can only belong to
						// the single call seen so far.
						for i := range partials {
							idx = i
						}
					}
					if idx < 0 {
						idx = len(partials)
						partials[idx] = &partialTool{ID: event.ToolCall.ID, Name: event.ToolCall.Name, Arguments: make(map[string]any)}
					}
					pt := partials[idx]
					if event.ToolCall.ID != "" {
						pt.ID = event.ToolCall.ID
					}
					if event.ToolCall.Name != "" {
						pt.Name = event.ToolCall.Name
					}
					for k, v := range event.ToolCall.Arguments {
						pt.Arguments[k] = v
					}
				}

			case "tool_call_complete":
				if event.ToolCall != nil {
					pendingToolCalls = appendCompletedToolCall(pendingToolCalls, *event.ToolCall)
				}

			case "usage":
				usage = event.Usage

			case "done":
			}
		}

		// Log usage if available
		if usage != nil {
			fmt.Printf("[hermes] LLM usage: %d in / %d out\n", usage.Input, usage.Output)
		}

		// Detect text-based tool calls before recording history, so
		// the raw JSON/XML text is not also kept as assistant text.
		// Some servers (e.g. FreeLLM) return tool calls as text JSON
		// instead of structured tool_calls.
		textIsToolCall := false
		if len(pendingToolCalls) == 0 && assistantText != "" {
			if detected := detectTextToolCall(assistantText); detected != nil {
				textIsToolCall = true
				pendingToolCalls = append(pendingToolCalls, *detected)
				fmt.Printf("[hermes] Detected text-based tool call: %s\n", detected.Name)
			}
		}

		// Also check for tool calls accumulated from delta events
		// that weren't emitted as complete. This must run even when
		// no call arrived as complete, or a delta-only turn would
		// fall through and be treated as the final answer.
		pendingToolCalls = appendPartialToolCalls(pendingToolCalls, partials)
		if len(pendingToolCalls) > 0 {
			fmt.Printf("[hermes] Tool calls: %d\n", len(pendingToolCalls))

			// Add text and tool calls as one assistant message.
			// Providers reject a tool result that does not follow
			// its call, and Anthropic/Google also reject two
			// assistant messages in a row.
			recordText := assistantText
			if textIsToolCall {
				recordText = ""
			}
			messages = append(messages, assistantTurnMessage(recordText, pendingToolCalls))

			// Execute each tool call
			for _, tc := range pendingToolCalls {
				result, err := toolregistry.Global().Call(tc.Name, tc.Arguments, map[string]any{})
				if err != nil {
					messages = append(messages, ai.NewToolResultMessage(tc.ID, tc.Name, err, true))
				} else {
					messages = append(messages, ai.NewToolResultMessage(tc.ID, tc.Name, result, false))
				}
			}

			continue
		}

		// No tool calls - this is the final response
		if assistantText != "" {
			messages = append(messages, ai.NewTextMessage(ai.RoleAssistant, assistantText))
		}
		finalResponse = assistantText
		foundFinal = true
		break
	}

	if !foundFinal {
		return "", fmt.Errorf("max iterations reached without final response")
	}
	return finalResponse, nil
}

// partialTool accumulates one streamed tool call from delta events.
// Arguments arrive as a decoded map on each delta, not as a JSON
// string, so they are merged key by key.
type partialTool struct {
	ID        string
	Name      string
	Arguments map[string]any
}

// appendPartialToolCalls appends calls that only arrived as deltas
// (no tool_call_complete) to pending, in stream index order. A call
// already completed is skipped, matched by non-empty ID.
func appendPartialToolCalls(pending []ai.ToolCallData, partials map[int]*partialTool) []ai.ToolCallData {
	idxs := make([]int, 0, len(partials))
	for idx := range partials {
		idxs = append(idxs, idx)
	}
	sort.Ints(idxs)
	for _, idx := range idxs {
		pt := partials[idx]
		if pt == nil || pt.Name == "" {
			continue
		}
		if pt.ID != "" {
			alreadyIn := false
			for _, tc := range pending {
				if tc.ID == pt.ID {
					alreadyIn = true
					break
				}
			}
			if alreadyIn {
				continue
			}
		}
		args := make(map[string]any, len(pt.Arguments))
		for k, v := range pt.Arguments {
			args[k] = v
		}
		pending = append(pending, ai.ToolCallData{ID: pt.ID, Name: pt.Name, Arguments: args})
	}
	return pending
}

// appendCompletedToolCall appends a completed tool call, dropping a
// second delivery of the same call. Calls are matched only by a
// non-empty ID: a provider that omits IDs (the OpenAI-compatible
// accumulator emits an empty ID when the provider never sent one)
// must not lose every parallel call after the first to an
// empty-equals-empty match.
func appendCompletedToolCall(pending []ai.ToolCallData, tc ai.ToolCallData) []ai.ToolCallData {
	if tc.ID != "" {
		for _, existing := range pending {
			if existing.ID == tc.ID {
				return pending
			}
		}
	}
	return append(pending, tc)
}

// shouldEmitToolStart reports whether a ToolStart event should be
// emitted for id, recording it as emitted. A streamed call first
// announces itself on the delta path and again at execution; without
// this guard the TUI prints two tool-start lines for one call. Calls
// with an empty ID cannot be matched across those paths, so they
// always emit (the delta path in pkg/aiclient only announces calls
// that carry an ID, so an empty-ID execution event is not a repeat).
func shouldEmitToolStart(emitted map[string]bool, id string) bool {
	if id == "" {
		return true
	}
	if emitted[id] {
		return false
	}
	emitted[id] = true
	return true
}

// assistantTurnMessage builds the single assistant message for a turn
// that produced tool calls, keeping any real assistant text in the
// same message so provider histories still alternate roles.
func assistantTurnMessage(text string, toolCalls []ai.ToolCallData) ai.Message {
	msg := ai.NewToolCallMessage(toolCalls)
	if text != "" {
		content := make([]ai.Content, 0, len(msg.Content)+1)
		content = append(content, ai.Content{Type: ai.ContentTypeText, Text: text})
		content = append(content, msg.Content...)
		msg.Content = content
	}
	return msg
}

// buildInitialMessages creates the initial message list with system prompt and user message.
func (a *Agent) buildInitialMessages(userText string) []ai.Message {
	messages := make([]ai.Message, 0, 4)

	// Add system prompt. Discovered skills are listed by name and
	// description so the model knows they exist; with none loaded the
	// prompt is byte-identical to before discovery was wired in.
	messages = append(messages, ai.NewTextMessage("system", a.config.SystemPrompt+skillsPromptSuffix(a.Skills())))

	// Add user message
	messages = append(messages, ai.NewTextMessage(ai.RoleUser, userText))

	return messages
}

// skillsPromptSuffix renders the discovered-skill catalogue appended
// to the system prompt. Sorted input (Repository.List) keeps the
// prompt deterministic across turns.
func skillsPromptSuffix(skills []*skill.Skill) string {
	if len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nAvailable skills (SKILL.md):\n")
	for _, s := range skills {
		if s == nil {
			continue
		}
		b.WriteString("- ")
		b.WriteString(s.Name)
		if s.Description != "" {
			b.WriteString(": ")
			b.WriteString(s.Description)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// buildToolDefinitions converts registered tools into AI-compatible definitions.
func (a *Agent) buildToolDefinitions() []ai.ToolDefinition {
	return buildToolDefinitionsFromTools(toolregistry.Global().List())
}

// buildToolDefinitionsFromTools converts registry tools to provider
// definitions. Registry entries store each parameter as a
// map[string]string or map[string]any with type/description keys;
// both forms must be read, or every parameter is sent to providers
// as a required string with no description.
func buildToolDefinitionsFromTools(registered []*toolregistry.Tool) []ai.ToolDefinition {
	defs := make([]ai.ToolDefinition, 0, len(registered))
	for _, t := range registered {
		if t == nil {
			continue
		}
		def := ai.ToolDefinition{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  make([]ai.ToolParameter, 0, len(t.Parameters)),
		}
		names := make([]string, 0, len(t.Parameters))
		for paramName := range t.Parameters {
			names = append(names, paramName)
		}
		sort.Strings(names)
		for _, paramName := range names {
			def.Parameters = append(def.Parameters, toolParameterFromInfo(paramName, t.Parameters[paramName]))
		}
		defs = append(defs, def)
	}
	return defs
}

// toolParameterFromInfo reads one registry parameter value. A
// parameter is required only when the registration says so; the
// handlers reject a missing argument the call truly needs.
func toolParameterFromInfo(name string, raw any) ai.ToolParameter {
	param := ai.ToolParameter{Name: name, Type: "string"}
	readField := func(key string) (string, bool) {
		switch info := raw.(type) {
		case map[string]any:
			if s, ok := info[key].(string); ok {
				return s, true
			}
		case map[string]string:
			if s, ok := info[key]; ok {
				return s, true
			}
		}
		return "", false
	}
	if typ, ok := readField("type"); ok && typ != "" {
		param.Type = typ
	}
	if desc, ok := readField("description"); ok {
		param.Description = desc
	}
	switch info := raw.(type) {
	case map[string]any:
		switch req := info["required"].(type) {
		case bool:
			param.Required = req
		case string:
			param.Required = strings.EqualFold(req, "true")
		}
	case map[string]string:
		if req, ok := info["required"]; ok {
			param.Required = strings.EqualFold(req, "true")
		}
	case string:
		param.Description = info
	}
	return param
}

// maybeCompact checks if the message list exceeds the token budget and compacts if needed.
func (a *Agent) maybeCompact(messages []ai.Message) []ai.Message {
	threshold := getEnvDefaultInt("HERMES_COMPACT_THRESHOLD", 8000)
	tokens := ai.EstimateTokenCount(messages)

	if tokens <= threshold {
		return messages
	}

	fmt.Printf("[hermes] Compacting context: ~%d tokens (threshold %d)\n", tokens, threshold)

	return compactMessages(messages)
}

// compactMessages performs lossy context compression by summarizing older messages.
func compactMessages(messages []ai.Message) []ai.Message {
	if len(messages) <= 4 {
		return messages
	}

	// Keep system prompt + last N recent messages
	keepRecent := 6 // system + user + assistant = at least 3 pairs
	if len(messages) <= keepRecent+2 {
		return messages
	}

	// Never start the kept window with a tool result: providers
	// reject a tool result whose assistant tool call was summarized
	// away. Walk back over every result of the same call so the
	// call itself is kept with its results.
	keepStart := len(messages) - keepRecent
	for keepStart > 1 && messages[keepStart].Role == ai.RoleTool {
		keepStart--
	}

	// Keep system prompt (index 0)
	compacted := []ai.Message{messages[0]}

	// Compress middle messages
	compressed := make([]string, 0, len(messages)-keepRecent)
	for i := 1; i < keepStart; i++ {
		msg := messages[i]
		for _, c := range msg.Content {
			if c.Text != "" {
				prefix := ""
				switch msg.Role {
				case ai.RoleUser:
					prefix = "User: "
				case ai.RoleAssistant:
					prefix = "Assistant: "
				case ai.RoleTool:
					prefix = fmt.Sprintf("Tool(%s): ", msg.ToolName)
				default:
					prefix = string(msg.Role) + ": "
				}
				// Truncate long content on a rune boundary
				content := ai.TruncateText(c.Text, 200)
				compressed = append(compressed, prefix+content)
			}
		}
	}

	recentStart := keepStart
	if len(compressed) > 0 {
		summary := "[Compressed history: " + strings.Join(compressed, "; ") + "]"
		if keepStart < len(messages) && messages[keepStart].Role == ai.RoleUser {
			// Merge the summary into the first kept user message:
			// a separate summary would put two user messages in a
			// row, which Anthropic and Google reject.
			merged := messages[keepStart]
			content := make([]ai.Content, 0, len(merged.Content)+1)
			content = append(content, ai.Content{Type: ai.ContentTypeText, Text: summary})
			content = append(content, merged.Content...)
			merged.Content = content
			compacted = append(compacted, merged)
			recentStart = keepStart + 1
		} else {
			compacted = append(compacted, ai.NewTextMessage(ai.RoleUser, summary))
		}
	}

	// Add recent messages
	for i := recentStart; i < len(messages); i++ {
		compacted = append(compacted, messages[i])
	}

	newTokens := ai.EstimateTokenCount(compacted)
	fmt.Printf("[hermes] Compacted: %d messages -> %d messages, ~%d tokens\n", len(messages), len(compacted), newTokens)

	return compacted
}

var textToolCallSeq int64

// textToolCallID returns the explicit ID when the text carried one,
// otherwise a synthesized unique ID. A tool call with an empty ID
// breaks provider pairing: its result cannot follow its call.
func textToolCallID(name, explicit string) string {
	if explicit != "" {
		return explicit
	}
	return fmt.Sprintf("textcall_%s_%d_%d", name, time.Now().UnixNano(), atomic.AddInt64(&textToolCallSeq, 1))
}

// detectTextToolCall checks if the assistant's text response contains a tool call.
// This handles servers that return tool calls as text instead of structured tool_calls.
func detectTextToolCall(text string) *ai.ToolCallData {
	if text == "" {
		return nil
	}

	// Pattern 1: JSON tool-call object. Require an actual arguments
	// shape: a "parameters" or "arguments" object, a "function"
	// string, or flat argument keys beside "name". A JSON final
	// answer that merely carries a "name" field (for example
	// {"name":"Detroit"}) is text, not a tool call; dispatching it
	// executed an unknown tool and burned the turn's iterations.
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "{") && strings.HasSuffix(text, "}") {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			name, hasName := parsed["name"].(string)
			if hasName && name != "" {
				var params map[string]any
				if p, ok := parsed["parameters"].(map[string]any); ok {
					params = p
				} else if a, ok := parsed["arguments"].(map[string]any); ok {
					params = a
				} else if pm, ok := parsed["function"].(string); ok {
					params = map[string]any{"raw": pm}
				} else {
					// Flat form: {"name":"tool","city":"Detroit"}.
					flat := make(map[string]any)
					for k, v := range parsed {
						if k != "name" && k != "id" && k != "parameters" && k != "arguments" {
							flat[k] = v
						}
					}
					if len(flat) > 0 {
						params = flat
					}
				}
				if params != nil {
					explicitID, _ := parsed["id"].(string)
					return &ai.ToolCallData{
						ID:        textToolCallID(name, explicitID),
						Name:      name,
						Arguments: params,
					}
				}
			}
		}
	}

	// Pattern 2: XML-like <tool_call> block
	if strings.Contains(text, "<tool_call>") {
		name := extractXMLTag(text, "function")
		if name == "" {
			name = extractXMLTag(text, "tool")
		}
		if name != "" {
			params := make(map[string]any)
			// Extract parameter tags
			paramPatterns := extractXMLParams(text)
			for k, v := range paramPatterns {
				params[k] = v
			}
			return &ai.ToolCallData{
				ID:        textToolCallID(name, ""),
				Name:      name,
				Arguments: params,
			}
		}
	}

	// Pattern 3: function=name in angle brackets
	if strings.Contains(text, "<function=") {
		parts := strings.Split(text, "<function=")
		if len(parts) >= 2 {
			name := strings.TrimSuffix(parts[1], ">")
			name = strings.Split(name, ">")[0]
			if name != "" {
				params := make(map[string]any)
				// Look for argument pattern
				paramPatterns := extractXMLParams(parts[1])
				for k, v := range paramPatterns {
					params[k] = v
				}
				return &ai.ToolCallData{
					ID:        textToolCallID(name, ""),
					Name:      name,
					Arguments: params,
				}
			}
		}
	}

	return nil
}

// extractXMLTag extracts the content of an XML tag.
func extractXMLTag(text, tag string) string {
	prefix := "<" + tag + "="
	idx := strings.Index(text, prefix)
	if idx < 0 {
		// Try <tag>...</tag>
		open := "<" + tag + ">"
		close := "</" + tag + ">"
		start := strings.Index(text, open)
		end := strings.Index(text, close)
		if start >= 0 && end > start {
			return strings.TrimSpace(text[start+len(open) : end])
		}
		return ""
	}
	rest := text[idx+len(prefix):]
	end := strings.IndexAny(rest, "> \n\r")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// extractXMLParams extracts named parameters from XML-style tag content.
func extractXMLParams(text string) map[string]any {
	params := make(map[string]any)
	for _, prefix := range []string{"<parameter=", "<param=", "<arg="} {
		idx := 0
		for {
			pos := strings.Index(text[idx:], prefix)
			if pos < 0 {
				break
			}
			pos += idx
			rest := text[pos+len(prefix):]
			end := strings.IndexAny(rest, "> \n\r")
			if end > 0 {
				paramName := rest[:end]
				// Look for the value after closing tag
				valStart := strings.Index(rest[end:], "</"+strings.TrimPrefix(prefix, "<")[:len(strings.TrimPrefix(prefix, "<"))-1]+">")
				if valStart > 0 && strings.HasPrefix(rest[end:], "\n") {
					// Newline after >, value is on next lines
					valLines := strings.Split(rest[end+1:], "</")
					if len(valLines) > 0 {
						params[paramName] = strings.TrimSpace(valLines[0])
					}
				} else {
					// Try <parameter=name>value</parameter>
					closeTag := "</" + strings.TrimSuffix(strings.TrimPrefix(prefix, "<"), "=") + ">"
					if rest[end:] != "\n" && !strings.HasPrefix(rest[end:], "\n") {
						closeIdx := strings.Index(rest[end:], closeTag)
						if closeIdx > 0 {
							params[paramName] = strings.TrimSpace(rest[end : end+closeIdx])
						}
					}
				}
			}
			idx = pos + 1
		}
	}
	return params
}

// parseJSONArgs attempts to parse a JSON string into a map.
func parseJSONArgs(s string, out *map[string]any) error {
	s = strings.TrimSpace(s)
	if s == "" {
		*out = make(map[string]any)
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		// Fallback: store raw string
		*out = make(map[string]any)
		(*out)["raw"] = s
		return nil
	}
	*out = parsed
	return nil
}
