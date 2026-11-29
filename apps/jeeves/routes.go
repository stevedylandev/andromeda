package main

import (
	"net/http"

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

	mux.HandleFunc("GET /login", a.loginGetHandler)
	mux.HandleFunc("POST /login", a.loginPostHandler)
	mux.HandleFunc("POST /logout", requireSession(a.logoutHandler))
	mux.HandleFunc("GET /{$}", requireSession(a.indexHandler))
	mux.HandleFunc("POST /conversations", requireSession(a.createConversationHandler))
	mux.HandleFunc("GET /conversations/{short_id}", requireSession(a.chatHandler))
	mux.HandleFunc("POST /conversations/{short_id}/delete", requireSession(a.deleteConversationHandler))
	mux.HandleFunc("POST /conversations/{short_id}/messages", requireSession(a.sendMessageHandler))
	mux.HandleFunc("GET /conversations/{short_id}/messages/{message_id}/html", requireSession(a.messageHTMLHandler))
	return mux
}
