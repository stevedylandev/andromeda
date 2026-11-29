package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// renameModalWidth caps the title input so the centered modal fits small
// terminals.
const renameModalWidth = 48

type renameModel struct {
	input   textinput.Model
	shortID string
}

func newRenameModel() renameModel {
	input := textinput.New()
	input.Placeholder = "Conversation title"
	input.CharLimit = 60
	input.Prompt = ""
	input.SetWidth(renameModalWidth)
	return renameModel{input: input}
}

func (r renameModel) Update(msg tea.Msg) (renameModel, tea.Cmd) {
	var cmd tea.Cmd
	r.input, cmd = r.input.Update(msg)
	return r, cmd
}

func (r renameModel) View() string { return r.input.View() }

// Start prefills the input with the conversation's current title and focuses it.
func (r *renameModel) Start(shortID, title string) tea.Cmd {
	r.shortID = shortID
	r.input.SetValue(title)
	r.input.CursorEnd()
	return r.input.Focus()
}

func (r *renameModel) Blur()          { r.input.Blur() }
func (r *renameModel) Reset()         { r.input.Reset(); r.shortID = "" }
func (r renameModel) Value() string   { return strings.TrimSpace(r.input.Value()) }
func (r renameModel) ShortID() string { return r.shortID }
