# Architecture

This document explains **how the system works**. The reasons behind each choice are in [decisions.md](decisions.md) (referenced as `D-xx`). Message formats are in [protocol.md](protocol.md).

## 1. The problem

The hosts we want to manage usually sit behind NAT: an office or home router, a shared public IP, no port forwarding. From the internet, those hosts **cannot be reached**. They **can**, however, reach the internet.

So the agent opens an outbound connection to a public server, and that connection is then used as the "way in" from the other direction (`D-01`). It is the same idea as `ssh -R`.

## 2. Components

```
┌───────────┐        HTTPS / WS        ┌──────────────────────────┐        WSS (dials out)          ┌────────────────┐
│  Browser  │ ───────────────────────► │  Caddy (TLS, :443)       │ ◄────────────────────────────── │ headnode-agent │
└───────────┘                          │      │ reverse proxy     │                                 │    (host A)    │
┌───────────┐   WS (tunnel, M5)        │      ▼                   │ ◄────────────────────────────── ├────────────────┤
│  hnctl    │ ───────────────────────► │  headnode (:8080 local)  │                                 │ headnode-agent │
└───────────┘                          │   ├─ HTTP: UI + API      │                                 │    (host B)    │
                                       │   ├─ agent registry      │                                 └────────────────┘
                                       │   ├─ session relay       │
                                       │   ├─ alerts, Telegram    │
                                       │   └─ SQLite + file store │
                                       └──────────────────────────┘
```

