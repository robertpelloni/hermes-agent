package sessionruntime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robertpelloni/hermes-agent/pkg/ai"
)

func TestForkClampsMsgCount(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	_ = s
	if err := rt.AppendMessage("a", ai.Message{Role: "user"}); err != nil {
		t.Fatal(err)
	}
	forked, err := rt.Fork("a", "b", 999)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 1 {
		t.Fatalf("messages=%d, want 1 (clamped)", len(forked.Messages))
	}
}

func TestTruncateEmptyDoesNotPanic(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("empty"); err != nil {
		t.Fatal(err)
	}
	if err := rt.Truncate("empty", 1); err != nil {
		t.Fatal(err)
	}
	if err := rt.Truncate("empty", -1); err != nil {
		t.Fatal(err)
	}
}

func TestTruncateDoesNotOrphanToolResult(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	msgs := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "old"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
		ai.NewTextMessage(ai.RoleUser, "next"),
	}
	for _, m := range msgs {
		if err := rt.AppendMessage("s", m); err != nil {
			t.Fatal(err)
		}
	}
	// keep=3: the kept window would start at the tool result.
	if err := rt.Truncate("s", 3); err != nil {
		t.Fatal(err)
	}
	got, ok := rt.Get("s")
	if !ok {
		t.Fatal("session missing")
	}
	for i, msg := range got.Messages {
		if msg.Role == ai.RoleTool {
			foundCall := false
			for _, prev := range got.Messages[:i] {
				for _, part := range prev.Content {
					if part.Type == ai.ContentTypeToolCall && part.ToolCallID == "call_1" {
						foundCall = true
					}
				}
			}
			if !foundCall {
				t.Fatalf("tool result at %d orphaned in %+v", i, got.Messages)
			}
		}
	}
	if got.Messages[0].Role != "system" {
		t.Fatalf("first message = %v, want system", got.Messages[0].Role)
	}
}

func TestTruncateZeroAndNegativeKeepOnNonEmptyDoesNotPanic(t *testing.T) {
	for _, keep := range []int{0, -1, -100} {
		rt := NewRuntime(t.TempDir(), false)
		if _, err := rt.Create("s"); err != nil {
			t.Fatal(err)
		}
		for _, m := range []ai.Message{
			ai.NewTextMessage("system", "sys"),
			ai.NewTextMessage(ai.RoleUser, "hi"),
			ai.NewTextMessage(ai.RoleAssistant, "reply"),
		} {
			if err := rt.AppendMessage("s", m); err != nil {
				t.Fatal(err)
			}
		}
		if err := rt.Truncate("s", keep); err != nil {
			t.Fatalf("Truncate(keep=%d) error = %v", keep, err)
		}
		got, ok := rt.Get("s")
		if !ok {
			t.Fatal("session missing")
		}
		if len(got.Messages) != 1 || got.Messages[0].Role != "system" {
			t.Fatalf("Truncate(keep=%d) messages = %+v, want only the system message", keep, got.Messages)
		}
	}
}

func TestSearchNonPositiveLimitReturnsEmpty(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello world")); err != nil {
		t.Fatal(err)
	}
	if got := rt.Search("hello", 0); len(got) != 0 {
		t.Fatalf("Search limit 0 = %d, want 0", len(got))
	}
	if got := rt.Search("hello", -1); len(got) != 0 {
		t.Fatalf("Search limit -1 = %d, want 0", len(got))
	}
	if got := rt.Search("hello", 1); len(got) != 1 {
		t.Fatalf("Search limit 1 = %d, want 1", len(got))
	}
}

func TestSearchEmptyAndBlankQueryReturnsEmpty(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello world")); err != nil {
		t.Fatal(err)
	}
	// strings.Contains(text, "") is always true, so an unguarded
	// empty query would return every message instead of none.
	for _, q := range []string{"", "   ", "\t\n"} {
		if got := rt.Search(q, 10); len(got) != 0 {
			t.Fatalf("Search(%q) = %d results, want 0", q, len(got))
		}
	}
}

func TestSearchTrimsQueryAndMatchesCaseInsensitively(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "Hello World")); err != nil {
		t.Fatal(err)
	}
	if got := rt.Search("  hello ", 10); len(got) != 1 {
		t.Fatalf("Search(padded) = %d results, want 1", len(got))
	}
	if got := rt.Search("WORLD", 10); len(got) != 1 {
		t.Fatalf("Search(upper) = %d results, want 1", len(got))
	}
	if got := rt.Search("missing", 10); len(got) != 0 {
		t.Fatalf("Search(missing) = %d results, want 0", len(got))
	}
}

