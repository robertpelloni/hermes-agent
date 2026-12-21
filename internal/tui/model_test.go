package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/robertpelloni/hermes-agent/pkg/agent"
)

func TestTypingQDoesNotQuit(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	got, ok := updated.(*Model)
	if !ok {
		t.Fatalf("Update returned %T, want *Model", updated)
	}
	if got.quit {
		t.Fatal("typing 'q' set quit; it should be entered as prompt text")
	}
	if got.input.Value() != "q" {
		t.Fatalf("input = %q, want %q", got.input.Value(), "q")
	}
	// A word containing q after the first letter must also type through.
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	got = updated.(*Model)
	if got.quit || got.input.Value() != "qu" {
		t.Fatalf("after 'qu': quit=%v input=%q, want quit=false input=%q", got.quit, got.input.Value(), "qu")
	}
}

func TestSlashMidPromptDoesNotOpenPalette(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	got := updated.(*Model)
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	got = updated.(*Model)
	if got.showPalette {
		t.Fatal("typing '/' mid-prompt opened the palette; it should be prompt text")
	}
	if got.input.Value() != "a/" {
		t.Fatalf("input = %q, want %q", got.input.Value(), "a/")
	}
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	got = updated.(*Model)
	if got.showPalette || got.input.Value() != "a/b" {
		t.Fatalf("after 'a/b': palette=%v input=%q, want palette=false input=%q", got.showPalette, got.input.Value(), "a/b")
	}
}

func TestSlashOnEmptyPromptOpensPalette(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	got := updated.(*Model)
	if !got.showPalette {
		t.Fatal("typing '/' on an empty prompt did not open the palette")
	}
}

