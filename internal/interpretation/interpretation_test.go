package interpretation

import "testing"

func TestValidateAcceptsValidInterpretation(t *testing.T) {
	value := Interpretation{
		Nodes: []Node{
			{ID: "system", Label: "System"},
			{ID: "api", Label: "API"},
			{ID: "db", Label: "DB"},
		},
		Structure: []Structure{
			{Parent: "system", Children: []string{"api", "db"}},
		},
		Flow: []Flow{
			{From: "api", To: "db", Via: "arrow"},
			{
				From: "api",
				To:   "db",
				Via:  "spatial",
				Appearance: map[string]any{
					"orientation": "left_to_right",
				},
			},
		},
		Notes: []string{},
	}

	if err := value.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsSpatialFlowWithoutOrientation(t *testing.T) {
	value := Interpretation{
		Nodes: []Node{
			{ID: "a", Label: "A"},
			{ID: "b", Label: "B"},
		},
		Structure: []Structure{},
		Flow: []Flow{
			{From: "a", To: "b", Via: "spatial"},
		},
		Notes: []string{},
	}

	if err := value.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestValidateAcceptsUnlabeledNode(t *testing.T) {
	value := Interpretation{
		Nodes: []Node{
			{ID: "gate"},
		},
		Structure: []Structure{},
		Flow:      []Flow{},
		Notes:     []string{},
	}

	if err := value.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeRemovesNullAppearanceFields(t *testing.T) {
	value := Interpretation{
		Nodes: []Node{
			{
				ID:    "api",
				Label: "API",
				Appearance: map[string]any{
					"shape": "box",
					"line":  nil,
					"bounds": map[string]any{
						"x": 0.1,
						"y": nil,
					},
				},
			},
		},
		Structure: []Structure{},
		Flow:      []Flow{},
		Notes:     []string{},
	}

	value.Normalize()

	if _, ok := value.Nodes[0].Appearance["line"]; ok {
		t.Fatal("line should be removed")
	}
	bounds := value.Nodes[0].Appearance["bounds"].(map[string]any)
	if _, ok := bounds["y"]; ok {
		t.Fatal("bounds.y should be removed")
	}
}
