package agent

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"

	"headnode/protocol"
)

// Pure parsers for Linux /proc files. They take the file's text, not a path,
// so they can be tested anywhere (the Windows laptop included). The code that
// actually reads the files is in sysinfo_linux.go (D-11, D-18).

// cpuTimes is a snapshot of the counters in the first line of /proc/stat.
// The kernel counts time since boot in "ticks"; one snapshot alone says
// nothing about the current load, two snapshots do.
type cpuTimes struct {
	idle  uint64
	total uint64
}

// parseCPUTimes reads the aggregate "cpu" line of /proc/stat:
//
//	cpu  user nice system idle iowait irq softirq steal guest guest_nice
//
// guest and guest_nice are left out because the kernel already counts them
// inside user and nice.
func parseCPUTimes(procStat string) (cpuTimes, error) {
	line, _, _ := strings.Cut(procStat, "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return cpuTimes{}, fmt.Errorf("unexpected first line of /proc/stat: %q", line)
	}

	var t cpuTimes
	for i, f := range fields[1:9] { // user nice system idle iowait irq softirq steal
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return cpuTimes{}, fmt.Errorf("parse /proc/stat field %d: %w", i+1, err)
		}
		t.total += n
		if i == 3 || i == 4 { // idle and iowait: the CPU was not doing work
			t.idle += n
		}
	}
	return t, nil
}

// cpuPercent is how busy the CPU was between two snapshots, 0-100.
// With prev = cpuTimes{} it gives the average since boot, which is what the
// very first heartbeat reports.
func cpuPercent(prev, cur cpuTimes) float64 {
	if cur.total <= prev.total {
		return 0 // no time has passed (or the counters went backwards)
	}
	totalDelta := cur.total - prev.total
	idleDelta := cur.idle - prev.idle
	return 100 * float64(totalDelta-idleDelta) / float64(totalDelta)
}

// parseMeminfo turns /proc/meminfo into key -> bytes ("MemTotal: 16137884 kB").
func parseMeminfo(content string) map[string]uint64 {
	values := make(map[string]uint64)
	for _, line := range strings.Split(content, "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		n, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if len(fields) > 1 && fields[1] == "kB" {
			n *= 1024
		}
		values[key] = n
	}
	return values
}

// procSocket is a listening or bound socket found in /proc/net, and the inode that ties it to
// the program that owns it.
type procSocket struct {
	listener protocol.Listener
	inode    uint64
}

// parseProcNet reads /proc/net/tcp, tcp6, udp or udp6 (proto is "tcp" or "udp") and returns
// the sockets that wait for connections: a TCP socket in the LISTEN state, a UDP socket that
// is bound and not connected. The columns are
//
//	sl  local_address rem_address st tx_queue:rx_queue tr:tm->when retrnsmt uid timeout inode
//
// with the address in hex, like 0100007F:1538 for 127.0.0.1 port 5432.
func parseProcNet(content, proto string) []procSocket {
	wantState := "0A" // TCP_LISTEN
	if proto == "udp" {
		wantState = "07" // TCP_CLOSE: how a UDP socket that is bound and not connected shows up
	}
	var sockets []procSocket
	lines := strings.Split(content, "\n")
	if len(lines) > 0 {
		lines = lines[1:] // the header
	}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[3] != wantState {
			continue
		}
		addrHex, portHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		addr := parseProcAddr(addrHex)
		port, err := strconv.ParseUint(portHex, 16, 16)
		inode, err2 := strconv.ParseUint(fields[9], 10, 64)
		if addr == nil || err != nil || err2 != nil {
			continue
		}
		sockets = append(sockets, procSocket{
			listener: protocol.Listener{Proto: proto, Addr: addr.String(), Port: int(port)},
			inode:    inode,
		})
	}
	return sockets
}

// parseProcAddr reads the address of a /proc/net line: 8 hex digits for IPv4, 32 for IPv6.
// The kernel prints each 32-bit word as a number in the machine's byte order, so on the
// little-endian machines this agent runs on (x86 and ARM) the bytes of each word are reversed.
func parseProcAddr(hex string) net.IP {
	if len(hex) != 8 && len(hex) != 32 {
		return nil
	}
	ip := make(net.IP, len(hex)/2)
	for i := 0; i < len(hex); i += 8 {
		word, err := strconv.ParseUint(hex[i:i+8], 16, 32)
		if err != nil {
			return nil
		}
		binary.LittleEndian.PutUint32(ip[i/2:], uint32(word))
	}
	return ip
}

// socketInode reads the target of a link in /proc/PID/fd: "socket:[12345]" is the socket with
// inode 12345.
func socketInode(link string) (uint64, bool) {
	rest, ok := strings.CutPrefix(link, "socket:[")
	if !ok {
		return 0, false
	}
	number, ok := strings.CutSuffix(rest, "]")
	if !ok {
		return 0, false
	}
	inode, err := strconv.ParseUint(number, 10, 64)
	return inode, err == nil
}

// parseOSRelease returns PRETTY_NAME from /etc/os-release, for example
// "Debian GNU/Linux 12 (bookworm)", or "" if the line is missing.
func parseOSRelease(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if value, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

// parseCPUModel returns the first "model name" in /proc/cpuinfo, or "" if
// there is none (some ARM kernels do not print it).
func parseCPUModel(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "model name") {
			_, value, _ := strings.Cut(line, ":")
			return strings.TrimSpace(value)
		}
	}
	return ""
}
