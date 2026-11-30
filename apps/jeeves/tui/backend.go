package tui

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/ai"
	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
	"github.com/stevedylandev/andromeda/pkg/config"
)

type Conversation = store.Conversation
type Message = store.Message

// StreamEvent is a single streamed content or reasoning fragment.
type StreamEvent = ai.StreamEvent

// Backend is the seam between the TUI and a jeeves deployment. LocalBackend
// talks to SQLite and OpenRouter directly; RemoteBackend uses the JSON/SSE
// API of a running jeeves server.
type Backend interface {
	Models() ([]string, string, error)
	ListConversations() ([]Conversation, error)
	CreateConversation(model string) (*Conversation, error)
	DeleteConversation(shortID string) (bool, error)
	RenameConversation(shortID, title string) (*Conversation, error)
	SetConversationPublic(shortID string, public bool) (*Conversation, error)
	Messages(shortID string) ([]Message, error)
	// SendMessage streams the assistant reply through emit and returns the
	// conversation title once the stream completes.
	SendMessage(ctx context.Context, shortID, content, model string, emit func(StreamEvent) error) (string, error)
	RemoteURL() string
	Close() error
}

type LocalBackend struct {
	DB           *sql.DB
	AI           *ai.Client
	SystemPrompt string
	ModelList    []string
	DefaultModel string
}

func (b *LocalBackend) Models() ([]string, string, error) {
	return b.ModelList, b.DefaultModel, nil
}

func (b *LocalBackend) ListConversations() ([]Conversation, error) {
	return store.ListConversations(b.DB)
}

func (b *LocalBackend) CreateConversation(model string) (*Conversation, error) {
	return store.CreateConversation(b.DB, model)
}

func (b *LocalBackend) DeleteConversation(shortID string) (bool, error) {
	return store.DeleteConversation(b.DB, shortID)
}

func (b *LocalBackend) RenameConversation(shortID, title string) (*Conversation, error) {
	return store.RenameConversation(b.DB, shortID, title)
}

func (b *LocalBackend) SetConversationPublic(shortID string, public bool) (*Conversation, error) {
	return store.SetConversationPublic(b.DB, shortID, public)
}

func (b *LocalBackend) Messages(shortID string) ([]Message, error) {
	conversation, err := store.GetConversation(b.DB, shortID)
	if err != nil || conversation == nil {
		return nil, err
	}
	return store.ListMessages(b.DB, conversation.ID, false)
}

func (b *LocalBackend) SendMessage(ctx context.Context, shortID, content, model string, emit func(StreamEvent) error) (string, error) {
	if b.AI == nil || strings.TrimSpace(b.AI.APIKey) == "" {
		return "", errors.New("OPENROUTER_API_KEY is not configured")
	}
	conversation, err := store.GetConversation(b.DB, shortID)
	if err != nil {
		return "", err
	}
	if conversation == nil {
		return "", errors.New("conversation not found")
	}
	if model == "" {
		model = conversation.Model
	}
	if err := store.UpdateConversationModel(b.DB, conversation.ID, model); err != nil {
		return "", err
	}
	if _, err := store.CreateMessage(b.DB, conversation.ID, "user", content, "", nil); err != nil {
		return "", err
	}
	title := conversation.Title
	if title == "New conversation" {
		title = store.ConversationTitle(content, nil)
	}

	history, err := store.ListMessages(b.DB, conversation.ID, true)
	if err != nil {
		return title, err
	}
	messages := ai.BuildChatMessages(b.SystemPrompt, history)

	var answer strings.Builder
	var reasoning strings.Builder
	streamErr := b.AI.StreamChat(ctx, model, messages, func(event StreamEvent) error {
		switch event.Type {
		case "content":
			answer.WriteString(event.Text)
		case "reasoning":
			reasoning.WriteString(event.Text)
		}
		return emit(event)
	})
	if answer.Len() > 0 || reasoning.Len() > 0 {
		if _, err := store.CreateMessage(b.DB, conversation.ID, "assistant", answer.String(), reasoning.String(), nil); err != nil && streamErr == nil {
			streamErr = errors.New("the response could not be saved")
		}
	}
	return title, streamErr
}

func (b *LocalBackend) RemoteURL() string { return "" }
func (b *LocalBackend) Close() error      { return b.DB.Close() }

type RemoteBackend struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func (r *RemoteBackend) RemoteURL() string { return r.BaseURL }
func (r *RemoteBackend) Close() error      { return nil }

func (r *RemoteBackend) newRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.BaseURL, "/")+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.APIKey != "" {
		req.Header.Set("x-api-key", r.APIKey)
	}
	return req, nil
}

