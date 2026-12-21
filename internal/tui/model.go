package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	skinpkg "github.com/robertpelloni/hermes-agent/hermes_cli/skin"
	"github.com/robertpelloni/hermes-agent/pkg/agent"
)

// transcriptItem implements list.Item – each line of the conversation is a separate item.
type transcriptItem struct {
	content string
}

func (t transcriptItem) Title() string       { return t.content }
func (t transcriptItem) Description() string { return "" }
func (t transcriptItem) FilterValue() string { return t.content }

// Model holds the TUI state.
type Model struct {
	transcriptList   list.Model
	input            textinput.Model
	agent            *agent.Agent
	thinking         bool
	spin             spinner.Model
	quit             bool
	program          *tea.Program // reference to running program (for async messages)
	activeToolName   string

	// In-progress streamed assistant text. EventText events carry
	// per-token fragments, not whole lines, so they accumulate into
	// one transcript item (pendingItem) instead of one item each.
	pendingText string
	pendingItem int // transcript index of pendingText, -1 when none

	// Slash command palette
	showPalette    bool
	paletteInput   textinput.Model
	paletteList    list.Model
	skin           *skinpkg.Skin // currently active skin
}

// streamMsg wraps an agent StreamEvent into a Bubble Tea message.
type streamMsg struct {
	ev agent.StreamEvent
}

// nilMsg is returned by commands that have no immediate message to deliver
// (they schedule work via goroutines instead).
type nilMsg struct{}

// SetProgram attaches the running *tea.Program to the Model.
// This is needed so that long-running background goroutines (e.g. the agent
// stream consumer) can inject messages back into the Bubble Tea event loop.
func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
}

// commandItem wraps CommandDef for the list.
type commandItem struct {
	cmd CommandDef
}

func (c commandItem) Title() string       { return "/" + c.cmd.Name }
func (c commandItem) Description() string { return c.cmd.Description }
func (c commandItem) FilterValue() string { return "/" + c.cmd.Name + " " + c.cmd.Description }

// skinNameFromConfig extracts display.skin from config YAML text.
// The real config nests it (display: then an indented "skin:" line,
// as in cli-config.yaml.example); the flat "display.skin:" line this
// TUI previously wrote is also accepted so files it created still load.
func skinNameFromConfig(data string) string {
	inDisplay := false
	for _, line := range strings.Split(data, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			if strings.HasPrefix(trimmed, "display.skin:") {
				return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "display.skin:")), `"'`)
			}
			inDisplay = trimmed == "display:"
			continue
		}
		if inDisplay && strings.HasPrefix(trimmed, "skin:") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "skin:")), `"'`)
		}
	}
	return ""
}

// updateSkinConfig returns config YAML text with display.skin set to
// name in the nested form the Python config loader reads. An existing
// nested skin line is replaced, a missing one is inserted under
// display:, a missing display: section is appended, and any legacy
// flat "display.skin:" line is dropped.
func updateSkinConfig(data, name string) string {
	lines := strings.Split(data, "\n")
	out := make([]string, 0, len(lines)+2)
	inDisplay := false
	displaySeen := false
	skinDone := false
	flushSkin := func() {
		if inDisplay && !skinDone {
			out = append(out, "  skin: "+name)
			skinDone = true
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") && (line == "" || (line[0] != ' ' && line[0] != '\t')) {
			// A top-level key ends any display: section.
			if strings.HasPrefix(trimmed, "display.skin:") {
				continue
			}
			flushSkin()
			inDisplay = trimmed == "display:"
			if inDisplay {
				displaySeen = true
			}
			out = append(out, line)
			continue
		}
		if inDisplay && !skinDone && strings.HasPrefix(trimmed, "skin:") {
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			out = append(out, indent+"skin: "+name)
			skinDone = true
			continue
		}
		out = append(out, line)
	}
	flushSkin()
	if !displaySeen {
		// Drop a trailing empty element so the new section is not
		// separated by a stray blank line from the split.
		if n := len(out); n > 0 && out[n-1] == "" {
			out = out[:n-1]
		}
		out = append(out, "display:", "  skin: "+name, "")
	}
	return strings.Join(out, "\n")
}

