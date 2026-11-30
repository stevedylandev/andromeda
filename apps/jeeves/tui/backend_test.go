package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
	"github.com/stevedylandev/andromeda/pkg/sqlite"
)

func writeTestConfig(t *testing.T, dir, remoteURL, apiKey string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := SaveConfig(Config{RemoteURL: remoteURL, APIKey: apiKey}); err != nil {
		t.Fatalf("save config: %v", err)
	}
}

func TestResolveBackendUsesConfiguredRemoteWhenNoLocalDB(t *testing.T) {
	writeTestConfig(t, t.TempDir(), "https://chat.example.com", "secret")
	t.Setenv("JEEVES_REMOTE_URL", "")
	t.Setenv("JEEVES_API_KEY", "")
	t.Setenv("JEEVES_DB_PATH", filepath.Join(t.TempDir(), "missing.sqlite"))

	backend, err := ResolveBackend(Options{})
	if err != nil {
		t.Fatalf("resolve backend: %v", err)
	}
	defer backend.Close()

	remote, ok := backend.(*RemoteBackend)
	if !ok {
		t.Fatalf("expected remote backend, got %T", backend)
	}
	if remote.BaseURL != "https://chat.example.com" || remote.APIKey != "secret" {
		t.Fatalf("remote = %#v", remote)
	}
}

func TestResolveBackendExplicitDBOverridesConfiguredRemote(t *testing.T) {
	writeTestConfig(t, t.TempDir(), "https://chat.example.com", "secret")
	t.Setenv("JEEVES_REMOTE_URL", "")
	t.Setenv("JEEVES_API_KEY", "")

	backend, err := ResolveBackend(Options{DBPath: filepath.Join(t.TempDir(), "local.sqlite")})
	if err != nil {
		t.Fatalf("resolve backend: %v", err)
	}
	defer backend.Close()

	if _, ok := backend.(*LocalBackend); !ok {
		t.Fatalf("expected local backend, got %T", backend)
	}
}

func TestResolveBackendExplicitRemoteWins(t *testing.T) {
	writeTestConfig(t, t.TempDir(), "https://chat.example.com", "secret")
	t.Setenv("JEEVES_REMOTE_URL", "")
	t.Setenv("JEEVES_API_KEY", "")

	backend, err := ResolveBackend(Options{
		RemoteURL: "https://override.example.com",
		APIKey:    "override-key",
		DBPath:    filepath.Join(t.TempDir(), "local.sqlite"),
	})
	if err != nil {
		t.Fatalf("resolve backend: %v", err)
	}
	defer backend.Close()

	remote, ok := backend.(*RemoteBackend)
	if !ok {
		t.Fatalf("expected remote backend, got %T", backend)
	}
	if remote.BaseURL != "https://override.example.com" || remote.APIKey != "override-key" {
		t.Fatalf("remote = %#v", remote)
	}
}

