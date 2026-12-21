package agent

import "testing"

func TestAutoCommitRejectsEmptyMessage(t *testing.T) {
	for _, msg := range []string{"", "   ", "\t\n"} {
		if err := AutoCommit(msg); err == nil {
			t.Fatalf("AutoCommit(%q) = nil, want empty-message error before staging", msg)
		}
	}
}
