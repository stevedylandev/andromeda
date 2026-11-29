package ai

import (
	"os"
	"strings"
)

const DefaultModel = "openai/gpt-5.2"

// ConfiguredModels reads JEEVES_MODELS (comma-separated allowlist) and
// JEEVES_MODEL (preferred default), returning the models and the default.
func ConfiguredModels() ([]string, string) {
	var models []string
	seen := make(map[string]bool)
	for _, value := range strings.Split(os.Getenv("JEEVES_MODELS"), ",") {
		model := strings.TrimSpace(value)
		if model != "" && !seen[model] {
			models = append(models, model)
			seen[model] = true
		}
	}

	preferred := strings.TrimSpace(os.Getenv("JEEVES_MODEL"))
	if len(models) == 0 {
		if preferred == "" {
			preferred = DefaultModel
		}
		models = []string{preferred}
	}
	if preferred == "" || !seen[preferred] {
		preferred = models[0]
	}
	return models, preferred
}
