package skill

import "testing"

func TestRegisterRejectsNilAndEmptyName(t *testing.T) {
	r := NewRepository()
	if err := r.Register(nil); err == nil {
		t.Fatal("Register(nil) = nil error, want rejection")
	}
	if err := r.Register(&Skill{Description: "no name"}); err == nil {
		t.Fatal("Register(empty name) = nil error, want rejection")
	}
	if got := r.List(); len(got) != 0 {
		t.Fatalf("List = %d skills, want 0 after rejected registers", len(got))
	}
}

func TestRegisterCopiesCallerSkill(t *testing.T) {
	r := NewRepository()
	in := &Skill{Name: "greet", Description: "say hi", Code: "v1", UsageCount: 1}
	if err := r.Register(in); err != nil {
		t.Fatalf("Register: %v", err)
	}
	// Mutating the caller's handle after Register must not rewrite
	// the stored skill.
	in.Description = "mutated"
	in.Code = "v2"
	in.UsageCount = 99

	got, ok := r.Lookup("greet")
	if !ok {
		t.Fatal("Lookup(greet) not found")
	}
	if got.Description != "say hi" || got.Code != "v1" || got.UsageCount != 1 {
		t.Fatalf("stored skill = %+v, want caller mutation ignored", got)
	}
}

func TestLookupAndListReturnCopies(t *testing.T) {
	r := NewRepository()
	if err := r.Register(&Skill{Name: "beta", Description: "b"}); err != nil {
		t.Fatalf("Register beta: %v", err)
	}
	if err := r.Register(&Skill{Name: "alpha", Description: "a"}); err != nil {
		t.Fatalf("Register alpha: %v", err)
	}

	// A reused Lookup handle stored again under its own name, then
	// mutated, must not corrupt the stored copy.
	handle, ok := r.Lookup("alpha")
	if !ok {
		t.Fatal("Lookup(alpha) not found")
	}
	handle.Description = "changed via handle"
	if err := r.Register(handle); err != nil {
		t.Fatalf("re-Register handle: %v", err)
	}
	handle.Description = "mutated after re-register"
	got, _ := r.Lookup("alpha")
	if got.Description != "changed via handle" {
		t.Fatalf("stored alpha = %q, want %q", got.Description, "changed via handle")
	}

	list := r.List()
	if len(list) != 2 || list[0].Name != "alpha" || list[1].Name != "beta" {
		t.Fatalf("List order = %v, want [alpha beta]", list)
	}
	list[0].Description = "mutated via list"
	again, _ := r.Lookup("alpha")
	if again.Description != "changed via handle" {
		t.Fatalf("stored alpha after List mutation = %q, want unchanged", again.Description)
	}
}

func TestLookupMissing(t *testing.T) {
	r := NewRepository()
	if _, ok := r.Lookup("nope"); ok {
		t.Fatal("Lookup(nope) = ok, want not found")
	}
}

func TestRegisterRejectsBlankNameAndTrims(t *testing.T) {
	r := NewRepository()
	if err := r.Register(&Skill{Name: "   "}); err == nil {
		t.Fatal("Register(blank name) = nil error, want rejection")
	}
	if err := r.Register(&Skill{Name: "  greet  ", Description: "hi"}); err != nil {
		t.Fatalf("Register(padded name): %v", err)
	}
	got, ok := r.Lookup("greet")
	if !ok || got.Name != "greet" {
		t.Fatalf("Lookup(greet) = (%+v, %v), want trimmed stored name", got, ok)
	}
	if _, ok := r.Lookup("  greet  "); !ok {
		t.Fatal("Lookup(padded) must find the trimmed registration")
	}
	// A padded duplicate overwrites the same trimmed entry.
	if err := r.Register(&Skill{Name: " greet ", Description: "v2"}); err != nil {
		t.Fatalf("Register(padded duplicate): %v", err)
	}
	if got := r.List(); len(got) != 1 || got[0].Description != "v2" {
		t.Fatalf("List = %+v, want one trimmed greet at v2", got)
	}
}
