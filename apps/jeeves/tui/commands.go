package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func loadModelsCmd(b Backend) tea.Cmd {
	return func() tea.Msg {
		models, def, err := b.Models()
		return modelsLoadedMsg{Models: models, Default: def, Err: err}
	}
}

func loadConversationsCmd(b Backend) tea.Cmd {
	return func() tea.Msg {
		list, err := b.ListConversations()
		return conversationsLoadedMsg{Conversations: list, Err: err}
	}
}

func createConversationCmd(b Backend, model string) tea.Cmd {
	return func() tea.Msg {
		conversation, err := b.CreateConversation(model)
		return conversationCreatedMsg{Conversation: conversation, Err: err}
	}
}

func deleteConversationCmd(b Backend, shortID string) tea.Cmd {
	return func() tea.Msg {
		_, err := b.DeleteConversation(shortID)
		return conversationDeletedMsg{ShortID: shortID, Err: err}
	}
}

func renameConversationCmd(b Backend, shortID, title string) tea.Cmd {
	return func() tea.Msg {
		conversation, err := b.RenameConversation(shortID, title)
		return conversationRenamedMsg{Conversation: conversation, Err: err}
	}
}

func setConversationPublicCmd(b Backend, shortID string, public bool) tea.Cmd {
	return func() tea.Msg {
		conversation, err := b.SetConversationPublic(shortID, public)
		return conversationPublicMsg{Conversation: conversation, Err: err}
	}
}

func loadMessagesCmd(b Backend, shortID string) tea.Cmd {
	return func() tea.Msg {
		messages, err := b.Messages(shortID)
		return messagesLoadedMsg{ShortID: shortID, Messages: messages, Err: err}
	}
}

// sendMessageCmd starts the streaming request on a goroutine and returns a
// streamStartedMsg carrying the event channel. The UI then drains the
// channel one event at a time via waitStreamCmd so deltas render as they
// arrive without blocking the event loop.
func sendMessageCmd(b Backend, shortID, content, model string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		ch := make(chan streamResult, 32)
		go func() {
			defer close(ch)
			title, err := b.SendMessage(ctx, shortID, content, model, func(event StreamEvent) error {
				select {
				case ch <- streamResult{event: event}:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			ch <- streamResult{title: title, err: err, done: true}
		}()
		return streamStartedMsg{shortID: shortID, ch: ch, cancel: cancel}
	}
}

func waitStreamCmd(ch <-chan streamResult) tea.Cmd {
	return func() tea.Msg {
		result, ok := <-ch
		if !ok {
			return nil
		}
		if result.done {
			return streamDoneMsg{title: result.title, err: result.err}
		}
		return streamDeltaMsg{event: result.event}
	}
}

func conversationURL(remoteBase, shortID string) string {
	if remoteBase == "" {
		return ""
	}
	return strings.TrimRight(remoteBase, "/") + "/conversations/" + shortID
}

// shareURL builds the public short link for a shared conversation, served
// without a session by the jeeves web UI.
func shareURL(remoteBase, shortID string) string {
	if remoteBase == "" {
		return ""
	}
	return strings.TrimRight(remoteBase, "/") + "/j/" + shortID
}