func (r *RemoteBackend) do(method, path string, body any, out any) error {
	req, err := r.newRequest(context.Background(), method, path, body)
	if err != nil {
		return err
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (r *RemoteBackend) Models() ([]string, string, error) {
	var out struct {
		Models  []string `json:"models"`
		Default string   `json:"default"`
	}
	if err := r.do("GET", "/api/models", nil, &out); err != nil {
		return nil, "", err
	}
	return out.Models, out.Default, nil
}

func (r *RemoteBackend) ListConversations() ([]Conversation, error) {
	var out []Conversation
	if err := r.do("GET", "/api/conversations", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *RemoteBackend) CreateConversation(model string) (*Conversation, error) {
	var out Conversation
	if err := r.do("POST", "/api/conversations", map[string]string{"model": model}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *RemoteBackend) DeleteConversation(shortID string) (bool, error) {
	req, err := r.newRequest(context.Background(), "DELETE", "/api/conversations/"+shortID, nil)
	if err != nil {
		return false, err
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return false, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return true, nil
}

// patchConversation sends a PATCH /api/conversations/{short_id} request and
// decodes the updated conversation.
func (r *RemoteBackend) patchConversation(shortID string, body any) (*Conversation, error) {
	req, err := r.newRequest(context.Background(), http.MethodPatch, "/api/conversations/"+shortID, body)
	if err != nil {
		return nil, err
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var out Conversation
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *RemoteBackend) RenameConversation(shortID, title string) (*Conversation, error) {
	return r.patchConversation(shortID, map[string]string{"title": title})
}

func (r *RemoteBackend) SetConversationPublic(shortID string, public bool) (*Conversation, error) {
	return r.patchConversation(shortID, map[string]any{"public": public})
}

func (r *RemoteBackend) Messages(shortID string) ([]Message, error) {
	var out []Message
	if err := r.do("GET", "/api/conversations/"+shortID+"/messages", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *RemoteBackend) SendMessage(ctx context.Context, shortID, content, model string, emit func(StreamEvent) error) (string, error) {
	req, err := r.newRequest(ctx, "POST", "/api/conversations/"+shortID+"/messages",
		map[string]string{"content": content, "model": model})
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return "", fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}

	var title string
	var eventName string
	var dataLines []string
	dispatch := func() error {
		defer func() { eventName, dataLines = "", nil }()
		if len(dataLines) == 0 {
			return nil
		}
		data := strings.Join(dataLines, "\n")
		switch eventName {
		case "content", "reasoning":
			var payload struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(data), &payload); err != nil {
				return fmt.Errorf("decode stream: %w", err)
			}
			if payload.Text != "" {
				return emit(StreamEvent{Type: eventName, Text: payload.Text})
			}
		case "done":
			var payload struct {
				Title string `json:"title"`
			}
			if err := json.Unmarshal([]byte(data), &payload); err == nil {
				title = payload.Title
			}
		case "error":
			var payload struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(data), &payload); err == nil && payload.Error != "" {
				return errors.New(payload.Error)
			}
			return errors.New("stream failed")
		}
		return nil
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch {
		case line == "":
			if err := dispatch(); err != nil {
				return title, err
			}
		case strings.HasPrefix(line, ":"):
			continue
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			dataLines = append(dataLines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		return title, err
	}
	if err := dispatch(); err != nil {
		return title, err
	}
	return title, nil
}

type Options struct {
	RemoteURL string
	APIKey    string
	DBPath    string
}

func ParseArgs(args []string) Options {
	opts := Options{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "--remote" || a == "-r") && i+1 < len(args):
			opts.RemoteURL = args[i+1]
			i++
		case strings.HasPrefix(a, "--remote="):
			opts.RemoteURL = strings.TrimPrefix(a, "--remote=")
		case (a == "--api-key" || a == "-k") && i+1 < len(args):
			opts.APIKey = args[i+1]
			i++
		case strings.HasPrefix(a, "--api-key="):
			opts.APIKey = strings.TrimPrefix(a, "--api-key=")
		case a == "--db" && i+1 < len(args):
			opts.DBPath = args[i+1]
			i++
		}
	}
	return opts
}

func ResolveBackend(opts Options) (Backend, error) {
	cfg, _ := LoadConfig()

	remoteURL := opts.RemoteURL
	if remoteURL == "" {
		remoteURL = os.Getenv("JEEVES_REMOTE_URL")
	}
	apiKey := opts.APIKey
	if apiKey == "" {
		apiKey = os.Getenv("JEEVES_API_KEY")
	}
	if apiKey == "" {
		apiKey = cfg.APIKey
	}

	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = config.Getenv("JEEVES_DB_PATH", "jeeves.sqlite")
	}

	useRemote := remoteURL != ""
	if !useRemote && opts.DBPath == "" {
		if _, err := os.Stat(dbPath); err != nil && cfg.RemoteURL != "" {
			remoteURL = cfg.RemoteURL
			useRemote = true
		}
	}

	if useRemote {
		return &RemoteBackend{
			BaseURL: remoteURL,
			APIKey:  apiKey,
			Client:  &http.Client{},
		}, nil
	}

	config.LoadDotEnv(".env")
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	prompt, err := ai.LoadSystemPrompt()
	if err != nil {
		db.Close()
		return nil, err
	}
	models, defaultModel := ai.ConfiguredModels()
	return &LocalBackend{
		DB:           db,
		SystemPrompt: prompt,
		ModelList:    models,
		DefaultModel: defaultModel,
		AI: &ai.Client{
			APIKey:     strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")),
			BaseURL:    ai.OpenRouterBaseURL,
			HTTPClient: &http.Client{},
			Tools:      ai.ConfiguredTools(os.Getenv("JEEVES_TOOLS")),
		},
	}, nil
}
