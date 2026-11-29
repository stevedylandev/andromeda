package main

import (
	"github.com/stevedylandev/andromeda/apps/jeeves/internal/ai"
	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
)

const openRouterBaseURL = ai.OpenRouterBaseURL

type (
	openRouterClient = ai.Client
	serverTool       = ai.ServerTool
	chatRequest      = ai.ChatRequest
	chatMessage      = ai.ChatMessage
	contentPart      = ai.ContentPart
	imageURL         = ai.ImageURL
	fileData         = ai.FileData
	streamEvent      = ai.StreamEvent
	thinkSplitter    = ai.ThinkSplitter
)

func configuredTools(value string) []serverTool {
	return ai.ConfiguredTools(value)
}

func buildChatMessages(systemPrompt string, history []store.Message) []chatMessage {
	return ai.BuildChatMessages(systemPrompt, history)
}
