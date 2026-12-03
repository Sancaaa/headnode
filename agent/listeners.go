package agent

import (
	"cmp"
	"slices"

	"headnode/protocol"
)

// collectListeners is what a heartbeat carries as `listeners` (M14, D-77): the ports this host
// listens on, which readListeners finds in the way of the operating system.
func collectListeners() []protocol.Listener {
	return finishListeners(readListeners(), tunnelPorts())
}

// finishListeners does what both systems share: it marks the agent's own tunnel listeners,
// sorts by port, and cuts the list to what a heartbeat may carry. The result is never nil,
// so the server can tell a host with no listening ports (an empty list) from an agent that
// does not report them (null).
func finishListeners(found []protocol.Listener, tunnel map[int]bool) []protocol.Listener {
	for i := range found {
		// A tunnel listener is always TCP on the loopback; a program that happens to use the
		// same port on another address is not one of ours.
		l := &found[i]
		l.Tunnel = l.Proto == "tcp" && l.Addr == "127.0.0.1" && tunnel[l.Port]
	}
	slices.SortFunc(found, func(a, b protocol.Listener) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Proto, b.Proto), cmp.Compare(a.Addr, b.Addr))
	})
	if len(found) > protocol.MaxListeners {
		found = found[:protocol.MaxListeners]
	}
	if found == nil {
		found = []protocol.Listener{}
	}
	return found
}
