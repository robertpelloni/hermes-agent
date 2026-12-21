package plugin

import (
	"errors"
	"testing"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

func pluginTestTool(name string) *toolregistry.Tool {
	return &toolregistry.Tool{
		Name: name,
		Handler: func(args map[string]any, context map[string]any) (any, error) {
			return "ok", nil
		},
	}
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	return &Manager{plugins: make(map[string]*Plugin)}
}

func TestRegisterRejectsNilPlugin(t *testing.T) {
	m := newTestManager(t)
	if err := m.Register(nil); err == nil {
		t.Fatal("expected error for nil plugin")
	}
}

func TestRegisterOnLoadFailureRollsBack(t *testing.T) {
	m := newTestManager(t)
	toolName := "plugin_test_onload_tool"
	p := &Plugin{
		Name:  "plugin_test_onload",
		Tools: []*toolregistry.Tool{pluginTestTool(toolName)},
		OnLoad: func() error {
			return errors.New("load failed")
		},
	}
	if err := m.Register(p); err == nil {
		t.Fatal("expected OnLoad error")
	}
	if _, ok := m.Get(p.Name); ok {
		t.Fatal("failed plugin must not be recorded")
	}
	if _, ok := toolregistry.Global().Get(toolName); ok {
		t.Fatal("failed plugin tool must be rolled back")
	}
}

func TestRegisterInvalidToolLeavesNothingBehind(t *testing.T) {
	m := newTestManager(t)
	toolName := "plugin_test_invalid_first_tool"
	p := &Plugin{
		Name:  "plugin_test_invalid",
		Tools: []*toolregistry.Tool{pluginTestTool(toolName), nil},
	}
	if err := m.Register(p); err == nil {
		t.Fatal("expected error for nil tool")
	}
	if _, ok := m.Get(p.Name); ok {
		t.Fatal("failed plugin must not be recorded")
	}
	if _, ok := toolregistry.Global().Get(toolName); ok {
		t.Fatal("earlier tool must not be left registered")
	}
}

func TestRegisterRejectsDuplicatePlugin(t *testing.T) {
	m := newTestManager(t)
	first := &Plugin{Name: "plugin_test_dup"}
	if err := m.Register(first); err != nil {
		t.Fatalf("first register: %v", err)
	}
	loaded := false
	second := &Plugin{
		Name: "plugin_test_dup",
		OnLoad: func() error {
			loaded = true
			return nil
		},
	}
	if err := m.Register(second); err == nil {
		t.Fatal("expected duplicate plugin error")
	}
	if loaded {
		t.Fatal("duplicate plugin OnLoad must not run")
	}
	got, ok := m.Get(first.Name)
	if !ok || got == nil || got.Name != first.Name {
		t.Fatal("first plugin must remain registered")
	}
	if got == first {
		t.Fatal("Get must return a copy, not the caller's plugin")
	}
}

func TestRegisterCopiesCallerPlugin(t *testing.T) {
	m := newTestManager(t)
	toolName := "plugin_test_copy_tool"
	p := &Plugin{
		Name:    "plugin_test_copy",
		Version: "1.0.0",
		Tools:   []*toolregistry.Tool{pluginTestTool(toolName)},
	}
	if err := m.Register(p); err != nil {
		t.Fatalf("register: %v", err)
	}
	// Mutating the caller's plugin must not rewrite the stored one.
	p.Name = "plugin_test_renamed"
	p.Version = "9.9.9"
	p.Tools[0].Name = "plugin_test_renamed_tool"
	got, ok := m.Get("plugin_test_copy")
	if !ok {
		t.Fatal("stored plugin must keep its registered name")
	}
	if got.Version != "1.0.0" || len(got.Tools) != 1 || got.Tools[0].Name != toolName {
		t.Fatalf("stored plugin = %+v, want original version and tool", got)
	}
	if _, ok := m.Get("plugin_test_renamed"); ok {
		t.Fatal("caller rename must not create a stored alias")
	}
	// Unload must remove the tool under its registered name.
	if err := m.Unload("plugin_test_copy"); err != nil {
		t.Fatalf("unload: %v", err)
	}
	if _, ok := toolregistry.Global().Get(toolName); ok {
		t.Fatal("tool must be removed on unload under its registered name")
	}
}

func TestGetAndListReturnCopies(t *testing.T) {
	m := newTestManager(t)
	toolName := "plugin_test_getcopy_tool"
	p := &Plugin{
		Name:  "plugin_test_getcopy",
		Tools: []*toolregistry.Tool{pluginTestTool(toolName)},
	}
	if err := m.Register(p); err != nil {
		t.Fatalf("register: %v", err)
	}
	t.Cleanup(func() { _ = m.Unload("plugin_test_getcopy") })

	got, ok := m.Get("plugin_test_getcopy")
	if !ok {
		t.Fatal("plugin missing")
	}
	got.Name = "mutated"
	got.Tools[0].Name = "mutated_tool"
	listed := m.List()
	if len(listed) != 1 {
		t.Fatalf("List = %d, want 1", len(listed))
	}
	listed[0].Name = "mutated"
	listed[0].Tools[0].Name = "mutated_tool"

	again, ok := m.Get("plugin_test_getcopy")
	if !ok || again.Name != "plugin_test_getcopy" || again.Tools[0].Name != toolName {
		t.Fatalf("stored plugin rewritten through a returned handle: %+v", again)
	}
}

func TestReusedHandleReRegisteredStaysIsolated(t *testing.T) {
	first := newTestManager(t)
	p := &Plugin{Name: "plugin_test_reused", Version: "1.0.0"}
	if err := first.Register(p); err != nil {
		t.Fatalf("register: %v", err)
	}
	fetched, ok := first.Get("plugin_test_reused")
	if !ok {
		t.Fatal("plugin missing")
	}
	// Store the fetched handle again under its own name in a second
	// manager, then mutate it; neither stored copy may change.
	second := newTestManager(t)
	if err := second.Register(fetched); err != nil {
		t.Fatalf("re-register fetched handle: %v", err)
	}
	fetched.Name = "mutated"
	fetched.Version = "9.9.9"
	for _, m := range []*Manager{first, second} {
		got, ok := m.Get("plugin_test_reused")
		if !ok || got.Version != "1.0.0" {
			t.Fatalf("stored plugin rewritten through a reused handle: %+v", got)
		}
	}
}

func TestRegisterSuccessThenUnloadRemovesTool(t *testing.T) {
	m := newTestManager(t)
	toolName := "plugin_test_success_tool"
	p := &Plugin{
		Name:  "plugin_test_success",
		Tools: []*toolregistry.Tool{pluginTestTool(toolName)},
	}
	if err := m.Register(p); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, ok := toolregistry.Global().Get(toolName); !ok {
		t.Fatal("tool must be registered on success")
	}
	if err := m.Unload(p.Name); err != nil {
		t.Fatalf("unload: %v", err)
	}
	if _, ok := toolregistry.Global().Get(toolName); ok {
		t.Fatal("tool must be removed on unload")
	}
}

func TestRegisterRejectsBlankNameAndTrims(t *testing.T) {
	m := newTestManager(t)
	if err := m.Register(&Plugin{Name: "   "}); err == nil {
		t.Fatal("Register(blank name) = nil error, want rejection")
	}
	toolName := "plugin_test_trim_tool"
	p := &Plugin{
		Name:  "  plugin_test_trim  ",
		Tools: []*toolregistry.Tool{pluginTestTool("  " + toolName + "  ")},
	}
	if err := m.Register(p); err != nil {
		t.Fatalf("Register(padded names): %v", err)
	}
	got, ok := m.Get("plugin_test_trim")
	if !ok || got.Name != "plugin_test_trim" || len(got.Tools) != 1 || got.Tools[0].Name != toolName {
		t.Fatalf("Get(plugin_test_trim) = %+v, want trimmed plugin and tool names", got)
	}
	if _, ok := m.Get("  plugin_test_trim  "); !ok {
		t.Fatal("Get(padded) must find the trimmed registration")
	}
	// A padded re-registration is still a duplicate.
	if err := m.Register(&Plugin{Name: " plugin_test_trim "}); err == nil {
		t.Fatal("Register(padded duplicate) = nil error, want rejection")
	}
	if err := m.Unload(" plugin_test_trim "); err != nil {
		t.Fatalf("Unload(padded): %v", err)
	}
	if _, ok := toolregistry.Global().Get(toolName); ok {
		t.Fatal("tool must be removed on unload")
	}
}

func TestRegisterRejectsPaddedDuplicateTools(t *testing.T) {
	m := newTestManager(t)
	p := &Plugin{
		Name: "plugin_test_pad_dup",
		Tools: []*toolregistry.Tool{
			pluginTestTool("plugin_test_pad_dup_tool"),
			pluginTestTool("  plugin_test_pad_dup_tool  "),
		},
	}
	if err := m.Register(p); err == nil {
		t.Fatal("Register(padded duplicate tools) = nil error, want rejection")
	}
	if _, ok := m.Get("plugin_test_pad_dup"); ok {
		t.Fatal("failed plugin must not be recorded")
	}
	if _, ok := toolregistry.Global().Get("plugin_test_pad_dup_tool"); ok {
		t.Fatal("no tool must be left registered")
	}
}
