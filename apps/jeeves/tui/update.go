package tui

import (
	"context"
	"errors"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	sharedtui "github.com/stevedylandev/andromeda/pkg/tui"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ready = true
		m.applyLayout()
		return m, nil

	case modelsLoadedMsg:
		if msg.Err != nil {
			return m, m.setStatus("models: "+msg.Err.Error(), false)
		}
		m.models = msg.Models
		m.defaultModel = msg.Default
		return m, nil

	case conversationsLoadedMsg:
		m.loading = false
		if msg.Err != nil {
			return m, m.setStatus("load: "+msg.Err.Error(), false)
		}
		cmd := m.list.SetConversations(msg.Conversations)
		if m.current != nil {
			for _, c := range msg.Conversations {
				if c.ShortID == m.current.ShortID {
					updated := c
					m.current = &updated
					break
				}
			}
		}
		return m, cmd

	case conversationCreatedMsg:
		if msg.Err != nil {
			return m, m.setStatus("create: "+msg.Err.Error(), false)
		}
		m.current = msg.Conversation
		m.selectedModel = msg.Conversation.Model
		m.chat.SetMessages(nil)
		m.state = stateCompose
		return m, tea.Batch(loadConversationsCmd(m.backend), m.compose.Focus())

	case conversationDeletedMsg:
		if msg.Err != nil {
			return m, m.setStatus("delete: "+msg.Err.Error(), false)
		}
		if m.current != nil && m.current.ShortID == msg.ShortID {
			m.current = nil
			m.chat.Clear()
		}
		m.state = stateList
		return m, tea.Batch(loadConversationsCmd(m.backend), m.setStatus("deleted", true))

	case conversationRenamedMsg:
		if msg.Err != nil {
			return m, m.setStatus("rename: "+msg.Err.Error(), false)
		}
		if msg.Conversation == nil {
			return m, tea.Batch(loadConversationsCmd(m.backend), m.setStatus("conversation not found", false))
		}
		if m.current != nil && m.current.ShortID == msg.Conversation.ShortID {
			updated := *msg.Conversation
			m.current = &updated
		}
		return m, tea.Batch(loadConversationsCmd(m.backend), m.setStatus("renamed", true))

	case conversationPublicMsg:
		if msg.Err != nil {
			return m, m.setStatus("share: "+msg.Err.Error(), false)
		}
		if msg.Conversation == nil {
			return m, m.setStatus("conversation not found", false)
		}
		if m.current != nil && m.current.ShortID == msg.Conversation.ShortID {
			updated := *msg.Conversation
			m.current = &updated
		}
		cmds := []tea.Cmd{loadConversationsCmd(m.backend)}
		if msg.Conversation.Public && m.isRemote {
			cmds = append(cmds, sharedtui.CopyToClipboardCmd(
				shareURL(m.backend.RemoteURL(), msg.Conversation.ShortID), "shared — link copied"))
		} else if msg.Conversation.Public {
			cmds = append(cmds, m.setStatus("public", true))
		} else {
			cmds = append(cmds, m.setStatus("private", true))
		}
		return m, tea.Batch(cmds...)

	case messagesLoadedMsg:
		if msg.Err != nil {
			return m, m.setStatus("messages: "+msg.Err.Error(), false)
		}
		if m.current != nil && m.current.ShortID == msg.ShortID {
			m.chat.SetMessages(msg.Messages)
		}
		return m, nil

	case streamStartedMsg:
		m.streaming = true
		m.streamingID = msg.shortID
		m.streamCh = msg.ch
		m.streamCancel = msg.cancel
		return m, waitStreamCmd(msg.ch)

	case streamDeltaMsg:
		if !m.streaming {
			return m, nil
		}
		if m.current != nil && m.current.ShortID == m.streamingID {
			m.chat.AppendDelta(msg.event)
		}
		return m, waitStreamCmd(m.streamCh)

	case streamDoneMsg:
		m.streaming = false
		m.streamCancel = nil
		cmds := []tea.Cmd{loadConversationsCmd(m.backend)}
		if m.current != nil && m.current.ShortID == m.streamingID {
			cmds = append(cmds, loadMessagesCmd(m.backend, m.current.ShortID))
		}
		if msg.err != nil {
			if errors.Is(msg.err, context.Canceled) {
				cmds = append(cmds, m.setStatus("aborted", true))
			} else {
				cmds = append(cmds, m.setStatus("stream: "+msg.err.Error(), false))
			}
		}
		return m, tea.Batch(cmds...)

	case statusMsg:
		return m, m.setStatus(msg.Text, msg.OK)

	case clearStatusMsg:
		if time.Now().Before(m.statusUntil) {
			return m, nil
		}
		m.status = ""
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	var cmd tea.Cmd
	switch m.state {
	case stateList:
		m.list, cmd = m.list.Update(msg)
	case stateChat:
		m.chat, cmd = m.chat.Update(msg)
	case stateCompose:
		m.compose, cmd = m.compose.Update(msg)
	case stateRename:
		m.rename, cmd = m.rename.Update(msg)
	}
	return m, cmd
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		if m.streamCancel != nil {
			m.streamCancel()
		}
		return m, tea.Quit
	}

	if m.confirmDelete {
		switch msg.String() {
		case "y", "Y":
			m.confirmDelete = false
			c, ok := m.list.Selected()
			if !ok {
				return m, nil
			}
			return m, deleteConversationCmd(m.backend, c.ShortID)
		case "n", "N", "esc", "q":
			m.confirmDelete = false
		}
		return m, nil
	}

	if m.showHelp {
		if key.Matches(msg, m.keys.Help) || msg.String() == "esc" || msg.String() == "q" {
			m.showHelp = false
		}
		return m, nil
	}

	switch m.state {
	case stateList:
		return m.handleListKey(msg)
	case stateChat:
		return m.handleChatKey(msg)
	case stateCompose:
		return m.handleComposeKey(msg)
	case stateRename:
		return m.handleRenameKey(msg)
	}
	return m, nil
}

