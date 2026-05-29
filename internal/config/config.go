package config

import (
	"errors"
	"os"
	"path/filepath"

	"diagrok/internal/detector/ocr"
	"diagrok/internal/interpreter/openai"

	"gopkg.in/yaml.v3"
)

type Config struct {
	OpenAI openai.Config `yaml:"openai"`
	OCR    ocr.Config    `yaml:"ocr"`
}

func Load() (Config, error) {
	cfg := Config{
		OpenAI: openai.DefaultConfig(),
		OCR:    ocr.DefaultConfig(),
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}

	path := filepath.Join(home, ".diagrok", "config.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, err
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.OpenAI.Validate(); err != nil {
		return Config{}, err
	}
	if err := cfg.OCR.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