// paletteArgs returns the argument text typed after the selected
// command's name or alias in the palette input ("skin mono" -> "mono"
// for the skin command). Filter text that is not the command name
// (a description word, for example) carries no arguments.
func paletteArgs(input string, cmd CommandDef) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	first := strings.Fields(trimmed)[0]
	matched := strings.EqualFold(first, cmd.Name)
	for _, alias := range cmd.Aliases {
		if strings.EqualFold(first, alias) {
			matched = true
			break
		}
	}
	if !matched {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed, first))
}

// NewModel builds a fresh Model wired to an Hermes agent.
func NewModel() *Model {
	ti := textinput.New()
	ti.Placeholder = "Enter a prompt…"
	ti.Focus()
	// No CharLimit (0 in bubbles textinput): the previous 256-rune
	// cap silently truncated a pasted prompt, so the agent answered
	// only its first 256 characters with no sign anything was lost.
	// The non-TUI REPL already accepts up to 1 MiB per line.
	ti.CharLimit = 0
	ti.Width = 80

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle()

	items := []list.Item{}
	delegate := list.NewDefaultDelegate()
	delegate.SetHeight(1)
	l := list.NewModel(items, delegate, 0, 0)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.DisableQuitKeybindings()

	// Palette input
	pi := textinput.New()
	pi.Placeholder = "Type command…"
	pi.Focus()
	// No CharLimit either: a command argument (the /skin name is the
	// one argument today) must not be silently cut at 50 runes.
	pi.CharLimit = 0
	pi.Width = 40

	// Palette list
	plItems := []list.Item{}
	for _, cmd := range CommandRegistry {
		plItems = append(plItems, commandItem{cmd: cmd})
	}
	plDelegate := list.NewDefaultDelegate()
	plDelegate.SetHeight(1)
	pl := list.NewModel(plItems, plDelegate, 50, 10)
	pl.SetShowStatusBar(false)
	pl.SetShowHelp(false)
	pl.DisableQuitKeybindings()

	ag := agent.New(agent.DefaultConfig())

	// Load skin name from $HERMES_HOME/config.yaml (display.skin: <name>)
	skinName := skinpkg.DefaultName()
	if home := os.Getenv("HERMES_HOME"); home != "" {
		cfgPath := filepath.Join(home, "config.yaml")
		if data, err := os.ReadFile(cfgPath); err == nil {
			if name := skinNameFromConfig(string(data)); name != "" {
				skinName = name
			}
		}
	}
	loadedSkin, err := skinpkg.Load(skinName)
	if err != nil {
		loadedSkin, _ = skinpkg.Load(skinpkg.DefaultName())
	}

	m := &Model{
		transcriptList: l,
		input:          ti,
		agent:          ag,
		spin:           sp,
		paletteInput:   pi,
		paletteList:    pl,
		skin:           loadedSkin,
		pendingItem:    -1,
	}
	m.applySkin(loadedSkin)
	return m}

// applySkin updates spinner style, colour and tool prefix according to the active skin.
func (m *Model) applySkin(s *skinpkg.Skin) {
	if s == nil {
		return
	}
	// Update spinner faces if the skin defines them.
	if len(s.Spinner.ThinkingFaces) > 0 {
		sp := spinner.New()
		sp.Spinner = spinner.Spinner{Frames: s.Spinner.ThinkingFaces, FPS: 30}
		if s.Spinner.Style != "" {
			sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(s.Spinner.Style))
		}
		m.spin = sp
	}
	// Store the skin for later rendering (e.g., tool prefix).
	m.skin = s
}

// Init returns the initial Bubble Tea command.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.spin.Tick)
}

