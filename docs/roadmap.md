# Roadmap

Each milestone is a **vertical slice**: it ends with a demo that runs end to end. Work through them in order, and don't start the next milestone until every done criterion of the current one is checked.

Feature codes (`A1`, `B2`, …) refer to the MeshCentral feature list chosen at the start of the project.

**Milestones M0 to M10 are done: version 1. M11 (accounts) and M12 (Docker) are built and wait for their tests below.** M12 was started before M11's done criteria were checked, because the owner decided so (2026-11-22): the two touch different files, but check both. **M13 (Run as, D-73 to D-76) is done**: it was started on the owner's decision (2026-12-02) while M11 and M12 still wait for their tests, and the owner tested it on a Linux host and closed it on 2026-12-03 (the agent is 0.13.4). **M14 (tunnels between hosts, D-77 to D-79) is done**: the owner ran its tests and closed it on 2026-12-03 (the agent is 0.14.0). **M15 (alerts, Telegram and the Overview, D-80, D-81, D-87 to D-89) is built and waits for its tests** (every item below is checked, the "Done when" line is not yet): it changes the server and the web page only, no agent. **M16 (systemd services, D-82, D-91, D-92) is built and waits for its tests** (started 2026-12-03, written in four parts, finished 2026-12-04; every item below is checked, the "Done when" line is not yet, and the checks need a real Linux host). It changes the agent (0.15.0), the server and the web page. **M17 (changing services without root, D-93) is built and waits for its tests**, below; it was asked for on 2026-12-04, after M16 was written. **M19 (Publish, D-107) is built and waits for its tests** (server and web page only, no agent change). What may come next is in "After the MVP" at the end.

---

## M0 — Foundation
- [x] Own git repo, `.gitignore`
- [x] Docs: README, architecture, protocol, decisions, roadmap, principles, design
- [x] Install Go 1.22+ on the laptop
- [x] Prepare one Linux machine to test the agent on (VM / LXC / WSL)
- [x] `go mod init headnode`, empty folder layout, a server `main.go` that answers "ok"

**Done when:** `go run ./cmd/headnode` runs and `http://localhost:8080` responds.

## M1 — Agent connects & host list (A1, A4, A5, C7, D1)
- [x] `headnode token create`: create an enroll token from the CLI
- [x] `POST /agent/enroll`: the agent gets an id + secret and saves them to `agent.json`
- [x] WS `/agent/connect`: `hello` + `heartbeat` (info read from `/proc`)
- [x] Reconnect with backoff
- [x] In-memory registry of online agents, `last_seen_at` in SQLite
- [x] **Hosts** page: host table, online/offline status, CPU/RAM/disk
- [x] **Host detail** page: full info

**Done when:** you start the agent on a VM and the host shows up *online* within 2 seconds. Stop the agent, and the host turns *offline* within 60 seconds. Restart the server, and the agent reconnects on its own.

⚠ M1 has no login yet, so the server listens **only** on `127.0.0.1` (the default). Don't deploy it to a VPS yet.

## M2 — Login, groups, permissions, audit (C1, C2, C5, A7)
- [x] First user created from the CLI: `headnode user create --admin`
- [x] Login/logout, cookie session, auth + Origin middleware
- [x] Groups, members + roles, the `can()` function
- [x] Enroll tokens from the dashboard (admin)
- [x] Rename / move group / delete host
- [x] Audit log + **Audit** page
- [x] Simple login rate limit

**Done when:** without login, every `/api/*` returns 401. A viewer cannot see hosts outside their groups. Every action above appears in the audit log.

## M3 — Web terminal (B1)
- [x] `POST /api/hosts/{id}/sessions` + the `open` message
- [x] Relay: pair browser WS ⇄ agent WS, 15-second timeout
- [x] Agent: shell in a PTY, resize
- [x] Terminal page with xterm.js (vendored)
- [x] Hosts row: Shell action
- [x] WAN address (seen by server)

**Done when:** `htop` and `vim` on the VM work normally from the browser, resizing the window resizes the terminal, and closing the tab kills the shell process on the host.

## M4 — File manager & bulk file send (B2, B3)
- [x] `files` session: list, mkdir, rename, delete, stat
- [x] Download from a host (`download` session → HTTP response)
- [x] Upload to the server + `POST /api/transfers` + `fetch` on the agent (`.part` → check sha256 → rename)
- [x] File manager page + "Send to multiple hosts" dialog
- [x] File change audit (D-37): the agent reports each mkdir/rename/delete, the server audits it under the session's user

**Done when:** the K3s Manager binary (~15 MB) is sent to 3 hosts at once with mode `0755`, with status visible per host, and a 1 GB file downloads without the server's RAM spiking.

## M5 — TCP tunnel / port forward (B6)
- [x] `tunnel` session in the agent
- [x] `hnctl login`, `hnctl forward 2222:<host>:127.0.0.1:22`
- [x] Host list via `hnctl hosts`

**Done when:** `ssh -p 2222 root@localhost` from the laptop logs into a VM behind NAT.

