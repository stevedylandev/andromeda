package ai

import (
	"encoding/base64"
	"mime"
	"path"
	"strings"

	"github.com/stevedylandev/andromeda/apps/jeeves/internal/store"
)

// BuildChatMessages converts persisted history into OpenRouter chat messages.
// Assistant reasoning is never replayed; user attachments are inlined on
// every turn so later requests keep their full context.
func BuildChatMessages(systemPrompt string, history []store.Message) []ChatMessage {
	messages := make([]ChatMessage, 0, len(history)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		messages = append(messages, ChatMessage{Role: "system", Content: systemPrompt})
	}
	for _, message := range history {
		if message.Role == "assistant" {
			messages = append(messages, ChatMessage{Role: "assistant", Content: message.Content})
			continue
		}

		text := message.Content
		parts := make([]ContentPart, 0, len(message.Attachments)+1)
		for _, attachment := range message.Attachments {
			dataURL := "data:" + mime.TypeByExtension(path.Ext(attachment.Filename)) + ";base64,"
			if attachment.MIMEType != "" {
				dataURL = "data:" + attachment.MIMEType + ";base64,"
			}
			dataURL += base64.StdEncoding.EncodeToString(attachment.Data)

			switch {
			case strings.HasPrefix(attachment.MIMEType, "image/"):
				parts = append(parts, ContentPart{
					Type:     "image_url",
					ImageURL: &ImageURL{URL: dataURL, Detail: "auto"},
				})
			case attachment.MIMEType == "application/pdf":
				parts = append(parts, ContentPart{
					Type: "file",
					File: &FileData{Filename: attachment.Filename, FileData: dataURL},
				})
			default:
				text += "\n\n" + fencedAttachment(attachment.Filename, string(attachment.Data))
			}
		}
		if text != "" {
			parts = append([]ContentPart{{Type: "text", Text: text}}, parts...)
		}
		messages = append(messages, ChatMessage{Role: "user", Content: parts})
	}
	return messages
}

func fencedAttachment(filename, content string) string {
	language := strings.TrimPrefix(path.Ext(filename), ".")
	fence := "```"
	for strings.Contains(content, fence) {
		fence += "`"
	}
	return filename + "\n" + fence + language + "\n" + content + "\n" + fence
}
