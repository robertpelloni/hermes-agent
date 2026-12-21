package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

func TestAssistantTurnMessageCombinesTextAndToolCalls(t *testing.T) {
	msg := assistantTurnMessage("checking weather", []ai.ToolCallData{
		{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}},
	})
	if msg.Role != ai.RoleAssistant {
		t.Fatalf("role = %q, want assistant", msg.Role)
	}
	if len(msg.Content) != 2 {
		t.Fatalf("content = %+v, want text plus one tool call in one message", msg.Content)
	}
	if msg.Content[0].Type != ai.ContentTypeText || msg.Content[0].Text != "checking weather" {
		t.Fatalf("first content = %+v, want assistant text", msg.Content[0])
	}
	if msg.Content[1].Type != ai.ContentTypeToolCall || msg.Content[1].ToolCallID != "call_1" {
		t.Fatalf("second content = %+v, want tool call call_1", msg.Content[1])
	}
}

func TestAssistantTurnMessageWithoutTextKeepsOnlyToolCalls(t *testing.T) {
	msg := assistantTurnMessage("", []ai.ToolCallData{
		{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}},
	})
	if len(msg.Content) != 1 || msg.Content[0].Type != ai.ContentTypeToolCall {
		t.Fatalf("content = %+v, want only the tool call", msg.Content)
	}
}

func TestBuildToolDefinitionsReadsStringMapParams(t *testing.T) {
	defs := buildToolDefinitionsFromTools([]*toolregistry.Tool{{
		Name: "lsp",
		Parameters: map[string]any{
			"line": map[string]string{"type": "integer", "description": "Line number"},
		},
	}})
	if len(defs) != 1 || len(defs[0].Parameters) != 1 {
		t.Fatalf("defs = %+v, want one tool with one parameter", defs)
	}
	p := defs[0].Parameters[0]
	if p.Type != "integer" || p.Description != "Line number" {
		t.Fatalf("parameter = %+v, want integer type with description", p)
	}
	if p.Required {
		t.Fatalf("parameter = %+v, want not required when registration does not say so", p)
	}
}

func TestBuildToolDefinitionsReadsAnyMapAndExplicitRequired(t *testing.T) {
	defs := buildToolDefinitionsFromTools([]*toolregistry.Tool{{
		Name: "web_search",
		Parameters: map[string]any{
			"query":       map[string]any{"type": "string", "description": "The search query", "required": true},
			"max_results": map[string]any{"type": "integer", "description": "Maximum number of results"},
		},
	}})
	if len(defs) != 1 || len(defs[0].Parameters) != 2 {
		t.Fatalf("defs = %+v, want one tool with two parameters", defs)
	}
	// Parameters are sorted by name: max_results, query.
	if defs[0].Parameters[0].Name != "max_results" || defs[0].Parameters[1].Name != "query" {
		t.Fatalf("parameters = %+v, want sorted by name", defs[0].Parameters)
	}
	if defs[0].Parameters[0].Type != "integer" || defs[0].Parameters[0].Required {
		t.Fatalf("max_results = %+v, want integer and not required", defs[0].Parameters[0])
	}
	if !defs[0].Parameters[1].Required || defs[0].Parameters[1].Description != "The search query" {
		t.Fatalf("query = %+v, want required with description", defs[0].Parameters[1])
	}
}

func TestDetectTextToolCallKeepsExplicitID(t *testing.T) {
	detected := detectTextToolCall(`{"name":"get_weather","id":"call_42","parameters":{"city":"Detroit"}}`)
	if detected == nil {
		t.Fatal("detected = nil, want a tool call")
	}
	if detected.ID != "call_42" || detected.Name != "get_weather" {
		t.Fatalf("detected = %+v, want ID call_42 name get_weather", detected)
	}
	if _, leaked := detected.Arguments["id"]; leaked {
		t.Fatalf("arguments = %v, want id not leaked into arguments", detected.Arguments)
	}
	if detected.Arguments["city"] != "Detroit" {
		t.Fatalf("arguments = %v, want city=Detroit", detected.Arguments)
	}
}

func TestDetectTextToolCallSynthesizesUniqueIDs(t *testing.T) {
	first := detectTextToolCall(`{"name":"get_weather","parameters":{"city":"Detroit"}}`)
	second := detectTextToolCall(`{"name":"get_weather","parameters":{"city":"Detroit"}}`)
	xml := detectTextToolCall(`<tool_call><function>get_weather</function></tool_call>`)
	for name, tc := range map[string]*ai.ToolCallData{"json1": first, "json2": second, "xml": xml} {
		if tc == nil {
			t.Fatalf("%s: detected = nil, want a tool call", name)
		}
		if tc.ID == "" {
			t.Fatalf("%s: ID is empty; a result cannot pair with its call", name)
		}
	}
	if first.ID == second.ID {
		t.Fatalf("IDs %q and %q collide; parallel or repeated calls would pair ambiguously", first.ID, second.ID)
	}
}

