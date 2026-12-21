package memory

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMessagesRoundTrip(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	_ = os.MkdirAll(filepath.Join(tmpHome, ".hermes"), 0o755)
	db := initSQLite()
	if db == nil {
		t.Fatalf("initSQLite returned nil")
	}
	defer db.close()
	if err := db.saveMessage("s1", "user", "hello"); err != nil {
		t.Fatalf("saveMessage: %v", err)
	}
	if err := db.saveMessage("s1", "assistant", "hi"); err != nil {
		t.Fatalf("saveMessage: %v", err)
	}
	if err := db.saveMessage("s2", "user", "other"); err != nil {
		t.Fatalf("saveMessage: %v", err)
	}
	msgs, err := db.loadMessages("s1")
	if err != nil {
		t.Fatalf("loadMessages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Content != "hello" || msgs[1].Content != "hi" {
		t.Fatalf("loadMessages = %+v, want [hello hi] in order", msgs)
	}
	none, err := db.loadMessages("missing")
	if err != nil {
		t.Fatalf("loadMessages missing: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("loadMessages missing = %+v, want empty", none)
	}
}
