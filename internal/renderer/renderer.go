package renderer

import (
	"context"

	"diagrok/internal/interpretation"
)

type Input struct {
	Interpretation interpretation.Interpretation
	Prompt         string
}

type TextRenderer interface {
	RenderText(ctx context.Context, input Input) (string, error)
}
