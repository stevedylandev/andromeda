// Package ai holds the OpenRouter streaming client shared by the jeeves
// web server and the terminal UI.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const OpenRouterBaseURL = "https://openrouter.ai/api/v1/chat/completions"

type Client struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
	Tools      []ServerTool
}

type ServerTool struct {
	Type string `json:"type"`
}

type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Tools    []ServerTool  `json:"tools,omitempty"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type ContentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
	File     *FileData `json:"file,omitempty"`
}

type ImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type FileData struct {
	Filename string `json:"filename"`
	FileData string `json:"file_data"`
}

type StreamEvent struct {
	Type string
	Text string
}

type completionChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			Reasoning string `json:"reasoning"`
		} `json:"delta"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func ConfiguredTools(value string) []ServerTool {
	var tools []ServerTool
	seen := make(map[string]bool)
	for _, item := range strings.Split(value, ",") {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if !strings.HasPrefix(name, "openrouter:") {
			name = "openrouter:" + name
		}
		if !seen[name] {
			tools = append(tools, ServerTool{Type: name})
			seen[name] = true
		}
	}
	return tools
}

func (c *Client) StreamChat(ctx context.Context, model string, messages []ChatMessage, emit func(StreamEvent) error) error {
	if strings.TrimSpace(c.APIKey) == "" {
		return errors.New("OPENROUTER_API_KEY is not configured")
	}
	payload, err := json.Marshal(ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true,
		Tools:    c.Tools,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("HTTP-Referer", "https://github.com/stevedylandev/andromeda")
	req.Header.Set("X-Title", "Jeeves")

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return httpError(resp)
	}

	splitter := &ThinkSplitter{}
	flushed := false
	flush := func() error {
		if flushed {
			return nil
		}
		flushed = true
		return emitStreamEvents(splitter.Flush(), emit)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	var dataLines []string
	dispatch := func() (bool, error) {
		if len(dataLines) == 0 {
			return false, nil
		}
		data := strings.Join(dataLines, "\n")
		dataLines = dataLines[:0]
		if strings.TrimSpace(data) == "[DONE]" {
			return true, flush()
		}

		var chunk completionChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return false, fmt.Errorf("decode OpenRouter stream: %w", err)
		}
		if chunk.Error != nil {
			message := strings.TrimSpace(chunk.Error.Message)
			if message == "" {
				message = "OpenRouter stream failed"
			}
			return false, errors.New(message)
		}
		if len(chunk.Choices) == 0 {
			return false, nil
		}
		delta := chunk.Choices[0].Delta
		if delta.Reasoning != "" {
			if err := emit(StreamEvent{Type: "reasoning", Text: delta.Reasoning}); err != nil {
				return false, err
			}
		}
		if delta.Content != "" {
			if err := emitStreamEvents(splitter.Push(delta.Content), emit); err != nil {
				return false, err
			}
		}
		return false, nil
	}

	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			done, err := dispatch()
			if err != nil {
				_ = flush()
				return err
			}
			if done {
				return nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := scanner.Err(); err != nil {
		_ = flush()
		return err
	}
	done, err := dispatch()
	if err != nil {
		_ = flush()
		return err
	}
	if !done {
		_ = flush()
		return errors.New("OpenRouter stream ended unexpectedly")
	}
	return nil
}

func httpError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil && strings.TrimSpace(payload.Error.Message) != "" {
		return errors.New(payload.Error.Message)
	}
	return fmt.Errorf("OpenRouter returned %s", resp.Status)
}

func emitStreamEvents(events []StreamEvent, emit func(StreamEvent) error) error {
	for _, event := range events {
		if event.Text == "" {
			continue
		}
		if err := emit(event); err != nil {
			return err
		}
	}
	return nil
}

type ThinkSplitter struct {
	buffer  string
	inThink bool
}

func (s *ThinkSplitter) Push(fragment string) []StreamEvent {
	s.buffer += fragment
	var events []StreamEvent
	for s.buffer != "" {
		tag := "<think>"
		eventType := "content"
		if s.inThink {
			tag = "</think>"
			eventType = "reasoning"
		}

		index := indexASCIIInsensitive(s.buffer, tag)
		if index >= 0 {
			if index > 0 {
				events = append(events, StreamEvent{Type: eventType, Text: s.buffer[:index]})
			}
			s.buffer = s.buffer[index+len(tag):]
			s.inThink = !s.inThink
			continue
		}

		keep := partialTagSuffix(s.buffer, tag)
		if keep < len(s.buffer) {
			events = append(events, StreamEvent{Type: eventType, Text: s.buffer[:len(s.buffer)-keep]})
		}
		s.buffer = s.buffer[len(s.buffer)-keep:]
		break
	}
	return events
}

func (s *ThinkSplitter) Flush() []StreamEvent {
	if s.buffer == "" {
		return nil
	}
	eventType := "content"
	if s.inThink {
		eventType = "reasoning"
	}
	event := StreamEvent{Type: eventType, Text: s.buffer}
	s.buffer = ""
	return []StreamEvent{event}
}

func indexASCIIInsensitive(value, tag string) int {
	if len(tag) == 0 {
		return 0
	}
	for start := 0; start+len(tag) <= len(value); start++ {
		matched := true
		for offset := 0; offset < len(tag); offset++ {
			if asciiLower(value[start+offset]) != asciiLower(tag[offset]) {
				matched = false
				break
			}
		}
		if matched {
			return start
		}
	}
	return -1
}

func partialTagSuffix(value, tag string) int {
	for length := min(len(tag)-1, len(value)); length > 0; length-- {
		if indexASCIIInsensitive(value[len(value)-length:], tag[:length]) == 0 {
			return length
		}
	}
	return 0
}

func asciiLower(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}
