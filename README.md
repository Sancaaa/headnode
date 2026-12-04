# headnode

Self-hosted remote host management in Go. Install `headnode-agent` on Linux or Windows machines and manage them from one web dashboard: interactive terminal, file manager, multi-host file transfers, VNC desktop access, Docker inspection and control, and local TCP port forwarding—without port forwarding on managed hosts.

```
Browser / hnctl ──HTTPS/WSS──► Caddy ──HTTP/WS──► headnode (VPS + SQLite) ◄──WSS (outbound)── headnode-agent (Linux / Windows)
```

Agents dial out to the server over a persistent WebSocket control channel. Sessions (`shell`, `files`, `download`, `tunnel`, `docker`, `services`) open a paired, single-use WebSocket relayed through the server, so machines behind NAT or home routers stay reachable.

## Features

| Area | Capabilities |
|---|---|
| **Host inventory** | Live online status, CPU, memory, disk, uptime, LAN/WAN addresses, OS/kernel/hardware metadata, and agent version checks via 20 s heartbeats. |
| **Web terminal** | Browser PTY (`xterm.js`) with resize and fullscreen keyboard lock (Linux hosts). Administrators can open it, and the file manager, Docker tab, downloads and file sends, as an app account (see **Run as an app account** and the security model). |
| **File manager & transfers** | Browse, filter, sort, upload (up to 4 GB, SHA-256 deduplicated), inline text edit (up to 512 KB, atomic writes), rename, copy, move, `chmod`, folder zip download, and multi-host fan-out transfers (Linux hosts). |
| **Remote screen (VNC)** | Browser desktop control via `noVNC` over a loopback tunnel with zoom/pan controls and start/stop VNC toggles. Supports TightVNC on Windows, `x11vnc` on X11, and private Unix-socket `wayvnc` on Wayland. |
| **Docker** | Per-host containers, Compose stacks, images, volumes, networks, logs, inspect (env values redacted), and prune via `/var/run/docker.sock`, showing the corresponding `docker` CLI command before actions (Linux hosts). |
| **Services** | Per-host systemd services (Linux hosts): list, status, journal logs, and a **Watched** list (a bookmark on each row) that raises a *service down* alert, and a Telegram message, when a pinned service is not active for a minute. Start, Stop and Restart appear when the agent runs as root, or, for a non-root agent, for the services root allowed on the host with `sudo headnode allow-service NAME` (one exact sudoers rule per service); each shows the command first. Needs the same role as a terminal. |
| **Run as an app account** | Administrators pick an app account (`app1`, `app2`) of a Linux host in one drop-down at the top right of the host page (just the account names), and the terminal, file manager, Docker tab, downloads and file sends all act as it while they stay on that host, so files they make belong to the app and `docker compose` can read the app's compose files. The next visit starts as the agent's own account again. The agent stays non-root and acts as the account only for that one session, through `sudo`. Root on the host picks the accounts with `sudo headnode add app1` (see the security model and [docs/deploy.md](docs/deploy.md)). |
| **Network & Tunnels** | Per-host listening ports (with reachability, well-known port hints, and admin-defined port labels) and interactive Cytoscape.js graphs of ports, containers, networks, watched services, and tunnels; managed host-to-host tunnels (**Table · Graph** views) plus `hnctl forward PORT:HOST:TARGET` for local workstation forwarding. |
| **Enrollment & self-update** | One-line Linux (`curl | sh`) and Windows PowerShell installers. Outdated agents are flagged in the UI and update themselves (`sudo headnode update` or Windows tray menu) with SHA-256 verification. |
| **Windows tray app** | System tray icon showing connection state, VNC toggle, self-update trigger, and clean exit ([docs/windows.md](docs/windows.md)). |
| **Accounts, groups & audit** | Mandatory RFC 6238 TOTP 2FA for all users (browser and `hnctl`), group-scoped RBAC (`admin`, per-group `operator` and `viewer`), self-service profile/password/OTP/session management, and SQLite `audit_log`. |

## Components

| Binary | Target | Responsibility |
|---|---|---|
| `headnode` | VPS / control server | Embedded web UI, HTTP/WS API, session relay, auth/RBAC, SQLite persistence, agent binary hosting |
| `headnode-agent` | Managed hosts (Linux, Windows) | Outbound control WS, sysinfo heartbeats, PTY shell, file ops, Docker API, VNC lifecycle, loopback tunnels, run-as helper (Linux), Windows tray |
| `hnctl` | Operator workstation | CLI authentication, host listing, and TCP port forwarding |

## Security Model

