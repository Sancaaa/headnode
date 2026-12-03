package agent

import (
	"os"
	"strconv"
	"strings"

	"headnode/protocol"
)

// readListeners finds the TCP ports in the LISTEN state and the bound UDP ports in /proc/net,
// on every address, and names the program that owns each one when this agent may look.
func readListeners() []protocol.Listener {
	var sockets []procSocket
	for _, f := range []struct{ file, proto string }{{"tcp", "tcp"}, {"tcp6", "tcp"}, {"udp", "udp"}, {"udp6", "udp"}} {
		content, err := os.ReadFile("/proc/net/" + f.file)
		if err != nil {
			continue // a host without IPv6 has no tcp6: the others still count
		}
		sockets = append(sockets, parseProcNet(string(content), f.proto)...)
	}

	owners := socketOwners(sockets)
	found := make([]protocol.Listener, 0, len(sockets))
	for _, s := range sockets {
		l := s.listener
		l.Name = owners[s.inode]
		found = append(found, l)
	}
	return found
}

// socketOwners maps the inode of each socket to the name of a program that holds it, by
// reading the links in /proc/PID/fd. A process of another account cannot be looked into (D-48:
// the agent is not root), so the sockets of those programs have no name: the port is still
// listed, and Docker's userland proxy, which runs as root, is one that shows up unnamed.
func socketOwners(sockets []procSocket) map[uint64]string {
	wanted := make(map[uint64]bool, len(sockets))
	for _, s := range sockets {
		wanted[s.inode] = true
	}
	owners := make(map[uint64]string, len(sockets))
	if len(wanted) == 0 {
		return owners
	}

	procs, err := os.ReadDir("/proc")
	if err != nil {
		return owners
	}
	for _, p := range procs {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue // not a process
		}
		fdDir := "/proc/" + p.Name() + "/fd"
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // another account's process, or it just ended
		}
		name, named := "", false // read lazily: most processes hold none of the sockets
		for _, fd := range fds {
			link, err := os.Readlink(fdDir + "/" + fd.Name())
			if err != nil {
				continue
			}
			inode, ok := socketInode(link)
			if !ok || !wanted[inode] || owners[inode] != "" {
				continue
			}
			if !named {
				comm, _ := os.ReadFile("/proc/" + p.Name() + "/comm")
				name, named = strings.TrimSpace(string(comm)), true
			}
			owners[inode] = name
		}
	}
	return owners
}
