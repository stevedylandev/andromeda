package tui

import (
	"charm.land/bubbles/v2/key"
	sharedtui "github.com/stevedylandev/andromeda/pkg/tui"
)

type keyMap struct {
	sharedtui.KeyMap
	Compose         key.Binding
	Send            key.Binding
	Cancel          key.Binding
	CycleModel      key.Binding
	ToggleReasoning key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		KeyMap:          sharedtui.DefaultKeys(),
		Compose:         key.NewBinding(key.WithKeys("i", "enter"), key.WithHelp("i/⏎", "write")),
		Send:            key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("⌃s", "send")),
		Cancel:          key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		CycleModel:      key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "model")),
		ToggleReasoning: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reasoning")),
	}
}

func (k keyMap) ListHelp() []key.Binding {
	return []key.Binding{k.Open, k.Create, k.Delete, k.Refresh, k.Help, k.Quit}
}

func (k keyMap) ChatHelp() []key.Binding {
	return []key.Binding{k.Compose, k.CycleModel, k.ToggleReasoning, k.Copy, k.Back, k.Help}
}

func (k keyMap) ComposeHelp() []key.Binding {
	return []key.Binding{k.Send, k.Cancel}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Open, k.Back, k.Create, k.Delete, k.Refresh},
		{k.Compose, k.Send, k.Cancel, k.CycleModel, k.ToggleReasoning},
		{k.Copy, k.CopyLink, k.OpenBrowser, k.ScrollUp, k.ScrollDown},
		{k.Help, k.Quit},
	}
}
