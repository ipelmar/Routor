package app

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Routor/src/internal/history"
	"github.com/ipelmar/Routor/src/internal/messaging"
	"strings"
)

type dashboardDeliveryChanged struct {
	delivery *messaging.Session
	err      error
}

func waitDelivery(delivery *messaging.Session) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-delivery.Done:
			return dashboardDeliveryChanged{delivery, delivery.Error()}
		case <-delivery.Changes:
			return dashboardDeliveryChanged{delivery, nil}
		}
	}
}
func messageLabel(message history.Message) string {
	label := terminalText(message.Text)
	if message.Direction == "you" && message.State != "" {
		label += " [" + message.State + "]"
	}
	return label
}
func (model *dashboardModel) reloadMessages() {
	messages, err := model.historyStore.List(model.chatPeer)
	if err != nil {
		model.notice = err.Error()
		return
	}
	model.chatLines = nil
	for _, message := range messages {
		prefix := "THEM  "
		if message.Direction == "you" {
			prefix = "YOU   "
		}
		model.chatLines = append(model.chatLines, prefix+messageLabel(message))
	}
}
func (model dashboardModel) openConversations() (tea.Model, tea.Cmd) {
	peers, err := model.historyStore.Conversations()
	if err != nil {
		model.notice = err.Error()
		return model, nil
	}
	model.conversationPeers = peers
	model.conversationSelected = 0
	model.page = pageConversations
	return model, nil
}
func (model dashboardModel) updateConversations(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "q", "ctrl+c":
		return model, tea.Quit
	case "esc":
		model.page = pageHome
	case "up":
		model.conversationSelected = max(0, model.conversationSelected-1)
	case "down":
		model.conversationSelected = min(max(0, len(model.conversationPeers)-1), model.conversationSelected+1)
	case "enter":
		if len(model.conversationPeers) > 0 {
			return model.openHistory(model.conversationPeers[model.conversationSelected])
		}
	}
	return model, nil
}
func (model dashboardModel) viewConversations(width int) string {
	lines := []string{}
	for index, peer := range model.conversationPeers {
		name := peer
		for _, contact := range model.contacts {
			if contact.ID == peer {
				name = contact.Name + "  " + peer
				break
			}
		}
		if index == model.conversationSelected {
			name = "› " + name
		}
		lines = append(lines, name)
	}
	if len(lines) == 0 {
		lines = append(lines, "No conversations yet. Open a contact's history to compose offline.")
	}
	return styleCard.Width(width).Render("CONVERSATIONS\n\n" + strings.Join(lines, "\n") + "\n\nEnter open · Esc back")
}
