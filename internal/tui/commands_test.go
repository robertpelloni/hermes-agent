package tui

import "testing"

func TestFindCommandReturnsCopy(t *testing.T) {
	found := FindCommand("help")
	if found == nil {
		t.Fatal("FindCommand(help) returned nil")
	}
	found.Name = "mutated"
	if len(found.Aliases) == 0 {
		t.Fatal("help command should have aliases")
	}
	found.Aliases[0] = "mutated-alias"

	again := FindCommand("/HELP")
	if again == nil {
		t.Fatal("FindCommand(/HELP) returned nil after mutation")
	}
	if again.Name != "help" {
		t.Fatalf("registry name rewritten: got %q, want %q", again.Name, "help")
	}
	if again.Aliases[0] != "?" {
		t.Fatalf("registry alias rewritten: got %q, want %q", again.Aliases[0], "?")
	}
	byAlias := FindCommand("?")
	if byAlias == nil || byAlias.Name != "help" {
		t.Fatalf("FindCommand(?) = %v, want help command", byAlias)
	}
}

func TestFindCommandMissingReturnsNil(t *testing.T) {
	if got := FindCommand("no-such-command"); got != nil {
		t.Fatalf("FindCommand(no-such-command) = %v, want nil", got)
	}
}

func TestFilterCommandsEmptyReturnsCopies(t *testing.T) {
	results := FilterCommands("")
	if len(results) != len(CommandRegistry) {
		t.Fatalf("FilterCommands(\"\") returned %d commands, want %d", len(results), len(CommandRegistry))
	}
	for i := range results {
		if results[i].Name == "help" {
			results[i].Name = "mutated"
			if len(results[i].Aliases) > 0 {
				results[i].Aliases[0] = "mutated-alias"
			}
		}
	}
	again := FindCommand("help")
	if again == nil || again.Name != "help" {
		t.Fatalf("registry rewritten via FilterCommands result: %v", again)
	}
	if len(again.Aliases) == 0 || again.Aliases[0] != "?" {
		t.Fatalf("registry alias rewritten via FilterCommands result: %v", again.Aliases)
	}
}

func TestFilterCommandsMatchesAliases(t *testing.T) {
	for query, want := range map[string]string{"exit": "quit", "cls": "clear", "?": "help", "EXIT": "quit"} {
		results := FilterCommands(query)
		if len(results) != 1 || results[0].Name != want {
			t.Fatalf("FilterCommands(%q) = %v, want one %s command", query, results, want)
		}
	}
}

func TestFilterCommandsWithArgsMatchesCommand(t *testing.T) {
	// "skin mono" is a command plus its argument, not a filter phrase.
	results := FilterCommands("skin mono")
	if len(results) != 1 || results[0].Name != "skin" {
		t.Fatalf("FilterCommands(skin mono) = %v, want one skin command", results)
	}
	if got := paletteArgs("skin mono", results[0]); got != "mono" {
		t.Fatalf("paletteArgs(skin mono) = %q, want mono", got)
	}
	if got := paletteArgs("skin", results[0]); got != "" {
		t.Fatalf("paletteArgs(skin) = %q, want empty", got)
	}
}

func TestFilterCommandsFilteredReturnsCopies(t *testing.T) {
	results := FilterCommands("clear")
	if len(results) != 1 || results[0].Name != "clear" {
		t.Fatalf("FilterCommands(clear) = %v, want one clear command", results)
	}
	results[0].Name = "mutated"
	if len(results[0].Aliases) > 0 {
		results[0].Aliases[0] = "mutated-alias"
	}
	again := FindCommand("clear")
	if again == nil || again.Name != "clear" {
		t.Fatalf("registry rewritten via filtered result: %v", again)
	}
	if len(again.Aliases) == 0 || again.Aliases[0] != "cls" {
		t.Fatalf("registry alias rewritten via filtered result: %v", again.Aliases)
	}
	// A fetched handle re-registered under its own name stays isolated:
	// mutating the copy must not affect a later alias lookup.
	if byAlias := FindCommand("cls"); byAlias == nil || byAlias.Name != "clear" {
		t.Fatalf("FindCommand(cls) = %v, want clear command", byAlias)
	}
}
