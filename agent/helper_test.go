package agent

import (
	"slices"
	"strings"
	"testing"
)

const samplePasswd = `root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
app1:x:2001:2001:App one:/home/app1:/bin/bash
svc:x:2002:2002::/nonexistent:/usr/sbin/nologin
broken line
short:x:2003
`

func TestPasswdEntry(t *testing.T) {
	name, home, shell, ok := passwdEntry(strings.NewReader(samplePasswd), 2001)
	if !ok || name != "app1" || home != "/home/app1" || shell != "/bin/bash" {
		t.Errorf("uid 2001 = %q %q %q %v", name, home, shell, ok)
	}
	name, home, shell, ok = passwdEntry(strings.NewReader(samplePasswd), 2002)
	if !ok || name != "svc" || home != "/nonexistent" || shell != "/usr/sbin/nologin" {
		t.Errorf("uid 2002 = %q %q %q %v", name, home, shell, ok)
	}
	// Lines that are not seven fields are skipped, not guessed at.
	for _, uid := range []int{2003, 4242} {
		if _, _, _, ok := passwdEntry(strings.NewReader(samplePasswd), uid); ok {
			t.Errorf("uid %d was found", uid)
		}
	}
}

func TestChooseShell(t *testing.T) {
	has := func(paths ...string) func(string) bool {
		return func(p string) bool { return slices.Contains(paths, p) }
	}

	// A real shell is used as it is, with nothing to say.
	if got, notice := chooseShell("/bin/zsh", has("/bin/zsh", "/bin/bash")); got != "/bin/zsh" || notice != "" {
		t.Errorf("zsh: %q %q", got, notice)
	}
	// Service accounts: nologin and false get bash, and the person is told.
	for _, shell := range []string{"/usr/sbin/nologin", "/sbin/nologin", "/bin/false", "/usr/bin/false", ""} {
		got, notice := chooseShell(shell, has(shell, "/bin/bash", "/bin/sh"))
		if got != "/bin/bash" {
			t.Errorf("shell %q: chose %q, want /bin/bash", shell, got)
		}
		if !strings.Contains(notice, "/bin/bash") || strings.Contains(notice, "\n") {
			t.Errorf("shell %q: notice %q should be one line naming bash", shell, notice)
		}
	}
	// A shell that is not there (or not an absolute path) is replaced too, and without bash, sh.
	if got, _ := chooseShell("/opt/gone/shell", has("/bin/sh")); got != "/bin/sh" {
		t.Errorf("missing shell: chose %q, want /bin/sh", got)
	}
	if got, _ := chooseShell("bash", has("bash", "/bin/sh")); got != "/bin/sh" {
		t.Errorf("relative shell: chose %q, want /bin/sh", got)
	}
	// Nothing at all: no shell, so the helper can say so.
	if got, _ := chooseShell("/usr/sbin/nologin", has()); got != "" {
		t.Errorf("no shells: chose %q", got)
	}
}

func TestHelperEnvIsBuiltFromTheAccount(t *testing.T) {
	env := helperEnv("app1", 2001, "/home/app1", "/bin/bash", true, "C.UTF-8")
	want := []string{
		"HOME=/home/app1", "USER=app1", "LOGNAME=app1", "SHELL=/bin/bash",
		"PATH=" + defaultPath, "TERM=xterm-256color",
		"XDG_RUNTIME_DIR=/run/user/2001", "LANG=C.UTF-8",
	}
	if !slices.Equal(env, want) {
		t.Errorf("env = %q\nwant  %q", env, want)
	}

	// No /run/user/UID (no lingering session) and no LANG: neither is invented.
	env = helperEnv("svc", 2002, "/", "/bin/bash", false, "")
	for _, e := range env {
		if strings.HasPrefix(e, "XDG_RUNTIME_DIR=") || strings.HasPrefix(e, "LANG=") {
			t.Errorf("env has %q", e)
		}
	}
}

func TestRunHelperRefusesWhatItDoesNotKnow(t *testing.T) {
	if err := RunHelper(nil); err == nil {
		t.Error("no command was accepted")
	}
	// Anything the agent does not ask for, including a shell command line.
	for _, bad := range []string{"", "sh", "files-evil", "-c"} {
		if err := RunHelper([]string{bad}); err == nil {
			t.Errorf("helper %q was accepted", bad)
		}
	}
}
