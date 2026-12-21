package sessionruntime

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

// Session represents a single conversation session.
type Session struct {
	ID        string       `json:"id"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
	Label     string       `json:"label,omitempty"`
	Messages  []ai.Message `json:"messages"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// MaxSessionFileBytes caps a persisted session file loaded into memory.
const MaxSessionFileBytes = 16 << 20 // 16 MiB

// Runtime manages sessions with optional file persistence.
type Runtime struct {
	mu          sync.RWMutex
	sessions    map[string]*Session
	sessionsDir string
	autoSave    bool
}

// NewRuntime creates a new session runtime.
func NewRuntime(sessionsDir string, autoSave bool) *Runtime {
	if sessionsDir == "" {
		home, _ := os.UserHomeDir()
		sessionsDir = filepath.Join(home, ".hermes", "sessions")
	}
	os.MkdirAll(sessionsDir, 0755)

	rt := &Runtime{
		sessions:    make(map[string]*Session),
		sessionsDir: sessionsDir,
		autoSave:    autoSave,
	}

	// Load existing sessions
	rt.loadSessions()

	return rt
}

// validSessionID reports whether id is safe to use as a session file
// name. Session IDs become "<id>.json" under sessionsDir, so an ID with
// a path separator, a drive/ADS colon, or a dot segment would let
// Create/Fork write and Delete remove files outside that directory.
func validSessionID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}
	if strings.ContainsAny(id, "/\\:") || strings.ContainsRune(id, 0) {
		return false
	}
	return filepath.Base(id) == id && !filepath.IsAbs(id)
}

func (r *Runtime) sessionPath(id string) string {
	return filepath.Join(r.sessionsDir, id+".json")
}

func (r *Runtime) loadSessions() {
	entries, err := os.ReadDir(r.sessionsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			id := strings.TrimSuffix(entry.Name(), ".json")
			if !validSessionID(id) {
				continue
			}
			f, err := os.Open(filepath.Join(r.sessionsDir, entry.Name()))
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(f, MaxSessionFileBytes+1))
			f.Close()
			if err != nil || len(data) > MaxSessionFileBytes {
				continue
			}
			var session Session
			if err := json.Unmarshal(data, &session); err == nil {
				// The file name is the session's address: Create,
				// saveSession, and Delete all reach the file through
				// the map key. A stored ID that disagrees (renamed
				// file, hand-edited JSON, missing id) would make
				// later saves write a second file under the stored
				// ID while this file went stale, and an empty stored
				// ID would make every autoSave fail. Trust the name.
				session.ID = id
				r.sessions[id] = &session
			}
		}
	}
}

// cloneSession deep-copies a session, so a returned handle never
// shares its messages or metadata with the stored session.
func cloneSession(s *Session) *Session {
	if s == nil {
		return nil
	}
	out := *s
	out.Messages = cloneMessages(s.Messages)
	if s.Metadata != nil {
		meta := make(map[string]string, len(s.Metadata))
		for k, v := range s.Metadata {
			meta[k] = v
		}
		out.Metadata = meta
	}
	return &out
}

// Create creates a new session.
func (r *Runtime) Create(id string) (*Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !validSessionID(id) {
		return nil, fmt.Errorf("invalid session id: %q", id)
	}
	if _, exists := r.sessions[id]; exists {
		return nil, fmt.Errorf("session already exists: %s", id)
	}

	session := &Session{
		ID:        id,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Messages:  make([]ai.Message, 0),
		Metadata:  make(map[string]string),
	}

	r.sessions[id] = session

	if r.autoSave {
		if err := r.saveSession(session); err != nil {
			delete(r.sessions, id)
			return nil, err
		}
	}

	return cloneSession(session), nil
}

// Get returns a session by ID.
func (r *Runtime) Get(id string) (*Session, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sessions[id]
	return cloneSession(s), ok
}