func TestSearchVisitsSessionsInSortedOrder(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	// Create in reverse ID order so map/insertion order cannot
	// accidentally produce the sorted result.
	for _, id := range []string{"b-session", "a-session"} {
		if _, err := rt.Create(id); err != nil {
			t.Fatal(err)
		}
		if err := rt.AppendMessage(id, ai.NewTextMessage(ai.RoleUser, "needle in "+id)); err != nil {
			t.Fatal(err)
		}
	}
	got := rt.Search("needle", 10)
	if len(got) != 2 {
		t.Fatalf("Search = %d results, want 2", len(got))
	}
	if got[0].SessionID != "a-session" || got[1].SessionID != "b-session" {
		t.Fatalf("Search order = [%s %s], want [a-session b-session]", got[0].SessionID, got[1].SessionID)
	}
	// The limit cut follows the same order.
	if got := rt.Search("needle", 1); len(got) != 1 || got[0].SessionID != "a-session" {
		t.Fatalf("Search limit 1 = %+v, want the a-session result only", got)
	}
}

func TestForkDoesNotEndWithUnpairedToolCall(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	msgs := []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "hi"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}, {ID: "call_2", Name: "get_time", Arguments: map[string]any{}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewToolResultMessage("call_2", "get_time", "noon", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
	}
	for _, m := range msgs {
		if err := rt.AppendMessage("s", m); err != nil {
			t.Fatal(err)
		}
	}
	// msgCount=3 ends right after the tool call; fork must include both results.
	forked, err := rt.Fork("s", "f", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 5 {
		t.Fatalf("messages=%d, want 5 (call plus both results)", len(forked.Messages))
	}
	if forked.Messages[len(forked.Messages)-1].Role != ai.RoleTool {
		t.Fatalf("last role=%v, want tool result", forked.Messages[len(forked.Messages)-1].Role)
	}
}

func TestForkDropsDanglingToolCall(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	for _, m := range []ai.Message{
		ai.NewTextMessage(ai.RoleUser, "hi"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{}}}),
	} {
		if err := rt.AppendMessage("s", m); err != nil {
			t.Fatal(err)
		}
	}
	forked, err := rt.Fork("s", "f", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 1 {
		t.Fatalf("messages=%d, want 1 (dangling tool call dropped)", len(forked.Messages))
	}
}

func TestForkExtendsPastPartialToolResults(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	for _, m := range []ai.Message{
		ai.NewTextMessage("system", "sys"),
		ai.NewTextMessage(ai.RoleUser, "hi"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{}}, {ID: "call_2", Name: "get_time", Arguments: map[string]any{}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
		ai.NewToolResultMessage("call_2", "get_time", "noon", false),
		ai.NewTextMessage(ai.RoleAssistant, "done"),
	} {
		if err := rt.AppendMessage("s", m); err != nil {
			t.Fatal(err)
		}
	}
	// msgCount=4 ends after only the first of two parallel results;
	// the fork must extend to the second result, not keep a partial pair.
	forked, err := rt.Fork("s", "f", 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 5 {
		t.Fatalf("messages=%d, want 5 (call plus both results)", len(forked.Messages))
	}
	if forked.Messages[len(forked.Messages)-1].ToolCallID != "call_2" {
		t.Fatalf("last ToolCallID=%q, want call_2", forked.Messages[len(forked.Messages)-1].ToolCallID)
	}
}

func TestForkDropsCallWithOnlyPartialResultsInSource(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	for _, m := range []ai.Message{
		ai.NewTextMessage(ai.RoleUser, "hi"),
		ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{}}, {ID: "call_2", Name: "get_time", Arguments: map[string]any{}}}),
		ai.NewToolResultMessage("call_1", "get_weather", "sunny", false),
	} {
		if err := rt.AppendMessage("s", m); err != nil {
			t.Fatal(err)
		}
	}
	// The source itself ends with only one of two results, so the
	// call and its partial result must both be dropped.
	forked, err := rt.Fork("s", "f", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(forked.Messages) != 1 {
		t.Fatalf("messages=%d, want 1 (partial tool call dropped)", len(forked.Messages))
	}
}

