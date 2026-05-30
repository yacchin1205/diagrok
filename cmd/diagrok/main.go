package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"diagrok/internal/config"
	"diagrok/internal/detector/ocr"
	"diagrok/internal/detector/yoloe"
	"diagrok/internal/interpretation"
	"diagrok/internal/interpreter"
	interpreteropenai "diagrok/internal/interpreter/openai"
	"diagrok/internal/prompt"
	"diagrok/internal/renderer"
	rendereropenai "diagrok/internal/renderer/openai"
	"diagrok/internal/renderer/pptx"
	pptxopenai "diagrok/internal/renderer/pptx/openai"
)

const usage = "usage: diagrok <image|interpretation.json> --prompt <text|@file> [" + yoloe.VisualNodesOption + " <text|@file>] [" + yoloe.ConfidenceOption + " <number>] [-o <file>]"

const maxInterpretationAttempts = 3

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	options, err := parseArgs(args)
	if err != nil {
		return err
	}
	if options.prompt == "" {
		return errors.New("--prompt is required")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	userPrompt, err := prompt.Read(options.prompt)
	if err != nil {
		return err
	}

	value, isInterpretation, err := readInterpretationInput(options.input)
	if err != nil {
		return err
	}
	if isInterpretation {
		if options.visualNodes != "" || options.yoloeConfidence != "" {
			return fmt.Errorf("%s and %s are only valid for image input", yoloe.VisualNodesOption, yoloe.ConfidenceOption)
		}
		openAIRenderer := rendereropenai.NewClient(os.Getenv("OPENAI_API_KEY"), cfg.OpenAI)
		renderInput := renderer.Input{
			Interpretation: value,
			Prompt:         userPrompt,
		}
		if filepath.Ext(options.output) == ".pptx" {
			pptxRenderer := pptxopenai.NewClient(os.Getenv("OPENAI_API_KEY"), cfg.OpenAI)
			drawing, err := pptxRenderer.Render(ctx, renderInput)
			if err != nil {
				return err
			}
			return writeOutput(options.output, func(writer io.Writer) error {
				return pptx.Write(writer, drawing)
			})
		}
		text, err := openAIRenderer.RenderText(ctx, renderInput)
		if err != nil {
			return err
		}
		return writeOutput(options.output, func(writer io.Writer) error {
			_, err := fmt.Fprintln(writer, text)
			return err
		})
	}

	visualNodeTerms, err := visualNodeTerms(cfg.YOLOE, options.visualNodes)
	if err != nil {
		return err
	}
	yoloeConfidence, err := yoloeConfidence(cfg.YOLOE, options.yoloeConfidence)
	if err != nil {
		return err
	}
	if options.yoloeConfidence != "" && len(visualNodeTerms) == 0 {
		return fmt.Errorf("%s requires %s", yoloe.ConfidenceOption, yoloe.VisualNodesOption)
	}

	imagePath := options.input
	ocrDetector := ocr.New(cfg.OCR)
	nodes, err := ocrDetector.Detect(ctx, imagePath)
	if err != nil {
		return err
	}
	if len(visualNodeTerms) > 0 {
		fmt.Fprintf(os.Stderr, "using YOLOE detector: %d visual node terms, confidence=%g\n", len(visualNodeTerms), yoloeConfidence)
		yoloeDetector := yoloe.New(cfg.YOLOE, visualNodeTerms, yoloeConfidence)
		yoloeNodes, err := yoloeDetector.Detect(ctx, imagePath)
		if err != nil {
			return err
		}
		nodes = append(nodes, yoloeNodes...)
	}

	structuredInterpreter := interpreteropenai.NewClient(os.Getenv("OPENAI_API_KEY"), cfg.OpenAI)
	interpretation, err := interpretWithValidation(ctx, structuredInterpreter, interpreter.Input{
		ImagePath: imagePath,
		Prompt:    userPrompt,
		Nodes:     nodes,
	}, maxInterpretationAttempts)
	if err != nil {
		return err
	}

	return writeOutput(options.output, func(writer io.Writer) error {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(interpretation)
	})
}

