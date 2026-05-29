package interpretation

import (
	"errors"
	"fmt"
)

type Interpretation struct {
	Nodes     []Node      `json:"nodes"`
	Structure []Structure `json:"structure"`
	Flow      []Flow      `json:"flow"`
	Notes     []string    `json:"notes"`
}

type Node struct {
	ID         string         `json:"id"`
	Label      string         `json:"label"`
	Semantics  map[string]any `json:"semantics,omitempty"`
	Appearance map[string]any `json:"appearance,omitempty"`
}

type Bounds struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type Structure struct {
	Parent    string         `json:"parent"`
	Children  []string       `json:"children"`
	Label     string         `json:"label,omitempty"`
	Semantics map[string]any `json:"semantics,omitempty"`
}

type Flow struct {
	From       string         `json:"from"`
	To         string         `json:"to"`
	Via        string         `json:"via"`
	Label      string         `json:"label,omitempty"`
	Semantics  map[string]any `json:"semantics,omitempty"`
	Appearance map[string]any `json:"appearance,omitempty"`
}

func (i *Interpretation) Normalize() {
	for index := range i.Nodes {
		i.Nodes[index].Semantics = cleanMap(i.Nodes[index].Semantics)
		i.Nodes[index].Appearance = cleanMap(i.Nodes[index].Appearance)
	}
	for index := range i.Structure {
		i.Structure[index].Semantics = cleanMap(i.Structure[index].Semantics)
	}
	for index := range i.Flow {
		i.Flow[index].Semantics = cleanMap(i.Flow[index].Semantics)
		i.Flow[index].Appearance = cleanMap(i.Flow[index].Appearance)
	}
}

func (i Interpretation) Validate() error {
	if i.Nodes == nil {
		return errors.New("nodes is required")
	}
	if i.Structure == nil {
		return errors.New("structure is required")
	}
	if i.Flow == nil {
		return errors.New("flow is required")
	}
	if i.Notes == nil {
		return errors.New("notes is required")
	}

	nodeIDs := map[string]struct{}{}
	for _, node := range i.Nodes {
		if node.ID == "" {
			return errors.New("node id is required")
		}
		if _, ok := nodeIDs[node.ID]; ok {
			return fmt.Errorf("duplicate node id %q", node.ID)
		}
		nodeIDs[node.ID] = struct{}{}
	}

	for _, structure := range i.Structure {
		if structure.Parent == "" {
			return errors.New("structure parent is required")
		}
		if _, ok := nodeIDs[structure.Parent]; !ok {
			return fmt.Errorf("structure parent %q is not a node", structure.Parent)
		}
		if len(structure.Children) == 0 {
			return fmt.Errorf("structure %q children is required", structure.Parent)
		}
		for _, child := range structure.Children {
			if _, ok := nodeIDs[child]; !ok {
				return fmt.Errorf("structure child %q is not a node", child)
			}
		}
	}

	for _, flow := range i.Flow {
		if _, ok := nodeIDs[flow.From]; !ok {
			return fmt.Errorf("flow from %q is not a node", flow.From)
		}
		if _, ok := nodeIDs[flow.To]; !ok {
			return fmt.Errorf("flow to %q is not a node", flow.To)
		}
		if flow.Via != "arrow" && flow.Via != "spatial" {
			return fmt.Errorf("flow %q -> %q has invalid via %q", flow.From, flow.To, flow.Via)
		}
		if flow.Via == "spatial" {
			if flow.Appearance == nil {
				return fmt.Errorf("spatial flow %q -> %q appearance is required", flow.From, flow.To)
			}
			if _, ok := flow.Appearance["orientation"]; !ok {
				return fmt.Errorf("spatial flow %q -> %q appearance.orientation is required", flow.From, flow.To)
			}
		}
	}

	return nil
}

func cleanMap(value map[string]any) map[string]any {
	for key, item := range value {
		switch typed := item.(type) {
		case nil:
			delete(value, key)
		case map[string]any:
			cleaned := cleanMap(typed)
			if len(cleaned) == 0 {
				delete(value, key)
			} else {
				value[key] = cleaned
			}
		}
	}
	if len(value) == 0 {
		return nil
	}
	return value
}
