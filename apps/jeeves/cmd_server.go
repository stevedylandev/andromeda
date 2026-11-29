package main

import (
	"html/template"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/stevedylandev/andromeda/pkg/auth"
	"github.com/stevedylandev/andromeda/pkg/config"
	"github.com/stevedylandev/andromeda/pkg/sqlite"
)

func runServer(args []string) {
	config.LoadDotEnv(".env")
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	host := config.Getenv("HOST", "127.0.0.1")
	port := config.Getenv("PORT", "3000")
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--host":
			if i+1 < len(args) {
				host = args[i+1]
				i++
			}
		case "--port", "-p":
			if i+1 < len(args) {
				if _, err := strconv.Atoi(args[i+1]); err == nil {
					port = args[i+1]
				}
				i++
			}
		}
	}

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
		APIKey:       strings.TrimSpace(os.Getenv("JEEVES_API_KEY")),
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

	addr := host + ":" + port
	logger.Info("jeeves server running", "addr", addr)
	if err := http.ListenAndServe(addr, app.routes()); err != nil {
		log.Fatal(err)
	}
}
