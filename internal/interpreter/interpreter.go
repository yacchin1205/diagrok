package interpreter

import (
	"context"

	"diagrok/internal/interpretation"
)

type Input struct {
	ImagePath string
	Prompt    string
	Nodes     []interpretation.Node
	Feedback  []string
}

type StructuredInterpreter interface {
	Interpret(ctx context.Context, input Input) (interpretation.Interpretation, error)
}
