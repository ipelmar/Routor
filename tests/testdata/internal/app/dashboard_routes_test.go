package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ipelmar/Relaytor/src/relaytor"
)

func TestRouteGraphDisplaysDirectionCountsAndEstimatedJunction(t *testing.T) {
	graph := renderRouteGraph(relaytor.PathStatus{Incoming: 1, Outgoing: 2}, 2)
	for _, expected := range []string{
		"You→○→◆→○→Peer  2/3 ready",
		"You←○←◆←○←Peer  1/3 ready",
		"Estimated 2 hops per side",
	} {
		if !strings.Contains(graph, expected) {
			t.Fatalf("route graph missing %q: %s", expected, graph)
		}
	}
}

func TestChatRouteShortcutTogglesDiagram(t *testing.T) {
	model := dashboardModel{page: pageChat}
	for _, visible := range []bool{true, false} {
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
		model = updated.(dashboardModel)
		if model.showRouteGraph != visible {
			t.Fatalf("route graph visible=%t, want %t", model.showRouteGraph, visible)
		}
	}
}
