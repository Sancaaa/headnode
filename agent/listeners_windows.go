//go:build windows

package agent

import (
	"encoding/binary"
	"errors"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"

	"headnode/protocol"
)

// Like kernel32 (sysinfo_windows.go), loaded from the system folder only.
var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTCPTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUDPTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	afInet  = 2  // AF_INET
	afInet6 = 23 // AF_INET6

	tcpTableOwnerPIDListener = 3 // TCP_TABLE_OWNER_PID_LISTENER: only the sockets in the LISTEN state
	udpTableOwnerPID         = 1 // UDP_TABLE_OWNER_PID: every bound UDP socket
)

// winSocket is one row of those tables, with the process that owns it.
type winSocket struct {
	listener protocol.Listener
	pid      uint32
}

// winRow says where the fields are in a row of one of the four tables. The rows are plain
// structures of 32-bit fields and byte arrays, so there is no padding to think about.
type winRow struct {
	size    int // the whole row
	addrAt  int
	addrLen int
	portAt  int
	pidAt   int
}

var (
	winTCP4 = winRow{size: 24, addrAt: 4, addrLen: 4, portAt: 8, pidAt: 20}  // MIB_TCPROW_OWNER_PID
	winTCP6 = winRow{size: 56, addrAt: 0, addrLen: 16, portAt: 20, pidAt: 52} // MIB_TCP6ROW_OWNER_PID
	winUDP4 = winRow{size: 12, addrAt: 0, addrLen: 4, portAt: 4, pidAt: 8}    // MIB_UDPROW_OWNER_PID
	winUDP6 = winRow{size: 28, addrAt: 0, addrLen: 16, portAt: 20, pidAt: 24} // MIB_UDP6ROW_OWNER_PID
)

// readListeners asks Windows for the listening TCP ports and the bound UDP ports, on every
// address, with the name of the program that owns each.
func readListeners() []protocol.Listener {
	var sockets []winSocket
	for _, t := range []struct {
		proc          *windows.LazyProc
		family, class uint32
		proto         string
		row           winRow
	}{
		{procGetExtendedTCPTable, afInet, tcpTableOwnerPIDListener, "tcp", winTCP4},
		{procGetExtendedTCPTable, afInet6, tcpTableOwnerPIDListener, "tcp", winTCP6},
		{procGetExtendedUDPTable, afInet, udpTableOwnerPID, "udp", winUDP4},
		{procGetExtendedUDPTable, afInet6, udpTableOwnerPID, "udp", winUDP6},
	} {
		table, err := winTable(t.proc, t.family, t.class)
		if err != nil {
			continue // one table failing (IPv6 turned off) must not hide the others
		}
		sockets = append(sockets, parseWinTable(table, t.proto, t.row)...)
	}

	names := processNames()
	found := make([]protocol.Listener, 0, len(sockets))
	for _, s := range sockets {
		l := s.listener
		l.Name = names[s.pid]
		found = append(found, l)
	}
	return found
}

// winTable calls GetExtendedTcpTable or GetExtendedUdpTable and returns the table: a 32-bit
// number of rows, then the rows. The table can grow between the call that asks for its size
// and the one that fills it, so it asks again a few times.
func winTable(proc *windows.LazyProc, family, class uint32) ([]byte, error) {
	var size uint32
	for range 5 {
		buf := make([]byte, size)
		var p uintptr
		if size > 0 {
			p = uintptr(unsafe.Pointer(&buf[0]))
		}
		// size is in and out: the buffer's size, then what is needed when it is too small.
		r, _, _ := proc.Call(p, uintptr(unsafe.Pointer(&size)), 0, uintptr(family), uintptr(class), 0)
		switch windows.Errno(r) {
		case 0:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 1024 // room for rows that appeared meanwhile
		default:
			return nil, windows.Errno(r)
		}
	}
	return nil, errors.New("the table of ports kept growing")
}

// parseWinTable reads the rows of a table that winTable returned.
func parseWinTable(table []byte, proto string, row winRow) []winSocket {
	if len(table) < 4 {
		return nil
	}
	count := int(binary.LittleEndian.Uint32(table))
	var sockets []winSocket
	for i := 0; i < count; i++ {
		start := 4 + i*row.size
		if start+row.size > len(table) {
			break
		}
		r := table[start : start+row.size]
		addr := make(net.IP, row.addrLen)
		copy(addr, r[row.addrAt:])
		// The port is a 32-bit field whose first two bytes are the port in network order.
		port := binary.BigEndian.Uint16(r[row.portAt:])
		sockets = append(sockets, winSocket{
			listener: protocol.Listener{Proto: proto, Addr: addr.String(), Port: int(port)},
			pid:      binary.LittleEndian.Uint32(r[row.pidAt:]),
		})
	}
	return sockets
}

// processNames maps a process id to the name of its program, from one snapshot of the
// process list. Unlike /proc on Linux, Windows lets any account see the names.
func processNames() map[uint32]string {
	names := map[uint32]string{}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return names
	}
	defer windows.CloseHandle(snapshot)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		names[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
	}
	return names
}