// List returns all sessions sorted by updated time (most recent first).
func (r *Runtime) List() []*Session {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Session, 0, len(r.sessions))
	for _, s := range r.sessions {
		result = append(result, cloneSession(s))
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

// cloneMessage deep-copies a message's content slice and tool-call
// argument maps, so a stored session never shares mutable state with
// a caller-owned message (or with another session forked from it).
func cloneMessage(msg ai.Message) ai.Message {
	out := msg
	if msg.Content != nil {
		out.Content = make([]ai.Content, len(msg.Content))
		for i, part := range msg.Content {
			out.Content[i] = part
			if part.Arguments != nil {
				args := make(map[string]any, len(part.Arguments))
				for k, v := range part.Arguments {
					args[k] = v
				}
				out.Content[i].Arguments = args
			}
		}
	}
	return out
}

func cloneMessages(messages []ai.Message) []ai.Message {
	if messages == nil {
		return nil
	}
	out := make([]ai.Message, len(messages))
	for i, msg := range messages {
		out[i] = cloneMessage(msg)
	}
	return out
}

// AppendMessage adds a message to a session.
func (r *Runtime) AppendMessage(sessionID string, msg ai.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	session, ok := r.sessions[sessionID]
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	prevUpdated := session.UpdatedAt
	session.Messages = append(session.Messages, cloneMessage(msg))
	session.UpdatedAt = time.Now()

	if r.autoSave {
		if err := r.saveSession(session); err != nil {
			session.Messages = session.Messages[:len(session.Messages)-1]
			session.UpdatedAt = prevUpdated
			return err
		}
	}

	return nil
}

// Truncate removes messages from a session to reduce context size.
func (r *Runtime) Truncate(sessionID string, keep int) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	session, ok := r.sessions[sessionID]
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}

	if len(session.Messages) == 0 || keep >= len(session.Messages) {
		return nil
	}
	if keep < 0 {
		keep = 0
	}
	if keep == 0 {
		oldMessages, oldUpdated := session.Messages, session.UpdatedAt
		session.Messages = []ai.Message{session.Messages[0]}
		session.UpdatedAt = time.Now()
		if r.autoSave {
			if err := r.saveSession(session); err != nil {
				session.Messages, session.UpdatedAt = oldMessages, oldUpdated
				return err
			}
		}
		return nil
	}

	// Always keep the first message (system prompt), plus the last
	// keep messages. Never start that window with a tool result:
	// providers reject a result whose assistant tool call was cut.
	keepStart := len(session.Messages) - keep
	if keepStart < 1 {
		keepStart = 1
	}
	for keepStart > 1 && keepStart < len(session.Messages) && session.Messages[keepStart].Role == ai.RoleTool {
		keepStart--
	}
	newMessages := make([]ai.Message, 0, len(session.Messages)-keepStart+1)
	newMessages = append(newMessages, session.Messages[0])
	newMessages = append(newMessages, session.Messages[keepStart:]...)
	oldMessages, oldUpdated := session.Messages, session.UpdatedAt
	session.Messages = newMessages
	session.UpdatedAt = time.Now()

	if r.autoSave {
		if err := r.saveSession(session); err != nil {
			session.Messages, session.UpdatedAt = oldMessages, oldUpdated
			return err
		}
	}

	return nil
}

func isToolCallMessage(msg ai.Message) bool {
	if msg.Role != ai.RoleAssistant {
		return false
	}
	for _, part := range msg.Content {
		if part.Type == ai.ContentTypeToolCall {
			return true
		}
	}
	return false
}

