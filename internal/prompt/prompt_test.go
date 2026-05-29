package prompt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadInlinePrompt(t *testing.T) {
	got, err := Read("Treat this as a flow diagram.")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Treat this as a flow diagram." {
		t.Fatalf("got %q", got)
	}
}

func TestReadPromptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompt.md")
	if err := os.WriteFile(path, []byte("Read arrows as flow."), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Read("@" + path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Read arrows as flow." {
		t.Fatalf("got %q", got)
	}
}
