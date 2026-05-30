package pptx

import "testing"

func TestDrawingValidateAcceptsDrawing(t *testing.T) {
	value := Drawing{
		Slides: []Slide{
			{
				Title: "Lifecycle",
				Commands: []Command{
					{Op: "shape", Shape: "rect", ID: "a", Text: "A", X: 0.1, Y: 0.2, W: 0.2, H: 0.1},
					{Op: "shape", Shape: "can", ID: "b", Text: "B", X: 0.5, Y: 0.2, W: 0.2, H: 0.1},
					{Op: "shape", Shape: "roundRect", ID: "c", Text: "C", X: 0.2, Y: 0.5, W: 0.2, H: 0.1},
					{Op: "connector", From: "a", To: "b", Label: "next"},
					{Op: "group", ID: "group", Text: "Group", X: 0.05, Y: 0.1, W: 0.8, H: 0.3, Children: []string{"a", "b"}},
				},
			},
		},
	}

	if err := value.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDrawingValidateRejectsConnectorToUnknownCommand(t *testing.T) {
	value := Drawing{
		Slides: []Slide{
			{
				Title: "Lifecycle",
				Commands: []Command{
					{Op: "shape", Shape: "rect", ID: "a", Text: "A", X: 0.1, Y: 0.2, W: 0.2, H: 0.1},
					{Op: "connector", From: "a", To: "b"},
				},
			},
		},
	}

	if err := value.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestDrawingValidateRejectsUnsupportedShape(t *testing.T) {
	value := Drawing{
		Slides: []Slide{
			{
				Title: "Lifecycle",
				Commands: []Command{
					{Op: "shape", Shape: "datastore", ID: "a", Text: "A", X: 0.1, Y: 0.2, W: 0.2, H: 0.1},
				},
			},
		},
	}

	if err := value.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestDrawingValidateRejectsNaturalLanguageColor(t *testing.T) {
	value := Drawing{
		Slides: []Slide{
			{
				Title: "Lifecycle",
				Commands: []Command{
					{Op: "shape", Shape: "rect", ID: "a", Text: "A", X: 0.1, Y: 0.2, W: 0.2, H: 0.1, Fill: "light blue"},
				},
			},
		},
	}

	if err := value.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}
