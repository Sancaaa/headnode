//go:build windows

package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// The tray icon of a Windows host (M9, D-57): `headnode-agent tray`. A person at the
// machine can see whether headnode is connected, and turn it off, without a command and
// without administrator rights. It runs in the person's own session. It may start the
// agent's service and send it control codes, which `service allow` permits that one
// person; it may not reconfigure any service (D-58): the agent, as LocalSystem, does
// that when it is asked.
//
// There is no "off" state in the icon (D-60): headnode is either on, with its icon, or
// off, with no icon at all. Exit turns headnode off completely (the service is stopped
// and set to start only by hand, so nothing of headnode runs) and closes the icon.
// Opening the headnode app (the Start menu entry, `tray -start`) brings both back. At
// login the icon appears only if headnode is on.

const trayRunValue = "headnode-tray" // the name of the login entry, in install.ps1 too
const trayShortcut = "headnode.lnk"  // the Start menu entry, in install.ps1 too

// RunTray shows the icon and runs until Exit is chosen. With startAgent (the Start menu
// entry: the person opened the app on purpose) headnode is turned on first, if it is off.
func RunTray(startAgent bool) error {
	// One icon per person: the login entry and the installer both start one, and a
	// second copy would only be a second icon.
	name, err := windows.UTF16PtrFromString(`Local\headnode-tray`)
	if err != nil {
		return err
	}
	lock, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("create the single-instance lock: %w", err)
	}
	defer windows.CloseHandle(lock)
	alreadyRunning := err != nil

	// An error here is not worth stopping for: the icon opens and says what state
	// headnode is in.
	if startAgent {
		switchAgent(true)
	}
	if alreadyRunning {
		return nil // its icon is there already, and now headnode is on
	}
	// Started at login, not by the person opening the app: headnode that was exited is
	// off, and off has no icon (D-60). A headnode set to start at boot gets its icon even
	// if the service has not finished starting yet.
	if !startAgent {
		if st := readTrayState(); st.err == nil && !st.running && st.notAtBoot {
			return nil
		}
	}

	// This program is a console program, and started at login it would keep an empty
	// console window open. The icon has nothing to print.
	windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()

	blue := BrandIcon() // the logo's own color: connected
	grey := trayIcon(0x8a, 0x8a, 0x8a)
	systray.Run(func() { trayReady(blue, grey) }, func() {})
	return nil
}

func trayReady(blue, grey []byte) {
	systray.SetIcon(grey)
	systray.SetTooltip("headnode")

	status := systray.AddMenuItem("headnode", "")
	status.Disable() // a line of text, not a command
	version := systray.AddMenuItem("Version "+Version, "The version of this program")
	version.Disable() // the same
	systray.AddSeparator()
	// The tunnels that start at this computer (D-78), one line each, filled in by the loop.
	// Rows cannot be added later, so there are a few, hidden until there is something to say.
	tunnelRows := make([]*systray.MenuItem, trayTunnelSlots)
	for i := range tunnelRows {
		tunnelRows[i] = systray.AddMenuItem("", "")
		tunnelRows[i].Disable() // text, not a command
		tunnelRows[i].Hide()
	}
	// Always there, also when no tunnel starts here: a tunnel can end at this computer, and
	// the person here may stop that too (the server ends it when it hears of this).
	closeTunnels := systray.AddMenuItem("Close all tunnels", "Close every tunnel to and from this computer. They stay closed until someone turns them on again in the dashboard.")
	systray.AddSeparator()
	screen := systray.AddMenuItem("Start VNC", "Share this computer's screen with headnode")
	screen.Hide() // until we know that TightVNC is installed
	// Windows hosts have no Shell tab, so this is how an update is started there (M10).
	// It can be pressed only when the server has a newer version (D-68); its label says which.
	update := systray.AddMenuItem("Update headnode…", "Install the newest headnode agent from your server (asks for an administrator, shows no window)")
	update.Disable()
	systray.AddSeparator()
	exit := systray.AddMenuItem("Exit", "Turn headnode off and close this icon. Open headnode from the Start menu to bring it back.")

	go trayLoop(status, tunnelRows, closeTunnels, screen, update, exit, blue, grey)
}

