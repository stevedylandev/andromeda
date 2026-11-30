package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	sharedtui "github.com/stevedylandev/andromeda/pkg/tui"
)

var (
	borderStyle      = sharedtui.Border(lipgloss.RoundedBorder())
	borderActive     = sharedtui.BorderActive(lipgloss.RoundedBorder())
	titleStyle       = sharedtui.TitleStyle
	statusOKStyle    = sharedtui.StatusOKStyle
	statusErrStyle   = sharedtui.StatusErrStyle
	hintStyle        = sharedtui.HintStyle
	modalStyle       = sharedtui.ModalStyle
	statusModalStyle = sharedtui.StatusModalStyle
)

// composerHeight is the composer box height: three textarea lines plus its
// top and bottom border.
const composerHeight = 5

func (m Model) View() tea.View {
	if !m.ready {
		return tea.View{Content: "loading...", AltScreen: true}
	}

	listW := m.width * 25 / 100
	if listW < 24 {
		listW = 24
	}
	rightW := m.width - listW
	bodyH := m.height - 1

	left := m.renderListPane(listW, bodyH)
	right := m.renderChatPane(rightW, bodyH)

	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	footer := m.renderFooter()
	base := lipgloss.JoinVertical(lipgloss.Left, body, footer)

	var overlays []*lipgloss.Layer
	if m.showHelp {
		overlays = append(overlays, centerLayer(m.width, m.height,
			modalStyle.Render(m.help.FullHelpView(m.keys.FullHelp())), 1))
	}
	if m.confirmDelete {
		name := ""
		if c, ok := m.list.Selected(); ok {
			name = c.Title
			if name == "" {
				name = c.ShortID
			}
		}
		overlays = append(overlays, centerLayer(m.width, m.height,
			modalStyle.Render(fmt.Sprintf("Delete %q?\n\ny / n", name)), 2))
	}
	if m.state == stateRename {
		overlays = append(overlays, centerLayer(m.width, m.height,
			modalStyle.Render("Rename conversation\n\n"+m.rename.View()), 2))
	}
	if m.status != "" {
		st := statusOKStyle
		if !m.statusOK {
			st = statusErrStyle
		}
		overlays = append(overlays, bottomCenterLayer(m.width, m.height,
			statusModalStyle.Render(st.Render(m.status)), 3))
	}

	content := base
	if len(overlays) > 0 {
		layers := append([]*lipgloss.Layer{lipgloss.NewLayer(base)}, overlays...)
		canvas := lipgloss.NewCanvas(m.width, m.height)
		canvas.Compose(lipgloss.NewCompositor(layers...))
		content = canvas.Render()
	}

	return tea.View{Content: content, AltScreen: true}
}

func (m Model) renderListPane(w, h int) string {
	style := borderStyle
	if m.state == stateList {
		style = borderActive
	}
	return style.Width(w).Height(h).Render(m.list.View())
}

func (m Model) renderChatPane(w, h int) string {
	style := borderStyle
	if m.state != stateList {
		style = borderActive
	}

	header := "jeeves"
	if m.current != nil {
		header = m.current.Title
		if m.selectedModel != "" {
			header += hintStyle.Render(" · " + m.selectedModel)
		}
		if m.current.Public {
			header += hintStyle.Render(" · public")
		}
		if m.streaming && m.current.ShortID == m.streamingID {
			header += hintStyle.Render(" · replying...")
		}
	}

	composerBox := borderStyle
	if m.state == stateCompose {
		composerBox = borderActive
	}
	composer := composerBox.Render(m.compose.View())

	inner := lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(header),
		m.chat.View(),
		composer,
	)
	return style.Width(w).Height(h).Render(inner)
}

func (m Model) renderFooter() string {
	mode := "local"
	if m.isRemote {
		mode = "remote " + m.backend.RemoteURL()
	}
	var hints string
	switch m.state {
	case stateChat:
		hints = m.help.ShortHelpView(m.keys.ChatHelp())
	case stateCompose:
		hints = m.help.ShortHelpView(m.keys.ComposeHelp())
	case stateRename:
		hints = m.help.ShortHelpView(m.keys.RenameHelp())
	default:
		hints = m.help.ShortHelpView(m.keys.ListHelp())
	}
	return hintStyle.Render(fmt.Sprintf("[%s] %s", mode, hints))
}

func centerLayer(w, h int, content string, z int) *lipgloss.Layer {
	cw, ch := lipgloss.Width(content), lipgloss.Height(content)
	x := (w - cw) / 2
	y := (h - ch) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return lipgloss.NewLayer(content).X(x).Y(y).Z(z)
}

func bottomCenterLayer(w, h int, content string, z int) *lipgloss.Layer {
	cw, ch := lipgloss.Width(content), lipgloss.Height(content)
	x := (w - cw) / 2
	y := h - ch - 1
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return lipgloss.NewLayer(content).X(x).Y(y).Z(z)
}

func paneFrameWidth() int  { return borderStyle.GetHorizontalFrameSize() }
func paneFrameHeight() int { return borderStyle.GetVerticalFrameSize() }
