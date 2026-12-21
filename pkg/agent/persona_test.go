package agent

import (
	"reflect"
	"testing"
)

func TestPersonaListSorted(t *testing.T) {
	pm := NewPersonaManager()
	want := []string{"default", "fun_mode", "security_architect"}
	if got := pm.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("List() = %v, want %v (sorted, not map order)", got, want)
	}
}

func TestPersonaListStableAcrossCalls(t *testing.T) {
	pm := NewPersonaManager()
	first := pm.List()
	for i := 0; i < 20; i++ {
		if got := pm.List(); !reflect.DeepEqual(got, first) {
			t.Fatalf("List() call %d = %v, want stable %v", i, got, first)
		}
	}
}
