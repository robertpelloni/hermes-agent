package modelregistry

import "testing"

func TestRegisterProviderCopiesCallerEnvVars(t *testing.T) {
	r := NewModelRegistry()
	in := ProviderInfo{Name: "custom", EnvVars: []string{"CUSTOM_KEY"}, Label: "Custom"}
	r.RegisterProvider(in)
	in.EnvVars[0] = "MUTATED_KEY"
	in.Label = "Mutated"

	got, ok := r.GetProviderInfo("custom")
	if !ok {
		t.Fatal("GetProviderInfo(custom) not found")
	}
	if len(got.EnvVars) != 1 || got.EnvVars[0] != "CUSTOM_KEY" || got.Label != "Custom" {
		t.Fatalf("stored provider = %+v, want caller mutation ignored", got)
	}
}

func TestGetProviderInfoReturnsCopy(t *testing.T) {
	r := NewModelRegistry()
	got, ok := r.GetProviderInfo("openai")
	if !ok {
		t.Fatal("GetProviderInfo(openai) not found")
	}
	got.EnvVars[0] = "MUTATED_KEY"

	again, _ := r.GetProviderInfo("openai")
	if again.EnvVars[0] != "OPENAI_API_KEY" {
		t.Fatalf("stored EnvVars[0] = %q, want OPENAI_API_KEY", again.EnvVars[0])
	}
}

func TestGetAllProvidersReturnsCopies(t *testing.T) {
	r := NewModelRegistry()
	for _, p := range r.GetAllProviders() {
		if p.Name == "openai" && len(p.EnvVars) > 0 {
			p.EnvVars[0] = "MUTATED_KEY"
		}
	}
	got, _ := r.GetProviderInfo("openai")
	if got.EnvVars[0] != "OPENAI_API_KEY" {
		t.Fatalf("stored EnvVars[0] = %q, want OPENAI_API_KEY", got.EnvVars[0])
	}
}

func TestReusedHandleReRegisteredStaysIsolated(t *testing.T) {
	r := NewModelRegistry()
	handle, ok := r.GetProviderInfo("anthropic")
	if !ok {
		t.Fatal("GetProviderInfo(anthropic) not found")
	}
	handle.EnvVars = []string{"REPLACED_KEY"}
	r.RegisterProvider(handle)
	handle.EnvVars[0] = "MUTATED_AFTER_REREGISTER"

	got, _ := r.GetProviderInfo("anthropic")
	if len(got.EnvVars) != 1 || got.EnvVars[0] != "REPLACED_KEY" {
		t.Fatalf("stored EnvVars = %v, want [REPLACED_KEY]", got.EnvVars)
	}
}

func TestProviderNameNormalization(t *testing.T) {
	r := NewModelRegistry()
	r.RegisterProvider(ProviderInfo{Name: "  CustomAI ", EnvVars: []string{"CUSTOMAI_KEY"}, Label: "CustomAI"})
	for _, name := range []string{"customai", "CustomAI", " CUSTOMAI "} {
		got, ok := r.GetProviderInfo(name)
		if !ok {
			t.Fatalf("GetProviderInfo(%q) not found", name)
		}
		if got.Name != "customai" {
			t.Fatalf("stored name = %q, want normalized %q", got.Name, "customai")
		}
	}
	if _, ok := r.GetProviderInfo("openai"); !ok {
		t.Fatal("default provider openai not found")
	}
	if _, ok := r.GetProviderInfo(" OpenAI "); !ok {
		t.Fatal("GetProviderInfo with case/space should find openai")
	}
	if len(r.GetModelsForProvider(" OpenAI ")) == 0 {
		t.Fatal("GetModelsForProvider with case/space should find OpenAI models")
	}
	prov, err := r.ResolveProvider("OpenRouter/openai/gpt-4o-mini")
	if err != nil || prov != "openrouter" {
		t.Fatalf("ResolveProvider(OpenRouter/...) = (%q, %v), want (openrouter, nil)", prov, err)
	}
}

func TestRegisterProviderBlankNameIgnored(t *testing.T) {
	r := NewModelRegistry()
	before := len(r.GetAllProviders())
	r.RegisterProvider(ProviderInfo{Name: "   ", EnvVars: []string{"BLANK_KEY"}})
	if len(r.GetAllProviders()) != before {
		t.Fatal("blank provider name must not be registered")
	}
	if _, ok := r.GetProviderInfo(""); ok {
		t.Fatal("GetProviderInfo(empty) = ok, want not found")
	}
	if _, ok := r.GetProviderInfo("   "); ok {
		t.Fatal("GetProviderInfo(blank) = ok, want not found")
	}
}

func TestSearchModelsEmptyAndBlankReturnNothing(t *testing.T) {
	r := NewModelRegistry()
	for _, pattern := range []string{"", "   ", "\t\n"} {
		if got := r.SearchModels(pattern); len(got) != 0 {
			t.Fatalf("SearchModels(%q) = %d models, want 0", pattern, len(got))
		}
	}
}

func TestSearchModelsTrimsAndMatchesCaseInsensitively(t *testing.T) {
	r := NewModelRegistry()
	got := r.SearchModels("  GPT-4O ")
	if len(got) == 0 {
		t.Fatal("SearchModels with padded uppercase pattern found nothing, want GPT-4o models")
	}
	for _, m := range got {
		if m.ID != "gpt-4o" && m.ID != "gpt-4o-mini" && m.ID != "openai/gpt-4o-mini" {
			t.Fatalf("SearchModels returned unexpected model %q", m.ID)
		}
	}
	if got := r.SearchModels("no-such-model-xyz"); len(got) != 0 {
		t.Fatalf("SearchModels(no match) = %d models, want 0", len(got))
	}
}

func TestGetProviderInfoMissing(t *testing.T) {
	r := NewModelRegistry()
	if _, ok := r.GetProviderInfo("nope"); ok {
		t.Fatal("GetProviderInfo(nope) = ok, want not found")
	}
}
