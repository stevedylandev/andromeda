package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"
)

const (
	maxRequestBytes   = 32 << 20
	maxAttachmentSize = 10 << 20
	maxTextFileSize   = 200 * 1024
)

func (a *App) sendMessageHandler(w http.ResponseWriter, r *http.Request) {
	if a.OpenRouter == nil || strings.TrimSpace(a.OpenRouter.APIKey) == "" {
		http.Error(w, "OPENROUTER_API_KEY is not configured", http.StatusServiceUnavailable)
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

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "Invalid multipart request or attachments too large (32 MB maximum)", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	content := strings.TrimSpace(r.FormValue("content"))
	model := strings.TrimSpace(r.FormValue("model"))
	if model == "" {
		model = conversation.Model
	}
	if !a.modelAvailable(model) {
		http.Error(w, "Selected model is not available", http.StatusBadRequest)
		return
	}
	attachments, err := readAttachments(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if content == "" && len(attachments) == 0 {
		http.Error(w, "Enter a message or attach a file", http.StatusBadRequest)
		return
	}
	a.streamChatResponse(w, r, conversation, content, model, attachments)
}

// streamChatResponse runs the shared send-and-stream core used by both the
// web multipart handler and the JSON API handler: it locks the conversation,
// persists the user message, streams the assistant reply over SSE, and saves
// the completed assistant message.
func (a *App) streamChatResponse(w http.ResponseWriter, r *http.Request, conversation *Conversation, content, model string, attachments []Attachment) {
	unlock := a.lockConversation(conversation.ID)
	defer unlock()

	if err := updateConversationModel(a.DB, conversation.ID, model); err != nil {
		a.internalError(w, "update conversation model", err)
		return
	}
	conversation.Model = model
	if _, err := createMessage(a.DB, conversation.ID, "user", content, "", attachments); err != nil {
		a.internalError(w, "save user message", err)
		return
	}
	if conversation.Title == "New conversation" {
		conversation.Title = conversationTitle(content, attachments)
	}

	history, err := listMessages(a.DB, conversation.ID, true)
	if err != nil {
		a.internalError(w, "load conversation history", err)
		return
	}
	messages := buildChatMessages(a.SystemPrompt, history)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	var answer strings.Builder
	var reasoning strings.Builder
	emit := func(event streamEvent) error {
		switch event.Type {
		case "content":
			answer.WriteString(event.Text)
		case "reasoning":
			reasoning.WriteString(event.Text)
		}
		return writeSSE(w, flusher, event.Type, map[string]string{"text": event.Text})
	}

	streamErr := a.OpenRouter.StreamChat(r.Context(), model, messages, emit)
	if streamErr != nil && !errors.Is(streamErr, context.Canceled) && r.Context().Err() == nil {
		_ = writeSSE(w, flusher, "error", map[string]string{"error": streamErr.Error()})
	}

	var messageID int64
	if answer.Len() > 0 || reasoning.Len() > 0 {
		assistant, err := createMessage(a.DB, conversation.ID, "assistant", answer.String(), reasoning.String(), nil)
		if err != nil {
			a.Log.Error("save assistant message", "err", err)
			_ = writeSSE(w, flusher, "error", map[string]string{"error": "The response could not be saved"})
		} else {
			messageID = assistant.ID
		}
	}
	_ = writeSSE(w, flusher, "done", map[string]any{
		"message_id": messageID,
		"title":      conversation.Title,
	})
}

func (a *App) modelAvailable(model string) bool {
	for _, candidate := range a.Models {
		if model == candidate {
			return true
		}
	}
	return len(a.Models) == 0 && model != ""
}

func readAttachments(r *http.Request) ([]Attachment, error) {
	if r.MultipartForm == nil {
		return nil, nil
	}
	headers := r.MultipartForm.File["files"]
	attachments := make([]Attachment, 0, len(headers))
	for _, header := range headers {
		if header == nil || header.Filename == "" {
			continue
		}
		if header.Size > maxAttachmentSize {
			return nil, fmt.Errorf("%s exceeds the 10 MB attachment limit", header.Filename)
		}
		file, err := header.Open()
		if err != nil {
			return nil, fmt.Errorf("open attachment: %w", err)
		}
		data, readErr := io.ReadAll(io.LimitReader(file, maxAttachmentSize+1))
		closeErr := file.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read attachment: %w", readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close attachment: %w", closeErr)
		}
		if len(data) > maxAttachmentSize {
			return nil, fmt.Errorf("%s exceeds the 10 MB attachment limit", header.Filename)
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("%s is empty", header.Filename)
		}

		filename := cleanFilename(header.Filename)
		mimeType, err := attachmentMIME(filename, data)
		if err != nil {
			return nil, err
		}
		attachments = append(attachments, Attachment{
			Filename: filename,
			MIMEType: mimeType,
			Size:     int64(len(data)),
			Data:     data,
		})
	}
	return attachments, nil
}

func cleanFilename(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	runes := []rune(name)
	if len(runes) > 255 {
		return string(runes[:255])
	}
	return name
}

func attachmentMIME(filename string, data []byte) (string, error) {
	detected := http.DetectContentType(data)
	switch detected {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "application/pdf":
		return detected, nil
	}
	if len(data) > maxTextFileSize {
		return "", fmt.Errorf("%s exceeds the 200 KB text attachment limit", filename)
	}
	if !utf8.Valid(data) || bytes.ContainsRune(data, '\x00') {
		return "", fmt.Errorf("%s is not a supported image, PDF, or UTF-8 text file", filename)
	}
	return "text/plain; charset=utf-8", nil
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