func interpretWithValidation(ctx context.Context, structuredInterpreter interpreter.StructuredInterpreter, input interpreter.Input, maxAttempts int) (interpretation.Interpretation, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		result, err := structuredInterpreter.Interpret(ctx, input)
		if err != nil {
			return interpretation.Interpretation{}, err
		}
		if err := result.Validate(); err == nil {
			return result, nil
		} else {
			lastErr = err
			if attempt < maxAttempts {
				fmt.Fprintf(os.Stderr, "interpretation attempt %d/%d failed validation: %v\n", attempt, maxAttempts, err)
				input.Feedback = append(input.Feedback, fmt.Sprintf("- Attempt %d returned an invalid interpretation: %v. Revise the interpretation so every structure parent/child and flow endpoint references an existing node id.", attempt, err))
			}
		}
	}
	return interpretation.Interpretation{}, fmt.Errorf("interpretation failed validation after %d attempts: %w", maxAttempts, lastErr)
}

type options struct {
	input           string
	prompt          string
	visualNodes     string
	yoloeConfidence string
	output          string
}

func parseArgs(args []string) (options, error) {
	var result options
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--prompt":
			i++
			if i >= len(args) {
				return options{}, errors.New("--prompt requires a value")
			}
			if result.prompt != "" {
				return options{}, errors.New("--prompt can only be specified once")
			}
			result.prompt = args[i]
		case strings.HasPrefix(arg, "--prompt="):
			if result.prompt != "" {
				return options{}, errors.New("--prompt can only be specified once")
			}
			result.prompt = strings.TrimPrefix(arg, "--prompt=")
		case arg == yoloe.VisualNodesOption:
			i++
			if i >= len(args) {
				return options{}, fmt.Errorf("%s requires a value", yoloe.VisualNodesOption)
			}
			if result.visualNodes != "" {
				return options{}, fmt.Errorf("%s can only be specified once", yoloe.VisualNodesOption)
			}
			result.visualNodes = args[i]
		case strings.HasPrefix(arg, yoloe.VisualNodesOption+"="):
			if result.visualNodes != "" {
				return options{}, fmt.Errorf("%s can only be specified once", yoloe.VisualNodesOption)
			}
			result.visualNodes = strings.TrimPrefix(arg, yoloe.VisualNodesOption+"=")
		case arg == yoloe.ConfidenceOption:
			i++
			if i >= len(args) {
				return options{}, fmt.Errorf("%s requires a value", yoloe.ConfidenceOption)
			}
			if result.yoloeConfidence != "" {
				return options{}, fmt.Errorf("%s can only be specified once", yoloe.ConfidenceOption)
			}
			result.yoloeConfidence = args[i]
		case strings.HasPrefix(arg, yoloe.ConfidenceOption+"="):
			if result.yoloeConfidence != "" {
				return options{}, fmt.Errorf("%s can only be specified once", yoloe.ConfidenceOption)
			}
			result.yoloeConfidence = strings.TrimPrefix(arg, yoloe.ConfidenceOption+"=")
		case arg == "-o":
			i++
			if i >= len(args) {
				return options{}, errors.New("-o requires a value")
			}
			result.output = args[i]
		case strings.HasPrefix(arg, "-o="):
			result.output = strings.TrimPrefix(arg, "-o=")
		case strings.HasPrefix(arg, "-"):
			return options{}, fmt.Errorf("unknown option %q", arg)
		default:
			if result.input != "" {
				return options{}, errors.New(usage)
			}
			result.input = arg
		}
	}
	if result.input == "" {
		return options{}, errors.New(usage)
	}
	return result, nil
}

func readInterpretationInput(path string) (interpretation.Interpretation, bool, error) {
	if filepath.Ext(path) != ".json" && !startsWithJSONObject(path) {
		return interpretation.Interpretation{}, false, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return interpretation.Interpretation{}, true, err
	}
	defer file.Close()

	var value interpretation.Interpretation
	if err := json.NewDecoder(file).Decode(&value); err != nil {
		return interpretation.Interpretation{}, true, err
	}
	value.Normalize()
	if err := value.Validate(); err != nil {
		return interpretation.Interpretation{}, true, err
	}
	return value, true, nil
}

func startsWithJSONObject(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(string(buffer[:n])), "{")
}

func writeOutput(path string, write func(io.Writer) error) error {
	if path == "" {
		return write(os.Stdout)
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return write(file)
}

func visualNodeTerms(config yoloe.Config, optionValue string) ([]string, error) {
	if optionValue == "" {
		return config.VisualNodes, nil
	}

	text, err := prompt.Read(optionValue)
	if err != nil {
		return nil, err
	}

	return yoloe.ParseTerms(text)
}

func yoloeConfidence(config yoloe.Config, optionValue string) (float64, error) {
	if optionValue == "" {
		return config.Confidence, nil
	}
	return yoloe.ParseConfidence(optionValue)
}
