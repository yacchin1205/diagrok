package pptx

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"diagrok/internal/renderer"
)

var hexColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

type Renderer interface {
	Render(ctx context.Context, input renderer.Input) (Drawing, error)
}

type Drawing struct {
	Slides []Slide `json:"slides"`
}

type Slide struct {
	Title    string    `json:"title"`
	Commands []Command `json:"commands"`
	Notes    []string  `json:"notes"`
}

type Command struct {
	Op    string `json:"op"`
	ID    string `json:"id,omitempty"`
	Text  string `json:"text,omitempty"`
	Shape string `json:"shape,omitempty"`
	Fill  string `json:"fill,omitempty"`
	Line  string `json:"line,omitempty"`

	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
	W float64 `json:"w,omitempty"`
	H float64 `json:"h,omitempty"`

	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
	Label     string   `json:"label,omitempty"`
	Children  []string `json:"children,omitempty"`
	TextColor string   `json:"text_color,omitempty"`
}

func (d Drawing) Validate() error {
	if len(d.Slides) == 0 {
		return errors.New("pptx drawing slides is required")
	}
	for slideIndex, slide := range d.Slides {
		if slide.Title == "" {
			return fmt.Errorf("slide %d title is required", slideIndex+1)
		}
		if len(slide.Commands) == 0 {
			return fmt.Errorf("slide %d commands is required", slideIndex+1)
		}

		commandIDs := map[string]Command{}
		for commandIndex, command := range slide.Commands {
			switch command.Op {
			case "shape":
				if command.ID == "" {
					return fmt.Errorf("slide %d command %d id is required", slideIndex+1, commandIndex+1)
				}
				if command.Shape == "" {
					return fmt.Errorf("slide %d command %q shape is required", slideIndex+1, command.ID)
				}
				if command.Text == "" {
					return fmt.Errorf("slide %d command %q text is required", slideIndex+1, command.ID)
				}
				if err := validateShape(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if err := validateColors(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if _, ok := commandIDs[command.ID]; ok {
					return fmt.Errorf("slide %d duplicate command id %q", slideIndex+1, command.ID)
				}
				commandIDs[command.ID] = command
			case "text":
				if command.ID == "" {
					return fmt.Errorf("slide %d command %d id is required", slideIndex+1, commandIndex+1)
				}
				if command.Text == "" {
					return fmt.Errorf("slide %d command %q text is required", slideIndex+1, command.ID)
				}
				if err := validateBounds(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if err := validateColors(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if _, ok := commandIDs[command.ID]; ok {
					return fmt.Errorf("slide %d duplicate command id %q", slideIndex+1, command.ID)
				}
				commandIDs[command.ID] = command
			case "connector":
				if command.From == "" || command.To == "" {
					return fmt.Errorf("slide %d connector %d from and to are required", slideIndex+1, commandIndex+1)
				}
			case "group":
				if command.ID == "" {
					return fmt.Errorf("slide %d command %d id is required", slideIndex+1, commandIndex+1)
				}
				if err := validateBounds(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if err := validateColors(command); err != nil {
					return fmt.Errorf("slide %d command %q: %w", slideIndex+1, command.ID, err)
				}
				if _, ok := commandIDs[command.ID]; ok {
					return fmt.Errorf("slide %d duplicate command id %q", slideIndex+1, command.ID)
				}
				commandIDs[command.ID] = command
			default:
				return fmt.Errorf("slide %d command %d has invalid op %q", slideIndex+1, commandIndex+1, command.Op)
			}
		}

		for commandIndex, command := range slide.Commands {
			switch command.Op {
			case "connector":
				if _, ok := commandIDs[command.From]; !ok {
					return fmt.Errorf("slide %d connector %d from %q is not a command", slideIndex+1, commandIndex+1, command.From)
				}
				if _, ok := commandIDs[command.To]; !ok {
					return fmt.Errorf("slide %d connector %d to %q is not a command", slideIndex+1, commandIndex+1, command.To)
				}
			case "group":
				for _, child := range command.Children {
					if _, ok := commandIDs[child]; !ok {
						return fmt.Errorf("slide %d group %q child %q is not a command", slideIndex+1, command.ID, child)
					}
				}
			}
		}
	}
	return nil
}

func validateShape(command Command) error {
	switch command.Shape {
	case "rect", "roundRect", "can", "ellipse", "triangle", "person":
	default:
		return fmt.Errorf("unsupported shape %q", command.Shape)
	}
	return validateBounds(command)
}

func validateBounds(command Command) error {
	if command.W <= 0 || command.H <= 0 {
		return errors.New("width and height must be positive")
	}
	if command.X < 0 || command.Y < 0 || command.X+command.W > 1 || command.Y+command.H > 1 {
		return errors.New("bounds must be normalized inside the slide")
	}
	return nil
}

func validateColors(command Command) error {
	for name, color := range map[string]string{
		"fill":       command.Fill,
		"line":       command.Line,
		"text_color": command.TextColor,
	} {
		if color != "" && !hexColorPattern.MatchString(color) {
			return fmt.Errorf("%s must be #RRGGBB, got %q", name, color)
		}
	}
	return nil
}