func (m Model) handleListKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.list.IsFiltering() {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Open):
		return m.openSelected()
	case key.Matches(msg, m.keys.Create):
		return m, createConversationCmd(m.backend, m.defaultModel)
	case key.Matches(msg, m.keys.Delete):
		if _, ok := m.list.Selected(); ok {
			m.confirmDelete = true
		}
		return m, nil
	case key.Matches(msg, m.keys.Rename):
		c, ok := m.list.Selected()
		if !ok {
			return m, nil
		}
		m.state = stateRename
		m.renameFrom = stateList
		return m, m.rename.Start(c.ShortID, c.Title)
	case key.Matches(msg, m.keys.Share):
		c, ok := m.list.Selected()
		if !ok {
			return m, nil
		}
		return m, setConversationPublicCmd(m.backend, c.ShortID, !c.Public)
	case key.Matches(msg, m.keys.Refresh):
		m.loading = true
		return m, loadConversationsCmd(m.backend)
	case key.Matches(msg, m.keys.CopyLink):
		if !m.isRemote {
			return m, m.setStatus("local mode: no link", false)
		}
		if c, ok := m.list.Selected(); ok {
			if c.Public {
				return m, sharedtui.CopyToClipboardCmd(shareURL(m.backend.RemoteURL(), c.ShortID), "copied share link")
			}
			return m, sharedtui.CopyToClipboardCmd(conversationURL(m.backend.RemoteURL(), c.ShortID), "copied link")
		}
		return m, nil
	case key.Matches(msg, m.keys.OpenBrowser):
		if !m.isRemote {
			return m, nil
		}
		if c, ok := m.list.Selected(); ok {
			return m, sharedtui.OpenURLCmd(conversationURL(m.backend.RemoteURL(), c.ShortID))
		}
		return m, nil
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
		return m, nil
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m Model) handleChatKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	streamingCurrent := m.streaming && m.current != nil && m.current.ShortID == m.streamingID

	switch {
	case msg.String() == "esc" && streamingCurrent:
		if m.streamCancel != nil {
			m.streamCancel()
		}
		return m, m.setStatus("aborting...", true)
	case key.Matches(msg, m.keys.Quit), key.Matches(msg, m.keys.Back):
		m.state = stateList
		return m, nil
	case key.Matches(msg, m.keys.Compose):
		if m.current == nil {
			return m, nil
		}
		m.state = stateCompose
		return m, m.compose.Focus()
	case key.Matches(msg, m.keys.CycleModel):
		return m.cycleModel()
	case key.Matches(msg, m.keys.ToggleReasoning):
		m.chat.ToggleReasoning()
		return m, nil
	case key.Matches(msg, m.keys.Rename):
		if m.current == nil {
			return m, nil
		}
		m.state = stateRename
		m.renameFrom = stateChat
		return m, m.rename.Start(m.current.ShortID, m.current.Title)
	case key.Matches(msg, m.keys.Share):
		if m.current == nil {
			return m, nil
		}
		return m, setConversationPublicCmd(m.backend, m.current.ShortID, !m.current.Public)
	case key.Matches(msg, m.keys.Copy):
		content := m.chat.LastAssistantContent()
		if content == "" {
			return m, nil
		}
		return m, sharedtui.CopyToClipboardCmd(content, "copied reply")
	case key.Matches(msg, m.keys.CopyLink):
		if !m.isRemote {
			return m, m.setStatus("local mode: no link", false)
		}
		if m.current != nil {
			if m.current.Public {
				return m, sharedtui.CopyToClipboardCmd(shareURL(m.backend.RemoteURL(), m.current.ShortID), "copied share link")
			}
			return m, sharedtui.CopyToClipboardCmd(conversationURL(m.backend.RemoteURL(), m.current.ShortID), "copied link")
		}
		return m, nil
	case key.Matches(msg, m.keys.OpenBrowser):
		if !m.isRemote || m.current == nil {
			return m, nil
		}
		return m, sharedtui.OpenURLCmd(conversationURL(m.backend.RemoteURL(), m.current.ShortID))
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
		return m, nil
	}

	var cmd tea.Cmd
	m.chat, cmd = m.chat.Update(msg)
	return m, cmd
}

