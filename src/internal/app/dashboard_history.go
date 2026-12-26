package app

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Relaytor/src/relaytor"
)

type dashboardSendResult struct {
	session      *relaytor.Session
	text         string
	err          error
	historyError error
}

func (model dashboardModel) openHistory(peer string) (tea.Model, tea.Cmd) {
	messages, err := model.historyStore.List(peer)
	if err != nil {
		model.notice = "Couldn't load conversation: " + err.Error()
		return model, nil
	}
	model.chatPeer = peer
	model.chatLines = nil
	for _, message := range messages {
		prefix := "THEM  "
		if message.Direction == "you" {
			prefix = "YOU   "
		}
		model.chatLines = append(model.chatLines, prefix+terminalText(message.Text))
	}
	model.historyOffset = max(0, len(model.chatLines)-12)
	model.page = pageHistory
	model.notice = ""
	return model, nil
}

func (model dashboardModel) updateHistory(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		model.page = pageContacts
	case "q", "ctrl+c":
		return model, tea.Quit
	case "up":
		model.historyOffset = max(0, model.historyOffset-1)
	case "down":
		model.historyOffset = min(max(0, len(model.chatLines)-12), model.historyOffset+1)
	case "r":
		return model.beginSession("ring", model.chatPeer)
	}
	return model, nil
}

func (model dashboardModel) viewHistory(width int) string {
	lines := model.chatLines
	if len(lines) > 0 {
		lines = lines[model.historyOffset:min(len(lines), model.historyOffset+12)]
	}
	if len(lines) == 0 {
		lines = []string{"No saved messages with this contact yet."}
	}
	return styleCard.Width(width).Render(styleBrand.Render("SAVED CONVERSATION") + "\n" + model.chatPeer + "\n\n" + strings.Join(lines, "\n"))
}
