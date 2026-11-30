package tui

import (
	"context"

	sharedtui "github.com/stevedylandev/andromeda/pkg/tui"
)

type modelsLoadedMsg struct {
	Models  []string
	Default string
	Err     error
}

type conversationsLoadedMsg struct {
	Conversations []Conversation
	Err           error
}

type conversationCreatedMsg struct {
	Conversation *Conversation
	Err          error
}

type conversationDeletedMsg struct {
	ShortID string
	Err     error
}

type conversationRenamedMsg struct {
	Conversation *Conversation
	Err          error
}

type conversationPublicMsg struct {
	Conversation *Conversation
	Err          error
}

type messagesLoadedMsg struct {
	ShortID  string
	Messages []Message
	Err      error
}

// streamResult is one item on a streaming response's channel: either a
// content/reasoning delta or the terminal done marker.
type streamResult struct {
	event StreamEvent
	title string
	err   error
	done  bool
}

type streamStartedMsg struct {
	shortID string
	ch      <-chan streamResult
	cancel  context.CancelFunc
}

type streamDeltaMsg struct {
	event StreamEvent
}

type streamDoneMsg struct {
	title string
	err   error
}

type (
	statusMsg      = sharedtui.StatusMsg
	clearStatusMsg = sharedtui.ClearStatusMsg
)