- **Default-deny API & group RBAC**: Every `/api/*` endpoint (except login) requires a valid session; unauthorized host/file/transfer lookups return `404` to avoid resource enumeration. Revoking a user, role, host, or session terminates active WebSocket sessions immediately.
- **Session & token storage**: Passwords use `bcrypt` and every login requires a 6-digit RFC 6238 TOTP code with per-step replay protection (first login guides mandatory setup via Base32 secret / `otpauth://` URI). Session tokens, enrollment tokens, and agent secrets are 256-bit random values stored only as SHA-256 digests. Failed logins, failed OTP attempts, and failed enrollments are rate-limited with bounded memory tracking.
- **Origin & CSP**: State-changing requests and browser WebSocket upgrades verify `Origin` (host and scheme). Embedded frontend assets use strict DOM construction (`document.createElement`, no `innerHTML`) and a strict `Content-Security-Policy`.
- **Agent isolation**: File operations block reads, writes, copies, renames, deletes, and `chmod` against `agent.json` and its parent directory. Agent self-updates verify `SHA256SUMS` before executing or swapping binaries. `wayvnc` binds to a `0600` Unix socket inside the agent's `0700` config directory; `x11vnc` and TightVNC generate a fresh password per start.
- **Run as an app account (admins only)**: an administrator can open a terminal, the file manager, the Docker tab, a download or a file send as one of a few app accounts (`app1`, `app2`) while the agent itself stays a normal, non-root user. Root on the host decides which accounts, with `sudo headnode add app1` on that host (`remove` and `user` too; anyone who can become root there can run them, and nothing that talks to the dashboard can); the dashboard can only pick from that list. Three checks must all agree: the server (a global admin, and the account is in that host's current `hello`), the agent (the account is in its own list, which only root can edit, and it is not uid 0, the agent's own account or in `sudo`/`wheel`/`admin`, unless the agent's own account may use sudo too: then it is allowed with a warning and its sudo still asks its password, D-76) and `sudo` (`/etc/sudoers.d/headnode-agent`, which allows only the agent's own program in `helper` mode). Every use is in the audit log (`run_as=app1`) and in the host's own auth log. Recommended for hosts that use it: a dedicated agent account with no password and no SSH key, because whoever controls the agent's account controls the listed accounts too ([docs/deploy.md](docs/deploy.md), D-73).
- **No shell interpolation**: External commands (`docker compose`, `systemctl`, VNC binaries) always pass discrete argv slices—never `sh -c` with request data.
- **Services note**: Reading services and states needs nothing special, but the **journal** needs the agent's account in `systemd-journal` or `adm`, and **Start, Stop, Restart** work only when the agent runs as root, or for the services root listed with `sudo headnode allow-service` (a sudoers rule that names exactly `systemctl start|stop|restart` of each, no wildcard; whoever controls the agent's account can run those as root): the agent checks that itself and refuses otherwise, whatever the dashboard shows. It never stops or restarts its own `headnode-agent` unit.
- **Docker note**: Adding the Linux agent's user to the `docker` group grants root-equivalent privileges on that host; enable it only per host where intended.

## Quick Start

### Local development

Requirements: Go 1.27+ (`go.mod` pins the exact version), `CGO_ENABLED=0` supported.

```sh
go vet ./...
go test ./...
go run ./cmd/headnode user create -username admin -admin
go run ./cmd/headnode                 # listens on 127.0.0.1:8080
```

Optional local setup:
- **Screen tab (noVNC)**: fetch vendored noVNC assets per [web/vendor/README.md](web/vendor/README.md) (`start.sh` handles this automatically on a server).
- **Agent binaries**: cross-compile Linux (`amd64`, `arm64`) and Windows (`amd64`) agents plus `dist/SHA256SUMS` with `./scripts/build-agents.sh` (or `scripts/build-agents.ps1`).

### Server flags & CLI

```sh
headnode [-addr 127.0.0.1:8080] [-db data/headnode.db] [-agents dist]
headnode user create -username <name> [-admin] [-db data/headnode.db]
headnode user totp-reset -username <name> [-db data/headnode.db]
headnode token create [-db data/headnode.db]

hnctl login <server-url>
hnctl hosts
hnctl forward 2222:<host>:127.0.0.1:22
```

On a managed Linux host, `headnode` is a link to the agent that the installer makes (when that name is free):

```sh
sudo headnode update      # replace the agent with the newest one on the server
sudo headnode add app1    # let administrators act as the app account app1 (Run as); restarts the agent
sudo headnode remove app1 # take it away again
headnode user             # list the accounts added with "add"
```

On a machine that also runs the server, `headnode` is the server program, so use `headnode-agent` for these.

### VPS deployment

Run behind Caddy on a Linux VPS using `start.sh` and the hardened systemd unit in `deploy/headnode.service`. Full instructions are in [docs/deploy.md](docs/deploy.md).

## Project Layout & Stack

```
cmd/
  headnode/         Control-plane server and CLI subcommands
  headnode-agent/   Host agent, service installers, Windows tray, self-updater
  hnctl/            Operator CLI client and TCP port forwarder
protocol/           Shared JSON wire messages and version helpers
server/             HTTP/WS handlers, relay, SQLite schema/migrations, RBAC, audit
agent/              OS collectors, Linux PTY, files/zip/fetch, Docker client, VNC, tunnels
web/                Embedded vanilla JS/CSS SPA (no build step) + vendored xterm.js
deploy/             Caddyfile and systemd unit
scripts/            Cross-compilation scripts for agent binaries and SHA256SUMS
docs/               Architecture, protocol, design guide, deploy, OS guides, decisions
```

**Tech stack**: Go standard library first, `modernc.org/sqlite` (pure-Go SQLite, WAL mode), `github.com/coder/websocket`, `github.com/creack/pty`, `golang.org/x/{crypto,sys,term}`, `fyne.io/systray` (Windows tray only), and zero-build vanilla JS/CSS embedded via `//go:embed`.

## Documentation

| Document | Scope |
|---|---|
| [docs/architecture.md](docs/architecture.md) | System flows, data model, security boundaries |
| [docs/protocol.md](docs/protocol.md) | Server/agent/browser WebSocket wire contract |
| [docs/deploy.md](docs/deploy.md) | VPS deployment behind Caddy and host enrollment |
| [docs/windows.md](docs/windows.md) | Windows agent, TightVNC, and system tray |
| [docs/linux-screen.md](docs/linux-screen.md) | X11 (`x11vnc`) and Wayland (`wayvnc`) screen sharing |
| [docs/decisions.md](docs/decisions.md) | Architecture and engineering decision log |
| [docs/design.md](docs/design.md) | UI tokens and layout specification |

## License

Licensed under the [GNU Affero General Public License v3.0](LICENSE).
