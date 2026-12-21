package gateway

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func startCLI(t *testing.T, input string, handle func(context.Context, string) (string, error)) (*CLIPlatform, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	p := &CLIPlatform{In: strings.NewReader(input), Out: out, Handle: handle}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return p, out
}

func TestCLIPlatformRoundTripsLines(t *testing.T) {
	p, out := startCLI(t, "hello\n\n  world  \n", func(_ context.Context, text string) (string, error) {
		return "resp:" + text, nil
	})
	<-p.done // EOF ends the loop
	got := out.String()
	if !strings.Contains(got, "resp:hello\n") || !strings.Contains(got, "resp:world\n") {
		t.Fatalf("output = %q, want trimmed echo responses (blank line skipped)", got)
	}
}

func TestCLIPlatformQuitStopsBeforeLaterLines(t *testing.T) {
	handled := 0
	p, _ := startCLI(t, "one\n/quit\ntwo\n", func(_ context.Context, text string) (string, error) {
		handled++
		return "ok", nil
	})
	<-p.done
	if handled != 1 {
		t.Fatalf("handled = %d, want 1 (lines after /quit are not processed)", handled)
	}
}

func TestCLIPlatformReportsHandlerErrorsAndContinues(t *testing.T) {
	p, out := startCLI(t, "bad\ngood\n", func(_ context.Context, text string) (string, error) {
		if text == "bad" {
			return "", errors.New("boom")
		}
		return "fine", nil
	})
	<-p.done
	got := out.String()
	if !strings.Contains(got, "Error: boom\n") || !strings.Contains(got, "fine\n") {
		t.Fatalf("output = %q, want error line then continued service", got)
	}
}

func TestCLIPlatformWithoutHandlerIsReadyOnly(t *testing.T) {
	out := &bytes.Buffer{}
	p := &CLIPlatform{In: strings.NewReader("ignored\n"), Out: out}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	p.Stop() // must not panic with no loop running
	if !strings.Contains(out.String(), "CLI platform ready") {
		t.Fatalf("output = %q, want ready line", out.String())
	}
}
