package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/robertpelloni/hermes-agent/pkg/toolregistry"
)

// Plugin represents a loaded plugin with lifecycle hooks.
type Plugin struct {
	Name        string
	Version     string
	Description string
	Directory   string
	OnLoad      func() error
	OnUnload    func()
	Tools       []*toolregistry.Tool
}

// clonePlugin returns a copy of a plugin whose Tools slice and tool
// entries are independent of the original, so a caller handle cannot
// rewrite the stored plugin (its name, tool names, or hooks) without
// the manager lock. Handler and hook func values are shared; func
// values are immutable. A tool's Parameters map is copied at the top
// level; the tool registry clones it recursively on registration.
func clonePlugin(p *Plugin) *Plugin {
	if p == nil {
		return nil
	}
	out := *p
	if p.Tools != nil {
		out.Tools = make([]*toolregistry.Tool, len(p.Tools))
		for i, tool := range p.Tools {
			if tool == nil {
				continue
			}
			toolCopy := *tool
			if tool.Parameters != nil {
				params := make(map[string]any, len(tool.Parameters))
				for k, v := range tool.Parameters {
					params[k] = v
				}
				toolCopy.Parameters = params
			}
			out.Tools[i] = &toolCopy
		}
	}
	return &out
}

// Manager discovers, loads, and manages plugins.
type Manager struct {
	mu          sync.RWMutex
	plugins     map[string]*Plugin
	pluginDirs  []string
}

// NewManager creates a plugin manager with search directories.
func NewManager(dirs ...string) *Manager {
	if len(dirs) == 0 {
		home, _ := os.UserHomeDir()
		dirs = []string{
			filepath.Join(home, ".hermes", "plugins"),
			filepath.Join(home, ".hermes", "go-plugins"),
		}
	}

	m := &Manager{
		plugins:    make(map[string]*Plugin),
		pluginDirs: dirs,
	}

	// Ensure directories exist
	for _, d := range dirs {
		os.MkdirAll(d, 0755)
	}

	return m
}

// Discover scans plugin directories and loads any found plugins.
func (m *Manager) Discover() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	discovered := make([]string, 0)

	for _, dir := range m.pluginDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			name := entry.Name()

			// Skip non-plugin directories/files
			if entry.IsDir() {
				// Directory-based plugin (contains plugin.yaml or similar)
				pluginPath := filepath.Join(dir, name, "plugin.yaml")
				if _, err := os.Stat(pluginPath); err == nil {
					p := &Plugin{
						Name:      name,
						Directory: filepath.Join(dir, name),
					}
					m.plugins[name] = p
					discovered = append(discovered, name)
				}
			} else if filepath.Ext(name) == ".so" {
				// Go plugin shared object
				pluginName := name[:len(name)-3]
				p := &Plugin{
					Name:      pluginName,
					Directory: filepath.Join(dir, name),
				}
				m.plugins[pluginName] = p
				discovered = append(discovered, pluginName)
			}
		}
	}

	return discovered, nil
}

// Register adds a plugin programmatically.
func (m *Manager) Register(p *Plugin) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if p == nil {
		return fmt.Errorf("cannot register nil plugin")
	}
	pluginName := strings.TrimSpace(p.Name)
	if pluginName == "" {
		return fmt.Errorf("plugin must have a name")
	}
	if _, exists := m.plugins[pluginName]; exists {
		return fmt.Errorf("plugin already registered: %s", pluginName)
	}

	// Validate every tool before any mutation, so a bad entry cannot
	// leave earlier tools registered without a plugin that owns them.
	// Tool names are compared trimmed, matching how the registry
	// stores them, so padded duplicates cannot slip past this check.
	seen := make(map[string]bool, len(p.Tools))
	for _, tool := range p.Tools {
		if tool == nil {
			return fmt.Errorf("plugin %s: cannot register nil tool", pluginName)
		}
		toolName := strings.TrimSpace(tool.Name)
		if toolName == "" {
			return fmt.Errorf("plugin %s: tool must have a name", pluginName)
		}
		if tool.Handler == nil {
			return fmt.Errorf("plugin %s: tool %s must have a handler", pluginName, toolName)
		}
		if seen[toolName] {
			return fmt.Errorf("plugin %s: duplicate tool %s", pluginName, toolName)
		}
		seen[toolName] = true
		if _, exists := toolregistry.Global().Get(toolName); exists {
			return fmt.Errorf("plugin %s: tool %s already registered", pluginName, toolName)
		}
	}

	registered := make([]*toolregistry.Tool, 0, len(p.Tools))
	rollback := func() {
		for _, tool := range registered {
			toolregistry.Global().Remove(tool.Name)
		}
	}
	for _, tool := range p.Tools {
		if err := toolregistry.Global().Register(tool); err != nil {
			rollback()
			return fmt.Errorf("plugin %s: failed to register tool %s: %w", pluginName, tool.Name, err)
		}
		registered = append(registered, tool)
	}

	// Call OnLoad hook before recording the plugin, so a failed load
	// leaves neither the plugin nor its tools behind.
	if p.OnLoad != nil {
		if err := p.OnLoad(); err != nil {
			rollback()
			return fmt.Errorf("plugin %s: OnLoad failed: %w", pluginName, err)
		}
	}

	stored := clonePlugin(p)
	stored.Name = pluginName
	for _, tool := range stored.Tools {
		if tool != nil {
			tool.Name = strings.TrimSpace(tool.Name)
		}
	}
	m.plugins[pluginName] = stored
	return nil
}

// Get returns a plugin by name as a copy, so the caller cannot mutate
// the stored plugin without the manager lock.
func (m *Manager) Get(name string) (*Plugin, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.plugins[strings.TrimSpace(name)]
	if !ok {
		return nil, false
	}
	return clonePlugin(p), true
}

// List returns all managed plugins as copies, sorted by name.
func (m *Manager) List() []*Plugin {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		result = append(result, clonePlugin(p))
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// Unload unloads a plugin and calls its OnUnload hook.
func (m *Manager) Unload(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	name = strings.TrimSpace(name)
	p, ok := m.plugins[name]
	if !ok {
		return fmt.Errorf("plugin not found: %s", name)
	}

	if p.OnUnload != nil {
		p.OnUnload()
	}

	// Remove plugin tools
	for _, tool := range p.Tools {
		toolregistry.Global().Remove(tool.Name)
	}

	delete(m.plugins, name)
	return nil
}

// FormatStatus returns a human-readable status of all plugins.
func (m *Manager) FormatStatus() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := fmt.Sprintf("Plugins (%d total):\n", len(m.plugins))
	result += fmt.Sprintf("%-25s %-15s %s\n", "NAME", "VERSION", "TOOLS")
	result += fmt.Sprintf("%-25s %-15s %s\n", "----", "-------", "-----")

	for _, p := range m.plugins {
		toolCount := len(p.Tools)
		version := p.Version
		if version == "" {
			version = "0.0.0"
		}
		result += fmt.Sprintf("%-25s %-15s %d\n", p.Name, version, toolCount)
	}

	return result
}
