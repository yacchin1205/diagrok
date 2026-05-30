package yoloe

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectParsesNodesFromScript(t *testing.T) {
	dir := t.TempDir()
	imagePath := filepath.Join(dir, "diagram.png")
	writeTestImage(t, imagePath)

	scriptPath := filepath.Join(dir, "detect.sh")
	script := `#!/bin/sh
printf '%s' '[{"id":"yoloe_001","label":"","semantics":{"kind":"robot_icon"},"appearance":{"bounds":{"x":0.1,"y":0.2,"w":0.3,"h":0.4},"shape":"robot_icon","confidence":0.9}}]'
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	detector := newDetector(Config{
		Python: "/bin/sh",
		Model:  "unused.pt",
	}, scriptPath, []string{"robot icon"}, DefaultConfidence)

	nodes, err := detector.Detect(context.Background(), imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("len(nodes) = %d, want 1", len(nodes))
	}
	if nodes[0].ID != "yoloe_001" {
		t.Fatalf("node id = %q, want yoloe_001", nodes[0].ID)
	}
	if nodes[0].Semantics["kind"] != "robot_icon" {
		t.Fatalf("node kind = %v, want robot_icon", nodes[0].Semantics["kind"])
	}
	if nodes[0].Appearance["confidence"] != 0.9 {
		t.Fatalf("node confidence = %v, want 0.9", nodes[0].Appearance["confidence"])
	}
}

func TestConfigValidate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Model = ""

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestConfigValidateRejectsInvalidConfidence(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Confidence = 0

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestParseTerms(t *testing.T) {
	terms, err := ParseTerms("person icon, robot icon\nAI robot icon")
	if err != nil {
		t.Fatal(err)
	}

	if len(terms) != 3 {
		t.Fatalf("len(terms) = %d, want 3", len(terms))
	}
	if terms[2] != "AI robot icon" {
		t.Fatalf("terms[2] = %q, want AI robot icon", terms[2])
	}
}

func TestParseTermsRejectsEmptyText(t *testing.T) {
	_, err := ParseTerms(" , \n")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseConfidenceRejectsOutOfRange(t *testing.T) {
	_, err := ParseConfidence("1.5")
	if err == nil {
		t.Fatal("expected error")
	}
}

func writeTestImage(t *testing.T, path string) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(1, 1, color.White)

	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
}
