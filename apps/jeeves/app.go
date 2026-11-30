package main

import (
	"database/sql"
	"embed"
	"html/template"
	"log/slog"
	"sync"

	"github.com/stevedylandev/andromeda/pkg/auth"
)

//go:embed templates/*.html static/*
var appFS embed.FS

type App struct {
	DB           *sql.DB
	Log          *slog.Logger
	Templates    *template.Template
	Sessions     *auth.Store
	Password     string
	APIKey       string
	CookieSecure bool
	Models       []string
	DefaultModel string
	SystemPrompt string
	OpenRouter   *openRouterClient

	locksMu sync.Mutex
	locks   map[int64]*sync.Mutex
}

func (a *App) lockConversation(id int64) func() {
	a.locksMu.Lock()
	if a.locks == nil {
		a.locks = make(map[int64]*sync.Mutex)
	}
	lock := a.locks[id]
	if lock == nil {
		lock = &sync.Mutex{}
		a.locks[id] = lock
	}
	a.locksMu.Unlock()

	lock.Lock()
	return lock.Unlock
}

type pageData struct {
	Page          string
	Title         string
	ActiveID      string
	Authenticated bool
}

type loginPageData struct {
	pageData
	Error string
}

type indexPageData struct {
	pageData
	Conversations []Conversation
	Error         string
	Success       string
}

type chatPageData struct {
	pageData
	Conversations []Conversation
	Conversation  Conversation
	Messages      []messageView
	Models        []string
	Error         string
}

type publicChatPageData struct {
	pageData
	Conversation Conversation
	Messages     []messageView
}

type messageView struct {
	Message
	Rendered template.HTML
}
