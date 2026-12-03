package agent

import (
	"testing"

	"headnode/protocol"
)

func TestParseProcNet(t *testing.T) {
	// A listening port on the loopback, one on every address, and an established connection
	// that must not count. 0x1538 is 5432 and 0x16 is 22.
	tcp := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1538 00000000:0000 0A 00000000:00000000 00:00000000 00000000   999        0 11111 1 0000000000000000 100 0 0 10 0
   1: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 22222 1 0000000000000000 100 0 0 10 0
   2: 0100007F:D2F4 0100007F:1538 01 00000000:00000000 00:00000000 00000000  1000        0 33333 1 0000000000000000 20 4 30 10 -1
`
	got := parseProcNet(tcp, "tcp")
	want := []procSocket{
		{protocol.Listener{Proto: "tcp", Addr: "127.0.0.1", Port: 5432}, 11111},
		{protocol.Listener{Proto: "tcp", Addr: "0.0.0.0", Port: 22}, 22222},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("tcp: got %+v, want %+v", got, want)
	}

	// IPv6: ::1 is printed as four words, the last one 01000000 (0x1F90 is 8080).
	tcp6 := `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000001000000:1F90 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 44444 1 0000000000000000 100 0 0 10 0
   1: 00000000000000000000000000000000:0016 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 55555 1 0000000000000000 100 0 0 10 0
`
	got = parseProcNet(tcp6, "tcp")
	if len(got) != 2 || got[0].listener.Addr != "::1" || got[0].listener.Port != 8080 ||
		got[1].listener.Addr != "::" || got[1].listener.Port != 22 {
		t.Errorf("tcp6: got %+v, want ::1:8080 and :::22", got)
	}

	// UDP: state 07 is a bound socket, 01 is one that was connected.
	udp := `   sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
   0: 00000000:0044 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 66666 2 0000000000000000 0
   1: 0100007F:9C40 0100007F:0035 01 00000000:00000000 00:00000000 00000000  1000        0 77777 2 0000000000000000 0
`
	got = parseProcNet(udp, "udp")
	if len(got) != 1 || got[0].listener.Proto != "udp" || got[0].listener.Port != 68 || got[0].inode != 66666 {
		t.Errorf("udp: got %+v, want one bound port, 68", got)
	}

	// Garbage and an empty file give nothing, not a crash.
	if got := parseProcNet("", "tcp"); len(got) != 0 {
		t.Errorf("empty file: got %+v", got)
	}
	if got := parseProcNet("header\n   0: nonsense\n   1: 0100007F:ZZZZ 0:0 0A 0 0 0 0 0 5\n", "tcp"); len(got) != 0 {
		t.Errorf("garbage: got %+v", got)
	}
}

func TestSocketInode(t *testing.T) {
	if inode, ok := socketInode("socket:[12345]"); !ok || inode != 12345 {
		t.Errorf("socket:[12345] = %d, %v", inode, ok)
	}
	for _, link := range []string{"pipe:[1]", "/dev/null", "socket:[x]", "socket:[12", ""} {
		if _, ok := socketInode(link); ok {
			t.Errorf("%q was taken for a socket", link)
		}
	}
}

func TestParseCPUTimes(t *testing.T) {
	// idle(800) + iowait(50) = 850; total = 100+0+50+800+50+0+0+0 = 1000
	stat := "cpu  100 0 50 800 50 0 0 0 0 0\ncpu0 50 0 25 400 25 0 0 0 0 0\n"
	got, err := parseCPUTimes(stat)
	if err != nil {
		t.Fatal(err)
	}
	if got.idle != 850 || got.total != 1000 {
		t.Errorf("got %+v, want idle=850 total=1000", got)
	}

	if _, err := parseCPUTimes("intr 12345\n"); err == nil {
		t.Error("expected an error for a first line that is not the cpu line")
	}
}

func TestCPUPercent(t *testing.T) {
	first := cpuTimes{idle: 850, total: 1000}
	second := cpuTimes{idle: 950, total: 1250}

	// Since boot: 150 busy ticks out of 1000.
	if got := cpuPercent(cpuTimes{}, first); got != 15 {
		t.Errorf("since boot = %v, want 15", got)
	}
	// Between the two samples: 250 ticks passed, 100 of them idle, so 150 busy.
	if got := cpuPercent(first, second); got != 60 {
		t.Errorf("between samples = %v, want 60", got)
	}
	// No time passed: must not divide by zero.
	if got := cpuPercent(first, first); got != 0 {
		t.Errorf("same sample twice = %v, want 0", got)
	}
}

func TestParseMeminfo(t *testing.T) {
	content := "MemTotal:       16137884 kB\nMemAvailable:    8000000 kB\nHugePages_Total:       0\n"
	got := parseMeminfo(content)
	if got["MemTotal"] != 16137884*1024 {
		t.Errorf("MemTotal = %d", got["MemTotal"])
	}
	if got["MemAvailable"] != 8000000*1024 {
		t.Errorf("MemAvailable = %d", got["MemAvailable"])
	}
	if v, ok := got["HugePages_Total"]; !ok || v != 0 {
		t.Errorf("HugePages_Total = %d, %v; a line without a unit must not be multiplied", v, ok)
	}
}

func TestParseOSRelease(t *testing.T) {
	content := "NAME=\"Debian GNU/Linux\"\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nID=debian\n"
	if got := parseOSRelease(content); got != "Debian GNU/Linux 12 (bookworm)" {
		t.Errorf("got %q", got)
	}
	if got := parseOSRelease("ID=debian\n"); got != "" {
		t.Errorf("got %q, want empty when PRETTY_NAME is missing", got)
	}
}

func TestParseCPUModel(t *testing.T) {
	content := "processor\t: 0\nvendor_id\t: GenuineIntel\nmodel name\t: Intel(R) Core(TM) i5-12400\nprocessor\t: 1\nmodel name\t: Intel(R) Core(TM) i5-12400\n"
	if got := parseCPUModel(content); got != "Intel(R) Core(TM) i5-12400" {
		t.Errorf("got %q", got)
	}
}