func TestDetectTextToolCallRejectsNameOnlyJSON(t *testing.T) {
	for _, text := range []string{
		`{"name":"Detroit"}`,
		`{"name":"get_weather"}`,
		`{"name":"get_weather","id":"call_1"}`,
		`{"name":"get_weather","parameters":"not-an-object"}`,
	} {
		if detected := detectTextToolCall(text); detected != nil {
			t.Fatalf("detectTextToolCall(%s) = %+v, want nil (JSON text, not a tool call)", text, detected)
		}
	}
}

func TestDetectTextToolCallReadsArgumentsObject(t *testing.T) {
	detected := detectTextToolCall(`{"name":"get_weather","arguments":{"city":"Detroit"}}`)
	if detected == nil {
		t.Fatal("detected = nil, want a tool call")
	}
	if detected.Arguments["city"] != "Detroit" {
		t.Fatalf("arguments = %v, want city=Detroit", detected.Arguments)
	}
	if _, leaked := detected.Arguments["arguments"]; leaked {
		t.Fatalf("arguments = %v, want no nested arguments key", detected.Arguments)
	}
}

func TestDetectTextToolCallKeepsFlatArguments(t *testing.T) {
	detected := detectTextToolCall(`{"name":"get_weather","city":"Detroit"}`)
	if detected == nil {
		t.Fatal("detected = nil, want a tool call")
	}
	if detected.Arguments["city"] != "Detroit" || detected.ID == "" {
		t.Fatalf("detected = %+v, want city=Detroit with a synthesized ID", detected)
	}
}

func TestAppendPartialToolCallsPreservesOrderAndArguments(t *testing.T) {
	partials := map[int]*partialTool{
		1: {ID: "call_2", Name: "second", Arguments: map[string]any{"b": 2}},
		0: {ID: "call_1", Name: "first", Arguments: map[string]any{"a": 1}},
	}
	got := appendPartialToolCalls(nil, partials)
	if len(got) != 2 {
		t.Fatalf("got = %+v, want two calls", got)
	}
	if got[0].ID != "call_1" || got[1].ID != "call_2" {
		t.Fatalf("order = %q, %q; want stream index order call_1, call_2", got[0].ID, got[1].ID)
	}
	if got[0].Arguments["a"] != 1 || got[1].Arguments["b"] != 2 {
		t.Fatalf("arguments = %v, %v; want delta arguments kept", got[0].Arguments, got[1].Arguments)
	}
	// The returned arguments must be a copy, not the partial's map.
	got[0].Arguments["a"] = 99
	if partials[0].Arguments["a"] != 1 {
		t.Fatalf("partial arguments mutated through result; want a copy")
	}
}

func TestAppendPartialToolCallsSkipsCompletedAndNameless(t *testing.T) {
	pending := []ai.ToolCallData{{ID: "call_1", Name: "first", Arguments: map[string]any{"a": 1}}}
	partials := map[int]*partialTool{
		0: {ID: "call_1", Name: "first", Arguments: map[string]any{"a": 1}},
		1: {ID: "", Name: "", Arguments: map[string]any{}},
		2: {ID: "call_3", Name: "third", Arguments: map[string]any{"c": 3}},
	}
	got := appendPartialToolCalls(pending, partials)
	if len(got) != 2 {
		t.Fatalf("got = %+v, want completed call kept once plus the new call", got)
	}
	if got[1].ID != "call_3" || got[1].Arguments["c"] != 3 {
		t.Fatalf("appended = %+v, want call_3 with its arguments", got[1])
	}
}

func TestAppendCompletedToolCallKeepsDistinctEmptyIDs(t *testing.T) {
	pending := appendCompletedToolCall(nil, ai.ToolCallData{ID: "", Name: "first", Arguments: map[string]any{"a": 1}})
	pending = appendCompletedToolCall(pending, ai.ToolCallData{ID: "", Name: "second", Arguments: map[string]any{"b": 2}})
	if len(pending) != 2 {
		t.Fatalf("pending = %+v, want both empty-ID calls kept", pending)
	}
	if pending[0].Name != "first" || pending[1].Name != "second" {
		t.Fatalf("pending = %+v, want first then second", pending)
	}
}

func TestAppendCompletedToolCallDedupesSameID(t *testing.T) {
	pending := appendCompletedToolCall(nil, ai.ToolCallData{ID: "call_1", Name: "first", Arguments: map[string]any{"a": 1}})
	pending = appendCompletedToolCall(pending, ai.ToolCallData{ID: "call_1", Name: "first", Arguments: map[string]any{"a": 1}})
	pending = appendCompletedToolCall(pending, ai.ToolCallData{ID: "call_2", Name: "second", Arguments: map[string]any{"b": 2}})
	if len(pending) != 2 {
		t.Fatalf("pending = %+v, want duplicate call_1 dropped and call_2 kept", pending)
	}
	if pending[1].ID != "call_2" {
		t.Fatalf("pending[1] = %+v, want call_2", pending[1])
	}
}