func TestWindowSizeResizesTranscriptAndInputs(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	if m.transcriptList.Width() != 0 || m.transcriptList.Height() != 0 {
		t.Fatalf("initial transcript size = %dx%d, want 0x0 before first WindowSizeMsg", m.transcriptList.Width(), m.transcriptList.Height())
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	got := updated.(*Model)
	if got.transcriptList.Width() != 120 || got.transcriptList.Height() != 35 {
		t.Fatalf("transcript size = %dx%d, want 120x35", got.transcriptList.Width(), got.transcriptList.Height())
	}
	if got.input.Width != 118 {
		t.Fatalf("input width = %d, want 118", got.input.Width)
	}
	if got.paletteList.Width() != 120 || got.paletteList.Height() != 10 {
		t.Fatalf("palette size = %dx%d, want 120x10", got.paletteList.Width(), got.paletteList.Height())
	}
	// A tiny terminal must not produce negative or zero sizes.
	updated, _ = got.Update(tea.WindowSizeMsg{Width: 10, Height: 3})
	got = updated.(*Model)
	if got.transcriptList.Width() != 10 || got.transcriptList.Height() != 1 {
		t.Fatalf("tiny transcript size = %dx%d, want 10x1", got.transcriptList.Width(), got.transcriptList.Height())
	}
	if got.input.Width != 8 {
		t.Fatalf("tiny input width = %d, want 8", got.input.Width)
	}
}

func TestClearKeepsTranscriptSize(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	got := updated.(*Model)
	got.addLine("**You:** hello")
	if len(got.transcriptList.Items()) != 1 {
		t.Fatalf("items before clear = %d, want 1", len(got.transcriptList.Items()))
	}
	clearCmd := FindCommand("clear")
	if clearCmd == nil {
		t.Fatal("FindCommand(clear) returned nil")
	}
	got.showPalette = true
	got.paletteList.SetItems([]list.Item{commandItem{cmd: *clearCmd}})
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = updated.(*Model)
	if got.showPalette {
		t.Fatal("/clear left the palette open")
	}
	if got.transcriptList.Width() != 120 || got.transcriptList.Height() != 35 {
		t.Fatalf("transcript size after /clear = %dx%d, want 120x35", got.transcriptList.Width(), got.transcriptList.Height())
	}
	if len(got.transcriptList.Items()) != 1 {
		t.Fatalf("items after /clear = %d, want 1 (the cleared line)", len(got.transcriptList.Items()))
	}
}

func TestNewKeepsTranscriptSize(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	got := updated.(*Model)
	got.addLine("**You:** hello")
	newCmd := FindCommand("new")
	if newCmd == nil {
		t.Fatal("FindCommand(new) returned nil")
	}
	got.showPalette = true
	got.paletteList.SetItems([]list.Item{commandItem{cmd: *newCmd}})
	updated, _ = got.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got = updated.(*Model)
	if got.showPalette {
		t.Fatal("/new left the palette open")
	}
	if got.transcriptList.Width() != 120 || got.transcriptList.Height() != 35 {
		t.Fatalf("transcript size after /new = %dx%d, want 120x35", got.transcriptList.Width(), got.transcriptList.Height())
	}
	if len(got.transcriptList.Items()) != 1 {
		t.Fatalf("items after /new = %d, want 1 (the new-session line)", len(got.transcriptList.Items()))
	}
}

func TestViewShowsPaletteWhenOpen(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	got := updated.(*Model)
	if !got.showPalette {
		t.Fatal("typing '/' on an empty prompt did not open the palette")
	}
	view := got.View()
	if !strings.Contains(view, "/help") || !strings.Contains(view, "/clear") {
		t.Fatalf("palette view does not list commands: %q", view)
	}
	if !strings.Contains(view, "Enter to run") {
		t.Fatalf("palette view does not explain selection: %q", view)
	}
}

func TestViewHidesPaletteWhenClosed(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	if view := m.View(); strings.Contains(view, "/help") {
		t.Fatalf("closed view lists palette commands: %q", view)
	}
}

func TestStreamedTextAccumulatesIntoOneLine(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	for _, frag := range []string{"Hello, ", "world"} {
		updated, _ := m.Update(streamMsg{ev: agent.StreamEvent{Type: agent.EventText, Text: frag}})
		m = updated.(*Model)
	}
	if len(m.transcriptList.Items()) != 1 {
		t.Fatalf("items after fragments = %d, want 1 (fragments are not lines)", len(m.transcriptList.Items()))
	}
	item, ok := m.transcriptList.Items()[0].(transcriptItem)
	if !ok || !strings.Contains(item.content, "Hello") || !strings.Contains(item.content, "world") {
		t.Fatalf("pending item = %#v, want accumulated Hello/world text", m.transcriptList.Items()[0])
	}
	// The outcome repeats the full text; it must settle the same
	// item, not add a second copy of the answer.
	updated, _ := m.Update(streamMsg{ev: agent.StreamEvent{Type: agent.EventOutcome, Outcome: "Hello, world"}})
	m = updated.(*Model)
	if len(m.transcriptList.Items()) != 1 {
		t.Fatalf("items after outcome = %d, want 1 (outcome must not duplicate the stream)", len(m.transcriptList.Items()))
	}
	updated, _ = m.Update(streamMsg{ev: agent.StreamEvent{Type: agent.EventDone}})
	m = updated.(*Model)
	if m.thinking {
		t.Fatal("EventDone left thinking set")
	}
	if len(m.transcriptList.Items()) != 1 {
		t.Fatalf("items after done = %d, want 1", len(m.transcriptList.Items()))
	}
}

func TestStreamedTextAfterToolStartsNewLine(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	send := func(ev agent.StreamEvent) {
		updated, _ := m.Update(streamMsg{ev: ev})
		m = updated.(*Model)
	}
	send(agent.StreamEvent{Type: agent.EventText, Text: "checking"})
	send(agent.StreamEvent{Type: agent.EventToolStart, ToolName: "bash"})
	send(agent.StreamEvent{Type: agent.EventToolDone, ToolName: "bash", ToolResult: "ok"})
	send(agent.StreamEvent{Type: agent.EventText, Text: "done"})
	send(agent.StreamEvent{Type: agent.EventOutcome, Outcome: "done"})
	// Items: pre-tool text, tool start, tool result, final text.
	if len(m.transcriptList.Items()) != 4 {
		t.Fatalf("items = %d, want 4 (text, tool start, tool result, final text)", len(m.transcriptList.Items()))
	}
}

func TestOutcomeWithoutStreamAddsOneLine(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, _ := m.Update(streamMsg{ev: agent.StreamEvent{Type: agent.EventOutcome, Outcome: "answer"}})
	m = updated.(*Model)
	if len(m.transcriptList.Items()) != 1 {
		t.Fatalf("items = %d, want 1", len(m.transcriptList.Items()))
	}
}

func TestSkinNameFromConfigNestedAndFlat(t *testing.T) {
	nested := "model: test\ndisplay:\n  theme: dark\n  skin: mono\nother: 1\n"
	if got := skinNameFromConfig(nested); got != "mono" {
		t.Fatalf("nested skin = %q, want mono", got)
	}
	// A skin key outside display: must not be picked up.
	if got := skinNameFromConfig("display:\n  theme: dark\nfoo:\n  skin: mono\n"); got != "" {
		t.Fatalf("skin outside display = %q, want empty", got)
	}
	// Legacy flat line written by the old TUI still loads.
	if got := skinNameFromConfig("display.skin: slate\n"); got != "slate" {
		t.Fatalf("flat skin = %q, want slate", got)
	}
	if got := skinNameFromConfig("display:\n  theme: dark\n"); got != "" {
		t.Fatalf("missing skin = %q, want empty", got)
	}
}

func TestUpdateSkinConfigNestedForms(t *testing.T) {
	// Replace in place, keeping neighbours.
	got := updateSkinConfig("display:\n  theme: dark\n  skin: default\nx: 1\n", "mono")
	if !strings.Contains(got, "display:\n  theme: dark\n  skin: mono\nx: 1\n") {
		t.Fatalf("replace = %q", got)
	}
	// Insert under an existing display: section.
	got = updateSkinConfig("display:\n  theme: dark\ny: 2\n", "slate")
	if !strings.Contains(got, "display:\n  theme: dark\n  skin: slate\ny: 2\n") {
		t.Fatalf("insert = %q", got)
	}
	// Create the section, and drop the legacy flat line.
	got = updateSkinConfig("display.skin: default\nmodel: test\n", "mono")
	if strings.Contains(got, "display.skin:") || !strings.Contains(got, "display:\n  skin: mono") {
		t.Fatalf("create = %q", got)
	}
	if skinNameFromConfig(got) != "mono" {
		t.Fatalf("round trip = %q, want mono", skinNameFromConfig(got))
	}
}

func TestPaletteSkinWithArgsChangesAndPersistsSkin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERMES_HOME", home)
	cfgPath := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("display:\n  skin: default\n"), 0644); err != nil {
		t.Fatal(err)
	}
	m := NewModel()
	if m.skin == nil || m.skin.Name != "default" {
		t.Fatalf("initial skin = %+v, want default from nested config", m.skin)
	}
	typeRunes := func(s string) {
		for _, r := range s {
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			m = updated.(*Model)
		}
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(*Model)
	typeRunes("skin mono")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(*Model)
	if m.showPalette {
		t.Fatal("/skin mono left the palette open")
	}
	if m.skin == nil || m.skin.Name != "mono" {
		t.Fatalf("skin after /skin mono = %+v, want mono", m.skin)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "display.skin:") || !strings.Contains(string(data), "display:\n  skin: mono") {
		t.Fatalf("persisted config = %q, want nested skin: mono", string(data))
	}
	// A fresh model must load the persisted nested value.
	fresh := NewModel()
	if fresh.skin == nil || fresh.skin.Name != "mono" {
		t.Fatalf("reloaded skin = %+v, want mono", fresh.skin)
	}
}

func TestPromptAcceptsLongInputWithoutTruncation(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	if m.input.CharLimit != 0 {
		t.Fatalf("prompt CharLimit = %d, want 0 (no limit)", m.input.CharLimit)
	}
	if m.paletteInput.CharLimit != 0 {
		t.Fatalf("palette CharLimit = %d, want 0 (no limit)", m.paletteInput.CharLimit)
	}
	// Type a prompt well past the old 256-rune cap through the real
	// Update path; every rune must survive.
	long := strings.Repeat("a", 300)
	for _, r := range long {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(*Model)
	}
	if m.input.Value() != long {
		t.Fatalf("prompt length = %d, want %d (input was truncated)", len([]rune(m.input.Value())), len([]rune(long)))
	}
}

func TestCtrlCStillQuits(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	m := NewModel()
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	got, ok := updated.(*Model)
	if !ok {
		t.Fatalf("Update returned %T, want *Model", updated)
	}
	if !got.quit {
		t.Fatal("ctrl+c did not set quit")
	}
	if cmd == nil {
		t.Fatal("ctrl+c returned nil command, want tea.Quit")
	}
}