func TestForkRejectsExistingSession(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Create("f"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("f", ai.NewTextMessage(ai.RoleUser, "keep me")); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Fork("s", "f", 0); err == nil {
		t.Fatal("Fork to existing session should error, matching Create")
	}
	got, _ := rt.Get("f")
	if len(got.Messages) != 1 {
		t.Fatalf("existing session overwritten: messages=%d, want 1", len(got.Messages))
	}
}

func TestCreateRejectsTraversalSessionID(t *testing.T) {
	dir := t.TempDir()
	rt := NewRuntime(dir, true)
	for _, id := range []string{"", ".", "..", "../escape", "..\\escape", "a/b", "a\\b", "/abs", "C:escape", "a:b"} {
		if _, err := rt.Create(id); err == nil {
			t.Fatalf("Create(%q) should reject an unsafe session id", id)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.json")); !os.IsNotExist(err) {
		t.Fatalf("traversal Create wrote outside the sessions dir: stat err = %v", err)
	}
	if _, ok := rt.Get("../escape"); ok {
		t.Fatal("traversal session should not be recorded")
	}
	// A normal ID still works.
	if _, err := rt.Create("ok-session_1"); err != nil {
		t.Fatalf("Create(valid) error = %v", err)
	}
}

func TestForkAndDeleteRejectTraversalSessionID(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "victim.json")
	if err := os.WriteFile(outside, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(outside) })
	rt := NewRuntime(dir, true)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Fork("s", "../victim", 0); err == nil {
		t.Fatal("Fork to a traversal id should error")
	}
	if err := rt.Delete("../victim"); err == nil {
		t.Fatal("Delete with a traversal id should error")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "keep" {
		t.Fatalf("outside file changed: data=%q err=%v", data, err)
	}
}

func TestAppendMessageCopiesCallerMessage(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	msg := ai.NewToolCallMessage([]ai.ToolCallData{{ID: "call_1", Name: "get_weather", Arguments: map[string]any{"city": "Detroit"}}})
	if err := rt.AppendMessage("s", msg); err != nil {
		t.Fatal(err)
	}
	// Mutating the caller's message must not corrupt stored history.
	msg.Content[0].Arguments["city"] = "Chicago"
	msg.Content[0].Name = "other_tool"
	got, ok := rt.Get("s")
	if !ok {
		t.Fatal("session missing")
	}
	if got.Messages[0].Content[0].Arguments["city"] != "Detroit" {
		t.Fatalf("stored args = %v, want Detroit", got.Messages[0].Content[0].Arguments)
	}
	if got.Messages[0].Content[0].Name != "get_weather" {
		t.Fatalf("stored name = %q, want get_weather", got.Messages[0].Content[0].Name)
	}
}

func TestForkDeepCopiesMessages(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello")); err != nil {
		t.Fatal(err)
	}
	forked, err := rt.Fork("s", "f", 0)
	if err != nil {
		t.Fatal(err)
	}
	forked.Messages[0].Content[0].Text = "mutated"
	src, _ := rt.Get("s")
	if src.Messages[0].Content[0].Text != "hello" {
		t.Fatalf("source text = %q, want hello", src.Messages[0].Content[0].Text)
	}
	// The returned fork is a copy: mutating it must not rewrite the
	// stored fork either.
	storedFork, _ := rt.Get("f")
	if storedFork.Messages[0].Content[0].Text != "hello" {
		t.Fatalf("stored fork text = %q, want hello", storedFork.Messages[0].Content[0].Text)
	}
	// Reused-handle chain: fork the fork again, then mutate the newest
	// copy; the intermediate fork must stay unchanged.
	second, err := rt.Fork("f", "f2", 0)
	if err != nil {
		t.Fatal(err)
	}
	second.Messages[0].Content[0].Text = "mutated again"
	mid, _ := rt.Get("f")
	if mid.Messages[0].Content[0].Text != "hello" {
		t.Fatalf("fork text = %q, want hello", mid.Messages[0].Content[0].Text)
	}
}

func TestCreateGetAndListReturnCopies(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	created, err := rt.Create("s")
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello")); err != nil {
		t.Fatal(err)
	}
	created.Label = "mutated"
	created.Metadata["k"] = "mutated"
	got, ok := rt.Get("s")
	if !ok {
		t.Fatal("session missing")
	}
	if got.Label == "mutated" || got.Metadata["k"] == "mutated" {
		t.Fatalf("Create handle leaked into stored session: %+v", got)
	}
	got.Messages[0].Content[0].Text = "mutated"
	got.Metadata["k"] = "mutated"
	listed := rt.List()
	if len(listed) != 1 {
		t.Fatalf("List = %d, want 1", len(listed))
	}
	listed[0].Messages[0].Content[0].Text = "mutated again"
	again, _ := rt.Get("s")
	if again.Messages[0].Content[0].Text != "hello" {
		t.Fatalf("stored text = %q, want hello", again.Messages[0].Content[0].Text)
	}
	if again.Metadata["k"] == "mutated" {
		t.Fatal("Get/List handle leaked into stored metadata")
	}
	// A mutated Get handle must not affect a later Fork of that session.
	again.Messages[0].Content[0].Text = "mutated"
	forked, err := rt.Fork("s", "f", 0)
	if err != nil {
		t.Fatal(err)
	}
	if forked.Messages[0].Content[0].Text != "hello" {
		t.Fatalf("fork text = %q, want hello", forked.Messages[0].Content[0].Text)
	}
}

