package openai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"diagrok/internal/interpretation"
	"diagrok/internal/interpreter"
)

type Client struct {
	apiKey      string
	model       string
	imageDetail string
	httpClient  *http.Client
}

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

func NewClient(apiKey string, config Config) Client {
	return Client{
		apiKey:      apiKey,
		model:       config.Model,
		imageDetail: config.ImageDetail,
		httpClient:  http.DefaultClient,
	}
}

func (c Client) Interpret(ctx context.Context, input interpreter.Input) (interpretation.Interpretation, error) {
	if c.apiKey == "" {
		return interpretation.Interpretation{}, errors.New("OPENAI_API_KEY is required")
	}

	imageURL, err := dataURL(input.ImagePath)
	if err != nil {
		return interpretation.Interpretation{}, err
	}
	nodesJSON, err := json.MarshalIndent(input.Nodes, "", "  ")
	if err != nil {
		return interpretation.Interpretation{}, err
	}
	message := fmt.Sprintf("Prompt:\n%s\n\nDetected nodes:\n%s", input.Prompt, nodesJSON)
	if len(input.Feedback) > 0 {
		message += "\n\nValidation feedback from previous attempts:\n" + strings.Join(input.Feedback, "\n")
	}

	body := responseRequest{
		Model:        c.model,
		Instructions: instructions,
		Input: []inputMessage{
			{
				Role: "user",
				Content: []inputContent{
					{
						Type: "input_text",
						Text: message,
					},
					{
						Type:     "input_image",
						ImageURL: imageURL,
						Detail:   c.imageDetail,
					},
				},
			},
		},
		Text: textConfig{
			Format: interpretationFormat(),
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return interpretation.Interpretation{}, err
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return interpretation.Interpretation{}, err
	}
	httpRequest.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		return interpretation.Interpretation{}, err
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return interpretation.Interpretation{}, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return interpretation.Interpretation{}, fmt.Errorf("openai response failed: %s: %s", response.Status, strings.TrimSpace(string(responseBody)))
	}

	text, err := outputText(responseBody)
	if err != nil {
		return interpretation.Interpretation{}, err
	}

	var result interpretation.Interpretation
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return interpretation.Interpretation{}, err
	}
	result.Normalize()
	return result, nil
}

func dataURL(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	contentType := http.DetectContentType(data)
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func outputText(data []byte) (string, error) {
	var response struct {
		Output []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return "", err
	}
	for _, output := range response.Output {
		for _, content := range output.Content {
			if content.Type == "output_text" && content.Text != "" {
				return content.Text, nil
			}
		}
	}
	return "", errors.New("openai response did not contain output_text")
}

type responseRequest struct {
	Model        string         `json:"model"`
	Instructions string         `json:"instructions"`
	Input        []inputMessage `json:"input"`
	Text         textConfig     `json:"text"`
}

type inputMessage struct {
	Role    string         `json:"role"`
	Content []inputContent `json:"content"`
}

type inputContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type textConfig struct {
	Format map[string]any `json:"format"`
}

const instructions = `You convert diagram images into a compact structured interpretation.

Return only JSON matching the requested schema.
Use detected nodes as evidence, but interpret the diagram as spatialized meaning. OCR-detected nodes may provide text, while visual detectors may provide unlabeled entities such as icons or shapes.
Use nodes for elements, structure for parent-child organization, flow for directed relations, and notes for concise uncertainty or interpretation notes.
Every structure parent and child, and every flow from and to, must reference an id in nodes. Do not invent container ids such as "diagram"; create an explicit node first if the container is meaningful.
Keep semantics under semantics.kind and observed visual form under appearance.`

func interpretationFormat() map[string]any {
	semanticsSchema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"kind"},
		"properties": map[string]any{
			"kind": map[string]any{"type": "string"},
		},
	}
	appearanceSchema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"bounds", "shape", "line", "arrow", "orientation", "confidence"},
		"properties": map[string]any{
			"bounds": map[string]any{
				"type":                 []string{"object", "null"},
				"additionalProperties": false,
				"required":             []string{"x", "y", "w", "h"},
				"properties": map[string]any{
					"x": map[string]any{"type": "number"},
					"y": map[string]any{"type": "number"},
					"w": map[string]any{"type": "number"},
					"h": map[string]any{"type": "number"},
				},
			},
			"shape":       map[string]any{"type": []string{"string", "null"}},
			"line":        map[string]any{"type": []string{"string", "null"}},
			"arrow":       map[string]any{"type": []string{"string", "null"}},
			"orientation": map[string]any{"type": []string{"string", "null"}},
			"confidence":  map[string]any{"type": []string{"number", "null"}},
		},
	}

	return map[string]any{
		"type":        "json_schema",
		"name":        "diagrok_interpretation",
		"description": "A structured interpretation of a diagram image.",
		"schema": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"nodes", "structure", "flow", "notes"},
			"properties": map[string]any{
				"nodes": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"id", "label", "semantics", "appearance"},
						"properties": map[string]any{
							"id":         map[string]any{"type": "string"},
							"label":      map[string]any{"type": "string"},
							"semantics":  semanticsSchema,
							"appearance": appearanceSchema,
						},
					},
				},
				"structure": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"parent", "children", "label", "semantics"},
						"properties": map[string]any{
							"parent":    map[string]any{"type": "string"},
							"children":  map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string"}},
							"label":     map[string]any{"type": "string"},
							"semantics": semanticsSchema,
						},
					},
				},
				"flow": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"from", "to", "via", "label", "semantics", "appearance"},
						"properties": map[string]any{
							"from":       map[string]any{"type": "string"},
							"to":         map[string]any{"type": "string"},
							"via":        map[string]any{"type": "string", "enum": []string{"arrow", "spatial"}},
							"label":      map[string]any{"type": "string"},
							"semantics":  semanticsSchema,
							"appearance": appearanceSchema,
						},
					},
				},
				"notes": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
			},
		},
	}
}
