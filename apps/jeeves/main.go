package main

import (
	"fmt"
	"html/template"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/stevedylandev/andromeda/pkg/auth"
	"github.com/stevedylandev/andromeda/pkg/config"
	"github.com/stevedylandev/andromeda/pkg/sqlite"
)

const defaultModel = "openai/gpt-5.2"

func main() {
	config.LoadDotEnv(".env")
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	db, err := sqlite.Open(config.Getenv("JEEVES_DB_PATH", "jeeves.sqlite"), schema)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	sessions := &auth.Store{
		DB:           db,
		CookieName:   "jeeves_session",
		CookieSecure: config.GetenvBool("COOKIE_SECURE", false),
	}
	if err := sessions.EnsureSchema(); err != nil {
		log.Fatal(err)
	}
	sessions.PruneExpired()

	prompt, err := loadSystemPrompt()
	if err != nil {
		log.Fatal(err)
	}

	tmpl := template.Must(template.New("jeeves").Funcs(template.FuncMap{
		"formatTime": formatTime,
	}).ParseFS(appFS, "templates/*.html"))

	password := config.Getenv("JEEVES_PASSWORD", "changeme")
	if password == "changeme" {
		logger.Warn("JEEVES_PASSWORD not set, using default 'changeme'")
	}
	apiKey := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
	if apiKey == "" {
		logger.Warn("OPENROUTER_API_KEY not set; sending messages will fail")
	}
	models, selectedDefault := configuredModels()

	app := &App{
		DB:           db,
		Log:          logger,
		Templates:    tmpl,
		Sessions:     sessions,
		Password:     password,
		CookieSecure: sessions.CookieSecure,
		Models:       models,
		DefaultModel: selectedDefault,
		SystemPrompt: prompt,
		OpenRouter: &openRouterClient{
			APIKey:     apiKey,
			BaseURL:    openRouterBaseURL,
			HTTPClient: &http.Client{},
			Tools:      configuredTools(os.Getenv("JEEVES_TOOLS")),
		},
	}

	addr := config.Getenv("HOST", "127.0.0.1") + ":" + config.Getenv("PORT", "3000")
	logger.Info("jeeves server running", "addr", addr)
	if err := http.ListenAndServe(addr, app.routes()); err != nil {
		log.Fatal(err)
	}
}

func configuredModels() ([]string, string) {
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
			preferred = defaultModel
		}
		models = []string{preferred}
	}
	if preferred == "" || !seen[preferred] {
		preferred = models[0]
	}
	return models, preferred
}

func loadSystemPrompt() (string, error) {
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
	data, err := appFS.ReadFile("prompt.md")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func formatTime(value string) string {
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.UTC)
	if err != nil {
		return value
	}
	return parsed.Format("Jan 2, 15:04")
}
