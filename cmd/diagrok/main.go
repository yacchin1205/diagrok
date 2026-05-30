package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"diagrok/internal/config"
	"diagrok/internal/detector/ocr"
	"diagrok/internal/detector/yoloe"
	"diagrok/internal/interpretation"
	"diagrok/internal/interpreter"
	"diagrok/internal/interpreter/openai"
	"diagrok/internal/prompt"
)

const usage = "usage: diagrok <image> --prompt <text|@file> [" + yoloe.VisualNodesOption + " <text|@file>] [" + yoloe.ConfidenceOption + " <number>] [-o <json>]"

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

	imagePath := options.image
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

	structuredInterpreter := openai.NewClient(os.Getenv("OPENAI_API_KEY"), cfg.OpenAI)
	interpretation, err := interpretWithValidation(ctx, structuredInterpreter, interpreter.Input{
		ImagePath: imagePath,
		Prompt:    userPrompt,
		Nodes:     nodes,
	}, maxInterpretationAttempts)
	if err != nil {
		return err
	}

	if options.output == "" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(interpretation)
	}

	file, err := os.Create(options.output)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(interpretation)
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
	image           string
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
			if result.image != "" {
				return options{}, errors.New(usage)
			}
			result.image = arg
		}
	}
	if result.image == "" {
		return options{}, errors.New(usage)
	}
	return result, nil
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
