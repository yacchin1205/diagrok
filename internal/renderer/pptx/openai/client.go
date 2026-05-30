package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"diagrok/internal/openaiapi"
	"diagrok/internal/renderer"
	"diagrok/internal/renderer/pptx"
)

const maxDrawingAttempts = 3

type Client struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

func NewClient(apiKey string, config openaiapi.Config) Client {
	return Client{
		apiKey:     apiKey,
		model:      config.Model,
		httpClient: http.DefaultClient,
	}
}

func (c Client) Render(ctx context.Context, input renderer.Input) (pptx.Drawing, error) {
	if c.apiKey == "" {
		return pptx.Drawing{}, errors.New("OPENAI_API_KEY is required")
	}

	interpretationJSON, err := json.MarshalIndent(input.Interpretation, "", "  ")
	if err != nil {
		return pptx.Drawing{}, err
	}

	var lastErr error
	var feedback []string
	for attempt := 1; attempt <= maxDrawingAttempts; attempt++ {
		result, err := c.renderAttempt(ctx, input, string(interpretationJSON), feedback)
		if err != nil {
			return pptx.Drawing{}, err
		}
		if err := result.Validate(); err == nil {
			return result, nil
		} else {
			lastErr = err
			if attempt < maxDrawingAttempts {
				feedback = append(feedback, fmt.Sprintf("- Attempt %d returned invalid PPTX drawing commands: %v", attempt, err))
			}
		}
	}
	return pptx.Drawing{}, fmt.Errorf("pptx drawing failed validation after %d attempts: %w", maxDrawingAttempts, lastErr)
}

func (c Client) renderAttempt(ctx context.Context, input renderer.Input, interpretationJSON string, feedback []string) (pptx.Drawing, error) {
	body := responseRequest{
		Model:        c.model,
		Instructions: instructions,
		Input: []inputMessage{
			{
				Role: "user",
				Content: []inputContent{
					{
						Type: "input_text",
						Text: renderMessage(input.Prompt, interpretationJSON, feedback),
					},
				},
			},
		},
		Text: textConfig{
			Format: drawingFormat(),
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return pptx.Drawing{}, err
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return pptx.Drawing{}, err
	}
	httpRequest.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		return pptx.Drawing{}, err
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return pptx.Drawing{}, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return pptx.Drawing{}, fmt.Errorf("openai response failed: %s: %s", response.Status, strings.TrimSpace(string(responseBody)))
	}

	text, err := outputText(responseBody)
	if err != nil {
		return pptx.Drawing{}, err
	}

	var result pptx.Drawing
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return pptx.Drawing{}, err
	}
	return result, nil
}

func renderMessage(prompt string, interpretationJSON string, feedback []string) string {
	message := fmt.Sprintf("Drawing prompt:\n%s\n\nInterpretation JSON:\n%s", prompt, interpretationJSON)
	if len(feedback) > 0 {
		message += "\n\nValidation feedback from previous attempts:\n" + strings.Join(feedback, "\n")
	}
	return message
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
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type textConfig struct {
	Format map[string]any `json:"format"`
}

const instructions = `You convert a diagrok interpretation into PowerPoint drawing commands.

Return only JSON matching the requested schema.
Create readable slides from the given interpretation. Do not invent nodes or relations.
Use normalized slide coordinates from 0 to 1. Colors in drawing commands must be #RRGGBB.`

func drawingFormat() map[string]any {
	command := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"op", "id", "text", "shape", "x", "y", "w", "h", "fill", "line", "text_color", "from", "to", "label", "children"},
		"properties": map[string]any{
			"op":         map[string]any{"type": "string", "enum": []string{"shape", "text", "connector", "group"}},
			"id":         map[string]any{"type": "string"},
			"text":       map[string]any{"type": "string"},
			"shape":      map[string]any{"type": "string", "enum": []string{"", "rect", "roundRect", "can", "ellipse", "triangle", "person"}},
			"x":          map[string]any{"type": "number"},
			"y":          map[string]any{"type": "number"},
			"w":          map[string]any{"type": "number"},
			"h":          map[string]any{"type": "number"},
			"fill":       map[string]any{"type": "string"},
			"line":       map[string]any{"type": "string"},
			"text_color": map[string]any{"type": "string"},
			"from":       map[string]any{"type": "string"},
			"to":         map[string]any{"type": "string"},
			"label":      map[string]any{"type": "string"},
			"children":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
	}

	return map[string]any{
		"type":        "json_schema",
		"name":        "diagrok_pptx_drawing",
		"description": "PowerPoint drawing commands generated from a diagrok interpretation.",
		"schema": map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"slides"},
			"properties": map[string]any{
				"slides": map[string]any{
					"type":     "array",
					"minItems": 1,
					"items": map[string]any{
						"type":                 "object",
						"additionalProperties": false,
						"required":             []string{"title", "commands", "notes"},
						"properties": map[string]any{
							"title": map[string]any{"type": "string"},
							"commands": map[string]any{
								"type":     "array",
								"minItems": 1,
								"items":    command,
							},
							"notes": map[string]any{
								"type":  "array",
								"items": map[string]any{"type": "string"},
							},
						},
					},
				},
			},
		},
	}
}
