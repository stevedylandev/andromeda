package ai

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
)

//go:embed prompt.md
var defaultPrompt string

// LoadSystemPrompt resolves the system prompt from JEEVES_SYSTEM_PROMPT,
// then JEEVES_SYSTEM_PROMPT_FILE, then the embedded prompt.md.
func LoadSystemPrompt() (string, error) {
	if prompt := strings.TrimSpace(os.Getenv("JEEVES_SYSTEM_PROMPT")); prompt != "" {
		return prompt, nil
	}
	if path := strings.TrimSpace(os.Getenv("JEEVES_SYSTEM_PROMPT_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read JEEVES_SYSTEM_PROMPT_FILE: %w", err)
		}
		if prompt := strings.TrimSpace(string(data)); prompt != "" {
			return prompt, nil
		}
	}
	return strings.TrimSpace(defaultPrompt), nil
}
