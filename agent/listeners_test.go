package agent

import (
	"net"
	"runtime"
	"strconv"
	"testing"

	"headnode/protocol"
)

func TestFinishListeners(t *testing.T) {
	found := []protocol.Listener{
		{Proto: "udp", Addr: "0.0.0.0", Port: 68},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 22, Name: "sshd"},
		{Proto: "tcp", Addr: "127.0.0.1", Port: 15432}, // one of the agent's tunnel listeners
		{Proto: "tcp", Addr: "0.0.0.0", Port: 9000},    // the same port as a tunnel, on another address
		{Proto: "tcp", Addr: "::", Port: 22, Name: "sshd"},
	}
	got := finishListeners(found, map[int]bool{15432: true, 9000: true})

	order := []string{"tcp 0.0.0.0 22", "tcp :: 22", "udp 0.0.0.0 68", "tcp 0.0.0.0 9000", "tcp 127.0.0.1 15432"}
	for i, l := range got {
		if line := l.Proto + " " + l.Addr + " " + strconv.Itoa(l.Port); line != order[i] {
			t.Errorf("entry %d is %q, want %q (sorted by port)", i, line, order[i])
		}
	}
	for _, l := range got {
		isTunnel := l.Port == 15432
		if l.Tunnel != isTunnel {
			t.Errorf("%s %s:%d has tunnel = %v, want %v", l.Proto, l.Addr, l.Port, l.Tunnel, isTunnel)
		}
	}
}

// A host with no listening ports sends an empty list, which is not the same as an agent that
// does not report them (null).
func TestFinishListenersIsNeverNull(t *testing.T) {
	if got := finishListeners(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("finishListeners(nil) = %#v, want an empty list that is not nil", got)
	}
}

func TestFinishListenersCutsTheList(t *testing.T) {
	var found []protocol.Listener
	for port := 1; port <= protocol.MaxListeners+50; port++ {
		found = append(found, protocol.Listener{Proto: "tcp", Addr: "0.0.0.0", Port: port})
	}
	got := finishListeners(found, nil)
	if len(got) != protocol.MaxListeners || got[len(got)-1].Port != protocol.MaxListeners {
		t.Errorf("got %d entries ending at port %d, want %d ending at port %d (the lowest ports are kept)",
			len(got), got[len(got)-1].Port, protocol.MaxListeners, protocol.MaxListeners)
	}
}

// The real system: a port this test opens must be in the list. It runs on Linux and on
// Windows (the two systems the agent supports) and proves the operating system calls work,
// which the parsers' tests cannot.
func TestReadListenersSeesAPortOfThisProcess(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("listing ports is not implemented on this system")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	for _, l := range readListeners() {
		if l.Proto == "tcp" && l.Port == port {
			if l.Addr != "127.0.0.1" {
				t.Errorf("the port is on %q, want 127.0.0.1", l.Addr)
			}
			if l.Name == "" {
				t.Errorf("the port is held by this very process, but has no name")
			}
			return
		}
	}
	t.Errorf("port %d, which this test listens on, is not in the list", port)
}
