package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Routor/src/internal/history"
)

func recordConnectedCall(store history.Store, peer, action string) error {
	switch action {
	case "join":
		return store.RecordCall(peer, "incoming")
	case "ring", "listen":
		return store.RecordCall(peer, "outgoing")
	default:
		return nil
	}
}

func (model dashboardModel) openRecentCalls() (tea.Model, tea.Cmd) {
	calls, err := model.historyStore.RecentCalls(100)
	if err != nil {
		model.notice = "Couldn't open call history: " + err.Error()
		return model, nil
	}
	model.recentCalls = calls
	model.recentCallSelected = 0
	model.page = pageRecentCalls
	model.notice = ""
	return model, nil
}

func (model dashboardModel) updateRecentCalls(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc", "left":
		model.page = pageCalls
	case "q", "ctrl+c":
		return model, tea.Quit
	case "up", "k":
		model.recentCallSelected = max(0, model.recentCallSelected-1)
	case "down", "j":
		model.recentCallSelected = min(max(0, len(model.recentCalls)-1), model.recentCallSelected+1)
	case "enter", "r":
		if len(model.recentCalls) > 0 {
			return model.beginSession("ring", model.recentCalls[model.recentCallSelected].Peer)
		}
	}
	return model, nil
}

func (model dashboardModel) viewRecentCalls(width int) string {
	if len(model.recentCalls) == 0 {
		return styleCard.Width(width).Render(styleBrand.Render("RECENT CALLS") + "\n\nNo connected calls yet.")
	}
	names := make(map[string]string, len(model.contacts))
	for _, contact := range model.contacts {
		if names[contact.ID] == "" {
			names[contact.ID] = contact.Name
		}
	}
	rows := min(12, max(1, model.height-16))
	if model.height == 0 {
		rows = 8
	}
	first := max(0, model.recentCallSelected-rows+1)
	lines := make([]string, 0, rows)
	for index := first; index < min(first+rows, len(model.recentCalls)); index++ {
		call := model.recentCalls[index]
		name := names[call.Peer]
		if name == "" {
			name = call.Peer[:8] + "…" + call.Peer[len(call.Peer)-6:]
		}
		line := fmt.Sprintf("%s  %-8s  %s", call.ConnectedAt.Local().Format("Jan 02 15:04"), call.Direction, name)
		if index == model.recentCallSelected {
			line = styleSelected.Render("› " + line)
		} else {
			line = "  " + line
		}
		lines = append(lines, line)
	}
	return styleCard.Width(width).Render(styleBrand.Render("RECENT CALLS") + "\n\n" + strings.Join(lines, "\n"))
}
