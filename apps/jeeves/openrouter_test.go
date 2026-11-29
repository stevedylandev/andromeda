package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestThinkSplitterAcrossFragments(t *testing.T) {
	var splitter thinkSplitter
	var events []streamEvent
	for _, fragment := range []string{"Before <th", "ink>secret</th", "ink> after", " <", "think>again</think>"} {
		events = append(events, splitter.Push(fragment)...)
	}
	events = append(events, splitter.Flush()...)
	want := []streamEvent{
		{Type: "content", Text: "Before "},
		{Type: "reasoning", Text: "secret"},
		{Type: "content", Text: " after"},
		{Type: "content", Text: " "},
		{Type: "reasoning", Text: "again"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestThinkSplitterHandlesUnicode(t *testing.T) {
	var splitter thinkSplitter
	events := splitter.Push("K <THINK>consider</THINK> ✓")
	events = append(events, splitter.Flush()...)
	want := []streamEvent{
		{Type: "content", Text: "K "},
		{Type: "reasoning", Text: "consider"},
		{Type: "content", Text: " ✓"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestThinkSplitterFlushesIncompleteTag(t *testing.T) {
	var splitter thinkSplitter
	events := splitter.Push("Visible <th")
	events = append(events, splitter.Flush()...)
	want := []streamEvent{{Type: "content", Text: "Visible "}, {Type: "content", Text: "<th"}}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestOpenRouterStreamChat(t *testing.T) {
	var request chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-Title") != "Jeeves" {
			t.Errorf("X-Title header = %q", r.Header.Get("X-Title"))
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, ": OPENROUTER PROCESSING")
		writeTestChunk(w, "", "Consider.")
		writeTestChunk(w, "Hello <th", "")
		writeTestChunk(w, "ink>carefully</think>, sir.", "")
		fmt.Fprint(w, "data: {\"choices\":[]}\n\n")
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer server.Close()

	client := &openRouterClient{
		APIKey:     "secret",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
		Tools:      configuredTools("web_search, openrouter:datetime"),
	}
	var events []streamEvent
	err := client.StreamChat(context.Background(), "test/model", []chatMessage{{Role: "user", Content: "Hello"}}, func(event streamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []streamEvent{
		{Type: "reasoning", Text: "Consider."},
		{Type: "content", Text: "Hello "},
		{Type: "reasoning", Text: "carefully"},
		{Type: "content", Text: ", sir."},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	if !request.Stream || request.Model != "test/model" {
		t.Fatalf("unexpected request: %#v", request)
	}
	if len(request.Tools) != 2 || request.Tools[0].Type != "openrouter:web_search" || request.Tools[1].Type != "openrouter:datetime" {
		t.Fatalf("tools = %#v", request.Tools)
	}
}

func TestOpenRouterStreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `data: {"error":{"message":"provider disconnected"},"choices":[]}`)
	}))
	defer server.Close()
	client := &openRouterClient{APIKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
	err := client.StreamChat(context.Background(), "test/model", nil, func(streamEvent) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "provider disconnected") {
		t.Fatalf("error = %v", err)
	}
}

func TestOpenRouterUnexpectedEOF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestChunk(w, "partial", "")
	}))
	defer server.Close()
	client := &openRouterClient{APIKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
	var events []streamEvent
	err := client.StreamChat(context.Background(), "test/model", nil, func(event streamEvent) error {
		events = append(events, event)
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "ended unexpectedly") {
		t.Fatalf("error = %v", err)
	}
	if len(events) != 1 || events[0].Text != "partial" {
		t.Fatalf("events = %#v", events)
	}
}

func TestOpenRouterHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"invalid model"}}`)
	}))
	defer server.Close()
	client := &openRouterClient{APIKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
	err := client.StreamChat(context.Background(), "bad/model", nil, func(streamEvent) error { return nil })
	if err == nil || err.Error() != "invalid model" {
		t.Fatalf("error = %v", err)
	}
}

func writeTestChunk(w http.ResponseWriter, content, reasoning string) {
	payload, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{"content": content, "reasoning": reasoning}}},
	})
	fmt.Fprintf(w, "data: %s\n\n", payload)
}
