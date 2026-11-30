package main

import (
	"net/http"

	"github.com/stevedylandev/andromeda/pkg/auth"
	"github.com/stevedylandev/andromeda/pkg/darkmatter"
	"github.com/stevedylandev/andromeda/pkg/web"
)

func (a *App) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/", web.EmbeddedHandler(appFS, "static"))
	darkmatter.Mount(mux, "/assets")

	requireSession := func(next http.HandlerFunc) http.HandlerFunc {
		return a.Sessions.RequireSession("/login", next)
	}
	requireAPIKey := func(next http.HandlerFunc) http.HandlerFunc {
		return auth.RequireAPIKey(a.APIKey, next)
	}

	mux.HandleFunc("GET /login", a.loginGetHandler)
	mux.HandleFunc("POST /login", a.loginPostHandler)
	mux.HandleFunc("POST /logout", requireSession(a.logoutHandler))
	mux.HandleFunc("GET /{$}", requireSession(a.indexHandler))
	mux.HandleFunc("POST /conversations", requireSession(a.createConversationHandler))
	mux.HandleFunc("GET /conversations/{short_id}", requireSession(a.chatHandler))
	mux.HandleFunc("POST /conversations/{short_id}/delete", requireSession(a.deleteConversationHandler))
	mux.HandleFunc("POST /conversations/{short_id}/rename", requireSession(a.renameConversationHandler))
	mux.HandleFunc("POST /conversations/{short_id}/share", requireSession(a.shareConversationHandler))
	mux.HandleFunc("POST /conversations/{short_id}/messages", requireSession(a.sendMessageHandler))
	mux.HandleFunc("GET /conversations/{short_id}/messages/{message_id}/html", requireSession(a.messageHTMLHandler))

	// Public short link: /j/{short_id} serves a read-only view of a shared
	// conversation without a session.
	mux.HandleFunc("GET /j/{short_id}", a.publicChatHandler)

	mux.HandleFunc("GET /api/models", requireAPIKey(a.apiModels))
	mux.HandleFunc("GET /api/conversations", requireAPIKey(a.apiListConversations))
	mux.HandleFunc("POST /api/conversations", requireAPIKey(a.apiCreateConversation))
	mux.HandleFunc("GET /api/conversations/{short_id}/messages", requireAPIKey(a.apiListMessages))
	mux.HandleFunc("PATCH /api/conversations/{short_id}", requireAPIKey(a.apiUpdateConversation))
	mux.HandleFunc("DELETE /api/conversations/{short_id}", requireAPIKey(a.apiDeleteConversation))
	mux.HandleFunc("POST /api/conversations/{short_id}/messages", requireAPIKey(a.apiSendMessage))
	return mux
}