## M5.5 — Pre-production polish
- [x] An admin can delete an uploaded file (Uploads page, confirm dialog, audited). The blob leaves the disk only when no other upload shares it, and a file that is being sent cannot be deleted (D-38)
- [x] The data directory is created `0700` (it holds password hashes, agent secret hashes and uploads)
- [x] Hosts page: "N hosts · M online" in the count pill, computed in the browser
- [x] Sidebar: a muted line with the server version and uptime, from `/api/me`
- [x] File manager quality of life (D-39): upload keeps both files, Move, Copy, Copy path, sort, filter, hidden files, multi-select, rename in the row, Properties (with a folder's size), chmod
- [x] File manager, third round (D-41): download a folder as a zip, view/edit a text file, send a file from a host to other hosts, drag and drop to upload and to move
- [x] Several files per upload and per send (D-42)
- [x] Send several items and whole folders from a host to other hosts (D-43): zip, `extract`, safe unpack on the agent

**Done when:** deleting an upload from the dashboard removes its row and (when nothing else uses it) its file in `data/files/`, a brand-new data directory has mode `0700`, the Hosts page shows the online count, and the sidebar shows the server version and uptime.

## M6 — Easy install & deploy (A2, C8)
- [x] Cross-OS/arch builds (`GOOS`/`GOARCH`), agent binaries served by the server (D-40)
- [x] `install.sh`: download the agent, enroll, install a systemd service (D-46); the agent runs as the installing user (D-48)
- [x] `headnode-agent service install|uninstall` (D-46)
- [x] VPS deploy guide: headnode as a service + Caddy, from a git clone with `start.sh` (`docs/deploy.md`, `deploy/`, D-45). Its checklist must include: **an existing data directory must be `chmod 700`** (the server creates new ones `0700`, but `os.MkdirAll` never changes a directory that already exists, and this one holds password hashes, agent secret hashes and uploaded files)

**Done when:** a new host can be managed from the public dashboard with **one** command.

---

Remote Windows is planned as two milestones (D-44). The idea: the agent never touches the screen. A normal VNC server on the host does that, listening on loopback only, and the agent reaches it with the `tunnel` session that already exists (D-35 stays as it is).

## M7 — Windows agent, minimal (D-12, D-44)
- [x] Windows system info (`sysinfo_windows.go`): hostname, OS version, CPU, RAM, disks, uptime (D-47)
- [x] The agent runs as a Windows service: `headnode-agent service install|uninstall` on Windows (D-47)
- [x] `windows/amd64` added to the build script and to the served agent list (D-40, D-47)
- [x] `install.ps1`: download the agent, enroll, install the service (same flow as `install.sh`)
- [x] Hosts page: Shell and Files are hidden for Windows hosts until they work there
- [x] Guide: TightVNC (or UltraVNC) on Windows, as a service, **loopback connections only**, with a password; optional: OpenSSH Server and RDP, reached with `hnctl forward` (`docs/windows.md`)

**Done when:** a Windows host is added with one command and shows *online* with CPU/RAM/disk. `hnctl forward 5900:<host>:127.0.0.1:5900` plus a VNC viewer on the laptop controls its screen, including the login screen. On a Windows Pro host, `hnctl forward 3389:<host>:127.0.0.1:3389` plus `mstsc` opens RDP.

## M8 — VNC in the browser (B4)
- [x] noVNC added, with a decisions entry (D-49); the server downloads it itself in `start.sh` (D-52)
- [x] The browser may open a `tunnel` session to `127.0.0.1:5900` only: same role as a shell in `can()`, audited, Origin-checked
- [x] Viewer page (**Screen** tab): screen scaled to the window, Ctrl+Alt+Del button, disconnect; a clear message when nothing listens on 5900
- [x] **VNC** button on host rows, and the Screen tab, shown for hosts that have a screen (Windows, or where the agent found a VNC server or can start one): none for a server with no display (D-50, D-65)
- [x] Screen page: Start VNC from the page, and zoom, pan and 1:1 for a host with several monitors (D-65)
- [x] **Start VNC** / **Stop VNC** from the dashboard for Windows hosts, to save the machine's resources (D-51)
- [x] `install.ps1` installs TightVNC 2.8.90 itself, loopback only, switched off, so a client runs one command and gets the screen (D-50, D-53); `-NoVnc`, `-VncPassword` and `-ReplaceVnc` options
- [x] Linux desktops (tested on a Raspberry Pi 5): `install.sh` prepares wayvnc or x11vnc, and Start VNC / Stop VNC run it on `127.0.0.1:5900` (D-54)

**Done when:** from the public dashboard, a Windows host's screen opens in a browser tab, mouse and keyboard work, Ctrl+Alt+Del reaches the login screen, and closing the tab ends the session on the host. A Linux host with a VNC server works the same way. A Windows host added with the one install command shows **Start VNC** (the screen is off by default, D-50), and after one click its VNC button, with nothing else to install.

## M9 — Windows tray icon: see that headnode is on, and exit it at the laptop (like Tailscale)
The idea: a person at the Windows machine must be able to turn headnode off, and be **certain** it is off, without typing commands. The dashboard cannot do this (the agent is the link to it), so the switch lives on the machine itself.
- [x] The agent service lets the person who installed it start it and send it the icon's control codes without administrator rights (the service's permissions are set at install time), so a program in their own session can turn it off and on; never the right to reconfigure a service (D-58)
- [x] `headnode-agent tray`: a tray icon in the user's session, in the same `.exe`: blue (the logo's colour) when the agent is connected, grey when it is running but cannot reach the server (D-60)
- [x] Menu: the status line, **Start VNC / Stop VNC** (the screen, D-51), **Exit** (D-59, D-60). No "Turn off / on" item and no "off" state in the icon: headnode is on with its icon, or off with none
- [x] "Off" really is off: after Exit the service is stopped **and** set not to start at boot, the icon is gone, and nothing of headnode runs until the headnode app is opened
- [x] `install.ps1` starts the tray at login (a per-user entry in the registry's Run key) and starts it now; `-NoTray` skips it; uninstalling the service removes the entry
- [x] Decisions entry for how the icon is drawn and how it talks to the service: the library `fyne.io/systray` (approved by the owner) and service permissions with control codes, never the right to reconfigure a service (D-57, D-58)
- [x] Guide in `docs/windows.md`: what the icon does, how to check by hand that headnode is off (`Get-Service headnode-agent`, `Get-Process headnode-agent`, nothing on port 5900)
- [x] **Exit** in the menu (in place of Quit) turns headnode off completely and closes the icon; **headnode** is a searchable Start menu app that shows the icon again and turns headnode on (D-59)

**Done when:** after installing with the one command, a blue tray icon appears; **Exit** closes the icon, the host goes *offline* in the dashboard within a minute, `Get-Service headnode-agent` says `Stopped` and `Manual` (D-58), no `headnode-agent` process exists, and a reboot does not bring it back or show an icon; typing **headnode** in the Start menu and opening it shows the icon and turns all of it back on. Linux has no tray (a Raspberry Pi or a server is managed with `systemctl`).

## M10 — Update notice: the dashboard says which agents are behind, the update stays manual (D-66)
The idea: the installers already update a host (run the install command again without a token). What is missing is knowing **which** hosts need it. The server tells you; you update each machine yourself.
- [x] The agent build script writes the agent version to `dist/VERSION`, next to the programs
- [x] The server reads `dist/VERSION` when it needs it (not once at start: agents can be rebuilt without a restart, D-40) and compares it with the version each agent sends in `hello`, number by number (`0.10.0` is newer than `0.9.2`)
- [x] Hosts page: an **Update available** badge on hosts that are behind, and "· N outdated" in the count pill
- [x] **How to update** dialog on such a host: the command for its OS and its agent, with a Copy button (D-67): `sudo headnode update` on Linux (paste it in the Shell tab), the tray's **Update headnode…** on Windows; the install command once, for an agent older than 0.11.0
- [x] The agent updates itself (D-67): `headnode-agent update`, on Linux `sudo headnode update` (`install.sh` links `headnode` to the agent). It reads `/download/VERSION`, downloads the program for its system next to the installed one, runs it with `version` to check it, and swaps it in and restarts the service. "Up to date" changes nothing
- [x] Windows tray: an **Update headnode…** menu item that starts that command elevated and with **no window**, behind the system's own administrator prompt. If the prompt is cancelled, nothing changes; if the update fails, the icon says why; if it works, the icon closes and comes back. From afar: Screen tab → tray icon → Update → prompt, through VNC
- [x] No new protocol message; no `dist/VERSION` means no badges and "cannot ask the server", not a crash

**Done when:** after building a newer agent into `dist/`, the hosts with the older version show *Update available* without restarting the server; running the command from the dialog (`sudo headnode update` on a Linux host) makes its badge disappear after it reconnects. On a Windows host, **Update headnode…** in the tray, after the administrator prompt and with no window, does the same and leaves one blue icon. Running `sudo headnode update` again says the host is up to date and changes nothing.

## M11 — Accounts: the last MVP slice (D-69)
The idea: today a password is set once, when the user is created, and never again; and `hnctl` tokens cannot be revoked from the dashboard (D-36). Fix the account basics. No picture upload: everyone gets one placeholder picture.

**Before building:** put the picture at **`web/sadaharu.jpg`** (next to `headnode-mark.svg`). It is compiled into the server like the logo, so the build fails until the file is there.

**Profile page (every user, for themselves)**
- [x] Change password: the current password is required; afterwards every **other** session of that user ends, `hnctl` tokens included; audited
- [x] Display name (optional), shown in the sidebar instead of the username; the username itself never changes
- [x] Logged-in sessions: browsers and `hnctl` tokens, with when they were last used, and **Sign out everywhere else** (each one can also be signed out on its own)
- [x] Reached by clicking the user block at the bottom of the sidebar (its menu: Profile, Log out)

**Users page (admin)**
- [x] Reset a user's password (ends all of that user's sessions)
- [x] Disable / enable a user instead of deleting: a disabled user cannot log in, and their sessions, tokens and open shells end at once
- [x] Make admin / remove admin
- [x] Guards: nobody can disable or demote themselves, and the last enabled admin cannot be disabled or demoted
- [x] Every change above is in the audit log

**Picture**
- [x] `web/sadaharu.jpg` added to the `//go:embed` line in `web/embed.go` and served like the logo
- [x] The sidebar user block and the Profile page show it for **every** user, in place of the initials

**Done when:** a user changes their password and their other browser and `hnctl` are logged out; an admin disables a user and that user's open shell closes and login fails; the last admin cannot remove their own admin rights; every one of these appears in the audit log; the sidebar shows the placeholder picture and the display name.

## M12 — Docker on a host (D-70)
The idea: the agent talks to the host's Docker Engine on its socket and shows containers, Compose stacks, images, volumes and networks in a **Docker** tab, with the `docker` command behind every button. Linux only. Nothing is forced: when Docker refuses, its own message is shown. The course this serves (Compose stacks, image sizes, named volumes, delivery by image tag) is why: the tab shows in one page what takes many commands in a terminal.
- [x] Heartbeat: whether the host has Docker and whether the agent may use it (`docker`: `none`, `no_access` or `ok`)
- [x] The agent picks the Engine API version from the engine's own `/version`, never above the newest one it was tested with and never below the engine's minimum
- [x] `docker` session: containers, inspect (environment values hidden), logs, start / stop / restart / remove, images, remove_image, volumes, networks, prune
- [x] Compose stacks from the containers' labels: list, down, up, restart, "down and up again" (`docker compose`, arguments always separate)
- [x] Every change is audited as `docker_<op>`, refused ones included (`docker_change` control message, like `file_change`)
- [x] **Docker** tab on the host page, shown only when the host has Docker; every action shows its command, a refusal shows Docker's own message
- [x] The agent is 0.12.0, so the Hosts page offers the update (M10)