func TestRemoteBackendAPIAndStream(t *testing.T) {
	conversation := Conversation{ID: 1, ShortID: "abc123", Title: "Greeting", Model: "test/model"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []string{"test/model"}, "default": "test/model"})
		case r.Method == "GET" && r.URL.Path == "/api/conversations":
			_ = json.NewEncoder(w).Encode([]Conversation{conversation})
		case r.Method == "POST" && r.URL.Path == "/api/conversations":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(conversation)
		case r.Method == "PATCH" && r.URL.Path == "/api/conversations/abc123":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("patch body = %#v, err = %v", body, err)
			}
			switch {
			case body["title"] == "Fresh title":
				renamed := conversation
				renamed.Title = "Fresh title"
				_ = json.NewEncoder(w).Encode(renamed)
			case body["public"] == true:
				shared := conversation
				shared.Public = true
				_ = json.NewEncoder(w).Encode(shared)
			default:
				t.Errorf("unexpected patch body = %#v", body)
			}
		case r.Method == "GET" && r.URL.Path == "/api/conversations/abc123/messages":
			_ = json.NewEncoder(w).Encode([]Message{{ID: 1, Role: "user", Content: "Hello"}})
		case r.Method == "DELETE" && r.URL.Path == "/api/conversations/abc123":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "POST" && r.URL.Path == "/api/conversations/abc123/messages":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["content"] != "Good evening" {
				t.Errorf("send body = %#v, err = %v", body, err)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: content\ndata: {\"text\":\"Very \"}\n\n")
			fmt.Fprint(w, "event: reasoning\ndata: {\"text\":\"Hmm.\"}\n\n")
			fmt.Fprint(w, "event: content\ndata: {\"text\":\"good, sir.\"}\n\n")
			fmt.Fprint(w, "event: done\ndata: {\"message_id\":2,\"title\":\"Good evening\"}\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	backend := &RemoteBackend{BaseURL: server.URL, APIKey: "secret", Client: server.Client()}

	models, def, err := backend.Models()
	if err != nil || def != "test/model" || len(models) != 1 {
		t.Fatalf("models = %v, %q, %v", models, def, err)
	}
	conversations, err := backend.ListConversations()
	if err != nil || len(conversations) != 1 || conversations[0].ShortID != "abc123" {
		t.Fatalf("conversations = %#v, %v", conversations, err)
	}
	created, err := backend.CreateConversation("test/model")
	if err != nil || created.ShortID != "abc123" {
		t.Fatalf("created = %#v, %v", created, err)
	}
	renamed, err := backend.RenameConversation("abc123", "Fresh title")
	if err != nil || renamed == nil || renamed.Title != "Fresh title" {
		t.Fatalf("renamed = %#v, %v", renamed, err)
	}
	missing, err := backend.RenameConversation("missing", "Fresh title")
	if err != nil || missing != nil {
		t.Fatalf("missing rename = %#v, %v", missing, err)
	}
	shared, err := backend.SetConversationPublic("abc123", true)
	if err != nil || shared == nil || !shared.Public {
		t.Fatalf("shared = %#v, %v", shared, err)
	}
	missingShare, err := backend.SetConversationPublic("missing", true)
	if err != nil || missingShare != nil {
		t.Fatalf("missing share = %#v, %v", missingShare, err)
	}
	messages, err := backend.Messages("abc123")
	if err != nil || len(messages) != 1 || messages[0].Content != "Hello" {
		t.Fatalf("messages = %#v, %v", messages, err)
	}

	var events []StreamEvent
	title, err := backend.SendMessage(context.Background(), "abc123", "Good evening", "test/model", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if title != "Good evening" {
		t.Fatalf("title = %q", title)
	}
	want := []StreamEvent{{Type: "content", Text: "Very "}, {Type: "reasoning", Text: "Hmm."}, {Type: "content", Text: "good, sir."}}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}

	deleted, err := backend.DeleteConversation("abc123")
	if err != nil || !deleted {
		t.Fatalf("deleted = %v, %v", deleted, err)
	}
}

func TestRemoteBackendStreamErrorEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: error\ndata: {\"error\":\"provider disconnected\"}\n\n")
	}))
	defer server.Close()
	backend := &RemoteBackend{BaseURL: server.URL, Client: server.Client()}
	_, err := backend.SendMessage(context.Background(), "abc123", "Hello", "test/model", func(StreamEvent) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "provider disconnected") {
		t.Fatalf("err = %v", err)
	}
}

