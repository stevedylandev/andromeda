package main

import (
	"net/http"
	"strings"

	"github.com/stevedylandev/andromeda/pkg/web"
)

func (a *App) apiListConversations(w http.ResponseWriter, r *http.Request) {
	conversations, err := listConversations(a.DB)
	if err != nil {
		a.internalError(w, "list conversations", err)
		return
	}
	if conversations == nil {
		conversations = []Conversation{}
	}
	web.WriteJSON(w, http.StatusOK, conversations)
}

type createConversationRequest struct {
	Model string `json:"model"`
}

func (a *App) apiCreateConversation(w http.ResponseWriter, r *http.Request) {
	var body createConversationRequest
	if !web.DecodeJSON(w, r, &body) {
		return
	}
	model := strings.TrimSpace(body.Model)
	if model == "" {
		model = a.DefaultModel
	}
	if model == "" && len(a.Models) > 0 {
		model = a.Models[0]
	}
	if model == "" {
		model = defaultModel
	}
	if !a.modelAvailable(model) {
		web.WriteError(w, http.StatusBadRequest, "Selected model is not available")
		return
	}
	conversation, err := createConversation(a.DB, model)
	if err != nil {
		a.internalError(w, "create conversation", err)
		return
	}
	web.WriteJSON(w, http.StatusCreated, conversation)
}

func (a *App) apiListMessages(w http.ResponseWriter, r *http.Request) {
	conversation, err := getConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	messages, err := listMessages(a.DB, conversation.ID, false)
	if err != nil {
		a.internalError(w, "list messages", err)
		return
	}
	if messages == nil {
		messages = []Message{}
	}
	web.WriteJSON(w, http.StatusOK, messages)
}

func (a *App) apiDeleteConversation(w http.ResponseWriter, r *http.Request) {
	deleted, err := deleteConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "delete conversation", err)
		return
	}
	if !deleted {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type updateConversationRequest struct {
	Title  string `json:"title"`
	Public *bool  `json:"public"`
}

func (a *App) apiUpdateConversation(w http.ResponseWriter, r *http.Request) {
	var body updateConversationRequest
	if !web.DecodeJSON(w, r, &body) {
		return
	}
	shortID := r.PathValue("short_id")
	title := strings.TrimSpace(body.Title)
	if title == "" && body.Public == nil {
		web.WriteError(w, http.StatusBadRequest, "Enter a title")
		return
	}
	conversation, err := getConversation(a.DB, shortID)
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	if title != "" {
		conversation, err = renameConversation(a.DB, shortID, title)
		if err != nil {
			a.internalError(w, "rename conversation", err)
			return
		}
		if conversation == nil {
			http.NotFound(w, r)
			return
		}
	}
	if body.Public != nil && conversation.Public != *body.Public {
		conversation, err = setConversationPublic(a.DB, shortID, *body.Public)
		if err != nil {
			a.internalError(w, "share conversation", err)
			return
		}
	}
	web.WriteJSON(w, http.StatusOK, conversation)
}

func (a *App) apiModels(w http.ResponseWriter, r *http.Request) {
	models := a.Models
	if models == nil {
		models = []string{}
	}
	web.WriteJSON(w, http.StatusOK, map[string]any{
		"models":  models,
		"default": a.DefaultModel,
	})
}

type sendMessageRequest struct {
	Content string `json:"content"`
	Model   string `json:"model"`
}

func (a *App) apiSendMessage(w http.ResponseWriter, r *http.Request) {
	if a.OpenRouter == nil || strings.TrimSpace(a.OpenRouter.APIKey) == "" {
		web.WriteError(w, http.StatusServiceUnavailable, "OPENROUTER_API_KEY is not configured")
		return
	}
	conversation, err := getConversation(a.DB, r.PathValue("short_id"))
	if err != nil {
		a.internalError(w, "load conversation", err)
		return
	}
	if conversation == nil {
		http.NotFound(w, r)
		return
	}
	var body sendMessageRequest
	if !web.DecodeJSON(w, r, &body) {
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		web.WriteError(w, http.StatusBadRequest, "Enter a message")
		return
	}
	model := strings.TrimSpace(body.Model)
	if model == "" {
		model = conversation.Model
	}
	if !a.modelAvailable(model) {
		web.WriteError(w, http.StatusBadRequest, "Selected model is not available")
		return
	}
	a.streamChatResponse(w, r, conversation, content, model, nil)
}
