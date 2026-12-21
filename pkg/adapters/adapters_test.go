package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverMCPConfigsSmall(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"name":"s","command":"echo"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfgs, err := DiscoverMCPConfigs(dir)
	if err != nil || len(cfgs) != 1 || cfgs[0].Name != "s" {
		t.Fatalf("cfgs=%v err=%v", cfgs, err)
	}
}

func TestDiscoverMCPConfigsRespectsExplicitEnabled(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{"omitted defaults enabled", `{"name":"s","command":"echo"}`, true},
		{"explicit true", `{"name":"s","command":"echo","enabled":true}`, true},
		{"explicit false stays disabled", `{"name":"s","command":"echo","enabled":false}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(tc.json), 0644); err != nil {
				t.Fatal(err)
			}
			cfgs, err := DiscoverMCPConfigs(dir)
			if err != nil || len(cfgs) != 1 {
				t.Fatalf("cfgs=%v err=%v", cfgs, err)
			}
			if cfgs[0].Enabled != tc.want {
				t.Fatalf("Enabled = %v, want %v (json %s)", cfgs[0].Enabled, tc.want, tc.json)
			}
		})
	}
}

func TestMCPAdapterStatusReportsConfigPresence(t *testing.T) {
	dir := t.TempDir()
	a := NewMCPAdapter(dir)
	if got := a.Status()["hasConfig"]; got != false {
		t.Fatalf("hasConfig without file = %v, want false", got)
	}
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"name":"s"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if got := a.Status()["hasConfig"]; got != true {
		t.Fatalf("hasConfig with file = %v, want true", got)
	}
	// A directory named .mcp.json is not a config file.
	dir2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir2, ".mcp.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := NewMCPAdapter(dir2).Status()["hasConfig"]; got != false {
		t.Fatalf("hasConfig with directory = %v, want false", got)
	}
}

func TestMCPAdapterStatusDoesNotLeakConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, ".mcp.json")
	if err := os.WriteFile(cfg, []byte(`{"name":"s"}`), 0644); err != nil {
		t.Fatal(err)
	}
	a := NewMCPAdapter(dir)
	for i := 0; i < 50; i++ {
		if got := a.Status()["hasConfig"]; got != true {
			t.Fatalf("Status %d hasConfig = %v, want true", i, got)
		}
	}
	// A leaked open handle prevents removal on Windows and wastes a
	// descriptor elsewhere; removal must succeed after many calls.
	if err := os.Remove(cfg); err != nil {
		t.Fatalf("config file not removable after Status calls (leaked handle?): %v", err)
	}
	if got := a.Status()["hasConfig"]; got != false {
		t.Fatalf("hasConfig after removal = %v, want false", got)
	}
}

func TestSelectProviderHonorsQualityPreference(t *testing.T) {
	route, err := SelectProvider(ProviderRouteRequest{TaskType: "coding", CostPreference: "quality"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Cost != "quality" || route.Provider != "anthropic" {
		t.Fatalf("quality coding route = %+v, want anthropic quality route", route)
	}
}

func TestSelectProviderHonorsBudgetAndFallbacks(t *testing.T) {
	route, err := SelectProvider(ProviderRouteRequest{TaskType: "analysis", CostPreference: " Budget "})
	if err != nil {
		t.Fatal(err)
	}
	if route.Cost != "budget" || route.Provider != "google" {
		t.Fatalf("budget analysis route = %+v, want google budget route", route)
	}
	// No quality route exists for chat, so it falls back to the first route.
	route, err = SelectProvider(ProviderRouteRequest{TaskType: "chat", CostPreference: "quality"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Provider != "openai" {
		t.Fatalf("quality chat fallback = %+v, want first (openai) route", route)
	}
	// No preference keeps the previous first-route behavior.
	route, err = SelectProvider(ProviderRouteRequest{TaskType: "coding"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Provider != "openai" || route.Cost != "budget" {
		t.Fatalf("default coding route = %+v, want first (openai budget) route", route)
	}
}

func TestSelectProviderNormalizesTaskTypeCaseAndSpace(t *testing.T) {
	route, err := SelectProvider(ProviderRouteRequest{TaskType: " Analysis ", CostPreference: "budget"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Provider != "google" || route.Cost != "budget" {
		t.Fatalf("spaced analysis route = %+v, want google budget analysis route", route)
	}
	route, err = SelectProvider(ProviderRouteRequest{TaskType: "CHAT"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Provider != "openai" {
		t.Fatalf("uppercase chat route = %+v, want first (openai) chat route", route)
	}
	route, err = SelectProvider(ProviderRouteRequest{TaskType: " CODING ", CostPreference: "quality"})
	if err != nil {
		t.Fatal(err)
	}
	if route.Provider != "anthropic" || route.Cost != "quality" {
		t.Fatalf("spaced coding quality route = %+v, want anthropic quality route", route)
	}
}

func TestFormatProviderInfoSortedAndStable(t *testing.T) {
	first := FormatProviderInfo()
	for i := 0; i < 20; i++ {
		if got := FormatProviderInfo(); got != first {
			t.Fatalf("FormatProviderInfo call %d differs:\n%s\nwant:\n%s", i, got, first)
		}
	}
	lines := strings.Split(strings.TrimRight(first, "\n"), "\n")
	if len(lines) != 10 {
		t.Fatalf("FormatProviderInfo lines = %d, want 10 (2 header + 8 routes):\n%s", len(lines), first)
	}
	wantTasks := []string{"analysis", "analysis", "analysis", "chat", "chat", "coding", "coding", "coding"}
	for i, want := range wantTasks {
		fields := strings.Fields(lines[2+i])
		if got := fields[len(fields)-1]; got != want {
			t.Fatalf("row %d task = %q, want %q:\n%s", i, got, want, first)
		}
	}
}

func TestDiscoverMCPConfigsSkipsOversized(t *testing.T) {
	dir := t.TempDir()
	big := `{"name":"` + strings.Repeat("a", MaxMCPConfigBytes) + `"}`
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(big), 0644); err != nil {
		t.Fatal(err)
	}
	cfgs, err := DiscoverMCPConfigs(dir)
	if err != nil || len(cfgs) != 0 {
		t.Fatalf("oversized config should be skipped, cfgs=%v err=%v", cfgs, err)
	}
}