func TestLocalBackendSendMessage(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"At your service, \",\"reasoning\":\"\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"sir.\",\"reasoning\":\"Noted.\"}}]}\n\n")
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	backendIface, err := ResolveBackend(Options{DBPath: filepath.Join(t.TempDir(), "local.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	local := backendIface.(*LocalBackend)
	defer local.Close()
	local.AI.BaseURL = upstream.URL
	local.AI.APIKey = "secret"
	local.AI.HTTPClient = upstream.Client()
	t.Setenv("OPENROUTER_API_KEY", "secret")

	conversation, err := local.CreateConversation("test/model")
	if err != nil {
		t.Fatal(err)
	}

	var events []StreamEvent
	title, err := local.SendMessage(context.Background(), conversation.ShortID, "Good evening", "test/model", func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if title != "Good evening" {
		t.Fatalf("title = %q", title)
	}
	if len(events) != 3 || events[0].Text != "At your service, " || events[1].Type != "reasoning" || events[2].Text != "sir." {
		t.Fatalf("events = %#v", events)
	}

	messages, err := local.Messages(conversation.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].Content != "At your service, sir." || messages[1].Reasoning != "Noted." {
		t.Fatalf("messages = %#v", messages)
	}
}

// stubBackend is an in-memory Backend for render/update smoke tests.
type stubBackend struct{}

func (stubBackend) Models() ([]string, string, error) {
	return []string{"test/model", "other/model"}, "test/model", nil
}
func (stubBackend) ListConversations() ([]Conversation, error) {
	return []Conversation{{ID: 1, ShortID: "abc123", Title: "Greeting", Model: "test/model"}}, nil
}
func (stubBackend) CreateConversation(model string) (*Conversation, error) {
	return &Conversation{ID: 2, ShortID: "new123", Title: "New conversation", Model: model}, nil
}
func (stubBackend) DeleteConversation(string) (bool, error) { return true, nil }
func (stubBackend) RenameConversation(shortID, _ string) (*Conversation, error) {
	return &Conversation{ID: 1, ShortID: shortID, Title: "Renamed", Model: "test/model"}, nil
}
func (stubBackend) SetConversationPublic(shortID string, public bool) (*Conversation, error) {
	return &Conversation{ID: 1, ShortID: shortID, Title: "Greeting", Model: "test/model", Public: public}, nil
}
func (stubBackend) Messages(string) ([]Message, error) {
	return []Message{
		{ID: 1, Role: "user", Content: "Hello Jeeves"},
		{ID: 2, Role: "assistant", Content: "**Good evening**, sir.", Reasoning: "A greeting."},
	}, nil
}
func (stubBackend) SendMessage(ctx context.Context, shortID, content, model string, emit func(StreamEvent) error) (string, error) {
	_ = emit(StreamEvent{Type: "content", Text: "Very good, sir."})
	return "Greeting", nil
}
func (stubBackend) RemoteURL() string { return "" }
func (stubBackend) Close() error      { return nil }

func TestComposeTypingDoesNotExit(t *testing.T) {
	m := newModel(stubBackend{})
	m.current = &Conversation{ShortID: "abc123", Model: "test/model"}
	m.state = stateCompose
	m.compose.Focus()

	var tm tea.Model = m
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	model := tm.(Model)

	for _, r := range "hello" {
		tm, _ = model.handleComposeKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		model = tm.(Model)
	}
	if model.state != stateCompose {
		t.Fatal("typing exited the composer")
	}
	if model.compose.Value() != "hello" {
		t.Fatalf("composed text = %q", model.compose.Value())
	}

	tm, _ = model.handleComposeKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	model = tm.(Model)
	if model.state != stateChat {
		t.Fatal("esc should return to the chat view")
	}
}

func TestModelStreamingAndRender(t *testing.T) {
	ctrlS := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}

	m := newModel(stubBackend{})
	var tm tea.Model = m

	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	model := tm.(Model)
	tm, _ = model.Update(conversationsLoadedMsg{Conversations: []Conversation{{ID: 1, ShortID: "abc123", Title: "Greeting", Model: "test/model"}}})
	model = tm.(Model)
	tm, _ = model.openSelected()
	model = tm.(Model)
	tm, _ = model.Update(messagesLoadedMsg{ShortID: "abc123", Messages: []Message{
		{ID: 1, Role: "user", Content: "Hello Jeeves"},
		{ID: 2, Role: "assistant", Content: "**Good evening**, sir.", Reasoning: "A greeting."},
	}})
	model = tm.(Model)
	model.chat.ToggleReasoning()

	// Empty input is ignored.
	tm, cmd := model.handleComposeKey(ctrlS)
	model = tm.(Model)
	if cmd != nil {
		t.Fatal("empty message should not send")
	}

	model.compose.ta.SetValue("Another question")
	tm, cmd = model.handleComposeKey(ctrlS)
	model = tm.(Model)
	if cmd == nil {
		t.Fatal("expected send command")
	}
	started, ok := cmd().(streamStartedMsg)
	if !ok {
		t.Fatalf("expected streamStartedMsg, got %T", cmd())
	}
	tm, cmd = model.Update(started)
	model = tm.(Model)
	if !model.streaming {
		t.Fatal("expected streaming state")
	}
	tm, cmd = model.Update(streamDeltaMsg{event: StreamEvent{Type: "content", Text: "Very good, sir."}})
	model = tm.(Model)
	view := model.View()
	if !strings.Contains(view.Content, "Very good, sir.") {
		t.Fatalf("streamed content missing from view: %q", view.Content)
	}
	if !strings.Contains(view.Content, "thinking") {
		t.Fatalf("reasoning block missing from view")
	}

	tm, _ = model.Update(streamDoneMsg{title: "Greeting"})
	model = tm.(Model)
	if model.streaming {
		t.Fatal("expected streaming to finish")
	}

	// The abort path must not panic or leave the stream marked active.
	model.compose.ta.SetValue("Third question")
	model.state = stateCompose
	tm, cmd = model.handleComposeKey(ctrlS)
	model = tm.(Model)
	started = cmd().(streamStartedMsg)
	tm, _ = model.Update(started)
	model = tm.(Model)
	model.streamCancel()
	deadline := time.After(2 * time.Second)
	for {
		result, ok := <-model.streamCh
		if !ok {
			t.Fatal("stream closed without done marker")
		}
		if result.done {
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for stream abort")
		default:
		}
	}
}

func TestLocalBackendRenameConversation(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "local.sqlite"), store.Schema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	backend := &LocalBackend{DB: db}

	conversation, err := backend.CreateConversation("test/model")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := backend.RenameConversation(conversation.ShortID, "  Fresh   title ")
	if err != nil || renamed == nil || renamed.Title != "Fresh title" {
		t.Fatalf("renamed = %#v, %v", renamed, err)
	}
	missing, err := backend.RenameConversation("missing000", "Fresh title")
	if err != nil || missing != nil {
		t.Fatalf("missing rename = %#v, %v", missing, err)
	}
}

func TestLocalBackendSetConversationPublic(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "local.sqlite"), store.Schema)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	backend := &LocalBackend{DB: db}

	conversation, err := backend.CreateConversation("test/model")
	if err != nil {
		t.Fatal(err)
	}
	if conversation.Public {
		t.Fatal("new conversations should default to private")
	}
	shared, err := backend.SetConversationPublic(conversation.ShortID, true)
	if err != nil || shared == nil || !shared.Public {
		t.Fatalf("shared = %#v, %v", shared, err)
	}
	loaded, err := backend.ListConversations()
	if err != nil || len(loaded) != 0 {
		t.Fatalf("empty conversation listed: %#v, %v", loaded, err)
	}
	private, err := backend.SetConversationPublic(conversation.ShortID, false)
	if err != nil || private == nil || private.Public {
		t.Fatalf("private = %#v, %v", private, err)
	}
	missing, err := backend.SetConversationPublic("missing000", true)
	if err != nil || missing != nil {
		t.Fatalf("missing share = %#v, %v", missing, err)
	}
}