// trayLoop keeps the icon up to date and does what the menu asks, one thing at a time.
func trayLoop(status *systray.MenuItem, tunnelRows []*systray.MenuItem, closeTunnels, screen, update, exit *systray.MenuItem, blue, grey []byte) {
	var (
		problem      string // the last action's error, shown for a while
		problemUntil time.Time
		shownBlue    *bool // which icon is up, so it is only replaced when it changes
		updateAsked  time.Time // when Update headnode… was chosen: only a later result is about it
	)
	refresh := func() {
		st := readTrayState()
		line, isBlue := trayView(st.running, st.connected)
		if st.err != nil {
			line, isBlue = st.err.Error(), false
		}
		// An update that failed says so here: it ran elevated and with no window, so this is the
		// only place the person can see why (D-67). One that worked closes this icon and opens a new one.
		if !updateAsked.IsZero() {
			if failed, at, reason, ok := parseUpdateResult(readUpdateResult()); ok && failed && !at.Before(updateAsked) {
				problem, problemUntil = "Update failed: "+reason, time.Now().Add(time.Minute)
				updateAsked = time.Time{}
			}
		}
		if problem != "" && time.Now().Before(problemUntil) {
			line = problem
		}
		status.SetTitle(line)
		systray.SetTooltip("headnode " + Version + ": " + line)
		// The newest version comes from the agent, which asks the server (D-68).
		label, canUpdate := updateView(Version, readLatest())
		update.SetTitle(label)
		if canUpdate {
			update.Enable()
		} else {
			update.Disable()
		}
		// What the agent last wrote. With the service stopped nobody updates it, so what is
		// left in the registry is not true any more.
		var lines []string
		if st.running {
			lines = readTunnels()
		}
		rows := trayTunnelRows(lines, len(tunnelRows))
		for i, row := range tunnelRows {
			if i < len(rows) {
				row.SetTitle(rows[i])
				row.Show()
			} else {
				row.Hide()
			}
		}
		if shownBlue == nil || *shownBlue != isBlue {
			if isBlue {
				systray.SetIcon(blue)
			} else {
				systray.SetIcon(grey)
			}
			shownBlue = &isBlue
		}
		// The agent switches the screen for the icon, so with headnode off there is
		// nobody to ask (and nothing to reach the screen through anyway).
		if st.vncKnown && st.running {
			screen.Show()
			if st.vncRunning {
				screen.SetTitle("Stop VNC")
			} else {
				screen.SetTitle("Start VNC")
			}
		} else {
			screen.Hide()
		}
	}
	fail := func(what string, err error) {
		problem = what + ": " + err.Error()
		problemUntil = time.Now().Add(15 * time.Second)
	}

	refresh()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			refresh()
		case <-closeTunnels.ClickedCh:
			if err := askAgentCloseTunnels(); err != nil {
				fail("Could not close the tunnels", err)
			}
			refresh()
		case <-screen.ClickedCh:
			st := readTrayState()
			screen.Disable()
			if err := askAgentVNC(!st.vncRunning); err != nil {
				fail("Could not switch VNC", err)
			}
			screen.Enable()
			refresh()
		case <-update.ClickedCh:
			// The update runs as an administrator, behind the system's own prompt, with no
			// window. If the person cancels, nothing happens. If they accept, it replaces the
			// program, closes this icon and starts a new one (D-67).
			updateAsked = time.Now().Add(-2 * time.Second) // a little before, so a result in the same second counts
			if err := runUpdate(); err != nil {
				fail("Could not start the update", err)
				refresh()
			}
		case <-exit.ClickedCh:
			// Exit: headnode off completely, then the icon goes. If turning it off fails the
			// icon stays and says why: closing it would leave headnode running with no
			// way to see that.
			exit.SetTitle("Exiting…")
			exit.Disable()
			if err := switchAgent(false); err != nil {
				fail("Could not turn headnode off", err)
				exit.SetTitle("Exit")
				exit.Enable()
				refresh()
				continue
			}
			systray.Quit()
			return
		}
	}
}

// trayState is what the icon knows about this machine.
type trayState struct {
	running, notAtBoot, connected bool
	vncKnown, vncRunning         bool  // TightVNC is installed, and running
	err                          error // headnode itself cannot be looked at
}

