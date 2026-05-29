package main

import "testing"

func TestParseArgsAcceptsImageBeforePrompt(t *testing.T) {
	options, err := parseArgs([]string{"board.jpg", "--prompt", "@prompt.md", "-o", "out.json"})
	if err != nil {
		t.Fatal(err)
	}
	if options.image != "board.jpg" {
		t.Fatalf("image = %q", options.image)
	}
	if options.prompt != "@prompt.md" {
		t.Fatalf("prompt = %q", options.prompt)
	}
	if options.output != "out.json" {
		t.Fatalf("output = %q", options.output)
	}
}

func TestParseArgsRejectsMultiplePrompts(t *testing.T) {
	_, err := parseArgs([]string{"board.jpg", "--prompt", "a", "--prompt", "b"})
	if err == nil {
		t.Fatal("expected error")
	}
}
