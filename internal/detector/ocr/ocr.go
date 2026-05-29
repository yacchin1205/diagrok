package ocr

import (
	"bytes"
	"context"
	"encoding/csv"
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

type Config struct {
	Languages []string `yaml:"languages"`
}

type Detector struct {
	Languages []string
}

func DefaultConfig() Config {
	return Config{
		Languages: []string{"jpn", "eng"},
	}
}

func (c Config) Validate() error {
	if len(c.Languages) == 0 {
		return errors.New("config ocr.languages is required")
	}
	return nil
}

func New(config Config) Detector {
	return Detector{
		Languages: config.Languages,
	}
}

func (d Detector) Detect(ctx context.Context, imagePath string) ([]interpretation.Node, error) {
	width, height, err := imageSize(imagePath)
	if err != nil {
		return nil, err
	}

	lang := strings.Join(d.Languages, "+")
	cmd := exec.CommandContext(ctx, "tesseract", imagePath, "stdout", "-l", lang, "tsv")
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	return parseTSV(output, width, height)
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

func parseTSV(data []byte, imageWidth int, imageHeight int) ([]interpretation.Node, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1

	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("tesseract returned empty TSV")
	}

	indexes, err := tsvIndexes(records[0])
	if err != nil {
		return nil, err
	}

	nodes := []interpretation.Node{}
	for _, record := range records[1:] {
		level, err := strconv.Atoi(record[indexes["level"]])
		if err != nil {
			return nil, err
		}
		text := strings.TrimSpace(record[indexes["text"]])
		if level != 5 || text == "" {
			continue
		}

		left, err := strconv.Atoi(record[indexes["left"]])
		if err != nil {
			return nil, err
		}
		top, err := strconv.Atoi(record[indexes["top"]])
		if err != nil {
			return nil, err
		}
		width, err := strconv.Atoi(record[indexes["width"]])
		if err != nil {
			return nil, err
		}
		height, err := strconv.Atoi(record[indexes["height"]])
		if err != nil {
			return nil, err
		}
		confidence, err := strconv.ParseFloat(record[indexes["conf"]], 64)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, interpretation.Node{
			ID:    fmt.Sprintf("ocr_%03d", len(nodes)+1),
			Label: text,
			Semantics: map[string]any{
				"kind": "text",
			},
			Appearance: map[string]any{
				"bounds": interpretation.Bounds{
					X: float64(left) / float64(imageWidth),
					Y: float64(top) / float64(imageHeight),
					W: float64(width) / float64(imageWidth),
					H: float64(height) / float64(imageHeight),
				},
				"confidence": confidence,
			},
		})
	}
	return nodes, nil
}

func tsvIndexes(header []string) (map[string]int, error) {
	indexes := map[string]int{}
	for i, name := range header {
		indexes[name] = i
	}
	for _, name := range []string{"level", "left", "top", "width", "height", "conf", "text"} {
		if _, ok := indexes[name]; !ok {
			return nil, fmt.Errorf("tesseract TSV missing %q column", name)
		}
	}
	return indexes, nil
}
