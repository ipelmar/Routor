package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDashboardRejectsInvalidSessionInputs(t *testing.T) {
	model := dashboardModel{ctx: context.Background(), socket: filepath.Join(t.TempDir(), "missing.sock"), input: textinput.New(), page: pageChat}
	for _, action := range []string{"ring", "join"} {
		progress := make(chan string, 8)
		message := model.startSession(context.Background(), action, "invalid", progress)().(dashboardSessionStartMsg)
		if message.err == nil || message.session != nil {
			t.Fatalf("invalid %s accepted", action)
		}
	}
}

const contactIDForTest = "QkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkI"

func TestDashboardIgnoresReadErrorAfterClosingChat(t *testing.T) {
	model := dashboardModel{page: pageHome, notice: "Chat closed."}
	updated, _ := model.Update(dashboardSessionEventMsg{err: context.Canceled})
	model = updated.(dashboardModel)
	if model.notice != "Chat closed." || model.page != pageHome {
		t.Fatalf("late read error changed the closed chat state: page=%d notice=%q", model.page, model.notice)
	}
}

func TestDashboardIgnoresPreviousCallSetupResults(t *testing.T) {
	oldProgress := make(chan string)
	activeProgress := make(chan string)
	contextToCancel, cancel := context.WithCancel(context.Background())
	defer cancel()
	model := dashboardModel{page: pageChat, sessionProgress: activeProgress, sessionCancel: cancel, chatState: "Connecting to new contact"}
	for _, message := range []tea.Msg{
		dashboardSessionProgressMsg{attempt: oldProgress, open: true, text: "old progress"},
		dashboardSessionStartMsg{attempt: oldProgress, err: context.Canceled},
	} {
		updated, command := model.Update(message)
		model = updated.(dashboardModel)
		if command != nil || model.page != pageChat || model.chatState != "Connecting to new contact" || contextToCancel.Err() != nil {
			t.Fatal("an earlier call changed the current call")
		}
	}
}
