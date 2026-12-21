package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const autoCommitTimeout = 30 * time.Second

// AutoCommit commits all changes in the repo. An empty message is
// rejected before staging so a doomed commit cannot mutate the index.
func AutoCommit(message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("git commit failed: empty commit message")
	}
	ctx, cancel := context.WithTimeout(context.Background(), autoCommitTimeout)
	defer cancel()

	add := exec.CommandContext(ctx, "git", "add", "-A")
	add.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("git add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	commit := exec.CommandContext(ctx, "git", "commit", "-m", message)
	commit.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := commit.CombinedOutput(); err != nil {
		return fmt.Errorf("git commit failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	fmt.Printf("[hermes:git] Auto-committed: %s\n", message)
	return nil
}
