package tui

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
)

type composeModel struct {
	ta textarea.Model
}

func newComposeModel() composeModel {
	ta := textarea.New()
	ta.Placeholder = "Message Jeeves..."
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.SetHeight(3)
	return composeModel{ta: ta}
}

func (c composeModel) Update(msg tea.Msg) (composeModel, tea.Cmd) {
	var cmd tea.Cmd
	c.ta, cmd = c.ta.Update(msg)
	return c, cmd
}

func (c composeModel) View() string { return c.ta.View() }

func (c *composeModel) Focus() tea.Cmd { return c.ta.Focus() }
func (c *composeModel) Blur()          { c.ta.Blur() }

func (c *composeModel) SetSize(w int) { c.ta.SetWidth(max(w, 1)) }

func (c *composeModel) Value() string { return strings.TrimSpace(c.ta.Value()) }
func (c *composeModel) Reset()        { c.ta.SetValue("") }
