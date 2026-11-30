package tui

import (
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	sharedtui "github.com/stevedylandev/andromeda/pkg/tui"
)

type conversationItem struct {
	conversation Conversation
}

func (c conversationItem) Title() string {
	title := c.conversation.Title
	if title == "" {
		title = c.conversation.ShortID
	}
	return title
}

func (c conversationItem) Description() string {
	if c.conversation.Public {
		return c.conversation.Model + " · public"
	}
	return c.conversation.Model
}

func (c conversationItem) FilterValue() string {
	return c.conversation.Title + " " + c.conversation.ShortID
}

type listModel struct {
	inner list.Model
}

func newListModel(conversations []Conversation) listModel {
	items := make([]list.Item, 0, len(conversations))
	for _, c := range conversations {
		items = append(items, conversationItem{conversation: c})
	}

	l := list.New(items, sharedtui.ANSIListDelegate(), 0, 0)
	l.Title = "conversations"
	l.Styles = sharedtui.ANSIListStyles()
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(true)
	l.DisableQuitKeybindings()

	return listModel{inner: l}
}

func (l listModel) Update(msg tea.Msg) (listModel, tea.Cmd) {
	var cmd tea.Cmd
	l.inner, cmd = l.inner.Update(msg)
	return l, cmd
}

func (l listModel) View() string { return l.inner.View() }

func (l *listModel) SetSize(w, h int) { l.inner.SetSize(w, h) }

func (l *listModel) SetConversations(conversations []Conversation) tea.Cmd {
	items := make([]list.Item, 0, len(conversations))
	for _, c := range conversations {
		items = append(items, conversationItem{conversation: c})
	}
	return l.inner.SetItems(items)
}

func (l listModel) Selected() (Conversation, bool) {
	it := l.inner.SelectedItem()
	if it == nil {
		return Conversation{}, false
	}
	c, ok := it.(conversationItem)
	if !ok {
		return Conversation{}, false
	}
	return c.conversation, true
}

func (l listModel) IsFiltering() bool {
	return l.inner.SettingFilter()
}

// SelectShortID moves the selection to the conversation with the given
// short ID, if present.
func (l *listModel) SelectShortID(shortID string) {
	for i, it := range l.inner.Items() {
		if c, ok := it.(conversationItem); ok && c.conversation.ShortID == shortID {
			l.inner.Select(i)
			return
		}
	}
}