func readTrayState() trayState {
	var st trayState
	s, err := openService(serviceName, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		switch {
		case errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST):
			st.err = errors.New("headnode is not installed")
		case errors.Is(err, windows.ERROR_ACCESS_DENIED):
			st.err = errors.New("no permission: run the install command again")
		default:
			st.err = err
		}
		return st
	}
	defer s.Close()

	if status, err := s.Query(); err == nil {
		st.running = status.State == svc.Running || status.State == svc.StartPending
	}
	if cfg, err := s.Config(); err == nil {
		st.notAtBoot = cfg.StartType != mgr.StartAutomatic
	}
	if st.running {
		st.connected = parseStatus(readStatus(), time.Now())
	}
	if v, err := openService(vncServiceName, windows.SERVICE_QUERY_STATUS); err == nil {
		defer v.Close()
		st.vncKnown = true
		if status, err := v.Query(); err == nil {
			st.vncRunning = status.State == svc.Running || status.State == svc.StartPending
		}
	}
	return st
}

// switchAgent turns headnode on or off for good. Off is stopped AND set to start by
// hand, so a reboot does not bring it back, and nothing of headnode runs; on is
// started, and the agent then sets itself to start at boot (service_windows.go). The
// icon changes no configuration itself (D-58): for off it asks the agent with a
// control code, and the agent sets its start type and stops.
func switchAgent(on bool) error {
	s, err := openService(serviceName, trayServiceRights)
	if err != nil {
		return err
	}
	defer s.Close()

	status, err := s.Query()
	if err != nil {
		return err
	}
	running := status.State == svc.Running || status.State == svc.StartPending
	if on {
		if running {
			return nil
		}
		return s.Start()
	}
	if !running {
		return nil
	}
	if _, err := s.Control(ctlTurnOff); err != nil {
		return fmt.Errorf("ask headnode to turn off: %w", err)
	}
	return waitStopped(s) // from service_windows.go
}

// askAgentVNC asks the agent to start or stop TightVNC, the same thing the
// dashboard's Start VNC / Stop VNC does. The agent runs as LocalSystem and may switch
// TightVNC's service; the icon's user may not, and needs not (D-58).
func askAgentVNC(on bool) error {
	s, err := openService(serviceName, trayServiceRights)
	if err != nil {
		return err
	}
	defer s.Close()
	code := ctlVNCOff
	if on {
		code = ctlVNCOn
	}
	if _, err := s.Control(code); err != nil {
		return fmt.Errorf("ask headnode to switch VNC: %w", err)
	}
	return nil
}

// askAgentCloseTunnels asks the agent to close every tunnel of this computer (D-78). The
// agent does the work: the listeners are its own, and the server has to be told that the
// tunnels must stay closed, which only the agent can do.
func askAgentCloseTunnels() error {
	s, err := openService(serviceName, trayServiceRights)
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := s.Control(ctlCloseTunnels); err != nil {
		return fmt.Errorf("ask headnode to close the tunnels: %w", err)
	}
	return nil
}

// runUpdate starts `headnode-agent update` as an administrator, with no window (M10,
// D-67). The system shows its own prompt, naming this program, and nothing runs without
// the person's consent; if they say no, nothing happens. The icon gains no right by it:
// whoever accepts the prompt is an administrator. Nothing is downloaded and run from a
// script: the program that is already installed fetches the new program, runs it once to
// check it, and swaps it in. How it went is written to the registry (writeUpdateResult),
// where the icon reads it.
func runUpdate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString("update")
	if err != nil {
		return err
	}
	err = windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return nil // the person said no at the prompt
	}
	return err
}

// removeTrayAutostart deletes the login entry and the Start menu entry that install.ps1
// made for the person running this (both are per user). Part of `service uninstall`; a
// failure, or no entry, is not worth an error: the point is that afterwards there is none.
func removeTrayAutostart() {
	if key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE); err == nil {
		key.DeleteValue(trayRunValue)
		key.Close()
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		os.Remove(filepath.Join(appData, `Microsoft\Windows\Start Menu\Programs`, trayShortcut))
	}
}
