# Deploying headnode on a VPS

The server runs on a small Linux VPS (Debian or Ubuntu, with systemd) behind Caddy for HTTPS. You clone the project there, and one script, [`start.sh`](../start.sh), builds and installs everything. There is nothing to copy over from your computer.

You need: a VPS you can log into as root (or with `sudo`), a domain name whose DNS record points at it (`headnode.example.com` below), and ports 80 and 443 open.

## 1. Install it

```sh
apt-get update && apt-get install -y git curl
git clone <the project's git address> headnode
cd headnode
sudo sh start.sh
```

`start.sh` does, in this order, and says what it is doing:

1. installs Go if the machine has none (it only needs a small starter Go: the project's own exact version is then downloaded by Go itself),
2. downloads the noVNC screen viewer (a pinned release from noVNC's GitHub, into `web/vendor/novnc/`, which git ignores; D-52) if it is not there yet,
3. downloads Cytoscape.js, the library of the Network graphs (one pinned release from its GitHub tag, into `web/vendor/cytoscape/`, which git ignores; D-101), and checks the file against the SHA-256 written in `start.sh`: if it does not match, nothing is installed and the script stops,
4. builds the server and the agent programs (Linux amd64 and arm64),
5. puts them in `/opt/headnode/` (owned by root, readable by everyone),
6. creates a system user `headnode` and the private data folder `/var/lib/headnode` (mode `0700`),
7. installs and starts the `headnode` service.

When it ends it says "headnode is running on 127.0.0.1:8080". The server listens on that local address only, so nothing from outside can reach it yet.

A private repository needs a way to log in for `git clone`: a deploy key, or a personal access token in the address.

## 2. Create the administrator

```sh
sudo sh start.sh admin
```

It asks for a password (nothing is shown while you type) and creates the user `admin`. For another name: `sudo sh start.sh admin sanca`.

## 3. HTTPS

Point your domain's DNS record at the VPS, then:

```sh
sudo sh start.sh caddy headnode.example.com
```

This installs Caddy (Debian and Ubuntu; elsewhere install it yourself first from caddyserver.com/docs/install), writes `/etc/caddy/Caddyfile` from `deploy/Caddyfile`, and starts it. Caddy gets the certificate by itself. If you use a firewall, allow the ports: `ufw allow 80,443/tcp` (and keep 22 for ssh).

Open `https://headnode.example.com` and log in.

## 4. Add a host

**Hosts → Add host**, pick a group, copy the command, and run it on the machine you want to manage:

```sh
curl -fsSL https://headnode.example.com/install.sh | sudo sh -s -- --token <TOKEN>
```

The host shows up within seconds. The same token works for other hosts for 24 hours.

The agent runs as **the user who typed `sudo`**, not as root: a terminal opened from the dashboard is that user's shell, and the file manager sees what that user may see. To use another account, add `--user NAME` after the token (`--user root` if you really want root). Logged in as root with no `--user`, it runs as root.

### Run as an app account (optional, administrators only)

If the apps on a host run under their own accounts (`app1`, `app2`), an administrator can open the terminal, the file manager, the Docker tab, downloads and file sends **as** one of them, so files made from the dashboard belong to the app and `docker compose` can read the app's compose files. The account is picked in one drop-down at the top right of the host page (just the account names); it applies to all those tabs while you stay on the host, and the next visit starts as the agent's own account again. The Docker tab as an app account needs that account to be allowed to use Docker itself (its own `docker` group membership, or its own rootless Docker); Docker's refusal is shown as it is. Root on that host decides which accounts, on the host, whenever one is wanted (the install command does not ask for them):

```sh
sudo headnode add app1          # and later: sudo headnode add app2
sudo headnode remove app1       # take one away again
headnode user                   # what is on the list now
```

`add` writes `/etc/sudoers.d/headnode-agent`, which lets the agent's account run **its own program** (in `helper` mode) as those accounts and nothing else, lists them on the service, and **restarts the agent** (terminals and transfers running at that moment end; the host is back in a few seconds). It refuses root, the agent's own account and any account in the `sudo`, `wheel` or `admin` group, except that a machine with two people who both use sudo can have both: when the agent's own account may use sudo, such an account is allowed (with a warning), since whoever controls the agent is then root-capable anyway, and sudo as that account still asks that account's password (D-76); an account in `docker` is allowed with a warning (it is root by another road). Anyone who can become root on the host can run these commands, which is the point: the list is root's decision, and nothing that talks to the dashboard can change it. Installing or updating the agent again keeps the accounts. `remove` of the last account removes the sudoers file, and `headnode-agent service uninstall` removes it too. Every switch is a line in the host's auth log (`/var/log/auth.log` or `journalctl _COMM=sudo`) and `run_as=NAME` in the dashboard's audit log. `sudo` and `visudo` must be installed.

**Use a dedicated agent account on such hosts** (install with `--user hn-agent`: no password, no SSH key, no sudo rights, nobody logs in as it). That also keeps people who open a terminal as the agent's account from adding accounts themselves: `sudo headnode add` needs real root. The sudoers rule belongs to the *account*, not to the program, so whoever controls the agent's account can act as the listed accounts too, not only the agent: with your own login as the agent's account, anyone who gets into your login gets the apps as well. The agent also turns run-as off, and says so in its log, unless `/usr/local/bin/headnode-agent` and its folder belong to root and nobody else can write to them. The helper processes it starts stay in the service's cgroup, so restarting the service (`sudo systemctl restart headnode-agent`) ends any terminal or transfer running as an app account.

### Tunnels between hosts (M14)

The design is in [roadmap.md](roadmap.md) (M14) and D-77 to D-79. What it means for running the server and the hosts:

- **The traffic goes through this VPS.** A tunnel `web-01:8080 → db-01:5432` carries every byte from web-01 to the server and from the server to db-01, so it counts twice against the VPS's monthly transfer and adds the round trip to the VPS to each connection. Size the VPS for it, and do not use tunnels for bulk copies (backups, replication of big databases).
- **Hosts need agent 0.14.0 or later** at both ends. Older ones are greyed out in the Add tunnel dialog; update them with `sudo headnode update` (Linux) or the tray (Windows) as usual.
- **Tunnels are stored in the database**, so the backup of `/var/lib/headnode/headnode.db` (Checklist) keeps them, and they come back by themselves after the server restarts or a host reboots.
- **A host listens on `127.0.0.1` only.** A Linux agent that is not root cannot listen below port 1024: pick a higher port on the source.
- **The person at a host can stop them.** On Linux: `headnode tunnels` lists the tunnels that start on this host and `sudo headnode tunnels stop` closes all tunnels to and from it; on Windows, **Close all tunnels** in the tray. Stopped tunnels stay down until someone enables them again in the dashboard, which says "stopped at" that host.
- **The list on a Linux host needs the new unit.** `headnode update` swaps the program and does not rewrite the systemd unit, so a host installed before M14 has no `/run/headnode-agent` folder (the unit's `RuntimeDirectory`) and `headnode tunnels` says that no list is available. `sudo headnode tunnels stop` works all the same. To get the list, run the install command from the dashboard again (it rewrites the unit and keeps the accounts added with `headnode add`).
- **A stop that could not be told is lost by a restart.** If the person closes the tunnels while the host cannot reach the server, the agent keeps the stop and sends it when the connection is back. If the agent is restarted before that, it forgets it, and the server brings the tunnels back.

### Services and the Watched list (M16)

The design is in [roadmap.md](roadmap.md) (M16) and D-82, D-91, D-92. What it means for the hosts:

- **Hosts need agent 0.15.0 or later, and systemd.** Others have no Services tab; update with `sudo headnode update`. The tab needs the same role as a terminal (an operator of the host's group, or an administrator): a viewer sees neither the tab, nor the Watched list, nor the *service down* alerts.
- **Looking needs nothing.** systemd lets any account read the state of units, so the list, the status and the Watched states work for a non-root agent.
- **The logs need the journal.** An agent account that is not in `systemd-journal` (or `adm`) gets no log lines, and the tab says so. To fix it, on the host:

  ```sh
  sudo usermod -aG systemd-journal <user>
  sudo systemctl restart headnode-agent
  ```

  `<user>` is the `User=` line of the agent's unit (`systemctl cat headnode-agent`). Reading the system journal shows what every service on the host printed, so grant it per host, where you want the logs.
- **Start, Stop and Restart need root's say-so, one service at a time (M17, D-93).** The usual install runs the agent as a normal account (D-48), so by default the tab is for looking and watching, and no buttons show. To let the dashboard change a service, run on the host, as root:

  ```sh
  sudo headnode allow-service caddy       # and more than one: sudo headnode allow-service caddy ssh
  sudo headnode deny-service caddy        # take one away again
  headnode allowed-services               # what is on the list now (no root needed)
  ```

  `allow-service` checks the name (it must be a service systemd knows, so a typo is caught here), writes `/etc/sudoers.d/headnode-agent-services` with **exactly** `systemctl start`, `stop` and `restart` of that service as root and nothing else (no `enable`, no other service, no wildcard; `visudo` checks it before it is put in place), puts the name on the agent's unit and **restarts the agent** (terminals and transfers running at that moment end; the host is back in a few seconds). The dashboard then offers the three buttons for those services only, and the dialog shows the `sudo systemctl …` command it will run. Installing or updating the agent again keeps the list, and `service uninstall` removes the rule.

  What it means: **whoever controls the agent's account can start, stop and restart those services as root**, with or without the dashboard, so use the dedicated agent account of the *Run as* section here, and allow services one by one: stopping `ssh` or a network service can lock people out. The agent never stops or restarts its own `headnode-agent` unit, and refuses `allow-service` for it. An agent that runs as root needs none of this and changes every service itself, which is root by another road for everyone who may open a terminal there: you decide that for each host. The list needs agent 0.16.0 or later; an older agent ignores it.
- **Watched** is kept by the server (in its database, with the backup of Checklist) and sent to the agent at every connection, so it survives a restart of either. A host watches at most 50 services. A watched service that is not `active` for one minute opens a *service down* alert (warning), sent to Telegram like the others, to people with the role of a shell on that host; it closes by itself when the service is back or no longer watched. A service the agent cannot read the state of (it was just added, or the look failed) is *unknown* and never raises an alert.
- **A self-hosted runner** needs nothing else: pin `actions.runner.*` (the exact unit name, see **All**) as Watched.

### With infra-node and orchestra-node (the links are built, M15; the other two apps are separate, OD-23 and D-81)

headnode and `infra-node` (Ansible and Terraform) stay two apps on the same VPS, behind the same Caddy (one block per name). They share nothing but conventions:

1. **Enroll the VPS itself as a headnode host** (the usual install command, on the VPS).
2. For each machine `infra-node` should configure, make a **tunnel between hosts** `VPS:122xx → <machine>:22` with the note `ssh for infra-node` (one `122xx` port per machine is the convention).
3. In `infra-node`, **Add host** with address `127.0.0.1` and that port. **Add to infra-node** on the tunnel's row opens that form already filled in.
4. Give each machine **the same name** in both apps: the links between them match on it.
5. An administrator puts the addresses of `infra-node` and `orchestra-node` in **Settings → Other dashboards** (`https://` only); every user's sidebar then links to them (after their next page reload).

Alerts and Telegram are headnode's only (M15). `infra-node` notifies nothing; its runs are in its History.

### Telegram alerts (M15)

Telegram needs nothing in front of the server: the server only calls out to `https://api.telegram.org` (port 443), so no webhook and no open port. Make a bot with BotFather, then in the dashboard (Settings → Telegram) paste its token. The token is kept in `/var/lib/headnode/telegram-token` (mode `0600`, readable only by the `headnode` user), never in the database; **back it up with the data folder, and rotate it with BotFather if the file ever leaks**. Set the **public address** in the same place (the address you open the dashboard at), so a message links to the host. Then each person links their own Telegram on their Profile.

A third app, `factory-node` (OD-25, planned, not built), would start GitHub Actions workflows across repositories. It would sit behind the same Caddy as well. Its GitHub token, which can start deploys, is kept on its own server and never in headnode (D-83).

## Updating

```sh
cd headnode
git pull
sudo sh start.sh
```

It rebuilds, replaces the program and restarts the service. The data is not touched. Hosts reconnect by themselves within a minute, and database changes are applied when the server starts (D-30). `start.sh` also writes `dist/VERSION` (the version of the agents it just built), and the dashboard then marks every host that runs an older agent: an **Update available** tag on the Hosts page and "N outdated" in the count, with a dialog that shows the command (D-66). Updating stays a decision for each machine: to update an agent on a Linux host, run **`sudo headnode update`** on it (D-67: the agent fetches the newest program from this server, checks that it runs, and restarts; it says "up to date" and changes nothing if it already is). On Windows it is the tray icon's **Update headnode…**, see [windows.md](windows.md). A host whose agent is older than 0.11.0 does not have the command yet: run its install command once, `curl -fsSL https://headnode.example.com/install.sh | sudo sh` (no `--token`), and it does from then on. To remove an agent: `headnode-agent service uninstall` on that host, then delete the host in the dashboard.

## Everyday commands

```sh
sh start.sh status       # is it running? does it answer?
sh start.sh logs         # the server's log, live (Ctrl+C to stop)
```

A host's log: `journalctl -u headnode-agent -f`.

## Checklist

- [ ] `ls -ld /var/lib/headnode` shows `drwx------ ... headnode headnode`. `start.sh` sets this every time. It holds password hashes, agent secrets and uploaded files, so nobody else may read it.
- [ ] The firewall allows only 22, 80 and 443. `ss -ltn` shows port 8080 on `127.0.0.1` only.
- [ ] `https://headnode.example.com` loads, and `http://` redirects to it.
- [ ] You can log in, and a host added with the one-line command appears and opens a terminal.
- [ ] Backups: copy `/var/lib/headnode/headnode.db` and `/var/lib/headnode/files/` somewhere safe. The database is in WAL mode, so stop the service for a moment first (`systemctl stop headnode`).

## If something does not work

- **"run this as root"**: put `sudo` in front, or log in as root. The script installs a system service, so it cannot run as a normal user.
- **The service does not start**: `start.sh` prints the end of the log when that happens. `sh start.sh logs` shows more. A common cause is another program already using port 8080.
- **The terminal or files do not open from the browser, but the pages load**: the proxy in front does not pass WebSockets. Caddy does by default.
- **Every login attempt from everyone seems to come from one address**: the server only believes `X-Forwarded-For` from a proxy on the same machine, so Caddy has to run on the VPS itself.
- **The install command says `404` for the download**: the agent for that processor is not in `/opt/headnode/dist`. Run `sudo sh start.sh` again and look for errors while it builds the agents.
- **Building is slow or fails on a very small VPS**: Go needs about 1 GB of memory to build. Add a swap file, or build on a bigger machine and use the update flow.
