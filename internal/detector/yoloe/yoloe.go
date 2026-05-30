package yoloe

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"diagrok/internal/interpretation"
)

const (
	VisualNodesOption = "--yoloe:visual-nodes"
	ConfidenceOption  = "--yoloe:confidence"
	DefaultConfidence = 0.03
)

//go:embed scripts/yoloe_detect.py
var embeddedScript []byte

type Config struct {
	Python      string   `yaml:"python"`
	Model       string   `yaml:"model"`
	VisualNodes []string `yaml:"visual_nodes"`
	Confidence  float64  `yaml:"confidence"`
}

type Detector struct {
	config     Config
	script     string
	terms      []string
	confidence float64
}

func DefaultConfig() Config {
	return Config{
		Python:      ".venv/bin/python",
		Model:       "yoloe-11s-seg.pt",
		VisualNodes: nil,
		Confidence:  DefaultConfidence,
	}
}

func (c Config) Validate() error {
	if c.Python == "" {
		return errors.New("config yoloe.python is required")
	}
	if c.Model == "" {
		return errors.New("config yoloe.model is required")
	}
	if c.Confidence <= 0 || c.Confidence > 1 {
		return errors.New("config yoloe.confidence must be greater than 0 and less than or equal to 1")
	}
	return nil
}

func New(config Config, terms []string, confidence float64) Detector {
	return newDetector(config, "", terms, confidence)
}

func newDetector(config Config, script string, terms []string, confidence float64) Detector {
	return Detector{
		config:     config,
		script:     script,
		terms:      terms,
		confidence: confidence,
	}
}

func (d Detector) Detect(ctx context.Context, imagePath string) ([]interpretation.Node, error) {
	if len(d.terms) == 0 {
		return nil, errors.New("yoloe detector requires at least one visual node term")
	}

	width, height, err := imageSize(imagePath)
	if err != nil {
		return nil, err
	}
	script, cleanup, err := d.scriptPath()
	if err != nil {
		return nil, err
	}
	defer cleanup()

	cmd := exec.CommandContext(
		ctx,
		d.config.Python,
		script,
		"--image", imagePath,
		"--model", d.config.Model,
		"--classes", strings.Join(d.terms, ","),
		"--confidence", strconv.FormatFloat(d.confidence, 'f', -1, 64),
		"--image-width", strconv.Itoa(width),
		"--image-height", strconv.Itoa(height),
	)
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var nodes []interpretation.Node
	decoder := json.NewDecoder(bytes.NewReader(output))
	if err := decoder.Decode(&nodes); err != nil {
		return nil, err
	}
	return nodes, nil
}

func (d Detector) scriptPath() (string, func(), error) {
	if d.script != "" {
		return d.script, func() {}, nil
	}

	file, err := os.CreateTemp("", "diagrok-yoloe-*.py")
	if err != nil {
		return "", nil, err
	}
	path := file.Name()
	if _, err := file.Write(embeddedScript); err != nil {
		file.Close()
		os.Remove(path)
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", nil, err
	}
	return path, func() { os.Remove(path) }, nil
}

func ParseTerms(text string) ([]string, error) {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	})

	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		term := strings.TrimSpace(field)
		if term != "" {
			terms = append(terms, term)
		}
	}
	if len(terms) == 0 {
		return nil, fmt.Errorf("%s must contain at least one term", VisualNodesOption)
	}
	return terms, nil
}

func ParseConfidence(text string) (float64, error) {
	confidence, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", ConfidenceOption)
	}
	if confidence <= 0 || confidence > 1 {
		return 0, fmt.Errorf("%s must be greater than 0 and less than or equal to 1", ConfidenceOption)
	}
	return confidence, nil
}

func imageSize(path string) (int, int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()

	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}
