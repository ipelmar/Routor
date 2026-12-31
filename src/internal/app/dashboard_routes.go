package app

import (
	"fmt"
	"strings"

	"github.com/ipelmar/Relaytor/src/relaytor"
)

const defaultRouteHops = 3

func (model dashboardModel) viewRouteGraph() string {
	var paths relaytor.PathStatus
	if model.client != nil {
		paths = model.client.PathStatus()
	}
	hops := model.estimatedRouteHops
	if hops == 0 {
		hops = defaultRouteHops
	}
	return renderRouteGraph(paths, hops)
}

func renderRouteGraph(paths relaytor.PathStatus, hops int) string {
	return strings.Join([]string{
		styleBrand.Render("CONNECTION ROUTES"),
		renderRouteDirection("Send", "→", paths.Outgoing, hops),
		renderRouteDirection("Recv", "←", paths.Incoming, hops),
		styleMuted.Render(fmt.Sprintf("Estimated %d hops per side · ◆ junction · ○ relay", hops)),
	}, "\n")
}

func renderRouteDirection(label, arrow string, active, hops int) string {
	// The sender's last hop and the receiver's first hop meet at one relay.
	// Each side is an estimate, and the two directions can use different relays.
	relayHops := strings.Repeat(arrow+"○", hops-1)
	route := "You" + relayHops + arrow + "◆" + relayHops + arrow + "Peer"
	detail := fmt.Sprintf("%-4s  %s  %d/3 ready", label, route, active)
	if active == 0 {
		return styleMuted.Render(detail)
	}
	return styleGood.Render(detail)
}
