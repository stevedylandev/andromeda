package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildChatMessages(t *testing.T) {
	history := []Message{
		{Role: "user", Content: "Inspect these", Attachments: []Attachment{
			{Filename: "image.png", MIMEType: "image/png", Data: []byte("image")},
			{Filename: "document.pdf", MIMEType: "application/pdf", Data: []byte("pdf")},
			{Filename: "main.go", MIMEType: "text/plain; charset=utf-8", Data: []byte("package main")},
		}},
		{Role: "assistant", Content: "Answer", Reasoning: "Do not replay this"},
	}
	messages := buildChatMessages("System prompt", history)
	if len(messages) != 3 || messages[0].Role != "system" {
		t.Fatalf("messages = %#v", messages)
	}
	parts, ok := messages[1].Content.([]contentPart)
	if !ok || len(parts) != 3 {
		t.Fatalf("user content = %#v", messages[1].Content)
	}
	if parts[0].Type != "text" || !strings.Contains(parts[0].Text, "```go\npackage main\n```") {
		t.Fatalf("text part = %#v", parts[0])
	}
	if parts[1].Type != "image_url" || !strings.HasPrefix(parts[1].ImageURL.URL, "data:image/png;base64,") {
		t.Fatalf("image part = %#v", parts[1])
	}
	if parts[2].Type != "file" || !strings.HasPrefix(parts[2].File.FileData, "data:application/pdf;base64,") {
		t.Fatalf("file part = %#v", parts[2])
	}
	encoded, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("Do not replay this")) {
		t.Fatal("reasoning was included in OpenRouter history")
	}
}

func TestAttachmentMIME(t *testing.T) {
	if got, err := attachmentMIME("note.txt", []byte("plain text")); err != nil || got != "text/plain; charset=utf-8" {
		t.Fatalf("text MIME = %q, err = %v", got, err)
	}
	if _, err := attachmentMIME("binary.dat", []byte{0, 1, 2}); err == nil {
		t.Fatal("expected binary attachment to be rejected")
	}
	if _, err := attachmentMIME("large.txt", bytes.Repeat([]byte("a"), maxTextFileSize+1)); err == nil {
		t.Fatal("expected oversized text attachment to be rejected")
	}
}

func TestSendMessageAndRenderHTML(t *testing.T) {
	var upstreamRequest chatRequest
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&upstreamRequest); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		writeTestChunk(w, "Very good, ", "A moment's consideration.")
		writeTestChunk(w, "sir.", "")
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	db := testDB(t)
	conversation, err := createConversation(db, "test/model")
	if err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("jeeves").Funcs(template.FuncMap{"formatTime": formatTime}).ParseFS(appFS, "templates/*.html"))
	app := &App{
		DB:           db,
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		Templates:    tmpl,
		Models:       []string{"test/model"},
		SystemPrompt: "Jeeves system prompt",
		OpenRouter:   &openRouterClient{APIKey: "secret", BaseURL: upstream.URL, HTTPClient: upstream.Client()},
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("content", "Hello")
	_ = writer.WriteField("model", "test/model")
	file, err := writer.CreateFormFile("files", "note.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("attached text"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/conversations/"+conversation.ShortID+"/messages", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("short_id", conversation.ShortID)
	response := httptest.NewRecorder()
	app.sendMessageHandler(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "event: content") || !strings.Contains(response.Body.String(), "event: done") {
		t.Fatalf("stream = %s", response.Body.String())
	}
	if len(upstreamRequest.Messages) != 2 || upstreamRequest.Messages[0].Content != "Jeeves system prompt" {
		t.Fatalf("upstream messages = %#v", upstreamRequest.Messages)
	}

	messages, err := listMessages(db, conversation.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].Content != "Very good, sir." || messages[1].Reasoning != "A moment's consideration." {
		t.Fatalf("saved messages = %#v", messages)
	}
	if len(messages[0].Attachments) != 1 || string(messages[0].Attachments[0].Data) != "attached text" {
		t.Fatalf("saved attachments = %#v", messages[0].Attachments)
	}

	htmlReq := httptest.NewRequest(http.MethodGet, "/html", nil)
	htmlReq.SetPathValue("short_id", conversation.ShortID)
	htmlReq.SetPathValue("message_id", fmt.Sprint(messages[1].ID))
	htmlResponse := httptest.NewRecorder()
	app.messageHTMLHandler(htmlResponse, htmlReq)
	if htmlResponse.Code != http.StatusOK || !strings.Contains(htmlResponse.Body.String(), "<p>Very good, sir.</p>") {
		t.Fatalf("rendered message = %d %s", htmlResponse.Code, htmlResponse.Body.String())
	}
	if !strings.Contains(htmlResponse.Body.String(), "<summary>Thinking...</summary>") {
		t.Fatalf("reasoning missing from HTML: %s", htmlResponse.Body.String())
	}
}

func TestMarkdownDoesNotRenderRawHTML(t *testing.T) {
	rendered, err := renderMarkdown(`Hello <script>alert("x")</script>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rendered), "<script>") {
		t.Fatalf("unsafe HTML rendered: %s", rendered)
	}
}
