package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIsServicesChange(t *testing.T) {
	for _, op := range []string{ServicesOpStart, ServicesOpStop, ServicesOpRestart} {
		if !IsServicesChange(op) {
			t.Errorf("%s should be a change", op)
		}
	}
	for _, op := range []string{ServicesOpList, ServicesOpStatus, ServicesOpLogs, "", "enable", "mask"} {
		if IsServicesChange(op) {
			t.Errorf("%q should not be a change", op)
		}
	}
}

// The agent acts on a name and the server stores it: both ask this one function.
func TestValidServiceName(t *testing.T) {
	for _, good := range []string{"caddy", "ssh", "getty@tty1", "systemd-fsck@dev-disk-by\\x2duuid-1234", "dbus-org.freedesktop.nm-dispatcher", "A_b:c", "actions.runner.acme-web.runner-1"} {
		if !ValidServiceName(good) {
			t.Errorf("%q refused", good)
		}
	}
	// An option for systemctl, a path, a command, a template, the ending the agent adds itself.
	for _, bad := range []string{"", "-h", "--now", "caddy.service", "getty@.service", "getty@", "a b", "a;b", "a/b", "../x", "$(x)", "caddy\n", strings.Repeat("a", 201)} {
		if ValidServiceName(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

// An agent older than 0.15.0 sends neither, and a host with nothing watched sends no units: the
// fields must be absent then, so that "not reported" is not mistaken for "all of them are down".
func TestServicesFieldsAreAbsentWhenEmpty(t *testing.T) {
	hb, _ := json.Marshal(Heartbeat{})
	if strings.Contains(string(hb), `"units"`) {
		t.Errorf("heartbeat without units: %s", hb)
	}
	var fromOld Heartbeat
	if err := json.Unmarshal([]byte(`{"cpu_percent":1}`), &fromOld); err != nil || fromOld.Units != nil {
		t.Errorf("old heartbeat: units %#v, err %v, want nil", fromOld.Units, err)
	}
	hello, _ := json.Marshal(Hello{})
	if strings.Contains(string(hello), `"services"`) {
		t.Errorf("hello without services: %s", hello)
	}
	// M17: a root agent, an agent older than 0.16.0 and a Windows agent send no list.
	if strings.Contains(string(hello), `"service_control"`) {
		t.Errorf("hello without service_control: %s", hello)
	}
	var withList Hello
	if err := json.Unmarshal([]byte(`{"service_control":["caddy","ssh"]}`), &withList); err != nil || len(withList.ServiceControl) != 2 {
		t.Errorf("hello with a list: %+v, err %v", withList, err)
	}
}
