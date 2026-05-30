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
)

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

func (c Client) RenderText(ctx context.Context, input renderer.Input) (string, error) {
	if c.apiKey == "" {
		return "", errors.New("OPENAI_API_KEY is required")
	}

	interpretationJSON, err := json.MarshalIndent(input.Interpretation, "", "  ")
	if err != nil {
		return "", err
	}
	message := fmt.Sprintf("Renderer prompt:\n%s\n\nInterpretation JSON:\n%s", input.Prompt, interpretationJSON)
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
				},
			},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	httpRequest.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("openai response failed: %s: %s", response.Status, strings.TrimSpace(string(responseBody)))
	}

	text, err := outputText(responseBody)
	if err != nil {
		return "", err
	}
	return text, nil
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
}

type inputMessage struct {
	Role    string         `json:"role"`
	Content []inputContent `json:"content"`
}

type inputContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

const instructions = `You render a diagrok interpretation into text for a human-agent feedback loop.

The input interpretation is already structured. Do not reinterpret it as an image and do not invent new nodes or relations.
Follow the renderer prompt to choose the output form, such as ASCII diagram, concise prose, checklist, or another text representation.
Preserve node ids when they help the agent discuss corrections, and use labels when they help humans read the result.
Return only the rendered text.`
