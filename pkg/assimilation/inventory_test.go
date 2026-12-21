package assimilation

import (
	"strings"
	"testing"
)

func TestFormatInventoryListsEveryItem(t *testing.T) {
	out := FormatInventory()
	for _, item := range Inventory() {
		if !strings.Contains(out, item.ID) {
			t.Errorf("FormatInventory missing %q (category %q)", item.ID, item.Category)
		}
	}
}

func TestFormatInventoryListsProviderRouterCategory(t *testing.T) {
	out := FormatInventory()
	if !strings.Contains(out, "Provider-Router (1 systems)") {
		t.Errorf("expected provider-router section in output:\n%s", out)
	}
	if !strings.Contains(out, "litellm") {
		t.Errorf("expected litellm in output:\n%s", out)
	}
}

func TestInventorySortedByID(t *testing.T) {
	items := Inventory()
	for i := 1; i < len(items); i++ {
		if items[i-1].ID >= items[i].ID {
			t.Fatalf("inventory not sorted: %q >= %q", items[i-1].ID, items[i].ID)
		}
	}
}
