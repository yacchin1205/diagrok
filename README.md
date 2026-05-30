# diagrok

diagrok is an agent-facing CLI tool for turning diagram images into structured interpretations that humans and agents can discuss, revise, and reuse. Instead of reconstructing drawings as low-level shapes, it uses a node detector followed by a structured interpreter to infer components, relationships, order, and groups from the whole image. The output is not meant to be an unquestioned source of truth; it is a compact representation of the current interpretation of the diagram, suitable for feedback loops and downstream generation.

For example, an agent may call diagrok when a human asks it to turn a hand-drawn diagram into a presentation. The agent can show the interpretation back to the human, collect corrections, fold those corrections into a new prompt, and iterate until the interpretation is good enough to generate PowerPoint, Mermaid, documentation, or another artifact.

## Getting started

### Requirements

diagrok currently uses OCR as its initial node detector. Install Tesseract before running it:

```sh
brew install tesseract
```

For diagrams that contain Japanese text, install Japanese language data as well:

```sh
brew install tesseract-lang
```

The optional YOLOE visual node detector needs a Python environment:

```sh
pyenv local 3.12.8
python -m venv .venv
.venv/bin/pip install -r requirements-yoloe.txt
```

diagrok reads non-secret defaults from `~/.diagrok/config.yaml`:

```yaml
openai:
  model: gpt-5.5
  image_detail: high
ocr:
  languages:
    - jpn
    - eng
yoloe:
  python: .venv/bin/python
  model: yoloe-11s-seg.pt
  confidence: 0.05
  visual_nodes:
    - person icon
    - robot icon
    - AI robot icon
    - database cylinder
    - arrow
    - note box
```

API keys should be provided through environment variables:

```sh
export OPENAI_API_KEY=...
```

## How to use

diagrok is intended to be called by an agent rather than used as a full interactive application. The basic input is a diagram image plus a prompt that describes how the image should be interpreted.

```sh
diagrok board.jpg --prompt @prompts/presentation.md -o interpretation.json
```

The CLI is intentionally small:

```sh
diagrok <image|interpretation.json> --prompt <text|@file> [--yoloe:visual-nodes <text|@file>] [--yoloe:confidence <number>] [-o <file>]
```

`--prompt` accepts either inline text or `@file` syntax:

```sh
diagrok board.jpg --prompt "Treat this as a system architecture diagram."
diagrok board.jpg --prompt @prompt.md
```

When the input is an interpretation JSON, node detection and structured interpretation are treated as already complete. In that mode, the prompt is a renderer prompt and the output is text:

```sh
diagrok interpretation.json --prompt "Render this as a compact ASCII diagram for review."
diagrok interpretation.json --prompt @render-ascii.md -o diagram.txt
```

If the output path ends with `.pptx`, diagrok asks the renderer to create PowerPoint drawing commands, validates and retries command generation when needed, and writes a PowerPoint file deterministically:

```sh
diagrok interpretation.json --prompt @render-slides.md -o diagram.pptx
```

YOLOE runs when `yoloe.visual_nodes` is configured. `--yoloe:visual-nodes` overrides the configured terms for a single run, and accepts comma-separated or newline-separated terms:

```sh
diagrok board.jpg --prompt @prompt.md --yoloe:visual-nodes "person icon, robot icon, arrow"
diagrok board.jpg --prompt @prompt.md --yoloe:visual-nodes @visual-nodes.txt
diagrok board.jpg --prompt @prompt.md --yoloe:visual-nodes @visual-nodes.txt --yoloe:confidence 0.05
```

If `-o` is omitted, the interpretation is written to stdout. Logs and errors are written to stderr.

This makes diagrok useful in a feedback loop: generate an interpretation, explain it to the human, collect corrections, have the agent combine the previous interpretation and feedback into a new prompt, regenerate, and then hand the agreed interpretation to another tool that creates slides, documentation, or executable diagrams.

## Pipeline

diagrok keeps the pipeline small:

