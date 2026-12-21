package memory

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ErrNoPersistenceBackend reports a SaveMessage/LoadMessages call on a
// Store whose SQLite backend failed to initialize. Returning nil in
// that case made a dropped write look persisted, and an unavailable
// backend indistinguishable from an empty session.
var ErrNoPersistenceBackend = errors.New("memory: SQLite persistence backend unavailable")

// Store implements the Hermes memory store.
// It combines an in-memory map for fast ephemeral storage
// with a SQLite backend for persistent session storage.
type Store struct {
	mu         sync.RWMutex
	items      map[string]string
	sqliteDB   *sqliteDB // nil if SQLite is unavailable
}

// NewStore creates a memory store.
func NewStore() *Store {
	s := &Store{items: make(map[string]string)}
	// Try to initialize SQLite backend; ignore failure
	if db := initSQLite(); db != nil {
		s.sqliteDB = db
	}
	return s
}

// Store saves a memory item (ephemeral, in-memory).
func (s *Store) Store(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[key] = value
	fmt.Printf("[hermes:memory] Stored: %s\n", key)
}

// Recall retrieves a memory item.
func (s *Store) Recall(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.items[key]
	return v, ok
}

// Search performs full-text search over memories. It matches the
// query as a case-insensitive substring of the key or the value, so
// searching for "milk" finds a memory stored as "buy milk". The
// previous form compared for exact equality only, so a substring
// query found nothing. An empty query matches nothing. Results are
// returned in key order so the output is deterministic instead of
// Go map iteration order.
func (s *Store) Search(query string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if strings.TrimSpace(query) == "" {
		return nil
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	keys := make([]string, 0, len(s.items))
	for k := range s.items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var results []string
	for _, k := range keys {
		v := s.items[k]
		if strings.Contains(strings.ToLower(k), needle) || strings.Contains(strings.ToLower(v), needle) {
			results = append(results, v)
		}
	}
	return results
}

// SaveMessage persists a message to SQLite. It returns
// ErrNoPersistenceBackend when the backend is unavailable, so a
// dropped write is never reported as persisted.
func (s *Store) SaveMessage(sessionID, role, content string) error {
	if s.sqliteDB != nil {
		return s.sqliteDB.saveMessage(sessionID, role, content)
	}
	return ErrNoPersistenceBackend
}

// LoadMessages retrieves messages from SQLite. It returns
// ErrNoPersistenceBackend when the backend is unavailable, so an
// unavailable backend is distinguishable from an empty session.
func (s *Store) LoadMessages(sessionID string) ([]MessageRecord, error) {
	if s.sqliteDB != nil {
		return s.sqliteDB.loadMessages(sessionID)
	}
	return nil, ErrNoPersistenceBackend
}

// Close closes the SQLite backend.
func (s *Store) Close() error {
	if s.sqliteDB != nil {
		return s.sqliteDB.close()
	}
	return nil
}
