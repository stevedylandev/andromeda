package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testAPIApp(t *testing.T, upstreamURL string) (*App, string) {
	t.Helper()
	db := testDB(t)
	app := &App{
		DB:           db,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		APIKey:       "api-secret",
		Models:       []string{"test/model"},
		DefaultModel: "test/model",
		SystemPrompt: "Jeeves system prompt",
	}
	if upstreamURL != "" {
		app.OpenRouter = &openRouterClient{APIKey: "secret", BaseURL: upstreamURL}
	}
	return app, "api-secret"
}

func apiRequest(t *testing.T, app *App, method, path, key string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	rec := httptest.NewRecorder()
	app.routes().ServeHTTP(rec, req)
	return rec
}

func TestAPIKeyAuth(t *testing.T) {
	app, key := testAPIApp(t, "")

	if rec := apiRequest(t, app, http.MethodGet, "/api/conversations", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d", rec.Code)
	}
	if rec := apiRequest(t, app, http.MethodGet, "/api/conversations", "wrong", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key status = %d", rec.Code)
	}
	app.APIKey = ""
	if rec := apiRequest(t, app, http.MethodGet, "/api/conversations", key, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("unconfigured key status = %d", rec.Code)
	}
}

func TestAPIConversationLifecycle(t *testing.T) {
	app, key := testAPIApp(t, "")

	rec := apiRequest(t, app, http.MethodGet, "/api/models", key, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "test/model") {
		t.Fatalf("models = %d %s", rec.Code, rec.Body.String())
	}

	rec = apiRequest(t, app, http.MethodPost, "/api/conversations", key, map[string]string{})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	var conversation Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &conversation); err != nil {
		t.Fatal(err)
	}
	if conversation.Model != "test/model" || conversation.ShortID == "" {
		t.Fatalf("conversation = %#v", conversation)
	}

	rec = apiRequest(t, app, http.MethodGet, "/api/conversations", key, nil)
	var conversations []Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &conversations); err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 0 {
		t.Fatalf("empty conversation should be hidden from the list: %#v", conversations)
	}

	rec = apiRequest(t, app, http.MethodGet, "/api/conversations/"+conversation.ShortID+"/messages", key, nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("messages = %d %s", rec.Code, rec.Body.String())
	}

	rec = apiRequest(t, app, http.MethodPost, "/api/conversations", key, map[string]string{"model": "other/model"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid model status = %d", rec.Code)
	}

	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/"+conversation.ShortID, key,
		map[string]string{"title": "  Tea   arrangements "})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename = %d %s", rec.Code, rec.Body.String())
	}
	var renamed Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &renamed); err != nil {
		t.Fatal(err)
	}
	if renamed.ShortID != conversation.ShortID || renamed.Title != "Tea arrangements" {
		t.Fatalf("renamed = %#v", renamed)
	}
	loaded, err := getConversation(app.DB, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Tea arrangements" {
		t.Fatalf("persisted title = %q", loaded.Title)
	}

	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/"+conversation.ShortID, key,
		map[string]string{"title": "   "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank rename status = %d", rec.Code)
	}

	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/missing000", key,
		map[string]string{"title": "Title"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing rename status = %d", rec.Code)
	}

	rec = apiRequest(t, app, http.MethodDelete, "/api/conversations/"+conversation.ShortID, key, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	rec = apiRequest(t, app, http.MethodDelete, "/api/conversations/"+conversation.ShortID, key, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing delete = %d", rec.Code)
	}
}

func TestAPISetConversationPublic(t *testing.T) {
	app, key := testAPIApp(t, "")
	conversation, err := createConversation(app.DB, "test/model")
	if err != nil {
		t.Fatal(err)
	}

	rec := apiRequest(t, app, http.MethodPatch, "/api/conversations/"+conversation.ShortID, key,
		map[string]any{"public": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("share = %d %s", rec.Code, rec.Body.String())
	}
	var shared Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &shared); err != nil {
		t.Fatal(err)
	}
	if !shared.Public {
		t.Fatalf("shared = %#v", shared)
	}
	loaded, err := getConversation(app.DB, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Public {
		t.Fatal("public flag not persisted")
	}

	// The flag can be combined with a rename in one request.
	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/"+conversation.ShortID, key,
		map[string]any{"title": "Fresh title", "public": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename + unshare = %d %s", rec.Code, rec.Body.String())
	}
	var updated Conversation
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Fresh title" || updated.Public {
		t.Fatalf("updated = %#v", updated)
	}

	// A request with nothing to update is rejected.
	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/"+conversation.ShortID, key, map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty patch status = %d", rec.Code)
	}

	rec = apiRequest(t, app, http.MethodPatch, "/api/conversations/missing000", key,
		map[string]any{"public": true})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing share status = %d", rec.Code)
	}
}

func TestAPISendMessageStreamsSSE(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeTestChunk(w, "At your service, ", "A brief pause.")
		writeTestChunk(w, "sir.", "")
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	app, key := testAPIApp(t, upstream.URL)
	conversation, err := createConversation(app.DB, "test/model")
	if err != nil {
		t.Fatal(err)
	}

	rec := apiRequest(t, app, http.MethodPost, "/api/conversations/"+conversation.ShortID+"/messages", key,
		map[string]string{"content": "Good evening"})
	if rec.Code != http.StatusOK {
		t.Fatalf("send = %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"event: content", "event: reasoning", "event: done", "At your service, "} {
		if !strings.Contains(body, want) {
			t.Fatalf("stream missing %q: %s", want, body)
		}
	}

	messages, err := listMessages(app.DB, conversation.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].Content != "At your service, sir." || messages[1].Reasoning != "A brief pause." {
		t.Fatalf("saved messages = %#v", messages)
	}
	loaded, err := getConversation(app.DB, conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "Good evening" {
		t.Fatalf("title = %q", loaded.Title)
	}

	conversations, err := listConversations(app.DB)
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 || conversations[0].ShortID != conversation.ShortID {
		t.Fatalf("list after first message = %#v", conversations)
	}

	rec = apiRequest(t, app, http.MethodPost, "/api/conversations/"+conversation.ShortID+"/messages", key,
		map[string]string{"content": "   "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty message status = %d", rec.Code)
	}
}