// renderLine markdown-renders one transcript line.
func (m *Model) renderLine(line string) string {
	rendered, err := glamour.Render(line, "dark")
	if err != nil {
		rendered = line
	}
	// Apply response border color from skin if defined.
	if m.skin != nil && m.skin.Colors.ResponseBorder != "" {
		style := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(m.skin.Colors.ResponseBorder))
		rendered = style.Render(rendered)
	}
	return rendered
}

// addLine appends a markdown-rendered line to the transcript list.
func (m *Model) addLine(line string) {
	m.transcriptList.InsertItem(len(m.transcriptList.Items()), transcriptItem{content: m.renderLine(line)})
}

// appendStreamText folds one streamed fragment into the pending
// assistant item, creating that item on the first fragment. The
// agent emits EventText per token chunk and then repeats the whole
// text as EventOutcome, so rendering each fragment as its own line
// (the previous behavior) showed every chunk on its own line plus
// the full answer again at the end.
func (m *Model) appendStreamText(text string) {
	if text == "" {
		return
	}
	if m.pendingItem < 0 || m.pendingItem >= len(m.transcriptList.Items()) {
		// No live pending item (first fragment, or the transcript
		// was cleared mid-stream): start from this fragment only.
		m.pendingText = ""
		m.pendingItem = -1
	}
	m.pendingText += text
	line := "**Assistant:** " + m.pendingText
	if m.pendingItem < 0 {
		m.addLine(line)
		m.pendingItem = len(m.transcriptList.Items()) - 1
		return
	}
	m.transcriptList.SetItem(m.pendingItem, transcriptItem{content: m.renderLine(line)})
}

// finishStreamText settles the pending assistant item with the final
// outcome text and clears the pending state, so the next streamed
// segment (for example after a tool call) starts a fresh item.
func (m *Model) finishStreamText(outcome string) {
	if m.pendingItem >= 0 && m.pendingItem < len(m.transcriptList.Items()) {
		if outcome != "" {
			m.transcriptList.SetItem(m.pendingItem, transcriptItem{content: m.renderLine("**Assistant:** " + outcome)})
		}
	} else if outcome != "" {
		m.addLine("**Assistant:** " + outcome)
	}
	m.pendingText = ""
	m.pendingItem = -1
}

// resetStreamText drops the pending state without touching the
// transcript; the accumulated item, if any, stays as its own line.
func (m *Model) resetStreamText() {
	m.pendingText = ""
	m.pendingItem = -1
}

// updateThinkingLine returns the spinner + "thinking…" line, or empty when idle.
func (m *Model) updateThinkingLine() string {
	if !m.thinking {
		return ""
	}
	label := "*Assistant: thinking…*"
	if m.activeToolName != "" {
		label = fmt.Sprintf("*Running tool:* %s", m.activeToolName)
	}
	prefix := ""
	if m.skin != nil && m.skin.ToolPrefix != "" {
		prefix = m.skin.ToolPrefix + " "
	}
	return fmt.Sprintf("%s%s  %s ", m.spin.View(), prefix, label)
}