func TestShareFlow(t *testing.T) {
	m := newModel(stubBackend{})
	var tm tea.Model = m

	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	model := tm.(Model)
	tm, _ = model.Update(conversationsLoadedMsg{Conversations: []Conversation{{ID: 1, ShortID: "abc123", Title: "Greeting", Model: "test/model"}}})
	model = tm.(Model)

	// p in the list view toggles the selected conversation public.
	tm, cmd := model.handleListKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	model = tm.(Model)
	if cmd == nil {
		t.Fatal("expected share command")
	}
	msg, ok := cmd().(conversationPublicMsg)
	if !ok {
		t.Fatalf("expected conversationPublicMsg, got %T", cmd())
	}
	if msg.Conversation == nil || !msg.Conversation.Public {
		t.Fatalf("shared = %#v", msg.Conversation)
	}

	tm, _ = model.Update(msg)
	model = tm.(Model)
	if model.status != "public" {
		t.Fatalf("status = %q", model.status)
	}

	// p in the chat view toggles the current conversation private again.
	tm, _ = model.openSelected()
	model = tm.(Model)
	model.current = &Conversation{ShortID: "abc123", Title: "Greeting", Model: "test/model", Public: true}
	tm, cmd = model.handleChatKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	model = tm.(Model)
	msg, ok = cmd().(conversationPublicMsg)
	if !ok || msg.Conversation == nil || msg.Conversation.Public {
		t.Fatalf("private msg = %#v", msg.Conversation)
	}
	tm, _ = model.Update(msg)
	model = tm.(Model)
	if model.status != "private" || model.current.Public {
		t.Fatalf("status = %q, current = %#v", model.status, model.current)
	}
}

