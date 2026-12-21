package toolregistry

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Tool is a registered tool that can be called by the agent.
type Tool struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Category    string            `json:"category"`
	Parameters  map[string]any   `json:"parameters"`
	Handler     func(args map[string]any, context map[string]any) (any, error) `json:"-"`
	Native      bool              `json:"native"`
}

// Registry holds all registered tools.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]*Tool
}

var (
	globalRegistry *Registry
	once           sync.Once
)

// Global returns the global tool registry (singleton).
func Global() *Registry {
	once.Do(func() {
		globalRegistry = New()
	})
	return globalRegistry
}

// New creates a new tool registry.
func New() *Registry {
	return &Registry{
		tools: make(map[string]*Tool),
	}
}

// cloneTool returns a copy of a tool whose Parameters map (including
// nested parameter maps) is independent of the original, so a caller
// handle cannot rewrite the stored registration without the lock.
// The Handler func value is shared; func values are immutable.
func cloneTool(t *Tool) *Tool {
	if t == nil {
		return nil
	}
	out := *t
	if t.Parameters != nil {
		out.Parameters = cloneParameters(t.Parameters)
	}
	return &out
}

func cloneParameters(params map[string]any) map[string]any {
	out := make(map[string]any, len(params))
	for k, v := range params {
		out[k] = cloneParameterValue(v)
	}
	return out
}

func cloneParameterValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, inner := range val {
			out[k] = cloneParameterValue(inner)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(val))
		for k, inner := range val {
			out[k] = inner
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, inner := range val {
			out[i] = cloneParameterValue(inner)
		}
		return out
	case []string:
		out := make([]string, len(val))
		copy(out, val)
		return out
	default:
		return v
	}
}

// Register adds a tool to the registry. The tool is copied on the
// way in, so later mutation of the caller's value (its description,
// handler, or parameter schema) cannot rewrite the stored tool.
func (r *Registry) Register(tool *Tool) error {
	if tool == nil {
		return fmt.Errorf("cannot register nil tool")
	}
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		return fmt.Errorf("tool must have a name")
	}
	if tool.Handler == nil {
		return fmt.Errorf("tool %s must have a handler", name)
	}
	stored := cloneTool(tool)
	stored.Name = name

	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[stored.Name] = stored
	return nil
}

// Get returns a tool by name as a copy, so the caller cannot mutate
// the stored tool (for example swapping its handler or schema)
// without the registry lock.
func (r *Registry) Get(name string) (*Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tool, ok := r.tools[strings.TrimSpace(name)]
	if !ok {
		return nil, false
	}
	return cloneTool(tool), true
}

// List returns all registered tools as copies, sorted by name.
func (r *Registry) List() []*Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Tool, 0, len(r.tools))
	for _, tool := range r.tools {
		result = append(result, cloneTool(tool))
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// Call invokes a tool by name with the given arguments and context.
// A panicking handler is recovered and returned as an error: tool
// arguments are model-supplied, so one handler bug must not crash
// the agent process when the caller can record a tool error instead.
func (r *Registry) Call(name string, args map[string]any, context map[string]any) (result any, err error) {
	tool, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("tool not found: %s", name)
	}

	defer func() {
		if rec := recover(); rec != nil {
			result = nil
			err = fmt.Errorf("tool %s panicked: %v", name, rec)
		}
	}()
	return tool.Handler(args, context)
}

// Remove removes a tool from the registry.
func (r *Registry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tools, strings.TrimSpace(name))
}

// Count returns the number of registered tools.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.tools)
}