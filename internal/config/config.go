package config

import (
	"errors"
	"os"
	"path/filepath"

	"diagrok/internal/detector/ocr"
	"diagrok/internal/detector/yoloe"
	"diagrok/internal/openaiapi"

	"gopkg.in/yaml.v3"
)

type Config struct {
	OpenAI openaiapi.Config `yaml:"openai"`
	OCR    ocr.Config       `yaml:"ocr"`
	YOLOE  yoloe.Config     `yaml:"yoloe"`
}

func Load() (Config, error) {
	cfg := Config{
		OpenAI: openaiapi.DefaultConfig(),
		OCR:    ocr.DefaultConfig(),
		YOLOE:  yoloe.DefaultConfig(),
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
	if err := cfg.YOLOE.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
