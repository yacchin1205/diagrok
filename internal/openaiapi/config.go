package openaiapi

import "errors"

type Config struct {
	Model       string `yaml:"model"`
	ImageDetail string `yaml:"image_detail"`
}

func DefaultConfig() Config {
	return Config{
		Model:       "gpt-5.5",
		ImageDetail: "high",
	}
}

func (c Config) Validate() error {
	if c.Model == "" {
		return errors.New("config openai.model is required")
	}
	if c.ImageDetail == "" {
		return errors.New("config openai.image_detail is required")
	}
	return nil
}