**Done when:** on a VM with Docker and a Compose stack, the Docker tab lists the stack, its containers and the image revision each runs; the logs of a container show; "down and up again" keeps a named volume's data; stopping and starting a container works; removing a running container shows Docker's refusal, and removing it after a stop works; removing an image that a container uses shows Docker's refusal; each of these, refusals included, is in the audit log; a viewer cannot open the tab; a host without Docker has no tab.

Not in M12: redeploying a container with another image tag, rollback to the previous container, forced removes, building or pulling images, editing compose files, an interactive `docker exec` (the Shell tab does that), Swarm, Docker on Windows or macOS.

## M13 — Run as an app account (D-73)
The idea: apps are deployed under their own accounts (`app1`, `app2`), and the agent's account cannot reach them. An **admin** picks **Run as** on the Shell tab, the file manager, a download or a file send, and the agent switches to that account for that one session through `sudo` and its own `helper` mode. The agent stays non-root (D-48). Root on the host decides which accounts are possible; the dashboard can only choose among them. Build it in the three parts below, in order: each part is usable on its own.

**Part 1: foundation and Shell**
- [x] `sudo headnode add app1` / `remove app1` / `headnode user` (D-74, which replaced the first form of this item, `install.sh --run-as`): root only; validates each name before writing anything (exists; not uid 0; not the agent's account as the unit names it; not in `sudo`/`wheel`/`admin`; warns for `docker`), writes `/etc/sudoers.d/headnode-agent` (`root:root 0440`, `visudo -cf` before it is moved in), rewrites the unit's `-run-as`, restarts the agent, prints "<agent user> can act as: …"; fails clearly when `sudo` is missing or the agent runs as root
- [x] `run -run-as …` reads the list from `ExecStart`; installing or updating the agent again (`service install`, so `install.sh`) keeps the list and moves the sudoers rule along when `--user` changes; `service uninstall` removes the sudoers file
- [x] At start the agent checks that its program and the program's folder are root-owned and not group/other-writable (else run-as is off, and the log says why), then probes each account with `sudo -n -u NAME -- <exe> helper ping`; uid 0 is refused whatever the list says
- [x] `hello` gains `user` and `run_as` (the accounts that passed); `shell` params gain `run_as`; `docs/protocol.md` updated
- [x] `helper ping` and `helper shell`: environment from the account (`HOME`, `USER`, `LOGNAME`, `SHELL`, `PATH`, `XDG_RUNTIME_DIR` when `/run/user/UID` exists), starts in home (or `/`), execs the login shell; `nologin`/`false` gets `/bin/bash` and a one-line notice
- [x] The agent refuses a `run_as` that is not in its own `-run-as` list; the PTY runs `sudo -n -u NAME -- <exe> helper shell`, arguments separate
- [x] Server: `actionRunAs` (granted by no role: admins only) is the `need` of every run-as session; `run_as` is accepted only if the host's current `hello` lists it; audit `run_as=NAME` on `session_open` and `session_close`
- [x] Hosts API sends `user` and `run_as` to admins only; one account drop-down of account names only, at the top right of the host page (D-75: no label, one choice for the Terminal, Files and Docker tabs for as long as you stay on the host, the agent's own account again on the next visit), shown only to admins and only when the host lists accounts; the terminal's browser tab says `NAME@host`

**Part 2: file manager**
- [x] `files` params gain `run_as`; `helper files [-readonly]` serves newline-delimited `FileRequest`/`FileResponse` on stdin/stdout with the same `doFileOp`
- [x] The agent relays the session to the helper: refuses changes itself when the session is read-only, bounds each answer line (8 MB), checks the id, and makes the `file_change` reports itself from the request and the answer; audit lines carry `run_as`
- [x] The file manager uses the account chosen for the host (one drop-down at the top right of the host page, D-75; it replaced the first form of this item, a box in the file manager header with a badge)

**Part 3: download and file send**
- [x] `download` params gain `run_as`: `helper download PATH` writes the header and bytes (a folder as zip) to stdout, the agent relays them; the writers are split from the WebSocket into an `io.Writer`
- [x] `fetch` gains `run_as`: the agent downloads with its credentials and pipes the body into `helper put …`, which does the `.part` file, the SHA-256 and size check and the rename (or the unzip) as that account, so the files belong to it
- [x] Transfers to several hosts check the account on each host and refuse a host that does not list it, with a clear message; audit lines carry `run_as`
- [x] **Run as** choice in the upload and transfer dialogs (the "Send to hosts" dialog; uploads and downloads in the file manager use the account of the host page)

**Docker as an app account (D-75, added after Part 3)**
- [x] `docker` params gain `run_as` (`protocol.DockerParams`); `helper docker` serves the Docker tab's requests as JSON lines with the same `dockerSession`, so `docker compose` reads the stack's files as the account that owns them
- [x] The agent relays the session, checks each request itself, matches answers by id (they come back in any order), and makes the `docker_change` reports itself, also for a change that ends after the tab was closed; audit lines carry `run_as`
- [x] The Docker tab uses the account chosen for the host; the agent is 0.13.2

**Docs and release**
- [x] `docs/architecture.md` §6 (permissions table) and §7 (what run-as means), README security model, `docs/deploy.md`: the dedicated agent account is the recommended setup for hosts that use run-as
- [x] The agent is 0.13.0, so the Hosts page offers the update (M10); 0.13.1 adds `sudo headnode add` (D-74), so hosts that already run 0.13.0 are offered the update again

**Done when:** on a VM with an agent running as a dedicated account and on which `sudo headnode add app1` was run: an admin opens a Shell as `app1`, `whoami` says `app1`, and a `nologin` account gets bash with the notice; the file manager as `app1` lists `/home/app1` (or the app folder), edits a file, and the file still belongs to `app1`; a file and a folder sent as `app1` belong to `app1`; a download as `app1` of a file only `app1` can read works; each of these is in the audit log with `run_as=app1`, and `/var/log/auth.log` (or the journal) shows the `sudo` lines; an operator and a viewer see no Run as and get 403 from the API; a `run_as` the host does not list (`root`, `app2`) is refused by the server and, sent by hand, by the agent; removing admin from a user ends their run-as session; an agent older than 0.13.0 is never sent a `run_as`; `sudo headnode remove app1` removes the sudoers file and the dropdown; the install command run again keeps `app1`; `headnode add` as the agent's own non-sudo account is refused. Added while it was being tested (D-75, D-76): the account is chosen once, in the drop-down at the top right of the host page, and kept across the Terminal, Files and Docker tabs until you leave the host; the Docker tab as `app1` restarts a stack whose compose file only `app1` can read (as the agent's own account the stack's buttons are greyed out, saying the file is not readable by this account); a Docker session as another account is refused for an agent older than 0.13.2; and on a host whose agent account may use sudo, `sudo headnode add` accepts another sudo account with a warning, which still asks its own password for sudo.

Not in M13: Windows, `doas`, run-as for tunnels or VNC, letting group operators use it, per-account permissions, choosing accounts from the dashboard (the list belongs to root on the host).

## M14 — Tunnels between hosts, managed from the dashboard (D-77, D-78, D-79)
The idea: today a tunnel needs `hnctl forward` running on a laptop, and the dashboard cannot see it. In M14 a tunnel can also go **from one host to another** (`web-01:8080 → db-01:5432`): the source host listens on its own loopback, the destination host dials its own loopback, and the server joins each connection with the relay that exists. Such a tunnel is **created with a button**, **stored** in the database, comes back by itself when both hosts are online, and is listed, stopped and deleted on a **Tunnels** page. A PC that should be a tunnel end is enrolled as a host (the Windows one has its tray); `hnctl` stays as it is, for computers that are not hosts. The person at a host can always stop the tunnels on it: the tray's **Close all tunnels** on Windows, `sudo headnode tunnels stop` on Linux.

**Part 1: agent and protocol**
- [x] `listen` session: the agent listens on `127.0.0.1:PORT` (loopback only, D-35), port 1-65535, and closes with the operating system's reason when it cannot (`"bind: address already in use"`, `"bind: permission denied"` below 1024 for a non-root agent; the words are the system's, so Windows says its own); the session lives as long as the listener
- [x] For every accepted connection the agent sends `{"type":"incoming","conn":N}` on the `listen` session and keeps the connection at most 15 seconds, waiting for its `rconn`
- [x] `rconn` session (params `{"listener":"s_…","conn":N}`): the agent hands that accepted connection to the session and copies bytes both ways, like `tunnel`; an unknown or expired `conn` closes with a reason
- [x] The destination side is the existing `tunnel` session, unchanged (loopback only); the copy loop moved out of `runTunnel` into `pipe`, which `rconn` shares
- [x] Limits in the agent: at most 64 connections at once per listener (more are accepted and closed at once), at most 20 listeners per host
- [x] **Listeners** in the heartbeat (`listeners`: `[{"proto":"tcp","addr":"127.0.0.1","port":5432,"name":"postgres"}]`): every TCP port in the listening state and every bound UDP port, on **every** address, sorted by port, at most 200; the agent's own tunnel listeners are marked `"tunnel":true`. Linux reads `/proc/net/tcp`, `tcp6`, `udp` and `udp6`; the process name comes from `/proc/<pid>/fd` and is left empty where the agent's account may not look (another account's process, D-48). Windows calls `GetExtendedTcpTable` and `GetExtendedUdpTable` from `iphlpapi.dll` through `golang.org/x/sys/windows`, which the agent already uses (no new dependency), and takes the names from the process list. Until Part 2 the server drops `listeners` from the heartbeat it hands out, so viewers never see them
- [x] **Open point for Part 3 (decided in Part 3, D-85: the narrower claim, no Docker label):** this item first said `name` is `docker-proxy` for a port Docker publishes, but `docker-proxy` runs as root and a non-root agent cannot look at it (D-48), so its port is listed **without a name**. Part 3's *Network (Docker)* label and the Done-when line about it need another way to tell (for example the published ports of the Docker session's `containers`) or a narrower claim; decide when Part 3 starts
- [x] Windows and Linux; the agent is 0.14.0 (the server's check of that version is in Part 2: a version, not a guess, the lesson of D-75)
- [x] `docs/protocol.md` §3 (heartbeat) and §4 gain `listen`, `rconn` and `listeners` in the same commit

**Part 2: server**
- [x] Table `tunnels`: `id`, `created_by`, `src_agent_id`, `src_port`, `dst_agent_id`, `dst_port`, `state` (`enabled` / `stopped_at_host` / `disabled`), `reason`, `note` (optional, at most 100 characters, no control characters: what the tunnel is for, like `ssh for infra-node`), `expires_at` (null = never), `created_at`; a migration (D-30)
- [x] A tunnel is brought up whenever it is `enabled`, not expired and both hosts are online with 0.14.0 or later: the server opens `listen` on the source and plays the client side itself (as it plays the browser for `download`); for each `incoming` it opens `rconn` on the source and `tunnel` on the destination and pairs them in the relay
- [x] Live status, in memory: `active` (with the number of open connections), `waiting for <host>`, `error: <agent's reason>` (tried again after a minute), `stopped at the host`, `disabled: <reason>`, `expired`
- [x] Permission (D-77): the creator needs the role of a shell on **both** hosts, checked when the tunnel is created, every time it is brought up and for every connection; a lost role, a disabled or deleted user, or a deleted host sets `disabled` with the reason, and the tunnel stays down until it is enabled again by someone allowed
- [x] `GET /api/tunnels[?host=ID]`, `POST /api/tunnels` `{src_host, src_port, dst_host, dst_port, expires_in, note}`, `PATCH /api/tunnels/{id}` `{note}`, `DELETE /api/tunnels/{id}`, `POST /api/tunnels/{id}/enable`: the creator and admins may change a tunnel; anyone who may open a shell on one of its two hosts may see it; Origin checks as usual
- [x] The rows of `hnctl forward` (sessions of kind `tunnel` with a bearer token) are listed too, grouped by login session, host and target, as "This computer (hnctl)"; closing one ends its open connections only (hnctl keeps listening: revoking the login on the Profile page is what stops it, D-69). As built (D-84): they come in the `forwards` key of `GET /api/tunnels`, and closing a group is `DELETE /api/tunnels/forwards?login=&host=&target=`
- [x] `listeners` is kept in memory with the heartbeat and given in the host object only to users who may open a shell on that host (it says which services run there); as built, the key is **absent** (not `null`) for everyone else, for an older agent and for an offline host
- [x] For each listener the server adds `reach`, worked out from the address: `host` (`127.0.0.0/8`, `::1`), `network` (`0.0.0.0`, `::`) or `address` (bound to one address of the host only); a TCP listener with `host` or `network` is one a tunnel can reach
- [x] Control message `tunnel_stop` from an agent (the tray or the Linux command): every tunnel with that host as an end becomes `stopped_at_host` (D-78)
- [x] Audit by tunnel, not by connection (D-79): `tunnel_create`, `tunnel_delete`, `tunnel_enable`, `tunnel_stop_host`, `tunnel_disable` (with the reason) and `tunnel_down` (how long it was up and how many connections it carried)
- [x] `src` and `dst` must be two different hosts; at most 20 tunnels per source host (the agent's own limit, checked first by the server)

**Part 3: dashboard**
- [x] **Tunnels** in the sidebar: **every tunnel headnode manages** (the stored tunnels between hosts the user may see), with **Add tunnel** (the page's one primary button) opening the dialog below; one table (`source → destination` with the note, created by, connections, state, since, actions), a count pill ("5 tunnels · 3 active"), the page asks every 5 seconds while it is open
- [x] Under it, a separate section **hnctl forwards**: the `hnctl forward` connections open right now, grouped by login, host and target; they are not managed by headnode (the listener is on a laptop), so they show only while they carry a connection, and the section is hidden when empty
- [x] Host page tabs in this order: **Overview · Network · Tunnels · Terminal · Files · Screen · Docker · Services** (and Proxmox, a link, last as in D-72); each tab still shows only where it applies
- [x] A **Tunnels** tab on the host page with the tunnels that touch that host and **Add tunnel** with this host filled in, and a **Tunnel** button among the Hosts row's actions (online hosts with agent 0.14.0 or later that the user may open a shell on): it opens the Add tunnel dialog right on the Hosts page, with that host filled in as the destination, and the dialog's ⇄ swaps it to the source; it is a sixth button next to Files, Shell, VNC, Docker and Proxmox, not hidden in a menu (owner's choice, 2026-12-03)
- [x] **Add tunnel** dialog: a **Source** cell and a **Destination** cell (host drop-down and port; the address is always `127.0.0.1` and is shown, not asked), with a **⇄** button between them that swaps the two cells; opened from a host it starts with that host as the destination, opened from the Tunnels page both are empty; hosts older than 0.14.0 are listed but greyed out, with "update the agent"
- [x] The source drop-down also offers **This computer (hnctl)**: then the dialog shows the `hnctl forward …` command and a Copy button instead of **Create** (hnctl itself does not change); it is never offered as a destination
- [x] A **Network** tab on the host page (anyone who may open a terminal there), drawn once per visit with a **Refresh** button (like Docker; the Overview is redrawn every 2 seconds, which a table with buttons cannot be): **Addresses** (LAN and WAN, also still on the Overview) and **Listening ports** with a filter **All · Network · Host only**: port, protocol, address, process, **Reachable from** (*Host only*, *Network* in the warning colour or *Only <address>*), and **Tunnel to it** for a TCP port a tunnel can reach, which opens the Add tunnel dialog with this host and port as the destination; the agent's own tunnel listeners are tagged "headnode tunnel". No firewall rules (they need root) and no claim about the internet: *Network* means reachable from the host's networks, which a router or a cloud firewall may still block
- [x] **Port suggestions**: once a host is chosen in a cell, its port box offers that host's TCP listeners that a tunnel can reach (`5432 postgres`, `22`), and typing any other port still works; in the source cell, ports already in use are marked so a clash is seen before Create (as built: the source cell offers no list, and says "Port N on host is in use…" under the cell as soon as the port is typed)
- [x] **Expires** in the dialog: 1 hour, 8 hours (default), 1 day, 7 days, never
- [x] **Note** in the dialog (optional, one line), shown muted under the tunnel in the table and editable from the row (creator and admins)
- [x] Actions per row: **Delete** (confirmed, names both ends), **Enable** for a stopped or disabled tunnel

**Part 4: stop at the host (D-78)**
- [x] Windows: the agent writes its tunnels to `HKLM\SOFTWARE\headnode`, value `Tunnels` (one line each: `127.0.0.1:8080 → db-01:5432`), next to `Status` (D-63); the tray shows the list and **Close all tunnels**, which sends the new control code `131`; the agent closes them and sends `tunnel_stop`. As built (D-86): the list has up to five rows above the item (a tray menu cannot grow once it is up), and only the tunnels that **start** at the host are in it; Close all tunnels is always there, because it also ends tunnels that end at the host
- [x] Linux: `headnode tunnels` lists them (the agent writes the same lines to `/run/headnode-agent/tunnels`, a `RuntimeDirectory` of its unit), `sudo headnode tunnels stop` signals the service (`SIGUSR1`) to do what control code `131` does. As built: listing needs no root, and a unit from before M14 has no folder until `service install` is run again
- [x] A tunnel stopped at a host never comes back by itself; the dashboard shows "stopped at <host>" and only **Enable** brings it back. As built (D-86): the stop is sent ahead of the next heartbeat, stays pending while the connection is down, and a `listen` is refused until it has been sent

**Docs and release**
- [x] `docs/protocol.md` (§3 `tunnel_stop`, §4 `listen` and `rconn`, §1 the `/api/tunnels` routes and audit actions), `docs/architecture.md` (§4 kinds of session, §6 the table, §7 what a tunnel between hosts reaches), `docs/windows.md` (the tray menu, and that operators of the host's group can make it listen), `docs/deploy.md` (traffic goes through the VPS)
- [x] The agent is 0.14.0, so the Hosts page offers the update (M10)

**Done when:** with two Linux hosts and a Windows host online: a tunnel `web-01:15432 → db-01:5432` made from web-01's Tunnel action carries `psql -h 127.0.0.1 -p 15432` on web-01; it shows `active` with its connection count on the Tunnels page and on both hosts' Tunnels tab, and a running `hnctl forward` shows under **hnctl forwards**, not among the managed tunnels; the host page's tabs are in the order Overview, Network, Tunnels, Terminal, Files, Screen, Docker, Services; the server restarted, it comes back by itself; db-01 stopped, it says "waiting for db-01" and comes back when db-01 does; a tunnel to a port that is in use on the source says the agent's reason; a viewer cannot see the Tunnel action and gets 403 from the API; removing the creator's operator role on db-01 disables the tunnel with that reason, and it does not come back until enabled; **Close all tunnels** in the Windows tray and `sudo headnode tunnels stop` on Linux stop every tunnel of that host, the dashboard says "stopped at <host>", and they stay down until **Enable**; a 1-hour tunnel is `expired` after an hour; the swap button turns `web-01 → db-01` into `db-01 → web-01`; choosing db-01 as the destination offers `5432` in its port box, and choosing a source port that is already in use there is marked before Create; db-01's Network tab lists `5432` as *Host only* and `22` as *Network*, and **Tunnel to it** on `5432` opens the dialog with db-01:5432 as the destination; choosing "This computer (hnctl)" shows the `hnctl forward` command, and running it makes the row appear under that name; a host older than 0.14.0 is greyed out in the dialog; the audit log has one line per create, delete, stop, disable and down, and none per connection.

Not in M14: targets other than the host's own loopback (D-35 stays), listening on anything but `127.0.0.1`, UDP, SOCKS (`ssh -D`), `hnctl reverse` and `hnctl` as a device that the dashboard drives, closing one tunnel at a time from the tray, traffic counters, a tunnel with the same host at both ends.

## M15 — Alerts, Telegram, and the Overview page (D-80, D-81, D-87 to D-89)
The idea: the dashboard only helps when it is open. In M15 the server watches what the agents already send (D-02's heartbeat, the tunnels of M14), opens an **alert** when something is wrong, closes it when it is right again, and tells the people who may see that host on **Telegram**. The first page after login becomes an **Overview** whose main content is the open alerts. No agent change: everything is decided on the server.

**Alerts (server)**
- [x] Rules, fixed in code with thresholds an admin can change in **Settings**: *host offline* (no control connection for 5 minutes), *disk full* (system disk ≥ 90%), *memory full* (≥ 95% for 10 minutes), *tunnel down* (an enabled tunnel of M14 not active for 5 minutes, with its reason), *agent outdated* (info only: shown, never sent). As built (D-87, D-89): the thresholds are saved by `PUT /api/settings/alerts` and edited on the **Settings** page
- [x] An alert is one row per rule, host and subject while it is open (no duplicates): `alerts` table with `rule`, `agent_id`, `subject`, `severity` (`critical` / `warning` / `info`), `opened_at`, `resolved_at`, `acked_by`, `acked_at`; it **resolves by itself** when the condition is gone. As built: also `detail` (the value, in words) and `notified` (the "opened" message went out); a partial unique index makes "no duplicates" true in the database
- [x] Rules are checked every 30 seconds (an offline host sends nothing). As built (D-87): **not** on every heartbeat: the heartbeat comes every 20 seconds, no rule needs an answer faster than the next look, and one place that decides is simpler than two
- [x] **Ack** (anyone who may see the host): the alert stays open until it resolves, but is not sent again and is shown muted
- [x] **Mute host** for 1 h, 8 h, 24 h (operators of the host, admins): nothing about that host is sent while muted, for maintenance; alerts are still recorded. As built: the body is `{"hours": 1 | 8 | 24}`, not an end time
- [x] `GET /api/alerts` (open ones, and the last 7 days with `?all=1`), `POST /api/alerts/{id}/ack`, `PUT /api/hosts/{id}/mute` `{hours}` / `DELETE`; a user sees alerts only for hosts they may see
- [x] Audit: `alert_ack`, `host_mute`, `host_unmute`, `alert_settings`

**Telegram**
- [x] **Settings → Telegram** (D-88, D-89) (admin): the bot token, write-only (stored in the data folder as a `0600` file, never in an API answer, a log or the audit), **Test**
- [x] **Profile → Telegram** (D-88, D-89) (every user): **Connect Telegram** shows `t.me/<bot>?start=<code>` (a random one-time code, valid 10 minutes); the user presses Start in Telegram, the server sees `/start <code>` and links that chat to the user; **Disconnect**
- [x] The server reads Telegram with **long polling** (`getUpdates`), outbound only: no webhook, no new public endpoint; it reads only `/start <code>` and ignores every other message
- [x] A message when an alert opens and when it resolves, to every linked user who may see the host and is not disabled, unless acked or the host is muted; plain text with a link to the host's page
- [x] Audit: `telegram_link`, `telegram_unlink`, `telegram_token_set` (and `telegram_token_clear`, `telegram_url_set`)

**Overview page**
- [x] The page after login (the Hosts page stays in the sidebar): counts (hosts online, open alerts, agents outdated, tunnels active), **Active alerts** with Ack and Mute, a compact **Hosts** grid (status, CPU, RAM, disk, the value that triggered an alert in its colour), **Recent activity** for admins (the last audit lines), and the **Telegram** card (connected or **Connect Telegram**). As built (D-89): the page is `#/` and the Hosts list moved to `#/hosts`; *Open alerts* counts critical and warning, the list shows the info ones last; it is made from the routes the other pages use, there is no `/api/overview`
- [x] It asks every 5 seconds while it is open

**Links to the other dashboards (D-81, OD-23)**
- [x] **Settings → Other dashboards** (admin): **Infra-node URL** and **Orchestra-node URL**, each `https://` only, at most 2048 bytes, empty to hide. They are the same for everybody (D-90; D-81 first put them on each user's Profile)
- [x] When set: **Infra-node ↗** and **Orchestra-node ↗** in the sidebar (new tab, `noopener`), **Open in infra-node** on a host's page, and **Add to infra-node** on a tunnel whose source is the server's own host. As built (D-89): the server cannot tell which host is its own, so **Add to infra-node** is on every tunnel the person may change when the Infra-node address is set (the form is only filled in, nothing is sent); the addresses are two rows of the `settings` table, saved by `PUT /api/settings/links` (admin), and ride along in `GET /api/me` for every user
- [x] Audit: `dashboard_links`

**Done when:** stopping an agent opens *host offline* after 5 minutes, a Telegram message reaches the linked users who may see that host and nobody else, and starting it again resolves the alert with a second message; filling a disk past 90% opens *disk full*; an acked alert is not sent again; a muted host sends nothing while muted; a viewer of another group sees neither the alert nor the message; the bot token never appears in an API answer or the audit log; the Overview is the first page after login and shows the alert; with an Infra-node URL set by an admin in Settings, every user's sidebar link and **Open in infra-node** open it in a new tab, and a URL that is not `https://` is refused.

Not in M15: graphs or history of metrics (Netdata or Grafana do that: a link, like D-72), alert rules written by users, e-mail, Slack or webhooks, Telegram commands beyond `/start`, a container that stopped (the heartbeat does not carry containers), a group chat for a team, an alert for a **new port open to the network** (the listeners of M14 would allow it; held back for now, 2026-12-03).

## M16 — systemd services on a host (D-82, D-91, D-92)
The idea: a **Services** tab that shows a Linux host's systemd services, with a short **Watched** list per host that M15 turns into alerts. Read-only, unless the agent runs as root.

Built in four parts, in this order: **Part 1, the agent and the protocol** (the `services` session, `service_change`, `watch_set`, the heartbeat's `units`, `services` in hello; agent 0.15.0; D-91) · **Part 2, the server** (opening the session with the right checks, the Watched table and its API, sending `watch_set`, the audit, the alert rule; D-92) · **Part 3, the Services tab** · **Part 4, docs and release** (README, deploy.md, architecture.md, design.md). All four are written. The items below are checked because each is built and its Go tests were written; none has been run against a real host yet, which is what "Done when" is for.

**As built, Part 1 (agent, D-91):** `agent/services.go`, `protocol/services.go`. Everything under `services` in `docs/protocol.md` §4 and §3 is done on the agent's side and tested with a fake `systemctl` and `journalctl`; nothing of it can be tried from the dashboard yet. Two things beyond the list below: the agent **refuses to stop or restart its own unit**, and `list` also reads the unit files, so that services that are not loaded are listed.

**As built, Part 2 (server, D-92):** `server/services.go` and edits in `sessions.go`, `agents.go`, `audit.go`, `hosts.go`, `alerts.go`, `alerts_api.go`, `telegram.go`, a new migration (`watched_services`). The server opens the session (shell role; `400` for a host that cannot serve it), keeps the Watched list and sends `watch_set`, audits `service_<op>` / `service_watch` / `service_unwatch`, and opens `service_down` after a minute (seen and notified only with the shell role). The host list has `can_services` and `services_root` for the page. Tested with a fake agent; the real `systemctl`, and the tab, are not tried yet.

**As built, Part 3 (the tab, `web/app.js`, `web/style.css`):** `mountServices`, drawn once per visit like Docker and reusing its styles. Watched (with failed ones added), Failed, Running and All, a filter, a bookmark per row, Start / Stop / Restart only with `services_root` (and never for `headnode-agent`), a page per unit with Status and Logs, and the audit labels `service_*`. It has been syntax-checked only (`node --check`), not tried in a browser against a real host.

- [x] `services` session (like `docker`, the role of a shell): `list` (services only: `systemctl list-units --type=service --all` and the unit files, with separate arguments, never a shell), `status` (`systemctl show` of one unit: state, since, main PID, memory, the unit file's path) and `logs` (`journalctl -u <unit> -n 200 --no-pager`); unit names checked against a strict pattern before they reach `systemctl`
- [x] `start`, `stop`, `restart` **only when the agent runs as root** (`user` is `root` in its `hello`); otherwise the agent refuses them and the tab has no such buttons, with one line saying why
- [x] When the agent's account cannot read the system journal, `logs` says so and how to fix it (`sudo usermod -aG systemd-journal <user>`, then restart the agent)
- [x] **Watched** services per host (operators and admins): a table on the server; the server sends the list to the agent (`watch_set`, a new control message) and the heartbeat carries their states (`units`: name → `active` / `failed` / `inactive` / …)
- [x] M15 rule *watched service down*: a watched service not `active` for 1 minute (warning)
- [x] The tab: **Watched** (the default, with every failed service added even if not watched), **Failed**, **Running**, **All**, and a search box; template units are hidden; a **pin** on each row adds it to or removes it from Watched
- [x] Every start, stop and restart is audited as `service_<op>` with the unit, ones that systemd refused included (` FAILED: …`); a change the agent refused before trying (not root, its own unit, a bad name) is not reported, because nothing was attempted; pin and unpin as `service_watch` / `service_unwatch`
- [x] Linux only; the agent is 0.15.0 (M14's is 0.14.0); the tab is shown for hosts whose agent says so in `hello`

**Done when:** on a Linux host the tab lists its services and opens on Watched; pinning `caddy` and stopping it by hand opens *watched service down* in M15 and a Telegram message; its logs show, or the journal hint when the agent may not read them; on a host whose agent is root, Restart works and is audited, and on a host whose agent is not, there is no Restart and the API refuses it; a viewer cannot open the tab.

**The checks for that, in order** (a Linux host with systemd, an operator, a viewer, and Telegram linked):
1. Update the agent to 0.15.0 (`sudo headnode update`). The host shows the **Services** tab for the operator and an administrator, and not for the viewer; a Windows host and a host with an older agent have none.
2. Open it: it lists the services and opens on **Watched** (empty, with its hint). Failed services, if any, are in it. Filter and the four tabs work; a unit page shows Status and Logs.
3. With an agent that is **not** root: no Start, Stop or Restart, one line says why; Logs show the lines, or the `usermod -aG systemd-journal` hint until the account is in that group and the agent restarted.
4. Pin `caddy` (or any simple service): the bookmark fills, and the audit log has *Service watched*. Stop it by hand (`sudo systemctl stop caddy`): after about a minute *Service down* is on the Overview and in Telegram. Start it: the alert closes by itself. Unpin it: *Service not watched any more*.
5. Restart the agent while a service is stopped: the alert stays open (unknown is not down), and the Watched list is still there.
6. With an agent that **is** root: Restart works and the audit log has *Service restarted* by that user; Stop of `headnode-agent` has no button. A viewer's `GET /api/hosts/{id}/watched` is `403`.

Not in M16: Windows services, editing unit files, enabling or disabling units at boot, timers and sockets, restart for a non-root agent (done afterwards as M17, D-93).


## M17 — start, stop and restart services without root (D-93)
The idea: M16's tab is for looking on every host whose agent is not root (the usual one, D-48). Here root on the host says, **one service at a time**, that the dashboard may also start, stop and restart it, through one exact sudoers rule, the way `sudo headnode add` does it for run-as accounts (D-74).

- [x] `sudo headnode allow-service NAME...`, `sudo headnode deny-service NAME...` and `headnode allowed-services`: names checked first (one service's name, only letters, digits and `_ . @ -`, not `headnode-agent`, and a unit that systemd knows), then `/etc/sudoers.d/headnode-agent-services` (checked with `visudo`, `root:root 0440`), the unit's `-service-control` list, `daemon-reload` and a restart of the agent
- [x] The rule has, for each service, **exactly** `systemctl start`, `stop` and `restart` of that one unit as root, with the arguments spelled out: no wildcard, no `enable`, no other unit
- [x] The agent (0.16.0) probes each listed service with `sudo -n -l …` when it starts, says the ones that pass in `hello` (`service_control`), changes only those through `sudo -n -- <systemctl> <op> NAME.service`, and refuses every other with the command that allows it; it still never touches its own unit, and a root agent needs no list
- [x] The list survives an install again (an update), a new agent account (the rule names the account), a run-as `add` or `remove`, and an agent that becomes root drops it; `service uninstall` removes the rule
- [x] The server keeps the cleaned names and gives them to the people who may use the tab as `services_control`, never in `info`; the page offers the three buttons for a service when the agent is root or the service is in the list, and shows `sudo systemctl …` in the dialog, and one line saying how to allow more

**Done when:** on a host whose agent is not root, the tab has no Start, Stop or Restart; after `sudo headnode allow-service caddy` the agent restarts, the tab shows the buttons for `caddy` and for nothing else, Restart works and the audit log has it under that user, and the command shown starts with `sudo`; a request for `ssh` over the API is refused by the agent with the command that would allow it; `sudo headnode deny-service caddy` takes the buttons away and removes the rule file; `sudo -l -U <agent user>` shows only the three commands of `caddy`.

Not in M17: `enable` and `disable` at boot, a polkit rule, letting the dashboard edit the list, a wildcard rule for all services.

---

## M18 — Docker Networks, exposure and network graphs (D-96 to D-104) · built, waits for its tests (parts 1 to 6 written 2026-12-04; the "Done when" lines are not yet checked)
The idea: the Networks tab of the Docker page lists every network with its members as one long line. It should show, at a glance, which project a network belongs to, whether it is internal, which members are stopped, and which containers join two networks. Read-only; nothing new to click except **Show empty**.

- [x] Agent: each network gets `internal`, `subnet` (first IPAM config, empty if none) and `project` (label `com.docker.compose.project`); each member gets `state` (from the container list the agent already reads). Added to `protocol.DockerNetwork` and `DockerNetworkMember`, and to `docs/protocol.md`. Agent 0.16.1
- [x] Page: networks grouped by Compose project like the Containers tab, the others under "Other"; networks with no members (`bridge`, `host`, `none`, an unused `_default`) hidden behind **Show empty**
- [x] Page: members as chips (`name · address`), a stopped member dimmed with "stopped", a member on two or more networks marked "joins N networks"; columns Network, Driver, Subnet, Internal, Containers
- [x] The filter box still matches names, addresses and project

**Done when:** on a host with two Compose projects, the tab groups their networks, hides `bridge`, `host` and `none` until Show empty is ticked, shows a stopped container as stopped, marks a container that is on a project's `default` and `internal` networks, and shows `internal` for a network declared `internal: true`; with an agent older than 0.16.1 the tab still loads, without those fields.

**Part 2: clearer Networks tab** (page only)
- [x] "joins N networks" names them: `also on: <network>, …`
- [x] The Internal column explains itself: `internal` with the title "no internet access, not reachable from outside"; the note above the table says what *internal* and *also on* mean in one sentence each

**Part 3: Exposure** (a new **Exposure** tab of the Docker page, next to Networks; the Docker session is already open there, so no new session and no second data source on the Network tab, D-85)
- [x] Agent: each container gets `network_mode` (`HostConfig.NetworkMode` of the container list it already reads). Added to `protocol.DockerContainer` and `docs/protocol.md`. Agent 0.16.2
- [x] Per container: published ports parsed from the existing `ports` strings, each with its reach (`0.0.0.0`/`::` → **Network**, `127.0.0.1`/`::1` → **Host only**, another address → **Only <address>**), its networks, and the containers it can reach (members of the same networks)
- [x] **Findings**, fixed rules computed in the page, each with one line of why: a database or cache image (name contains `postgres`, `mysql`, `mariadb`, `redis`, `mongo`, `memcached`) published to the network; `network_mode` `host`; a running container on the default `bridge`; a container on a network of another Compose project. The page says the database rule matches on the image name
- [x] One note: ports Docker publishes are not blocked by `ufw`
- [x] **Export**: JSON and CSV of the table and findings, with the host name and the time, made in the browser

**Part 4: Graph of one host** (a *Table · Graph* switch on the Exposure tab)
- [x] Plain SVG, three fixed columns: **Outside** (one node per published port, marked Network or Host only) → **Containers** (grouped by project) → **Networks** (internal ones marked); lines for "port → container" and "container → network"; stopped containers dimmed
- [x] Clicking a container highlights its lines and what it can reach; no drag, no zoom, no layout algorithm, no library

**Done when:** (Part 1 as above) "also on" names the other network; on a host with a Compose project whose database is published on `0.0.0.0`, Exposure shows that port as Network and lists the finding; a container with `network_mode: host` is a finding; Export gives a JSON and a CSV with the host and the time; the Graph shows the same ports, containers and networks as the table, and a click highlights a container's lines; with an agent older than 0.16.2 the tab still loads, without the `host` finding.

**Part 5: Network graphs with Cytoscape.js (D-100, D-101), replacing Part 4's graph and the export** (owner's review, 2026-12-04: the column graph read like the table with a filter, and the export is not needed)
- [x] Remove the *Table · Graph* switch, the column SVG and **Export JSON / CSV** from the Exposure tab; it keeps its table, findings and notes
- [x] Exposure marks an address in `100.64.0.0/10` as `Only <address> (Tailscale range)`
- [x] Cytoscape.js, one pinned release, fetched by `start.sh` into `web/vendor/cytoscape/` like noVNC (D-52), loaded only by the two graph views
- [x] **Sidebar → Network** (new page, everyone; later moved into **Tunnels** as a *Table · Graph* switch in D-104): a graph of the hosts the viewer may see; nodes are hosts (online or offline), the only edges are tunnels, with their direction and ports. Hover shows a card (OS, agent version, online since, listeners open to the network, open alerts, tunnels in and out). Click opens that host's Network tab in Graph mode
- [x] **Host → Network tab**: a *List · Graph* switch. List is today's tab, unchanged. Graph opens the Docker session only when chosen and draws: the host in the middle; Compose projects as compound nodes holding their containers; Docker networks as nodes joined to their containers (internal ones marked); published ports and non-Docker listeners open to the network as port nodes joined to their container or to the host; Watched services as nodes on the host; tunnels in and out as nodes of the other host, which open that host's graph. Hover shows a card; click highlights the neighbours; double click opens the container in the Docker tab
- [x] Pan, zoom, pinch, drag and **Fit** come from the library; the layout is its built-in force layout (`cose`), run once per draw; colours come from the page's CSS tokens, so dark and light both work
- [x] Without Docker access, or with the host offline, the Graph shows what it has (listeners from the last heartbeat, tunnels) and says what is missing

**Done when:** Exposure has no Graph and no Export, and a `100.x` address says Tailscale range; the Tunnels Graph view (formerly the sidebar Network page, D-104) shows every visible host and one edge per tunnel, a hover card, and a click that lands on that host's Network tab in Graph mode; the host graph shows projects as groups, a container on two networks between them, a published database port as a port node, and tunnels as nodes that lead to the other host; pan, zoom, pinch and Fit work; a viewer does not see hosts or tunnels of groups they cannot see.

**Part 6: what a port is for, and hover cards that say enough (D-103, D-104)** (owner's review, 2026-12-04: ports such as 8085, 8095 and 8100 did not show, nothing said what a port is for, and the hover card printed `[object HTMLDivElement]`)
- [x] Fix the hover card: its parts are inserted as elements, never turned into text
- [x] **Host only ports in the graph**: the host graph also draws listeners bound to loopback, dimmed, behind a **Host only** toggle (on by default); the List view is unchanged
- [x] **Well-known port hints**: a fixed table in the page (22 ssh, 53 dns, 67 dhcp, 80 http, 443 https, 2379–2380 etcd, 6443 Kubernetes API, 8472/udp flannel VXLAN, 10250 kubelet, 41641/udp Tailscale, 51820/udp WireGuard, and the usual database ports); shown as "usually <name>", never as fact
- [x] **Port labels**: an admin names a port of a host (protocol, port, label up to 40 characters, for example `8085 → orchestra-node`). Stored on the server in a small `port_labels` table (host, protocol, port, label), changed with `PUT /api/hosts/{id}/port-labels/{proto}/{port}` and `DELETE` on the same path (admin only, audited), and sent with the host's listeners. Shown in the List view, the graph and the hover card. A label stays when the port closes, so it is ready when the app comes back; deleting the host deletes its labels
- [x] **Hover cards by node:**
  - port: protocol and port, bind address, reach (Network, Host only, Only <address>, Tailscale range), process when the agent could read it, the label, the hint, the container that publishes it, and tunnels using it
  - host: OS, agent version, online since, CPU, memory and disk, number of ports per reach, open alerts, tunnels in and out
  - container: image and tag, revision, state and status, project and service, address per network, published ports, Exposure findings
  - network: driver, subnet, internal or not, number of members, project
  - service: unit, state, since when

**Done when:** a hover card never shows `[object …]`; on the VPS, 8085, 8095 and 8100 appear dimmed with Host only on and disappear with it off; `:6443` shows "usually Kubernetes API"; an admin labels 8085 as `orchestra-node` and the label shows in List, Graph and hover, a non-admin cannot change it, and the audit log has the change; each node type's card has the fields above that the host reports.

Not in M18: history or diffs of exposure, a "new open port" alert, scans and firewall rules, lines between hosts other than tunnels, saving node positions, reading Caddy or other proxy configs to link `:443` to an app, probing ports for banners, a root helper to name processes.

---

## M19 — Publish: token-gated download links for uploaded files (D-107) · built, waits for its tests
The idea: when provisioning a new host (from `infra-node`, cloud-init, or a fresh shell) and adding a custom binary or bootstrap artifact, enrolling `headnode-agent` just to send one file is heavy. **Publish** turns `headnode` into an opt-in, token-gated file publisher on top of its existing content-addressed uploads (`data/files/<sha256>`), with copy-paste download commands for Linux, Windows, and Ansible. Server and web page only; no agent change.

- [x] **Migration (`server/migrations.go`)**: add `published_files` table (`id`, `file_id`, `token`, `name`, `note`, `created_by`, `created_at`, `expires_at`, `revoked_at`, `downloads`), with indexes on `file_id` and `token`.
- [x] **API (`server/publish.go`, `server/http.go`)**:
  - `GET /api/files/mine` (requires `canUpload`): returns the caller's own uploads (all uploads for an admin) so operators can re-publish files they uploaded while `GET /api/files` stays admin-only.
  - `GET /api/publishes` (requires `canUpload`): lists publishes with file metadata (`name`, `size`, `sha256`), `note`, `created_by_name`, `created_at`, `expires_at`, `revoked_at`, `downloads`, `status` (`active`, `expired`, `revoked`), and `url` (built from `serverURL(r)`). Operators see only their own (`created_by = u.ID`); admins see all. Viewers get `403`.
  - `POST /api/publishes` (requires `canUpload`): `{"file_id":"f_…","expires_in":"24h","note":"…"}` (`expires_in`: `15m`, `1h`, `24h`, `7d`, or `never` default; `note` ≤ 100 chars, no control chars). Operators may publish only their own uploads (`404` for someone else's, `403` for viewers). Generates a 256-bit random hex token, writes `file_publish` to the audit log (never logging the token), and returns `201`.
  - `POST /api/publishes/{id}/revoke` and `DELETE /api/publishes/{id}` (requires `canUpload`, Origin-checked): creator or admin only (`404` if unknown or owned by another non-admin). `revoke` sets `revoked_at` (audited `file_unpublish`; `409` if already revoked); `DELETE` removes a revoked or expired row (`409` while still active, or revokes + removes—follow `docs/protocol.md`).
- [x] **Public download (`GET /pub/{token}` and `GET /pub/{token}/{name}`)**:
  - Registered on the outer mux (no login/cookie required), rate-limited on repeated 404 probes per IP (`pubLimit`).
  - Returns `404` when the token is unknown, revoked, or past `expires_at` (identical answer for all three).
  - Atomically increments `downloads` and streams `data/files/<sha256>` via `http.ServeContent` (`Range` supported) with `Content-Type: application/octet-stream`, `Content-Disposition: attachment; filename="..."`, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-store`.
- [x] **Upload deletion guard (`server/upload.go`)**: `handleDeleteFile` rejects `409 Conflict` when any active (non-revoked, non-expired) publish references `file_id`, and `fileView.in_use` reflects active publishes as well as pending transfers.
- [x] **Web UI (`web/app.js`, `web/style.css`)**:
  - Add **Publish** (`#/publish`) to the main sidebar under **Transfers** for `me.can_upload` users (admins and operators), and a **Publish** button on rows of the admin **Uploads** page.
  - **Publish** page: **+ Publish file** primary button opening a dialog that supports either uploading a new file (`POST /api/files` with progress bar) and publishing it in one flow, or picking an existing upload (`GET /api/files/mine` for operators, `GET /api/files` for admins), with lifetime selector (`Never`, `15 minutes`, `1 hour`, `24 hours`, `7 days`) and optional note.
  - Table showing File (name, size, short `sha256`), Note, By (for admins), Status (`Active`, `Expires in …`, `Expired`, `Revoked`), Downloads count, and Actions (**Commands**, **Revoke**, **Delete**).
  - **Commands** dialog using `commandBlock` with copyable snippets for **Linux / macOS** (one `curl -fsSL '<url>' -o '<name>' && echo '<sha256>  <name>' | sha256sum -c`, saving into the current directory), **Windows** (PowerShell `Invoke-WebRequest`, `curl.exe`, and `Get-FileHash`), **Ansible** (`ansible.builtin.get_url` with `checksum: sha256:<sha256>`), and **URL only**.
  - Add `file_publish` and `file_unpublish` labels to `AUDIT_LABELS`.
- [x] **Tests (`server/publish_test.go`, `server/admin_test.go`)**: viewer `403`, operator isolation (cannot list/publish/revoke another user's upload or publish), public download + `Range` + counter increment, expired/revoked `404`, and `DELETE /api/files/{id}` `409` while published.

**Done when:** an operator (and an admin) opens **Publish** in the sidebar, uploads a binary, sets a lifetime, copies the Linux `curl` or Windows PowerShell command, fetches the exact bytes from a fresh unauthenticated host via `GET /pub/{token}/{name}` and verifies the SHA-256 checksum; revoking or letting the token expire makes the same `curl` return 404; deleting the underlying upload is blocked while published and succeeds after revoking; and a viewer sees neither the **Publish** nav item nor any `/api/publishes` data.

Not in M19: unauthenticated uploads, listing published files publicly (directory index), per-download user accounts, custom vanity URLs chosen by users.

---

## After the MVP (not scheduled)
To be chosen later by the project owner: shell and file manager on Windows, RDP in the browser, one-click agent update from the dashboard (A3, see D-66 for what it needs first), profile picture upload (D-69), session recording (C6), HTTP web relay (B7), CCTV (B15). 2FA (C3) is done: mandatory TOTP, D-71. Telegram notifications (D2) became M15. Bulk commands (B8) are left to `infra-node` (OD-23), and Wake-on-LAN was considered and dropped (2026-12-03).

From the CI/CD discussion (D-83, 2026-12-03). CI/CD, releases and code security stay in GitHub and in a separate app, `factory-node` (OD-25). headnode may later add:
- **Deployments**: one page that groups every host's containers by image, with the revision each host runs (from the image labels). It needs a short container list in the heartbeat.
- **Builds**: read-only polling of the GitHub Actions runs of the repositories an admin lists. It adds a *build failed* alert for admins only, and a small card on the Overview.
- A third **Other dashboards** link in Settings, **Factory-node**, once that app exists.

Self-hosted runners need nothing new: pin `actions.runner.*` as Watched (M16) and M15 alerts on it.

From the backup discussion (OD-27, 2026-12-03). Backups run on each host with a ready-made tool installed by `infra-node`, and headnode watches them: pin the backup service as Watched (M16) and M15 alerts when it fails. headnode may later add a *stale* rule: for a Watched unit started by a timer, the agent reports when it last finished successfully, and the server alerts when that is older than N hours (26 hours for a daily backup). That catches a backup that never runs. Also possible: replace the "stop the service" step of the deploy checklist with `sqlite3 headnode.db ".backup <file>"`.

From the reachability discussion (D-96, 2026-12-04), exposure and the graph of one host moved into M18; the map of all hosts became the sidebar Network page in M18 Part 5 and later moved into **Tunnels** (`Table · Graph`) in D-104.
