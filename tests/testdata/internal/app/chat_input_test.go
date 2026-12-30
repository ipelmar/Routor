package app

import (
	"context"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Routor/src/internal/history"
	"path/filepath"
	"testing"
)

func TestConnectingChatAcceptsAndKeepsDraft(t *testing.T) {
	model := dashboardModel{ctx: context.Background(), input: textinput.New()}
	model, _ = model.beginSession("ring", contactIDForTest)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello")})
	model = updated.(dashboardModel)
	if model.input.Value() != "hello" {
		t.Fatal("connecting chat discarded typed input")
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if updated.(dashboardModel).input.Value() != "hello" {
		t.Fatal("Enter discarded unsent draft")
	}
}

func TestSavedConversationAvailableOffline(t *testing.T) {
	store := history.NewStore(filepath.Join(t.TempDir(), "history"))
	if err := store.Append(contactIDForTest, "you", "saved hello"); err != nil {
		t.Fatal(err)
	}
	model := dashboardModel{historyStore: store}
	updated, _ := model.openHistory(contactIDForTest)
	model = updated.(dashboardModel)
	if model.page != pageHistory || len(model.chatLines) != 1 || model.chatLines[0] != "YOU   saved hello" {
		t.Fatalf("saved conversation missing: %+v", model.chatLines)
	}
}

func TestOfflineComposeQueuesBeforeClearingDraft(t *testing.T) {
	store := history.NewStore(t.TempDir())
	model := dashboardModel{historyStore: store, input: textinput.New(), page: pageChat, chatPeer: contactIDForTest}
	model.input.SetValue("offline message")
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(dashboardModel)
	if model.input.Value() != "" {
		t.Fatal("persisted draft was not cleared")
	}
	messages, err := store.List(contactIDForTest)
	if err != nil || len(messages) != 1 || messages[0].State != "pending" {
		t.Fatalf("%+v %v", messages, err)
	}
	updated, _ = model.openConversations()
	if len(updated.(dashboardModel).conversationPeers) != 1 {
		t.Fatal("queued conversation missing")
	}
}