```text
image
  -> node detector
  -> structured interpreter
```

The node detector finds visible elements, such as text, icons, shapes, arrows, boundaries, or repeated visual groups. The structured interpreter assigns meaning and relationships in context.

## Interpretation Format

The machine-readable part of the interpretation is designed as a small language for describing meaning that has been mapped into space. Its core distinction is between `structure` and `flow`: structure describes parent-child organization, while flow describes directed relations between elements.

```json
{
  "nodes": [
    {
      "id": "backend",
      "label": "Backend",
      "semantics": {
        "kind": "container"
      },
      "appearance": {
        "bounds": { "x": 0.35, "y": 0.3, "w": 0.6, "h": 0.3 },
        "shape": "box",
        "color": "light blue"
      }
    },
    {
      "id": "client",
      "label": "Client",
      "semantics": {
        "kind": "actor"
      },
      "appearance": {
        "bounds": { "x": 0.1, "y": 0.4, "w": 0.2, "h": 0.1 },
        "shape": "box"
      }
    },
    {
      "id": "api",
      "label": "API",
      "semantics": {
        "kind": "component"
      },
      "appearance": {
        "bounds": { "x": 0.4, "y": 0.4, "w": 0.2, "h": 0.1 },
        "shape": "box"
      }
    },
    {
      "id": "db",
      "label": "DB",
      "semantics": {
        "kind": "datastore"
      },
      "appearance": {
        "bounds": { "x": 0.7, "y": 0.4, "w": 0.2, "h": 0.1 },
        "shape": "cylinder"
      }
    }
  ],
  "structure": [
    {
      "parent": "backend",
      "children": ["api", "db"],
      "label": "Backend",
      "semantics": {
        "kind": "containment"
      }
    }
  ],
  "flow": [
    {
      "from": "client",
      "to": "api",
      "via": "arrow",
      "label": "request"
    },
    {
      "from": "api",
      "to": "db",
      "via": "arrow",
      "label": "query",
      "semantics": {
        "kind": "dependency"
      },
      "appearance": {
        "line": "dashed",
        "color": "gray"
      }
    }
  ],
  "notes": [
    "The API to DB relation appears to be drawn as a dashed arrow."
  ]
}
```

`appearance` is a hint attached to an element or relation, not the primary meaning of the interpretation. It records how something appears in the source image, such as approximate bounds, shape, line style, arrow form, or color, so downstream tools can inspect, compare, or render the recovered structure without treating pixels as the main object of interpretation. Colors may be literal color codes or human descriptions such as `light blue`, `pale green`, or `明るい青`.

`semantics` contains interpreted meaning that goes beyond the basic relation syntax. For example, a node may be interpreted as an actor or datastore, a structure as containment, and a flow as a dependency. Keeping semantics separate from fields like `from`, `to`, and `via` makes the format easier to compare while still allowing domain-specific interpretation.

`label` is an optional textual anchor between appearance and semantics. It may come from visible text in the source image, or from the current human-agent interpretation of what an element or relation should be called. Some meaningful elements have no visible text label; their meaning may instead be inferred from iconography, shape, position, or grouping.

`structure` is grouped by parent so that a single structural relation can contain multiple children. Different structural interpretations can exist, such as containment, grouping, lanes, or other domain-specific parent-child views.

`flow` is normalized as one directed relation at a time: `from` an element `to` another element. A flow can be explicitly indicated by an arrow, or inferred from spatial arrangement:

```json
{
  "from": "subject",
  "to": "object",
  "via": "spatial",
  "label": "has",
  "appearance": {
    "orientation": "left_to_right"
  }
}
```

In this sense, diagrok is not only extracting diagram shapes. It is trying to recover spatialized meaning: a diagram, or even text rendered as a spatial composition, can express relations through arrows, containment, ordering, proximity, and reading direction. The structured representation should stay small and comparable, while prompts, feedback, uncertainty, and reasoning traces can support the surrounding human-agent conversation.