func TestShouldEmitToolStartOnlyOncePerID(t *testing.T) {
	emitted := make(map[string]bool)
	if !shouldEmitToolStart(emitted, "call_1") {
		t.Fatal("first emit for call_1 = false, want true")
	}
	if shouldEmitToolStart(emitted, "call_1") {
		t.Fatal("second emit for call_1 = true, want false (duplicate tool-start line)")
	}
	if !shouldEmitToolStart(emitted, "call_2") {
		t.Fatal("first emit for call_2 = false, want true")
	}
}

func TestShouldEmitToolStartEmptyIDAlwaysEmits(t *testing.T) {
	emitted := make(map[string]bool)
	// Empty-ID calls cannot be matched between the delta and
	// execution paths, and the aiclient delta path only announces
	// calls with an ID, so suppressing them would lose the event.
	if !shouldEmitToolStart(emitted, "") || !shouldEmitToolStart(emitted, "") {
		t.Fatal("empty ID should always emit")
	}
}

func TestGetEnvDefaultIntStrictParsing(t *testing.T) {
	const key = "HERMES_TEST_GET_ENV_DEFAULT_INT"
	cases := []struct {
		value string
		want  int
	}{
		{"12000", 12000},
		{" 12000 ", 12000},
		{"8000abc", 4242}, // numeric prefix must not parse; falls back
		{"8000.5", 4242},
		{"abc", 4242},
		{"0", 4242},  // non-positive would compact every turn
		{"-5", 4242}, // non-positive would compact every turn
		{"", 4242},
		{"999999999999999999999999", 4242}, // overflow falls back
	}
	for _, tc := range cases {
		t.Setenv(key, tc.value)
		if got := getEnvDefaultInt(key, 4242); got != tc.want {
			t.Errorf("getEnvDefaultInt(%q) = %d, want %d", tc.value, got, tc.want)
		}
	}
}

func TestDefaultConfigHonoursModelProviderEnv(t *testing.T) {
	t.Setenv("HERMES_MODEL", "")
	t.Setenv("HERMES_PROVIDER", "")
	cfg := DefaultConfig()
	if cfg.Model != "free-llm" || cfg.Provider != "local-llm" {
		t.Fatalf("defaults = %q/%q, want free-llm/local-llm", cfg.Model, cfg.Provider)
	}
	t.Setenv("HERMES_MODEL", "gpt-test")
	t.Setenv("HERMES_PROVIDER", "openai-test")
	cfg = DefaultConfig()
	if cfg.Model != "gpt-test" || cfg.Provider != "openai-test" {
		t.Fatalf("env override = %q/%q, want gpt-test/openai-test", cfg.Model, cfg.Provider)
	}
}

func TestNewLoadsSkillsFromDir(t *testing.T) {
	dir := t.TempDir()
	// Fixtures mirror the repo's SKILL.md frontmatter format.
	writeTestSkill(t, dir+"/cat/alpha/SKILL.md", "---\nname: alpha\ndescription: first skill\n---\nbody\n")
	writeTestSkill(t, dir+"/cat/beta/SKILL.md", "---\nname: beta\n---\nbody\n")

	a := New(Config{SystemPrompt: "base", SkillsDir: dir})
	if a.SkillLoadError() != nil {
		t.Fatalf("SkillLoadError = %v, want nil", a.SkillLoadError())
	}
	if a.SkillCount() != 2 {
		t.Fatalf("SkillCount = %d, want 2", a.SkillCount())
	}
	skills := a.Skills()
	if len(skills) != 2 || skills[0].Name != "alpha" || skills[1].Name != "beta" {
		t.Fatalf("Skills = %v, want [alpha beta]", skills)
	}
	msgs := a.buildInitialMessages("hi")
	if len(msgs) == 0 || !strings.Contains(textOf(t, msgs[0]), "base\n\nAvailable skills (SKILL.md):\n- alpha: first skill\n- beta\n") {
		t.Fatalf("system prompt = %q, want base + skill catalogue", textOf(t, msgs[0]))
	}
}

func TestNewMissingSkillsDirRecordsErrorNotFatal(t *testing.T) {
	a := New(Config{SystemPrompt: "base", SkillsDir: t.TempDir() + "/missing"})
	if a.SkillLoadError() == nil {
		t.Fatal("SkillLoadError = nil, want recorded discovery failure")
	}
	if a.SkillCount() != 0 {
		t.Fatalf("SkillCount = %d, want 0", a.SkillCount())
	}
	msgs := a.buildInitialMessages("hi")
	if got := textOf(t, msgs[0]); got != "base" {
		t.Fatalf("system prompt = %q, want unchanged base prompt", got)
	}
}

func writeTestSkill(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func textOf(t *testing.T, msg ai.Message) string {
	t.Helper()
	for _, c := range msg.Content {
		if c.Type == ai.ContentTypeText {
			return c.Text
		}
	}
	t.Fatalf("message has no text content: %+v", msg)
	return ""
}

func TestRunConversationZeroIterationsReturnsError(t *testing.T) {
	a := New(Config{MaxIterations: 0})
	got, err := a.runConversation(context.Background(), "hello")
	if err == nil {
		t.Fatalf("runConversation = %q, nil; want max-iterations error, not empty success", got)
	}
	if got != "" {
		t.Fatalf("runConversation = %q, want empty on error", got)
	}
}
