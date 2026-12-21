package agent

import "testing"

func TestApplyDiffBlock(t *testing.T) {
	content := `func main() {
	fmt.Println("Hello")
}`

	searchBlock := `	fmt.Println("Hello")`
	replaceBlock := `	fmt.Println("World")`

	expected := `func main() {
	fmt.Println("World")
}`

	result, err := ApplyDiffBlock(content, searchBlock, replaceBlock)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result != expected {
		t.Fatalf("expected:\n%s\ngot:\n%s", expected, result)
	}
}

func TestApplyDiffBlockRejectsEmptySearch(t *testing.T) {
	content := "func main() {}\n"
	for _, search := range []string{"", "   ", "\n\t \r\n"} {
		result, err := ApplyDiffBlock(content, search, "replacement")
		if err == nil {
			t.Fatalf("search %q: expected error, got result %q", search, result)
		}
		if result != "" {
			t.Fatalf("search %q: expected empty result, got %q", search, result)
		}
	}
}

func TestApplyDiffBlockNotFound(t *testing.T) {
	content := `func main() {
	fmt.Println("Hello")
}`

	searchBlock := `	fmt.Println("Goodbye")`
	replaceBlock := `	fmt.Println("World")`

	_, err := ApplyDiffBlock(content, searchBlock, replaceBlock)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestApplyDiffBlockFuzzy(t *testing.T) {
	content := `func main() {
    // This is a test
	fmt.Println("Hello")
}`

	// Search block with slightly different indentation/whitespace
	searchBlock := `
func main() {
 // This is a test
 fmt.Println("Hello")
}
`
	replaceBlock := `func main() {
	fmt.Println("World")
}`

	_, err := ApplyDiffBlock(content, searchBlock, replaceBlock)
	// Currently we expect it to find the fuzzy match but error on replacement
	if err == nil || err.Error() != "search block found via fuzzy match, but fuzzy replacement is not yet implemented" {
		t.Fatalf("expected fuzzy match error, got %v", err)
	}
}
