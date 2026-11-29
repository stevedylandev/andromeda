package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	userLabel       = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	assistantLabel  = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	reasoningStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Italic(true)
	emptyStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	attachmentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

type chatModel struct {
	vp       viewport.Model
	renderer *mdRenderer

	open     bool
	messages []Message

	streamContent   strings.Builder
	streamReasoning strings.Builder
	showReasoning   bool
}

func newChatModel() chatModel {
	return chatModel{vp: viewport.New(), renderer: newRenderer(80)}
}

func (c chatModel) Update(msg tea.Msg) (chatModel, tea.Cmd) {
	var cmd tea.Cmd
	c.vp, cmd = c.vp.Update(msg)
	return c, cmd
}

func (c chatModel) View() string { return c.vp.View() }

func (c *chatModel) SetSize(w, h int) {
	c.vp.SetWidth(w)
	c.vp.SetHeight(h)
	c.renderer.resize(w)
	c.rebuild(false)
}

func (c *chatModel) Clear() {
	c.open = false
	c.messages = nil
	c.resetStream()
	c.rebuild(false)
}

func (c *chatModel) SetMessages(messages []Message) {
	c.open = true
	c.messages = messages
	c.resetStream()
	c.rebuild(true)
}

// AppendUserEcho appends a just-sent user message so the transcript updates
// immediately; the next SetMessages replaces it with the persisted record.
func (c *chatModel) AppendUserEcho(content string) {
	c.messages = append(c.messages, Message{ID: -1, Role: "user", Content: content})
	c.resetStream()
	c.rebuild(true)
}

func (c *chatModel) AppendDelta(event StreamEvent) {
	switch event.Type {
	case "content":
		c.streamContent.WriteString(event.Text)
	case "reasoning":
		c.streamReasoning.WriteString(event.Text)
	}
	c.rebuild(true)
}

func (c *chatModel) ToggleReasoning() {
	c.showReasoning = !c.showReasoning
	c.rebuild(false)
}

func (c *chatModel) LastAssistantContent() string {
	for i := len(c.messages) - 1; i >= 0; i-- {
		if c.messages[i].Role == "assistant" && c.messages[i].Content != "" {
			return c.messages[i].Content
		}
	}
	return c.streamContent.String()
}

func (c *chatModel) resetStream() {
	c.streamContent.Reset()
	c.streamReasoning.Reset()
}

func (c *chatModel) wrap(text string) string {
	w := c.vp.Width()
	if w < 1 {
		return text
	}
	return lipgloss.NewStyle().Width(w).Render(text)
}

func (c *chatModel) rebuild(scroll bool) {
	var b strings.Builder
	if !c.open {
		b.WriteString(emptyStyle.Render(c.wrap("Select a conversation with enter, or press c to start a new one.")))
	} else {
		for _, message := range c.messages {
			b.WriteString(c.renderMessage(message))
		}
		if c.streamContent.Len() > 0 || c.streamReasoning.Len() > 0 {
			if c.showReasoning && c.streamReasoning.Len() > 0 {
				b.WriteString(reasoningStyle.Render(c.wrap("thinking\n"+c.streamReasoning.String())) + "\n")
			}
			b.WriteString(assistantLabel.Render("jeeves") + "\n")
			b.WriteString(c.wrap(c.streamContent.String()+" ▌") + "\n\n")
		}
		if len(c.messages) == 0 && c.streamContent.Len() == 0 && c.streamReasoning.Len() == 0 {
			b.WriteString(emptyStyle.Render(c.wrap("No messages yet. Press i to write, m to change model.")))
		}
	}
	c.vp.SetContent(b.String())
	if scroll {
		c.vp.GotoBottom()
	}
}

func (c *chatModel) renderMessage(message Message) string {
	var b strings.Builder
	if message.Role == "user" {
		b.WriteString(userLabel.Render("you") + "\n")
		b.WriteString(c.wrap(message.Content) + "\n")
	} else {
		b.WriteString(assistantLabel.Render("jeeves") + "\n")
		if message.ID > 0 {
			b.WriteString(c.renderer.render(strconv.FormatInt(message.ID, 10), message.Content))
		} else {
			b.WriteString(c.wrap(message.Content) + "\n")
		}
		if c.showReasoning && message.Reasoning != "" {
			b.WriteString(reasoningStyle.Render(c.wrap("thinking\n"+message.Reasoning)) + "\n")
		}
	}
	for _, attachment := range message.Attachments {
		b.WriteString(attachmentStyle.Render(fmt.Sprintf("📎 %s", attachment.Filename)) + "\n")
	}
	b.WriteString("\n")
	return b.String()
}
