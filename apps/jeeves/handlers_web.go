package main

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/stevedylandev/andromeda/pkg/auth"
	"github.com/stevedylandev/andromeda/pkg/web"
)

func (a *App) loginGetHandler(w http.ResponseWriter, r *http.Request) {
	if a.Sessions.HasValid(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	web.Render(a.Templates, w, "base", loginPageData{
		pageData: pageData{Page: "login-page", Title: "Sign in"},
		Error:    r.URL.Query().Get("error"),
	}, a.Log)
}

func (a *App) loginPostHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		web.RedirectWithError(w, r, "/login", "Invalid request")
		return
	}
	if !auth.SecureEqual(r.FormValue("password"), a.Password) {
		web.RedirectWithError(w, r, "/login", "Invalid password")
		return
	}
	token, err := a.Sessions.Create()
	if err != nil {
		a.Log.Error("create session failed", "err", err)
		web.RedirectWithError(w, r, "/login", "Server error")
		return
	}
	http.SetCookie(w, a.Sessions.SessionCookie(token))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(a.Sessions.CookieName); err == nil && cookie.Value != "" {
		a.Sessions.Delete(cookie.Value)
	}
	http.SetCookie(w, a.Sessions.ClearCookie())
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) indexHandler(w http.ResponseWriter, r *http.Request) {
	conversations, err := listConversations(a.DB)
	if err != nil {
		a.internalError(w, "list conversations", err)
		return
	}
	web.Render(a.Templates, w, "base", indexPageData{
		pageData:      pageData{Page: "index-page", Title: "Conversations", Authenticated: true},
		Conversations: conversations,
		Error:         r.URL.Query().Get("error"),
		Success:       r.URL.Query().Get("success"),
	}, a.Log)
}

func (a *App) createConversationHandler(w http.ResponseWriter, r *http.Request) {
	model := a.DefaultModel
	if model == "" && len(a.Models) > 0 {
		model = a.Models[0]
	}
	if model == "" {
		model = defaultModel
	}
	conversation, err := createConversation(a.DB, model)
	if err != nil {
		a.internalError(w, "create conversation", err)
		return
	}
	http.Redirect(w, r, "/conversations/"+conversation.ShortID, http.StatusSeeOther)
}

func (a *App) chatHandler(w http.ResponseWriter, r *http.Request) {
	conversation, err := getConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	conversations, err := listConversations(a.DB)
	if err != nil {
		a.internalError(w, "list conversations", err)
		return
	}
	messages, err := listMessages(a.DB, conversation.ID, false)
	if err != nil {
		a.internalError(w, "list messages", err)
		return
	}
	views := make([]messageView, 0, len(messages))
	for _, message := range messages {
		view, err := makeMessageView(message)
		if err != nil {
			a.internalError(w, "render markdown", err)
			return
		}
		views = append(views, view)
	}
	displayConversation := *conversation
	if !a.modelAvailable(displayConversation.Model) {
		displayConversation.Model = a.DefaultModel
	}
	web.Render(a.Templates, w, "base", chatPageData{
		pageData:      pageData{Page: "chat-page", Title: conversation.Title, ActiveID: conversation.ShortID, Authenticated: true},
		Conversations: conversations,
		Conversation:  displayConversation,
		Messages:      views,
		Models:        a.Models,
		Error:         r.URL.Query().Get("error"),
	}, a.Log)
}

func (a *App) deleteConversationHandler(w http.ResponseWriter, r *http.Request) {
	deleted, err := deleteConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "delete conversation", err)
		return
	}
	if !deleted {
		http.NotFound(w, r)
		return
	}
	web.RedirectWithSuccess(w, r, "/", "Conversation deleted")
}

func (a *App) renameConversationHandler(w http.ResponseWriter, r *http.Request) {
	shortID := r.PathValue("short_id")
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		web.RedirectWithError(w, r, "/conversations/"+shortID, "Enter a title")
		return
	}
	conversation, err := renameConversation(a.DB, shortID, title)
	if err != nil {
		a.internalError(w, "rename conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	web.RedirectWithSuccess(w, r, "/conversations/"+shortID, "Conversation renamed")
}

// shareConversationHandler toggles a conversation between public and private.
// Public conversations are readable by anyone at /j/{short_id}.
func (a *App) shareConversationHandler(w http.ResponseWriter, r *http.Request) {
	shortID := r.PathValue("short_id")
	conversation, err := getConversation(a.DB, shortID)
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	updated, err := setConversationPublic(a.DB, shortID, !conversation.Public)
	if err != nil {
		a.internalError(w, "share conversation", err)
		return
	}
	if updated.Public {
		web.RedirectWithSuccess(w, r, "/conversations/"+shortID, "Conversation is now public at /j/"+shortID)
		return
	}
	web.RedirectWithSuccess(w, r, "/conversations/"+shortID, "Conversation is now private")
}

// publicChatHandler renders the read-only public view of a conversation at
// /j/{short_id}. Private and missing conversations look identical (404) so
// the short links do not leak which IDs exist.
func (a *App) publicChatHandler(w http.ResponseWriter, r *http.Request) {
	conversation, err := getConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil || !conversation.Public {
		http.NotFound(w, r)
		return
	}
	messages, err := listMessages(a.DB, conversation.ID, false)
	if err != nil {
		a.internalError(w, "list messages", err)
		return
	}
	views := make([]messageView, 0, len(messages))
	for _, message := range messages {
		view, err := makeMessageView(message)
		if err != nil {
			a.internalError(w, "render markdown", err)
			return
		}
		views = append(views, view)
	}
	web.Render(a.Templates, w, "base", publicChatPageData{
		pageData:     pageData{Page: "public-chat-page", Title: conversation.Title},
		Conversation: *conversation,
		Messages:     views,
	}, a.Log)
}

func (a *App) messageHTMLHandler(w http.ResponseWriter, r *http.Request) {
	conversation, err := getConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("message_id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	message, err := getMessage(a.DB, id)
	if err != nil {
		a.internalError(w, "load message", err)
		return
	}
	if message == nil || message.ConversationID != conversation.ID {
		http.NotFound(w, r)
		return
	}
	view, err := makeMessageView(*message)
	if err != nil {
		a.internalError(w, "render markdown", err)
		return
	}
	var buf bytes.Buffer
	if err := a.Templates.ExecuteTemplate(&buf, "message-content", view); err != nil {
		a.internalError(w, "render message", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

func makeMessageView(message Message) (messageView, error) {
	view := messageView{Message: message}
	if message.Role == "assistant" {
		rendered, err := renderMarkdown(message.Content)
		if err != nil {
			return messageView{}, err
		}
		view.Rendered = rendered
	}
	return view, nil
}

func (a *App) internalError(w http.ResponseWriter, action string, err error) {
	a.Log.Error(action, "err", err)
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}
