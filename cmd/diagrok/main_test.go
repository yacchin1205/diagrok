package main

import (
	"context"
	"errors"
	"testing"

	"diagrok/internal/detector/yoloe"
	"diagrok/internal/interpretation"
	"diagrok/internal/interpreter"
)

func TestParseArgsAcceptsImageBeforePrompt(t *testing.T) {
	options, err := parseArgs([]string{"board.jpg", "--prompt", "@prompt.md", yoloe.VisualNodesOption, "@visual-nodes.txt", yoloe.ConfidenceOption, "0.05", "-o", "out.json"})
	if err != nil {
		t.Fatal(err)
	}
	if options.image != "board.jpg" {
		t.Fatalf("image = %q", options.image)
	}
	if options.prompt != "@prompt.md" {
		t.Fatalf("prompt = %q", options.prompt)
	}
	if options.visualNodes != "@visual-nodes.txt" {
		t.Fatalf("visualNodes = %q", options.visualNodes)
	}
	if options.yoloeConfidence != "0.05" {
		t.Fatalf("yoloeConfidence = %q", options.yoloeConfidence)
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

func TestParseArgsRejectsMultipleVisualNodes(t *testing.T) {
	_, err := parseArgs([]string{"board.jpg", "--prompt", "a", yoloe.VisualNodesOption, "a", yoloe.VisualNodesOption, "b"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseArgsRejectsMultipleYOLOEConfidences(t *testing.T) {
	_, err := parseArgs([]string{"board.jpg", "--prompt", "a", yoloe.ConfidenceOption, "0.1", yoloe.ConfidenceOption, "0.2"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestVisualNodeTermsUsesConfigDefault(t *testing.T) {
	terms, err := visualNodeTerms(yoloe.Config{VisualNodes: []string{"person icon"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 1 || terms[0] != "person icon" {
		t.Fatalf("terms = %#v, want config default", terms)
	}
}

func TestYOLOEConfidenceUsesConfigDefault(t *testing.T) {
	confidence, err := yoloeConfidence(yoloe.Config{Confidence: 0.07}, "")
	if err != nil {
		t.Fatal(err)
	}
	if confidence != 0.07 {
		t.Fatalf("confidence = %v, want 0.07", confidence)
	}
}

func TestInterpretWithValidationRetriesWithFeedback(t *testing.T) {
	fake := &fakeInterpreter{
		results: []interpretation.Interpretation{
			{
				Nodes:     []interpretation.Node{{ID: "node_1", Label: "Node 1"}},
				Structure: []interpretation.Structure{{Parent: "diagram", Children: []string{"node_1"}}},
				Flow:      []interpretation.Flow{},
				Notes:     []string{},
			},
			{
				Nodes:     []interpretation.Node{{ID: "node_1", Label: "Node 1"}},
				Structure: []interpretation.Structure{},
				Flow:      []interpretation.Flow{},
				Notes:     []string{},
			},
		},
	}

	_, err := interpretWithValidation(context.Background(), fake, interpreter.Input{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.inputs) != 2 {
		t.Fatalf("len(inputs) = %d, want 2", len(fake.inputs))
	}
	if len(fake.inputs[1].Feedback) != 1 {
		t.Fatalf("len(feedback) = %d, want 1", len(fake.inputs[1].Feedback))
	}
}

type fakeInterpreter struct {
	inputs  []interpreter.Input
	results []interpretation.Interpretation
}

func (f *fakeInterpreter) Interpret(ctx context.Context, input interpreter.Input) (interpretation.Interpretation, error) {
	f.inputs = append(f.inputs, input)
	if len(f.results) == 0 {
		return interpretation.Interpretation{}, errors.New("unexpected call")
	}
	result := f.results[0]
	f.results = f.results[1:]
	return result, nil
}