// Fork creates a new session starting from the Nth message of an existing one.
func (r *Runtime) Fork(sourceID, newID string, msgCount int) (*Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	source, ok := r.sessions[sourceID]
	if !ok {
		return nil, fmt.Errorf("source session not found: %s", sourceID)
	}
	if !validSessionID(newID) {
		return nil, fmt.Errorf("invalid session id: %q", newID)
	}
	if _, exists := r.sessions[newID]; exists {
		return nil, fmt.Errorf("session already exists: %s", newID)
	}

	if msgCount <= 0 || msgCount > len(source.Messages) {
		msgCount = len(source.Messages)
	}
	// Never end the fork with an assistant tool call whose results
	// were cut off, or with only some of its parallel results:
	// providers reject a call that is not followed by every result.
	// Extend the prefix over every result of the call in the source,
	// and if the source itself has no complete set, drop the call
	// together with any partial results already in the prefix.
	for msgCount > 0 {
		// Find the assistant tool call that governs the end of the
		// prefix, if any: either the last message itself, or the
		// message just before a trailing run of tool results.
		runStart := msgCount
		for runStart > 0 && source.Messages[runStart-1].Role == ai.RoleTool {
			runStart--
		}
		if runStart == msgCount && !isToolCallMessage(source.Messages[msgCount-1]) {
			break
		}
		callIdx := runStart - 1
		if callIdx < 0 || !isToolCallMessage(source.Messages[callIdx]) {
			// Trailing tool results with no call in the prefix.
			msgCount = runStart
			continue
		}
		// Extend over every consecutive result in the source.
		end := msgCount
		for end < len(source.Messages) && source.Messages[end].Role == ai.RoleTool {
			end++
		}
		paired := true
		for _, part := range source.Messages[callIdx].Content {
			if part.Type != ai.ContentTypeToolCall {
				continue
			}
			found := false
			for _, result := range source.Messages[callIdx+1 : end] {
				if result.ToolCallID == part.ToolCallID {
					found = true
					break
				}
			}
			if !found {
				paired = false
				break
			}
		}
		if !paired {
			msgCount = callIdx
			continue
		}
		msgCount = end
		break
	}

	msgs := cloneMessages(source.Messages[:msgCount])

	newSession := &Session{
		ID:        newID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Label:     fmt.Sprintf("forked from %s", sourceID),
		Messages:  msgs,
		Metadata: map[string]string{
			"forked_from": sourceID,
		},
	}

	r.sessions[newID] = newSession

	if r.autoSave {
		if err := r.saveSession(newSession); err != nil {
			delete(r.sessions, newID)
			return nil, err
		}
	}

	return cloneSession(newSession), nil
}

// Delete removes a session.
func (r *Runtime) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !validSessionID(id) {
		return fmt.Errorf("invalid session id: %q", id)
	}
	session, ok := r.sessions[id]
	if !ok {
		return fmt.Errorf("session not found: %s", id)
	}

	delete(r.sessions, id)

	// Remove file. A missing file is already the desired end state;
	// any other failure leaves the session on disk, so keep it in
	// memory instead of letting it silently resurrect on next load.
	path := r.sessionPath(id)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		r.sessions[id] = session
		return fmt.Errorf("deleting session %s: %w", id, err)
	}

	return nil
}

// Search finds messages matching a query across all sessions. The
// query is matched as a case-insensitive substring of message text.
// An empty or blank query matches nothing: strings.Contains with an
// empty needle is always true, so without this guard Search("")
// returned the first limit messages in the store. Sessions are
// visited in sorted ID order (messages in stored order) so results
// and the limit cut are deterministic instead of Go map order.
func (r *Runtime) Search(query string, limit int) []struct {
	SessionID string
	Message   ai.Message
} {
	r.mu.RLock()
	defer r.mu.RUnlock()

	results := make([]struct {
		SessionID string
		Message   ai.Message
	}, 0)
	if limit <= 0 {
		return results
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return results
	}

	ids := make([]string, 0, len(r.sessions))
	for sid := range r.sessions {
		ids = append(ids, sid)
	}
	sort.Strings(ids)

	for _, sid := range ids {
		session := r.sessions[sid]
		for _, msg := range session.Messages {
			for _, content := range msg.Content {
				if strings.Contains(strings.ToLower(content.Text), q) {
					results = append(results, struct {
						SessionID string
						Message   ai.Message
					}{SessionID: sid, Message: cloneMessage(msg)})
					break
				}
			}
			if len(results) >= limit {
				return results
			}
		}
	}

	return results
}

func (r *Runtime) saveSession(session *Session) error {
	if session == nil {
		return fmt.Errorf("cannot save a nil session")
	}
	if !validSessionID(session.ID) {
		return fmt.Errorf("invalid session id: %q", session.ID)
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("saving session %s: %w", session.ID, err)
	}
	path := r.sessionPath(session.ID)
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("saving session %s: %w", session.ID, err)
	}
	return nil
}
