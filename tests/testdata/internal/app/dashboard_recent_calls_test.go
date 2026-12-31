package app

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Routor/src/internal/history"
)

func TestRecentCallsSurviveRestartAndCanRedialUnknownCaller(t *testing.T) {
	directory := t.TempDir()
	store := history.NewStore(directory)
	for _, action := range []string{"ring", "join", "resume"} {
		if err := recordConnectedCall(store, contactIDForTest, action); err != nil {
			t.Fatal(err)
		}
	}
	model := dashboardModel{historyStore: history.NewStore(directory), ctx: context.Background(), input: textinput.New()}
	updated, _ := model.openRecentCalls()
	model = updated.(dashboardModel)
	if model.page != pageRecentCalls || len(model.recentCalls) != 2 || model.recentCalls[0].Direction != "incoming" {
		t.Fatalf("unexpected recent calls: %+v", model.recentCalls)
	}
	if !strings.Contains(model.viewRecentCalls(65), contactIDForTest[:8]) {
		t.Fatal("unsaved caller is missing")
	}
	updated, command := model.updateRecentCalls(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(dashboardModel)
	defer model.suspendChat()
	if model.page != pageChat || model.chatPeer != contactIDForTest || command == nil {
		t.Fatal("selected caller did not start a new call")
	}
}