func TestRenameFlow(t *testing.T) {
	m := newModel(stubBackend{})
	var tm tea.Model = m

	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	model := tm.(Model)
	tm, _ = model.Update(conversationsLoadedMsg{Conversations: []Conversation{{ID: 1, ShortID: "abc123", Title: "Greeting", Model: "test/model"}}})
	model = tm.(Model)
	tm, _ = model.openSelected()
	model = tm.(Model)
	if model.state != stateChat {
		t.Fatalf("open state = %v", model.state)
	}

	// R opens the rename modal prefilled with the current title.
	tm, _ = model.handleChatKey(tea.KeyPressMsg{Code: 'R', Text: "R"})
	model = tm.(Model)
	if model.state != stateRename || model.rename.Value() != "Greeting" {
		t.Fatalf("state = %v, title = %q", model.state, model.rename.Value())
	}
	if !strings.Contains(model.View().Content, "Rename conversation") {
		t.Fatalf("rename modal missing from view: %q", model.View().Content)
	}

	// Typing stays inside the modal; esc cancels back to the chat.
	tm, _ = model.handleRenameKey(tea.KeyPressMsg{Code: 'x', Text: "x"})
	model = tm.(Model)
	if model.state != stateRename || model.rename.Value() != "Greetingx" {
		t.Fatalf("typed state = %v, title = %q", model.state, model.rename.Value())
	}
	tm, _ = model.handleRenameKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	model = tm.(Model)
	if model.state != stateChat || model.rename.Value() != "" {
		t.Fatalf("cancel state = %v, title = %q", model.state, model.rename.Value())
	}

	// A blank title keeps the modal open with an error status.
	tm, _ = model.handleChatKey(tea.KeyPressMsg{Code: 'R', Text: "R"})
	model = tm.(Model)
	model.rename.input.SetValue("   ")
	tm, _ = model.handleRenameKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	model = tm.(Model)
	if model.state != stateRename || model.statusOK {
		t.Fatalf("blank state = %v, status = %q", model.state, model.status)
	}

	// Enter submits the rename command and the header picks up the new title.
	model.rename.input.SetValue("Fresh title")
	tm, cmd := model.handleRenameKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	model = tm.(Model)
	if model.state != stateChat {
		t.Fatalf("submit state = %v", model.state)
	}
	if cmd == nil {
		t.Fatal("expected rename command")
	}
	msg, ok := cmd().(conversationRenamedMsg)
	if !ok {
		t.Fatalf("expected conversationRenamedMsg, got %T", cmd())
	}

	tm, _ = model.Update(msg)
	model = tm.(Model)
	if model.current == nil || model.current.Title != "Renamed" {
		t.Fatalf("current = %#v", model.current)
	}
	if !strings.Contains(model.View().Content, "Renamed") {
		t.Fatalf("renamed title missing from view: %q", model.View().Content)
	}
}
