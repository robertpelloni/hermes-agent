package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestRunReplAnswersFinalLineWithoutNewline(t *testing.T) {
	var got []string
	var out strings.Builder
	runRepl(strings.NewReader("hello"), &out, func(input string) (string, error) {
		got = append(got, input)
		return "hi there", nil
	})
	if len(got) != 1 || got[0] != "hello" {
		t.Fatalf("handled = %v, want [hello]", got)
	}
	if !strings.Contains(out.String(), "Jules: hi there") {
		t.Fatalf("output = %q, want Jules answer", out.String())
	}
	if strings.Contains(out.String(), "Error reading input") {
		t.Fatalf("output = %q, EOF must end quietly", out.String())
	}
}

func TestRunReplAnswersEachLineAndStopsAtQuit(t *testing.T) {
	var got []string
	var out strings.Builder
	runRepl(strings.NewReader("one\ntwo\nquit\nthree\n"), &out, func(input string) (string, error) {
		got = append(got, input)
		return "ok:" + input, nil
	})
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("handled = %v, want [one two]", got)
	}
	if !strings.Contains(out.String(), "Shutting down agent loop.") {
		t.Fatalf("output = %q, want shutdown line", out.String())
	}
}

func TestRunReplSkipsBlankLinesAndReportsHandlerError(t *testing.T) {
	var got []string
	var out strings.Builder
	runRepl(strings.NewReader("\n  \nboom\n"), &out, func(input string) (string, error) {
		got = append(got, input)
		return "", errors.New("kaboom")
	})
	if len(got) != 1 || got[0] != "boom" {
		t.Fatalf("handled = %v, want [boom]", got)
	}
	if !strings.Contains(out.String(), "Error: kaboom") {
		t.Fatalf("output = %q, want handler error", out.String())
	}
}

func TestRunReplEmptyInputEndsQuietly(t *testing.T) {
	called := false
	var out strings.Builder
	runRepl(strings.NewReader(""), &out, func(input string) (string, error) {
		called = true
		return "", nil
	})
	if called {
		t.Fatal("handler called for empty input")
	}
	if strings.Contains(out.String(), "Error reading input") {
		t.Fatalf("output = %q, EOF must end quietly", out.String())
	}
}
