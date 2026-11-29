package main

import (
	"reflect"
	"testing"
)

func TestConfiguredModels(t *testing.T) {
	t.Setenv("JEEVES_MODELS", "one/model, two/model,one/model")
	t.Setenv("JEEVES_MODEL", "two/model")
	models, selected := configuredModels()
	if !reflect.DeepEqual(models, []string{"one/model", "two/model"}) || selected != "two/model" {
		t.Fatalf("models = %#v, selected = %q", models, selected)
	}

	t.Setenv("JEEVES_MODEL", "missing/model")
	models, selected = configuredModels()
	if selected != "one/model" {
		t.Fatalf("fallback model = %q", selected)
	}
}

func TestLoadSystemPromptPrecedence(t *testing.T) {
	t.Setenv("JEEVES_SYSTEM_PROMPT", "Inline prompt")
	t.Setenv("JEEVES_SYSTEM_PROMPT_FILE", "does-not-exist")
	prompt, err := loadSystemPrompt()
	if err != nil || prompt != "Inline prompt" {
		t.Fatalf("prompt = %q, err = %v", prompt, err)
	}

	t.Setenv("JEEVES_SYSTEM_PROMPT", "")
	t.Setenv("JEEVES_SYSTEM_PROMPT_FILE", "")
	prompt, err = loadSystemPrompt()
	if err != nil || prompt == "" {
		t.Fatalf("embedded prompt = %q, err = %v", prompt, err)
	}
}
