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
	"diagrok/internal/interpreter"
	"diagrok/internal/interpreter/openai"
	"diagrok/internal/prompt"
)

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

	imagePath := options.image
	ocrDetector := ocr.New(cfg.OCR)
	nodes, err := ocrDetector.Detect(ctx, imagePath)
	if err != nil {
		return err
	}

	structuredInterpreter := openai.NewClient(os.Getenv("OPENAI_API_KEY"), cfg.OpenAI)
	interpretation, err := structuredInterpreter.Interpret(ctx, interpreter.Input{
		ImagePath: imagePath,
		Prompt:    userPrompt,
		Nodes:     nodes,
	})
	if err != nil {
		return err
	}
	if err := interpretation.Validate(); err != nil {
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

type options struct {
	image  string
	prompt string
	output string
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
				return options{}, errors.New("usage: diagrok <image> --prompt <text|@file> [-o <json>]")
			}
			result.image = arg
		}
	}
	if result.image == "" {
		return options{}, errors.New("usage: diagrok <image> --prompt <text|@file> [-o <json>]")
	}
	return result, nil
}