| Component | Responsible for | Not responsible for |
|---|---|---|
| **headnode** (server) | User login, storing data, knowing which agents are online, sending commands to agents, connecting sessions, noticing when a host is in trouble and telling the people who may see it on Telegram (M15, D-80) | TLS (Caddy's job, `D-07`), executing anything on a host |
| **headnode-agent** | Reporting host info; running shell, file, tunnel and Docker sessions **only** when the server asks (and, on Linux for administrators, acting as a few app accounts for one session at a time through `sudo` and its own `helper` mode, D-73); starting and stopping the host's VNC server when asked (D-51, D-54); on Linux, talking to the host's Docker Engine on its socket (D-70); on Windows, a tray icon for the person at the machine (D-57) | Storing user data, authorization decisions |
| **hnctl** | Opening a local port on the laptop and forwarding it through the server to a target host | — |
| **Caddy** | Let's Encrypt certificates, HTTPS | Application logic |

Authorization is **always** decided by the server. The agent trusts the server because its connection to the server URL uses verified TLS.

## 3. Two kinds of agent connection

This is the core of the architecture (`D-02`).

### 3.1 Control connection (one per agent, long-lived)

```
agent ──WS /agent/connect──► server
  → hello      (once at the start: hostname, OS, arch, version)
  → heartbeat  (every 20 s: CPU, RAM, disk, uptime, whether a VNC server runs or can be started, whether Docker is usable)
  → heartbeat's `units`  (M16: the state of each watched service, when the agent could read them)
  → file_change / docker_change / service_change  (what a files, docker or services session changed, for the audit log, D-37, D-70, D-82)
  ← watch_set  (M16: the services this host's owner wants watched, at every connection and after every change)
  ← open       (server asks the agent to open a session)
  ← fetch      (server asks the agent to download a file)
  ← vnc_set    (server asks the agent to start or stop the host's VNC server)
```

- While this connection is open, the agent counts as **online**. The server keeps an in-memory map `agentID → connection` (file `server/agents.go`).
- When the connection drops, the agent reconnects with a growing delay (1s, 2s, 4s, … up to 60s) plus some random jitter. The jitter stops hundreds of agents from hitting the server at the same moment after a server restart.

### 3.2 Session connection (one per activity, short-lived)

Every time someone opens a shell, a file view or a tunnel, a **new WebSocket** is created just for that.

```
 Browser                      Server                                Agent
    │  POST /api/hosts/A/sessions {kind:"shell"}                       │
    │ ──────────────────────────►│ check login + permission,           │
    │                            │ create sessionID=s1, write audit log│
    │                            │ ── control: {type:"open",id:s1} ──► │
    │ ◄── {id:s1} ───────────────│                                     │
    │  WS /ui/sessions/s1        │                                     │
    │ ──────────────────────────►│ (waits for the other side)          │
    │                            │ ◄──── WS /agent/sessions/s1 ─────── │ agent dials, starts a PTY
    │                            │ pair them: copy(a→b) & copy(b→a)    │
    │ ◄═════════ terminal bytes flow both ways ═══════════════════════►│
```

The server **does not understand** what flows through a session. It only copies bytes from one side to the other (file `server/relay.go`). Shell, file manager and tunnel all use the same mechanism. The only differences are the `kind` and what the agent does with it.

Relay rules:
- If the other side does not arrive within 30 seconds, the session is cancelled.
- If one side closes, the other side is closed too.
- `sessionID` is a random 128-bit value, single-use, and bound to the user who requested it.

## 4. Features per session kind

| `kind` | Browser/client side | What the agent does | What flows |
|---|---|---|---|
| `shell` | xterm.js | Runs a shell in a PTY (`creack/pty` on Linux) | Binary: terminal bytes. Text: JSON `resize` |
| `files` | File manager page | Simple file operations | JSON request/response (`list`, `stat`, `mkdir`, `rename`, `delete`) |
| `download` | The server itself (forwarded to the browser as an HTTP response) | Reads a file and sends its bytes | Binary until EOF |
| `tunnel` | `hnctl` | `net.Dial` to the target `host:port` | Raw binary, both ways |
| `docker` | Docker tab | Calls the Docker Engine API on `/var/run/docker.sock` (and the `docker compose` CLI for stacks) | JSON request/response, like `files`; needs the role of a shell (the socket is root) |
| `services` | Services tab | Runs `systemctl` and `journalctl` with separate arguments (`list`, `status`, `logs`; `start`, `stop`, `restart` when the agent is root, or through `sudo` for the services root allowed, D-93) | JSON request/response, like `docker`; needs the role of a shell (names and logs say what runs there) |
| `listen` | The server itself (never a browser) | Listens on `127.0.0.1:port` and announces each accepted connection | Text: `{"type":"incoming","conn":N}`; the connection's bytes go in an `rconn` session |
| `rconn` | The server itself | Takes one connection that a `listen` session of the same agent accepted | Raw binary, both ways, like `tunnel` |

**A tunnel between two hosts (M14, D-77)** is the source host's `listen`, and for each connection an `rconn` on the source paired with an ordinary `tunnel` on the destination, joined by the relay (which never reads the bytes, D-27). The server stores the tunnels, brings them up and plays the client side of the two internal sessions itself. A person at either host can close all of them without the dashboard (tray icon on Windows, `sudo headnode tunnels stop` on Linux): the agent closes its listeners and sends the control message `tunnel_stop`, and the server then keeps every tunnel of that host down until someone enables it in the dashboard (D-78).

**Uploads, bulk sends, and publishing** deliberately do **not** go through sessions (`D-03`, `D-107`):
1. The browser uploads the file to the server (`POST /api/files`). The server stores it at `data/files/<sha256>`.
2. For managed hosts (**Transfers**), the user picks target hosts and a path. The server sends `fetch` to each agent over its control connection, and each agent downloads `GET /agent/files/<id>` with its own credentials, saves it to the target path, and reports the result.
3. For fresh or un-enrolled hosts (**Publish**, M19, D-107), a user with upload permission (`canUpload`) generates a scoped public link (`GET /pub/<token>/<name>`) with an optional expiry and copyable `curl` / PowerShell / Ansible commands. Unpublished uploads remain private.

So uploading to 1 host and to 50 hosts uses the **same** code path.

## 5. Agent enrollment

```
1. An admin creates an "enroll token" for a device group in the dashboard (valid 24 h, reusable).
2. The dashboard shows the install command:
     curl -fsSL https://headnode.example.com/install.sh | sh -s -- --token <TOKEN>
3. The agent calls POST /agent/enroll {token, hostname, os}
   → the server replies {agent_id, agent_secret} (the secret is sent ONCE)
4. The agent saves both to /etc/headnode/agent.json (permission 0600) and installs itself as a systemd service
   (`headnode-agent service install`). The script is served by the headnode server itself (`GET /install.sh`),
   and so is the agent program (`GET /download/headnode-agent-linux-<arch>`, D-40, D-46): the host needs nothing
   but `curl`, root and systemd. How to run the server on a VPS: docs/deploy.md.
5. Every later connection sends the header  Authorization: Bearer <agent_id>.<agent_secret>
```

The server stores only a **hash** of the secret (`D-09`). If a host is stolen or decommissioned, the admin deletes the agent in the dashboard and its secret stops working.

## 6. Data model (SQLite)

Only the tables the MVP needs. The exact schema will live in `server/schema.sql`.

```
users          id, username, password_hash, is_admin, display_name, disabled,
               totp_secret, totp_enabled, totp_last_step, created_at
groups         id, name
group_members  user_id, group_id, role            -- role: 'operator' | 'viewer'
agents         id, group_id, name, secret_hash, hostname, os, arch, version,
               info_json, wan_addr, last_seen_at, created_at
enroll_tokens  token_hash, group_id, expires_at, created_by
web_sessions   token_hash, user_id, expires_at     -- login cookie
files          id, name, size, sha256, uploaded_by, created_at
published_files id, file_id, token, name, note, created_by, created_at, expires_at, revoked_at, downloads
audit_log      id, at, user_id, agent_id, action, detail
tunnels        id, created_by, src_agent_id, src_port, dst_agent_id, dst_port,
               state, reason, note, expires_at, created_at   -- state: 'enabled' | 'stopped_at_host' | 'disabled'
alerts         id, rule, agent_id, subject, severity, detail, opened_at, resolved_at,
               acked_by, acked_at, notified                  -- one open row per (rule, agent_id, subject), by a partial unique index
host_mutes     agent_id, until, muted_by
settings       key, value                                    -- admin settings: alert thresholds, the public address, the two dashboard links (never the bot token)
telegram_links user_id, chat_id, linked_at                   -- one chat per user, one user per chat
telegram_codes code_hash, user_id, expires_at                -- one-time link code, stored hashed, valid 10 minutes
watched_services agent_id, unit                              -- the Watched list of the Services tab (M16, D-92); goes with the host
port_labels    agent_id, proto, port, label, updated_at, updated_by -- admin-written port names (M18, D-103); goes with the host
```

**Online** status is not stored in the database. It exists only in memory: "is there an open control connection?". `last_seen_at` is written on heartbeat so the dashboard can show "last online 3 hours ago".

### Permissions (simple RBAC)

| Role | See hosts | Shell / tunnel | Files (read) | Files (write/send) | Manage users, groups, tokens |
|---|---|---|---|---|---|
| `is_admin` | all | ✓ | ✓ | ✓ | ✓ |
| `operator` (per group) | its groups | ✓ | ✓ | ✓ | — |
| `viewer` (per group) | its groups | — | ✓ | — | — |

**Run as another account (M13, D-73)** is a separate action, `run_as`, that **no role has**: `can()` answers true for a global admin and false for everyone else, an operator included. Every run-as session (a terminal, a file manager, a download) uses it as the permission it needs to stay alive, so a user who stops being an admin has them ended at once, like any lost permission. A file send as an account checks it for the request and answers per host.

All checks go through **one function**, `can(user, agent, action)`, so they are easy to audit.

## 7. Security

This system is effectively a "master key" to every host, so the items below are required from day one, not "later":

| Threat | Countermeasure |
|---|---|
| Someone else opens the dashboard | Login required; passwords hashed with bcrypt + mandatory RFC 6238 TOTP (D-71) with replay guard; cookie `HttpOnly; Secure; SameSite=Lax` |
| Another site triggers actions as the user (CSRF / CSWSH) | Check the `Origin` header on every POST and every browser WebSocket |
| A fake agent pretends to be another host | A secret per agent, stored only as a hash |
| Eavesdropping | Everything over TLS (Caddy); the agent rejects servers without a valid certificate (except with an `--insecure` flag for dev) |
| Command injection | No `sh -c` with concatenated strings; arguments are always separate |
| Abuse by a legitimate user | Audit log: login, enroll, session open, file operations, file sends |
| Login brute force | Growing delay after repeated failures per IP (simple, in memory) |

**Run as an app account (D-73).** The agent stays one non-root account and may act as a short list of others for one session, through `sudo -n -u NAME -- <agent program> helper <shell|files|download|put>`; the helper is the same program, started by sudo, and the sudoers rule names only that. Three independent checks must all pass, so a compromised server still cannot reach an account the host's root did not list: the **server** (a global admin, a Linux host, and the account in the `hello` of the connection that is open now), the **agent** (the account is in its own `-run-as` list, which is in its service unit and so only root's to change, passed a `sudo` probe, and is not uid 0, the agent's own account or in `sudo`/`wheel`/`admin`; and the agent program and its folder belong to root), and **sudo** itself (`/etc/sudoers.d/headnode-agent`, written by `sudo headnode add` after `visudo -cf`, D-74). What the helper says is untrusted: the agent bounds each line (8 MB), checks ids, re-encodes the answers, enforces read-only sessions itself, and makes the `file_change` audit reports itself from the request and the answer, never from the helper, because an app that is broken into could rewrite its own helper's output. The helper never sees the agent's credentials: for a file send the agent downloads and the helper only writes. The residual risk is that the sudoers rule is for the agent's **account**: whoever controls it controls the listed accounts too, so hosts that use run-as should have a dedicated agent account (no password, no SSH key). An app account in the `docker` group is root by another road: `headnode add` warns, and the agent reports it. The agent cannot signal another account's processes: the PTY's hangup, `sudo`'s relay of it, helpers that end when their input closes, and the service's cgroup (a restart kills everything) are what end them.

Limitation **accepted** for now: the agent usually runs as root/SYSTEM. Anyone allowed to open a shell on a host is treated as allowed to do anything on that host.

**What a tunnel between hosts reaches (M14, D-77, D-35).** Only the **destination's own loopback** (`127.0.0.1:port`), and the source listens on **its own loopback** only, so a tunnel never makes a host listen to its network or reach one. Making one needs the role of a shell on **both** hosts, because the tunnel carries a person from one to the other; the right is checked when it is made, whenever it is brought up and for every connection, so it cannot outlive the creator's role. The bytes go through the server (a hop through the VPS), which moves them without reading them. A person at either host can stop all of them locally (D-78), which is why a tunnel that was closed there stays down until someone enables it again.

**Alerts and Telegram (M15, D-80, D-87, D-88).** The server looks at the hosts every 30 seconds (the heartbeat and the tunnels it already has: no agent change) and opens or resolves alerts; a person sees an alert only for a host they may see. Telegram is **outbound only**: the server calls `https://api.telegram.org` (long polling for `/start <code>`, and sending), so there is no webhook and no new public endpoint. The bot token lives only in the file `<datadir>/telegram-token` (mode `0600`), never in the database, an API answer, a log or the audit; errors from Telegram are stripped of the address that holds it. A link code is random, stored hashed, valid 10 minutes and replaced by the next one. Who gets a message is decided **when it is sent** (the user may still see the host and is not disabled), so a removed role stops the messages at once. **A message leaves our systems**: it names the host and the value (for example the disk percentage) and, if an admin set the public address, links to the host's page; it carries nothing from the host's files or shell. Sending is a queue of 256 and a failed send is logged, not tried again.

**Docker (D-70).** The Docker tab needs the agent's user to be in the `docker` group, and **membership of that group is root on the machine** (a container can mount `/`). On a host where that is granted, the agent is effectively root again, which is the opposite of what D-48 chose for the default; the person decides that per host. For the same reason a `docker` session needs the role of a shell, not a read-only one: even listing containers would leak their environment, and `inspect` hides the values anyway as a second line.

## 8. Code layout (planned)

```
cmd/headnode/main.go        flags + start the server
cmd/headnode-agent/main.go  subcommands: run | enroll | service install/uninstall
scripts/build-agents.*      cross-compile the agent into dist/, which the server serves at /download (D-40)
cmd/hnctl/                  main.go (commands), config.go (saved login), client.go (API calls), forward.go (tunnels)
server/                     one package, split by FILE:
  http.go                   routing + login/origin middleware
  auth.go                   login, cookies, mandatory TOTP flow
  totp.go                   RFC 6238 TOTP helper (stdlib-only, D-71)
  ratelimit.go              login attempt limiter
  permissions.go            roles, can()
  admin.go                  admin API: users, groups, members
  audit.go                  audit log writer
  agents.go                 online agent registry, control connections
  sessions.go               session table, open/attach handlers
  relay.go                  copies messages between two WebSockets
  upload.go                 upload to the server, serve a file to an agent
  publish.go                opt-in public publish links (/pub/{token}) with TTL and revoke (M19, D-107)
  transfers.go              bulk send: status per host, fetch results
  download.go               stream a file from a host to the browser
  db.go, schema.sql         SQLite access
  enroll.go                 enroll tokens, agent enrollment
  hosts.go                  host list / detail API
  port_labels.go            admin-written port labels per host (M18 Part 6, D-103)
  tunnels.go, tunnels_api.go  tunnels between hosts: bringing them up, the API (M14)
  alerts.go, alerts_api.go  the alert rules and their 30-second look; the alerts, ack, mute and settings API (M15)
  telegram.go, telegram_api.go  the bot (polling, a send queue), the token file; linking a user, test, public address (M15)
  links.go                  the links to the other dashboards, set by an admin, shown to everybody (M15, D-90)
  services.go               the Watched list of a host: the table, its API, and telling the agent (M16, D-92); the session itself is in sessions.go
  audit.go
agent/                      conn.go (control + reconnect), shell.go, files.go, download.go, fetch.go, tunnel.go, sysinfo.go,
                            docker.go (the session loop and the heartbeat probe), docker_api.go (the Engine API on the socket),
                            docker_compose.go (stacks from labels, the `docker compose` CLI),
                            services.go (the Services tab's session on `systemctl` and `journalctl`, and the watched units of the heartbeat, M16),
                            servicecontrol.go (`sudo headnode allow-service`: the sudoers rule and the list on the unit, and the agent's check of it, M17),
                            runas*.go (which app accounts the agent may act as, and their sudo probe), helper*.go (`headnode-agent helper`, the part
                            that runs as the app account), files_runas.go and transfer_runas.go (the agent's side of a files session, a download and a
                            file send as another account, D-73),
                            service*.go (systemd unit, Windows service), vnc*.go (start and stop a VNC server),
                            tray*.go + trayicon.go (the Windows tray icon), status*.go (connection line for the icon)
protocol/                   JSON message structs shared by server and agent
web/                        index.html, *.js, style.css (embedded into the server binary)
```

## 9. Deliberately NOT included yet

RDP in the browser, a shell and file manager on Windows, CCTV, agent auto-update, SSO, multiple servers, plugins, notifications other than Telegram (M15: no e-mail, Slack or webhooks). (Remote desktop **is** included, as VNC: the host runs an ordinary VNC server on its own loopback, the agent's existing tunnel carries it, and noVNC in the dashboard draws it, so no screen code of our own, D-44 and D-49 to D-54, D-65.) Any of these may be added later, but the architecture above is **not** prepared for them in advance (`D-10`). When the time comes, we change the architecture.