func (m Model) handleComposeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Send):
		if m.current == nil {
			m.state = stateChat
			return m, nil
		}
		content := m.compose.Value()
		if content == "" {
			return m, nil
		}
		if m.streaming && m.current.ShortID == m.streamingID {
			return m, m.setStatus("reply in progress", false)
		}
		m.chat.AppendUserEcho(content)
		m.compose.Reset()
		m.compose.Blur()
		m.state = stateChat
		return m, sendMessageCmd(m.backend, m.current.ShortID, content, m.selectedModel)
	case key.Matches(msg, m.keys.Cancel):
		m.compose.Blur()
		m.state = stateChat
		return m, nil
	}

	var cmd tea.Cmd
	m.compose, cmd = m.compose.Update(msg)
	return m, cmd
}

func (m Model) handleRenameKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.rename.Blur()
		m.rename.Reset()
		m.state = m.renameFrom
		return m, nil
	case "enter":
		title := m.rename.Value()
		if title == "" {
			return m, m.setStatus("enter a title", false)
		}
		shortID := m.rename.ShortID()
		m.rename.Blur()
		m.rename.Reset()
		m.state = m.renameFrom
		return m, renameConversationCmd(m.backend, shortID, title)
	}

	var cmd tea.Cmd
	m.rename, cmd = m.rename.Update(msg)
	return m, cmd
}

func (m Model) openSelected() (tea.Model, tea.Cmd) {
	c, ok := m.list.Selected()
	if !ok {
		return m, nil
	}
	m.current = &c
	m.selectedModel = c.Model
	if m.defaultModel != "" && !containsString(m.models, m.selectedModel) {
		m.selectedModel = m.defaultModel
	}
	m.state = stateChat
	return m, loadMessagesCmd(m.backend, c.ShortID)
}

func (m Model) cycleModel() (tea.Model, tea.Cmd) {
	if m.current == nil || len(m.models) == 0 {
		return m, nil
	}
	next := m.models[0]
	for i, model := range m.models {
		if model == m.selectedModel {
			next = m.models[(i+1)%len(m.models)]
			break
		}
	}
	m.selectedModel = next
	return m, m.setStatus("model: "+next, true)
}

func (m *Model) applyLayout() {
	if !m.ready {
		return
	}
	listW := m.width * 25 / 100
	if listW < 24 {
		listW = 24
	}
	rightW := m.width - listW
	if rightW < 20 {
		rightW = 20
	}
	bodyH := m.height - 1
	if bodyH < 8 {
		bodyH = 8
	}

	m.list.SetSize(max(listW-paneFrameWidth(), 1), max(bodyH-paneFrameHeight(), 1))

	innerW := max(rightW-paneFrameWidth(), 1)
	chatH := max(bodyH-paneFrameHeight()-1-composerHeight, 1)
	m.chat.SetSize(innerW, chatH)
	m.compose.SetSize(max(innerW-paneFrameWidth(), 1))
}

func (m *Model) setStatus(text string, ok bool) tea.Cmd {
	m.status = text
	m.statusOK = ok
	m.statusUntil = time.Now().Add(2 * time.Second)
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}
