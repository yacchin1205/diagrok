package detector

import (
	"context"

	"diagrok/internal/interpretation"
)

type NodeDetector interface {
	Detect(ctx context.Context, imagePath string) ([]interpretation.Node, error)
}