func TestSearchReturnsCopies(t *testing.T) {
	rt := NewRuntime(t.TempDir(), false)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello world")); err != nil {
		t.Fatal(err)
	}
	results := rt.Search("hello", 1)
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	results[0].Message.Content[0].Text = "mutated"
	got, _ := rt.Get("s")
	if got.Messages[0].Content[0].Text != "hello world" {
		t.Fatalf("stored text = %q, want hello world", got.Messages[0].Content[0].Text)
	}
}

func TestCreateSaveFailureReturnsErrorAndLeavesNoSession(t *testing.T) {
	notDir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(notDir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(notDir, true)
	if _, err := rt.Create("s"); err == nil {
		t.Fatal("Create with an unwritable sessions dir should return the save error")
	}
	if _, ok := rt.Get("s"); ok {
		t.Fatal("failed Create must not leave the session recorded")
	}
}

func TestAppendMessageSaveFailureRollsBack(t *testing.T) {
	dir := t.TempDir()
	rt := NewRuntime(dir, true)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	// Break persistence: replace the sessions dir with a regular file.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(dir) })
	if err := rt.AppendMessage("s", ai.NewTextMessage(ai.RoleUser, "hello")); err == nil {
		t.Fatal("AppendMessage with broken persistence should return the save error")
	}
	got, ok := rt.Get("s")
	if !ok {
		t.Fatal("session missing after failed append")
	}
	if len(got.Messages) != 0 {
		t.Fatalf("failed append left %d messages, want 0 (rolled back)", len(got.Messages))
	}
}

func TestDeleteRemoveFailureKeepsSession(t *testing.T) {
	dir := t.TempDir()
	rt := NewRuntime(dir, true)
	if _, err := rt.Create("s"); err != nil {
		t.Fatal(err)
	}
	// Make the session path a non-empty directory so Remove fails.
	path := filepath.Join(dir, "s.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "keep"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := rt.Delete("s"); err == nil {
		t.Fatal("Delete should return the file-removal error")
	}
	if _, ok := rt.Get("s"); !ok {
		t.Fatal("failed Delete must keep the session in memory")
	}
}

func TestLoadSessionsSkipsOversized(t *testing.T) {
	dir := t.TempDir()
	big := `{"id":"big","messages":[],"metadata":{"x":"` + strings.Repeat("a", MaxSessionFileBytes) + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "big.json"), []byte(big), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ok.json"), []byte(`{"id":"ok","messages":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(dir, false)
	if _, ok := rt.Get("big"); ok {
		t.Fatal("oversized session should be skipped")
	}
	if _, ok := rt.Get("ok"); !ok {
		t.Fatal("small session should load")
	}
}

func TestLoadSessionsUsesFilenameID(t *testing.T) {
	dir := t.TempDir()
	// A renamed session file: the stored id disagrees with the name.
	renamed := `{"id":"original","messages":[{"role":"user","content":[{"type":"text","text":"hello"}],"timestamp":0}]}`
	if err := os.WriteFile(filepath.Join(dir, "renamed.json"), []byte(renamed), 0644); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(dir, true)
	got, ok := rt.Get("renamed")
	if !ok {
		t.Fatal("renamed session should load under its file name")
	}
	if got.ID != "renamed" {
		t.Fatalf("loaded ID = %q, want %q (the file name)", got.ID, "renamed")
	}
	if _, ok := rt.Get("original"); ok {
		t.Fatal("stored id must not become a second session key")
	}
	// Saving must update renamed.json, not create original.json.
	if err := rt.AppendMessage("renamed", ai.NewTextMessage(ai.RoleUser, "again")); err != nil {
		t.Fatalf("AppendMessage on loaded session: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "original.json")); !os.IsNotExist(err) {
		t.Fatalf("append wrote a second file under the stored id: stat err = %v", err)
	}
	// A fresh runtime sees one session with both messages.
	reloaded := NewRuntime(dir, false)
	again, ok := reloaded.Get("renamed")
	if !ok {
		t.Fatal("renamed session missing after reload")
	}
	if len(again.Messages) != 2 {
		t.Fatalf("reloaded messages = %d, want 2", len(again.Messages))
	}
}

func TestLoadSessionsMissingIDStillSaves(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "noid.json"), []byte(`{"messages":[]}`), 0644); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(dir, true)
	got, ok := rt.Get("noid")
	if !ok {
		t.Fatal("id-less session should load under its file name")
	}
	if got.ID != "noid" {
		t.Fatalf("loaded ID = %q, want %q (the file name)", got.ID, "noid")
	}
	// With the file name as ID, autoSave append works instead of
	// failing on an empty session id.
	if err := rt.AppendMessage("noid", ai.NewTextMessage(ai.RoleUser, "hi")); err != nil {
		t.Fatalf("AppendMessage on id-less loaded session: %v", err)
	}
}
