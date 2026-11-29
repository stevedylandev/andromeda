package tui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
)

type sessionState uint8

const (
	stateList sessionState = iota
	stateChat
	stateCompose
	stateRename
)

type Model struct {
	backend  Backend
	isRemote bool

	state   sessionState
	list    listModel
	chat    chatModel
	compose composeModel
	rename  renameModel

	models       []string
	defaultModel string

	current       *Conversation
	selectedModel string
	renameFrom    sessionState

	streaming    bool
	streamingID  string
	streamCh     <-chan streamResult
	streamCancel context.CancelFunc

	width, height int
	ready         bool
	loading       bool

	showHelp      bool
	confirmDelete bool

	status      string
	statusOK    bool
	statusUntil time.Time

	help help.Model
	keys keyMap
}

func newModel(backend Backend) Model {
	return Model{
		backend:  backend,
		isRemote: backend.RemoteURL() != "",
		state:    stateList,
		list:     newListModel(nil),
		chat:     newChatModel(),
		compose:  newComposeModel(),
		rename:   newRenameModel(),
		help:     help.New(),
		keys:     defaultKeys(),
		loading:  true,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestWindowSize, loadConversationsCmd(m.backend), loadModelsCmd(m.backend))
}
