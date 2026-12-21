package memory

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveAndLoadWithoutBackendReturnError(t *testing.T) {
	s := &Store{items: make(map[string]string)}
	if err := s.SaveMessage("s1", "user", "hello"); !errors.Is(err, ErrNoPersistenceBackend) {
		t.Fatalf("SaveMessage without backend = %v, want ErrNoPersistenceBackend (a dropped write must not look persisted)", err)
	}
	msgs, err := s.LoadMessages("s1")
	if !errors.Is(err, ErrNoPersistenceBackend) {
		t.Fatalf("LoadMessages without backend = (%v, %v), want ErrNoPersistenceBackend", msgs, err)
	}
	if msgs != nil {
		t.Fatalf("LoadMessages without backend msgs = %+v, want nil", msgs)
	}
}

func TestSearchMatchesSubstringCaseInsensitively(t *testing.T) {
	s := &Store{items: map[string]string{
		"groceries": "buy milk and eggs",
		"note":      "Call Alice about Milk delivery",
		"other":     "nothing relevant",
	}}
	if got, want := s.Search("milk"), []string{"buy milk and eggs", "Call Alice about Milk delivery"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Search(milk) = %v, want %v (substring, case-insensitive, key order)", got, want)
	}
	if got, want := s.Search("MILK"), []string{"buy milk and eggs", "Call Alice about Milk delivery"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Search(MILK) = %v, want %v", got, want)
	}
	if got := s.Search("groceries"); len(got) != 1 || got[0] != "buy milk and eggs" {
		t.Fatalf("Search(groceries) by key = %v, want [buy milk and eggs]", got)
	}
	if got := s.Search("missing"); len(got) != 0 {
		t.Fatalf("Search(missing) = %v, want empty", got)
	}
	if got := s.Search(""); len(got) != 0 {
		t.Fatalf("Search(empty) = %v, want empty (empty query must not match everything)", got)
	}
	if got := s.Search("   "); len(got) != 0 {
		t.Fatalf("Search(blank) = %v, want empty", got)
	}
}

func TestSaveAndLoadWithBackendRoundTrip(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	_ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
	db := initSQLite()
	if db == nil {
		t.Fatalf("initSQLite returned nil")
	}
	s := &Store{items: make(map[string]string), sqliteDB: db}
	defer s.Close()
	if err := s.SaveMessage("s1", "user", "hello"); err != nil {
		t.Fatalf("SaveMessage with backend: %v", err)
	}
	msgs, err := s.LoadMessages("s1")
	if err != nil {
		t.Fatalf("LoadMessages with backend: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Content != "hello" {
		t.Fatalf("LoadMessages with backend = %+v, want [hello]", msgs)
	}
	none, err := s.LoadMessages("missing")
	if err != nil {
		t.Fatalf("LoadMessages empty session with backend: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("LoadMessages empty session = %+v, want empty", none)
	}
}
