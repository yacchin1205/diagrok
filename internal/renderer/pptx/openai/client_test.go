package openai

import (
	"strings"
	"testing"
)

func TestRenderMessageIncludesFeedbackOnlyWhenPresent(t *testing.T) {
	message := renderMessage("make slides", `{"nodes":[]}`, nil)
	if strings.Contains(message, "Validation feedback") {
		t.Fatalf("message should not include feedback:\n%s", message)
	}

	message = renderMessage("make slides", `{"nodes":[]}`, []string{"- Attempt 1 returned invalid PPTX drawing commands: slide 1 command text is required"})
	if !strings.Contains(message, "Validation feedback from previous attempts") {
		t.Fatalf("message should include feedback:\n%s", message)
	}
	if !strings.Contains(message, "slide 1 command text is required") {
		t.Fatalf("message should include validation error:\n%s", message)
	}
}