// Update handles incoming Bubble Tea messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width <= 0 || msg.Height <= 0 {
			return m, nil
		}
		// View renders the transcript, an optional thinking line, the
		// "> prompt" line, and the quit footer below it.
		transcriptHeight := msg.Height - 5
		if transcriptHeight < 1 {
			transcriptHeight = 1
		}
		m.transcriptList.SetSize(msg.Width, transcriptHeight)
		paletteHeight := msg.Height / 3
		if paletteHeight < 1 {
			paletteHeight = 1
		}
		if paletteHeight > 10 {
			paletteHeight = 10
		}
		m.paletteList.SetSize(msg.Width, paletteHeight)
		inputWidth := msg.Width - 2
		if inputWidth < 1 {
			inputWidth = 1
		}
		m.input.Width = inputWidth
		m.paletteInput.Width = inputWidth
		return m, nil

	case tea.KeyMsg:
		if m.showPalette {
			// Palette mode – handle keys for palette navigation / filtering.
			switch msg.String() {
			case "esc":
				// Hide palette and return to normal mode.
				m.showPalette = false
				return m, nil
			case "enter":
				// Execute the selected command.
				if sel, ok := m.paletteList.SelectedItem().(commandItem); ok {
					cmdDef := sel.cmd
					args := paletteArgs(m.paletteInput.Value(), cmdDef)
					// Run the command's handler and capture output.
					output := cmdDef.Handler(args)
					// Special handling for built‑in commands that affect UI.
					if cmdDef.Name == "quit" || cmdDef.Name == "exit" || cmdDef.Name == "q" {
						m.quit = true
						return m, tea.Quit
					}
					if cmdDef.Name == "clear" {
					m.resetStreamText()
						// Clear transcript in place: replacing the list model would
						// reset its size to 0x0 and lose the delegate and display
						// settings, so the transcript stayed blank until the next
						// terminal resize.
						m.transcriptList.SetItems([]list.Item{})
						m.addLine(output)
						m.showPalette = false
						return m, nil
					}
if cmdDef.Name == "new" {
			m.resetStreamText()
				// Reset everything in place, for the same reason as /clear
				// above: keep the sized list model and only drop its items.
				m.transcriptList.SetItems([]list.Item{})
				m.addLine(output)
				m.showPalette = false
				return m, nil
			}
			if cmdDef.Name == "skin" {
				if args == "" {
					m.addLine("**Error:** usage: /skin <name>")
					m.showPalette = false
					return m, nil
				}
				newSkin, err := skinpkg.Load(args)
				if err != nil {
					m.addLine(fmt.Sprintf("**Error:** unknown skin \"%s\"", args))
					m.showPalette = false
					return m, nil
				}
				// Persist choice to config.yaml in the nested
				// display.skin form the Python loader reads.
				if home := os.Getenv("HERMES_HOME"); home != "" {
					cfgPath := filepath.Join(home, "config.yaml")
					data, _ := os.ReadFile(cfgPath)
					if err := os.WriteFile(cfgPath, []byte(updateSkinConfig(string(data), args)), 0644); err != nil {
						m.addLine(fmt.Sprintf("**Error:** could not save skin \"%s\": %v", args, err))
						m.showPalette = false
						return m, nil
					}
				}
				// Apply the skin now.
				m.applySkin(newSkin)
				m.addLine(fmt.Sprintf("**Skin changed to** `%s`", args))
				m.showPalette = false
				return m, nil
			}
			// Default: treat output as a normal assistant message.
			m.addLine(output)
			m.showPalette = false
			return m, nil
				}
				return m, nil
			case "up", "down", "ctrl+k", "ctrl+j":
				// Forward navigation keys to the list.
				var cmd tea.Cmd
				m.paletteList, cmd = m.paletteList.Update(msg)
				return m, cmd
			default:
				// Update the palette input (filter) and refresh the list.
				var cmd tea.Cmd
				m.paletteInput, cmd = m.paletteInput.Update(msg)
				// Filter commands based on the current input value.
				filtered := FilterCommands(m.paletteInput.Value())
				items := []list.Item{}
				for _, c := range filtered {
					items = append(items, commandItem{cmd: c})
				}
				m.paletteList.SetItems(items)
				return m, cmd
			}
		}

		switch msg.String() {
		case "ctrl+c":
			m.quit = true
			return m, tea.Quit

		case "enter":
			if m.thinking {
				return m, nil
			}
			user := strings.TrimSpace(m.input.Value())
			if user == "" {
				return m, nil
			}
			m.addLine(fmt.Sprintf("**You:** %s", user))
			m.input.SetValue("")
			m.thinking = true
			m.activeToolName = ""
			// Start spinner ticks AND run the agent streaming call.
			return m, tea.Batch(m.spin.Tick, m.callAgent(user))

		case "/":
			if strings.TrimSpace(m.input.Value()) != "" {
				// A slash inside a prompt (e.g. "a/b", a path, "and/or")
				// is prompt text, not a command opener. Only an empty
				// prompt treats "/" as opening the palette.
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				m.transcriptList, _ = m.transcriptList.Update(msg)
				return m, cmd
			}
			// Open slash command palette.
			m.showPalette = true
			// Reset palette input.
			m.paletteInput.SetValue("")
			// Show all commands initially.
			items := []list.Item{}
			for _, c := range CommandRegistry {
				items = append(items, commandItem{cmd: c})
			}
			m.paletteList.SetItems(items)
			return m, nil

		default:
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			m.transcriptList, _ = m.transcriptList.Update(msg)
			return m, cmd
		}

	case streamMsg:
		 ev := msg.ev
		 switch ev.Type {
		 case agent.EventText:
		 	 m.appendStreamText(ev.Text)
		 case agent.EventToolStart:
		 	 // Text streamed before a tool call is its own segment;
		 	 // text after the tool must start a fresh item.
		 	 m.resetStreamText()
		 	 m.activeToolName = ev.ToolName
		 	 m.addLine(fmt.Sprintf("*Tool start:* `%s`", ev.ToolName))
		 case agent.EventToolDone:
		 	 m.resetStreamText()
		 	 if ev.ToolError != nil {
		 		 m.addLine(fmt.Sprintf("**Tool %s error:** %v", ev.ToolName, ev.ToolError))
		 	 } else {
		 		 m.addLine(fmt.Sprintf("**Tool %s result:** %s", ev.ToolName, ev.ToolResult))
		 	 }
		 	 m.activeToolName = ""
		 case agent.EventOutcome:
		 	 m.finishStreamText(ev.Outcome)
		 case agent.EventDone:
		 	 m.resetStreamText()
		 	 m.thinking = false
		 	 m.activeToolName = ""
		 case agent.EventError:
		 	 m.resetStreamText()
		 	 m.thinking = false
		 	 m.activeToolName = ""
		 	 m.addLine(fmt.Sprintf("**Error:** %v", ev.Error))
		 }
		 return m, nil

	case nilMsg:
		return m, nil

	case spinner.TickMsg:
		if m.thinking {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return m, cmd
		}
		return m, nil
	}

	// Fallback – let the input field process any other messages.
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// callAgent kicks off a streaming conversation in a background goroutine
// and forwards every StreamEvent into the Bubble Tea loop via program.Send.
func (m *Model) callAgent(user string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		ch := m.agent.HandleMessageStream(ctx, "tui", "user", user)
		go func() {
			for ev := range ch {
				if m.program != nil {
					m.program.Send(streamMsg{ev: ev})
				}
			}
		}()
		return nilMsg{}
	}
}

// View renders the current UI.
func (m *Model) View() string {
	if m.quit {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(m.transcriptList.View())
	sb.WriteRune('\n')
	if m.showPalette {
		// The palette state, filter input, and command list were
		// updated in Update but never rendered, so pressing "/" on
		// an empty prompt appeared to do nothing and the user could
		// not see which command Enter would run.
		sb.WriteString("/ ")
		sb.WriteString(m.paletteInput.View())
		sb.WriteString("\n")
		sb.WriteString(m.paletteList.View())
		sb.WriteString("\nPress Esc to close, Enter to run the selected command.")
		return sb.String()
	}
	if thinkingLine := m.updateThinkingLine(); thinkingLine != "" {
		sb.WriteString(thinkingLine + "\n")
	}
	sb.WriteString("> ")
	sb.WriteString(m.input.View())
	sb.WriteString("\n\nPress Ctrl‑C to quit (or type /quit).")
	return sb.String()
}
