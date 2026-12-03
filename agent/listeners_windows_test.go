//go:build windows

package agent

import (
	"encoding/binary"
	"testing"
)

// The table is what Windows hands back: a count, then rows. This one is made by hand, to
// check where each field is read from.
func TestParseWinTable(t *testing.T) {
	// One MIB_TCPROW_OWNER_PID: state, local address, local port, remote address, remote
	// port, owning process. 127.0.0.1 is stored as its four bytes, the port as its two bytes
	// in network order at the start of a 32-bit field (5432 is 0x1538), the process id as a
	// little-endian number.
	table := make([]byte, 4+winTCP4.size)
	binary.LittleEndian.PutUint32(table, 1)
	row := table[4:]
	binary.LittleEndian.PutUint32(row[0:], 2) // state
	copy(row[4:], []byte{127, 0, 0, 1})
	copy(row[8:], []byte{0x15, 0x38, 0, 0})
	binary.LittleEndian.PutUint32(row[20:], 1234)

	got := parseWinTable(table, "tcp", winTCP4)
	if len(got) != 1 || got[0].listener.Addr != "127.0.0.1" || got[0].listener.Port != 5432 || got[0].pid != 1234 {
		t.Errorf("tcp4: got %+v, want 127.0.0.1:5432 of process 1234", got)
	}

	// IPv6, UDP: the address is 16 bytes (::1 here), the port follows the scope id.
	table = make([]byte, 4+winUDP6.size)
	binary.LittleEndian.PutUint32(table, 1)
	row = table[4:]
	row[15] = 1
	copy(row[20:], []byte{0x00, 0x44, 0, 0}) // port 68
	binary.LittleEndian.PutUint32(row[24:], 4321)
	got = parseWinTable(table, "udp", winUDP6)
	if len(got) != 1 || got[0].listener.Addr != "::1" || got[0].listener.Port != 68 || got[0].pid != 4321 {
		t.Errorf("udp6: got %+v, want [::1]:68 of process 4321", got)
	}

	// A count that is larger than the bytes there are stops at the last whole row.
	table = make([]byte, 4+winTCP4.size)
	binary.LittleEndian.PutUint32(table, 5)
	if got := parseWinTable(table, "tcp", winTCP4); len(got) != 1 {
		t.Errorf("a table that says 5 rows but holds 1: got %d rows", len(got))
	}
	if got := parseWinTable(nil, "tcp", winTCP4); len(got) != 0 {
		t.Errorf("an empty table: got %+v", got)
	}
}
