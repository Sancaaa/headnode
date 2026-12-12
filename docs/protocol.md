# Protocol

The communication contract between the browser/`hnctl`, the `headnode` server, and `headnode-agent`. If the code and this document disagree, one of them is a bug. Change both in the same commit.

Protocol version: **1**

## 1. HTTP endpoints

All API responses are JSON. Errors use the shape `{"error": "message"}` with a matching HTTP status (400, 401, 403, 404, 409, 500).

### For the browser and hnctl (login required, except `/api/login`)

| Method | Path | Purpose | Milestone |
|---|---|---|---|
| `POST` | `/api/login` | `{username, password, code?, client?}` → mandatory TOTP step 1 (`totp_setup` / `totp_required`) and step 2 (sets `hn_session` cookie or returns CLI token) | M2 |
| `POST` | `/api/logout` | Ends the login session | M2 |
| `GET` | `/api/me` | Current user, what they may do, the server's version and start time, and the installation's `infra_url`, `orchestra_url` and `factory_url` (M15, D-90, D-95) | M2 |
| `POST` | `/api/me/totp/reset` | `{password, code}` → resets the caller's authenticator, ends all their sessions | D-71 |
| `GET` | `/api/hosts` | Agents the user may see, with online status | M1 |
| `GET` | `/api/hosts/{id}` | Details of one agent | M1 |
| `PATCH` | `/api/hosts/{id}` | Change `name` / `group_id` | M2 |
| `DELETE` | `/api/hosts/{id}` | Delete an agent; its secret stops working | M2 |
| `POST` | `/api/hosts/{id}/sessions` | `{kind, params}` → `{id}` (see §4) | M3 |
| `GET` | `/api/hosts/{id}/download?path=…` | Download a file from a host (streamed), or a folder as a zip | M4 |
| `POST` | `/api/hosts/{id}/pull` | `{path}` → copy a file from a host to the server's uploads → `{id, name, size, sha256}` | M5.5 |
| `POST` | `/api/files` | Multipart upload → `{id, name, size, sha256}` | M4 |
| `GET` | `/api/files` | Every upload on the server, newest first (admin) | M5.5 |
| `GET` | `/api/files/mine` | Caller's own uploads (or all for an admin), newest first (`can_upload`) | M19 |
| `DELETE` | `/api/files/{id}` | Delete an upload and, if nothing else uses it, its file on disk (admin) | M5.5 |
| `GET`, `POST` | `/api/publishes` | List active/past publish links / publish an uploaded file (`can_upload`) | M19 |
| `POST` | `/api/publishes/{id}/revoke` | Revoke an active publish link (`can_upload`, creator or admin) | M19 |
| `DELETE` | `/api/publishes/{id}` | Remove a revoked or expired publish record (`can_upload`, creator or admin) | M19 |
| `POST` | `/api/transfers` | `{file_id, agent_ids[], dest_path, mode}` → the transfer, with a status per host | M4 |
| `GET` | `/api/transfers` | The user's transfers, newest first (an admin sees everyone's, at most 50) | M4 |
| `GET` | `/api/transfers/{id}` | Status per agent: `pending` / `ok` / `error` | M4 |
| `GET`, `POST` | `/api/tunnels` | List the tunnels between hosts (and the open `hnctl forward` connections) / make one | M14 |
| `PATCH`, `DELETE` | `/api/tunnels/{id}` | Change the note / delete | M14 |
| `POST` | `/api/tunnels/{id}/enable` | Bring back a tunnel that was stopped at its host or disabled | M14 |
| `POST` | `/api/tunnels/{id}/refresh` | Bring back an expired tunnel with a newly chosen lifetime | M14 |
| `DELETE` | `/api/tunnels/forwards?login=&host=&target=` | End the open connections of one group of `hnctl forward` | M14 |
| `GET` | `/api/alerts[?all=1]` | The open alerts of the hosts the user may see (with `all=1` also those resolved in the last 7 days) | M15 |
| `POST` | `/api/alerts/{id}/ack` | Say "I know": the alert is not sent again | M15 |
| `PUT`, `DELETE` | `/api/hosts/{id}/mute` | `{hours: 1 \| 8 \| 24}`: send nothing about this host for a while / end that | M15 |
| `GET` | `/api/hosts/{id}/watched` | The host's Watched services, `{units: [...]}` (the role of a shell) | M16 |
| `PUT`, `DELETE` | `/api/hosts/{id}/watched/{unit}` | Pin / unpin a service; the answer is the whole list | M16 |
| `PUT`, `DELETE` | `/api/hosts/{id}/port-labels/{proto}/{port}` | `{label}`: name a port of the host / remove the name (admin) | M18 |
| `GET`, `PUT` | `/api/settings/alerts` | The thresholds of the alert rules (admin) | M15 |
| `GET`, `PUT`, `DELETE` | `/api/settings/telegram` | The bot token (write-only) and the public address for the links in messages (admin) / remove the token | M15 |
| `POST` | `/api/settings/telegram/test` | Send a test message to the administrator's own linked chat | M15 |
| `GET`, `DELETE` | `/api/me/telegram` | Is there a bot, is my account linked / unlink it | M15 |
| `POST` | `/api/me/telegram/link` | A `t.me/<bot>?start=<code>` address that links the chat that opens it to my account | M15 |
| `PUT` | `/api/settings/links` | `{infra_url, orchestra_url, factory_url}`: the links to the other dashboards, the same for everybody (admin; https only, empty hides) | M15 |
| `GET`, `POST` | `/api/groups` | List / create groups (admin) | M2 |
| `GET`, `POST` | `/api/users` | List / create users (admin) | M2 |
| `GET` | `/api/groups/{id}` | One group with its members (admin) | M2 |
| `PATCH` | `/api/groups/{id}` | `{name}`: rename a group (admin) | M2 |
| `DELETE` | `/api/groups/{id}` | Delete a group (admin) | M2 |
| `PUT` | `/api/groups/{id}/members/{user_id}` | `{role}`: add a member or change their role (admin) | M2 |
| `DELETE` | `/api/groups/{id}/members/{user_id}` | Remove a member (admin) | M2 |
| `POST` | `/api/enroll-tokens` | `{group_id}` → `{token, expires_at, group_id, group_name, install_command}` (admin) | M2 |
| `GET` | `/api/audit?limit=&before=` | Audit log (admin) | M2 |

M1 has no login yet, so enroll tokens are created with a CLI command on the server machine (`headnode token create`), not over HTTP. That way there is never an unauthenticated endpoint that creates tokens.

Since M2 every `/api/*` route except `POST /api/login` needs a login. The group filter (a user sees only hosts in their groups) arrives with groups, later in M2.

#### Host objects (M1)

`GET /api/hosts` → a JSON array (`[]` when empty) of:
```json
{"id":"a_4411ec05776b5fa5","name":"web-01","hostname":"web-01","os":"linux","arch":"amd64",
 "version":"0.1.0","online":true,"wan_addr":"203.0.113.5","can_shell":true,
 "group_id":1,"group_name":"Office",
 "last_seen_at":"2026-11-20T04:19:22Z","created_at":"2026-11-20T04:18:06Z",
 "heartbeat":{"cpu_percent":2.4,"mem_used":7516192768,"mem_total":16523436032,
              "disk_used":41000000000,"disk_total":250000000000,"uptime_sec":67240,"vnc":false},
 "info":{"protocol":1,"agent_version":"0.1.0","hostname":"web-01","os":"linux","arch":"amd64",
         "platform":"Debian GNU/Linux 12 (bookworm)","kernel":"6.1.0-18-amd64",
         "cpu_model":"Intel(R) Core(TM) i5-12400","cpu_cores":12,
         "mem_total":16523436032,"lan_ips":["192.168.10.2"]}}
```
- `last_seen_at` is `null` if the agent never connected.
- `update_available` (always present) is `true` when the agents folder (`dist/`) holds a newer agent than the host's `version`, and then `latest_version` says which. The server reads the file `VERSION` in that folder **each time the list is built** (the build scripts write it: the agent's `Version` constant, like `0.10.0`) and compares it with `version` number by number, so `0.9.2` is older than `0.10.0`. No `VERSION` file, one that is not a version, or a host whose version is unknown, means `false`, not an error. It only says so: updating is done by hand on each host with the install command (D-66).
- `heartbeat` is `null` when the host is offline (so old numbers are never shown as live) or before its first heartbeat.
- `online` is true exactly while the agent's control connection is open.

- `info` is the agent's last `hello` data (§3), or `null` before the first hello. It is in the list too, because the Hosts page shows addresses and platform. Three of its fields are for **administrators only** and are empty for everybody else, even a person who uses the host every day: `user` (the account the agent runs as), `run_as` (the accounts it can act as, M13, D-73) and `run_as_docker` (the part of `run_as` that is in the `docker` group).
- `group_id` and `group_name` are `null` for a host that is in no group.
- `wan_addr` is the address the **server** saw the agent's control connection come from, as of its last connect (§3). `""` if the agent never connected. The agent sends nothing for it. Behind Caddy it is the client address from `X-Forwarded-For`; on a local test it is `127.0.0.1`.
- `can_shell` says whether the current user may open a terminal on this host (an operator in its group, or an admin). The Hosts page shows its Shell button only when this is true and the host is online. It is computed for the user making the request, so the same host can say `true` to one person and `false` to another.
- `can_files_write` is the same for sending files and changing them (an operator in its group, or an admin). The Send file dialog lists only hosts where it is true.
- `can_services` and `services_root` (M16, D-82) are about the Services tab, and computed for the user making the request. `can_services` is `true` when the host runs systemd (its last `hello` said `services`) **and** the user may open a shell on it: the page shows the tab only then. `services_root` says that the agent runs as root (`user` is `root` in its `hello`), so Start, Stop and Restart will work, and the page shows those buttons only then; it is `true` only together with `can_services`, because "the agent is root" is not for people who cannot use the tab (the `info.user` of the same object is still administrators' only). The agent decides for itself whether it changes anything: the flag is only what the page believes. **`services_control`** (M17, D-93) is the list of services a **non-root** agent may start, stop and restart through sudo, because root on the host allowed them (`sudo headnode allow-service`): an array of names, left out when there are none. It is given to the same people as `can_services` and to nobody else, and it is never in `info`. The page offers Start, Stop and Restart for a service when `services_root` is true or the service is in this list.
- `listeners` (M14, D-77) are the ports the host listens on, from its latest heartbeat (§3), each with a `reach` the server works out from the address: `"host"` (loopback only: `127.0.0.1`, `::1`), `"network"` (every address: `0.0.0.0`, `::`) or `"address"` (one particular address). Like `heartbeat.listeners`, they say which services run on the host, so they are **present only for a user who may open a shell on it, and only while it is online**; for everybody else the key is absent, and the `heartbeat` of the same object never carries them. Example entry: `{"proto":"tcp","addr":"127.0.0.1","port":5432,"name":"postgres","reach":"host"}`.
- `port_labels` (M18 Part 6, D-103) are the names an admin gave to ports of this host, `[{"proto":"tcp","port":8085,"label":"orchestra-node"}, …]`, sorted by protocol then port. They go to the same people as `listeners` (a user who may open a shell on the host) but **whether or not the host is online**, because a label outlives the port being open; for everybody else the key is absent, and it is absent too when the host has no label. Changed with the `port-labels` endpoint (§ REST, below the Watched list).

**Who sees which hosts:** an admin sees every host. Anyone else sees the hosts in groups they belong to, with any role. A host in no group is visible to admins only. `GET /api/hosts/{id}` for a host the user may not see answers `404`, the same as for an id that does not exist, so it does not reveal which hosts exist.

`GET /api/hosts/{id}` → one object of the same shape. Unknown id → `404 {"error":"host not found"}`.

The agent-supplied strings in these objects (`hostname`, `platform`, `kernel`, …) are **untrusted**. Clients must show them as text, never as HTML.

#### Users, groups and members (M2, admin only)

Every route here answers `403 {"error":"admin only"}` to a logged-in non-admin.

| Request | Reply |
|---|---|
| `GET /api/users` | `[{"id":1,"username":"admin","display_name":"","is_admin":true,"disabled":false,"totp_enabled":true,"created_at":"…"}]` (`totp_secret` is never returned) |
| `POST /api/users/{id}/password` `{"password"}` | `204` (M11, D-69). Gives the user a new password and ends **all** of that user's logins (browsers and `hnctl` tokens) and everything they have open (shells, file sessions, tunnels). `400` for a password that is not 8-72 bytes, `404` for an unknown user, `409` for the caller's own account (that needs the current password: `POST /api/me/password`). Audited as `password_reset` (never the password). |
| `POST /api/users/{id}/totp-reset` | `204` (D-71). Clears the user's authenticator secret (`totp_enabled = 0`, `totp_last_step = 0`) and ends **all** of their logins and open WebSocket sessions so they enroll a new authenticator on their next login. `404` for an unknown user, `409` for the caller's own account (use `POST /api/me/totp/reset` instead). Audited as `user_totp_reset`. |
| `PATCH /api/users/{id}` `{"disabled"?, "is_admin"?}` | `200` + the user (M11, D-69). At least one field. `disabled: true` ends all of the user's logins and open sessions at once and stops them logging in (the login answer is the usual `401`, with a `login_failed … account disabled` line in the audit log); `false` lets them in again. `is_admin` grants or removes administrator rights. `409` when the caller disables or demotes **themselves**, and when the target is the **last enabled administrator** (checked in the same transaction as the change). `404` for an unknown user. A change that changes nothing is not audited. Audited as `user_disable`, `user_enable`, `admin_grant`, `admin_revoke`. |
| `POST /api/users` `{"username","password","is_admin"}` | `201` + the user. `400` for a bad username (1-32 of `a-z 0-9 . _ -`, lowercased) or a password that is not 8-72 bytes. `409` if the name is taken (case-insensitive). The reply never contains the password or its hash. |
| `GET /api/groups` | `[{"id":1,"name":"Office","member_count":2,"host_count":3}]` |
| `POST /api/groups` `{"name"}` | `201 {"id":1,"name":"Office","member_count":0,"host_count":0}`. `400` if the name is empty, longer than 64 characters or has control characters. `409` if it exists (case-insensitive). |
| `GET /api/groups/{id}` | The group plus `"members":[{"user_id":2,"username":"alice","role":"operator"}]` and `"hosts":[…]`, the hosts in the group as full host objects (the same shape as `GET /api/hosts`). Both lists are `[]` when empty. `404` if it does not exist. |
| `PATCH /api/groups/{id}` `{"name"}` | `204`. The same name checks as `POST /api/groups`: `400` for a name that is empty, longer than 64 characters or has control characters, `404` for an unknown group, `409` if the new name is taken (case-insensitive). Renaming a group to its own name changes nothing and is not audited. |
| `DELETE /api/groups/{id}` | `204`. `404` if it does not exist. Members and enroll tokens are removed with it (they reference it); its hosts are kept and become ungrouped, so they are visible to administrators only. Open sessions and stored tunnels that depended on the group's members are ended at once. Audited as `group_delete`. |
| `PUT /api/groups/{id}/members/{user_id}` `{"role"}` | `204`. `role` is `operator` or `viewer` (`400` otherwise). Adds the user, or changes their role if they are already a member. `404` for an unknown group or user. |
| `DELETE /api/groups/{id}/members/{user_id}` | `204`. `404` if the group or user is unknown, or the user is not a member. |

Roles (architecture.md §6): an `operator` can view, use shells and tunnels, read files and change or send files. A `viewer` can view and read files only.

#### Audit log (M2, admin only)

`GET /api/audit?limit=&before=` → a JSON array (`[]` when empty), newest first:

```json
{"id":42,"at":"2026-11-20T05:15:46Z","user_id":1,"username":"admin","agent_id":null,"host_name":null,
 "action":"login","detail":"ip=127.0.0.1"}
```

- `limit` is how many entries to return: default 50, at most 200 (a bigger number is capped, not refused). `before` is an entry id: only older entries come back, so a client pages backwards by passing the `id` of the last entry it has. Ids only grow, so new entries never shift a page. A `limit` or `before` that is not a positive number is `400`.
- The log stores ids, because it must outlive the users and hosts it mentions. `username` and `host_name` are looked up when the log is read, and are `null` when the user or host no longer exists, or never applied (a failed login has no user, an enroll has no user, a login has no host).
- `detail` is free text for people, and can contain text that came from an agent (a hostname). Clients must show it as text.

Actions written so far: `login`, `login_failed`, `logout`, `totp_enabled`, `totp_reset`, `user_totp_reset`, `password_change`, `password_reset`, `display_name_set`, `session_revoke`, `sessions_revoke_others`, `user_disable`, `user_enable`, `admin_grant`, `admin_revoke`, `user_create`, `group_create`, `group_rename`, `group_delete`, `member_set`, `member_remove`, `agent_enroll`, `token_create`, `host_rename`, `host_move`, `host_delete`, `session_open`, `session_close`, `vnc_on`, `vnc_off`, `file_download`, `file_upload`, `upload_delete`, `file_publish`, `file_unpublish`, `file_mkdir`, `file_rename`, `file_copy`, `file_chmod`, `file_write`, `file_delete`, `transfer_start`, `transfer_result`, `docker_start`, `docker_stop`, `docker_restart`, `docker_remove`, `docker_remove_image`, `docker_prune`, `docker_stack`, `port_label_set`, `port_label_delete`. A failed login records the address only, never the username, password, TOTP secret, or TOTP code that was typed.

#### Uploading and sending files (M4)

**`POST /api/files`**: a `multipart/form-data` body with one part named `file`. Allowed for an admin and for anyone who is an operator in at least one group (`403` otherwise; `503` if the server has no files directory). The file is streamed to disk while it is hashed, so the server never holds it in memory, and it is stored as `data/files/<sha256>` (the same bytes uploaded twice are stored once). The name is cleaned: no folders, no control characters, at most 255 bytes.

```json
← 201 {"id":"f_5a1c…","name":"k3s-manager","size":15728640,"sha256":"9f86d081…"}
```

| Status | When |
|---|---|
| 400 | The body is not multipart, or has no `file` part, or the upload broke off. |
| 403 | No permission, or a missing/foreign `Origin` (it is a change request). |
| 413 | Larger than 4 GB. |

**`POST /api/transfers`**: `{"file_id":"f_…","agent_ids":["a_…","a_…"],"dest_path":"/usr/local/bin/k3s-manager","mode":"0755"}`. `mode` is three octal digits (`644`, `0755`) and defaults to `0644`. At most 200 hosts. The user needs `files_write` on **every** host, and the file must be their own upload (an admin may send any). Everything is checked before anything is sent: one bad host refuses the whole request, and none of the others is started.

With `"run_as": "app1"` (M13, D-73) the file is saved as that account on **every** host of the transfer: global administrators only (`403` otherwise, before anything starts), and the transfer object and the audit entries (`transfer_start`, `transfer_result`) carry it (` run_as=app1`). Each host answers for itself: one that is Linux, online and lists the account in its current `hello` is sent `fetch` with the account, and every other host fails on its own with `"this host does not offer the account \"app1\""` or `"running as another account is only supported on Linux hosts"` (or `"host offline"`), and is **never sent** the account, so the others go ahead.

With `"extract": true` the file must be a `.zip` (`400` otherwise) and `dest_path` is an **existing folder** the archive is unpacked into, instead of a path to save the file at. `mode` is not used then (it is ignored, and the transfer's `mode` is `""`): every file keeps the mode it had in the archive. The transfer object has `"extract": true`, and the audit entry `transfer_start` ends with ` unpack=yes`. This is how a whole folder is sent: the file manager's "Send to hosts…" copies the folder to the server as a zip (`pull`, below), then sends it with `extract`. See `fetch` in §3 for what the agent checks.

| Status | When |
|---|---|
| 201 | Started. Each online host was sent a `fetch`; an offline host is already `error` with `"host offline"`. |
| 400 | No hosts or more than 200, empty `dest_path`, or a bad `mode`. |
| 403 | The user can see a host but may not write to it (a `viewer`). |
| 404 | A host does not exist or the user may not see it, or the file is not found or is somebody else's. |

```json
← 201 {"id":"t_9f3a…","file_name":"k3s-manager","file_size":15728640,"dest_path":"/usr/local/bin/k3s-manager",
       "mode":"0755","started_by":"alice","created_at":"2026-11-20T09:00:00Z",
       "hosts":[{"agent_id":"a_1…","host_name":"web-01","status":"pending"},
                {"agent_id":"a_2…","host_name":"web-02","status":"error","error":"host offline"}]}
```

**`GET /api/transfers`** returns an array (`[]` when empty) of these objects, newest first: the user's own, or everyone's for an admin, at most 50. It is what the Transfers page lists.

**`GET /api/transfers/{id}`** returns the same object with the current status of each host: `pending`, `ok` or `error` (with `error` text). Only the user who started the transfer, or an admin, can read it (`404` for anyone else). `host_name` is `null` if the host has been deleted since.

#### Tunnels between hosts (M14, D-77, D-78, D-79)
None of these routes is admin-only: the rule is the one of a terminal. A user needs the role of a **shell** (`operator`, or admin) on **both** hosts to make a tunnel, and sees a tunnel when they have one on **either**; anyone else gets `404`, as for an unknown id (D-24). The server asks again at every bring-up and for every connection, so a stored tunnel cannot outlive the right of the person it is checked against.

A tunnel object:
```json
{"id":3,"src_host":"a_…","src_name":"web-01","src_port":15432,"dst_host":"a_…","dst_name":"db-01","dst_port":5432,
 "created_by":2,"created_by_name":"alice","note":"for the backup","expires_at":"2026-12-04T08:00:00Z","created_at":"2026-12-03T00:00:00Z",
 "state":"enabled","reason":"","status":"active","status_text":"active","connections":1,"since":"2026-12-03T00:00:05Z","can_change":true}
```
- `state` is what is **stored**: `enabled`, `stopped_at_host` (the person at a host closed it, D-78) or `disabled` (with `reason`: `expired`, or why the creator no longer has the right to it). `status` is what it is **doing now**, kept in memory, as a word for the page's colours: `active`, `waiting` (`status_text` says for what: `waiting for db-01`, `starting`, or `update the agent on db-01 (0.14.0 or later)`), `error` (`status_text` is `error: ` and the agent's own words, such as `bind: address already in use`), `stopped_at_host`, `disabled` or `expired`. `connections` is how many are open now, `since` when it came up (only while `active`), `expires_at` is `null` for a tunnel that never expires.
- `can_change` is whether the person asking may delete it, enable it and change its note: its creator, or an administrator.

**`GET /api/tunnels[?host=ID]`** → `{"tunnels":[…],"forwards":[…]}`. `tunnels` has the tunnels the user may see (`[]` when none), `host` keeps those with that host at either end. `forwards` are the open `hnctl forward` connections (§4 `tunnel`), grouped by login, host and target: `{"login_id":7,"user":"alice","host_id":"a_…","host_name":"web-01","target":"127.0.0.1:22","connections":2}`. Headnode does not manage them (the listener is on somebody's computer), so they are listed only while they carry a connection; a user sees their own, an administrator everyone's. `login_id` is the id of the login on the Profile page.

**`POST /api/tunnels`**: `{"src_host":"a_…","src_port":15432,"dst_host":"a_…","dst_port":5432,"expires_in":"8h","note":"…"}` → `201` and the tunnel. The tunnel listens on `127.0.0.1:src_port` of the source host and reaches `127.0.0.1:dst_port` of the destination (D-35, D-77); both ports are 1 to 65535. `expires_in` is `1h`, `8h` (the default), `1d`, `7d` or `never`. `note` is optional: at most 100 characters, no control characters. `400` for the same host at both ends, a bad port, an unknown `expires_in`, a bad note, or an agent older than 0.14.0 at either end (the message says to update it); `403` when the user may see a host but has no shell there; `404` for a host they cannot see; `409` when the source already has **20** tunnels, or a tunnel already uses that source port. The audit log has `tunnel_create` on the source host with `tunnel=3 web-01:15432 -> db-01:5432 expires=8h` (the note is never audited).

**`PATCH /api/tunnels/{id}`**: `{"note":"…"}` → the tunnel. **`DELETE /api/tunnels/{id}`** → `204`: the tunnel is gone and its connections end at once (audit `tunnel_delete`). Both are for the tunnel's creator or an administrator (`403` for anyone else who can see it).

**`POST /api/tunnels/{id}/enable`** → the tunnel. For one that is `stopped_at_host` or `disabled` (not for one that `expired`: `409`, refresh it with a new lifetime; and `409` for one that is `enabled` already). The user needs a shell on both hosts again, and **becomes the person whose right is checked from then on** (`created_by` and `created_by_name` change), because enabling a tunnel whose creator lost the role would otherwise disable it again at once. Audit `tunnel_enable`.

**`POST /api/tunnels/{id}/refresh`**: `{"expires_in":"8h"}` → the tunnel. For an expired tunnel (`disabled` with `reason = "expired"`, or `enabled` whose `expires_at` has already passed), brings it back with a new `expires_at` counted from now using the same lifetimes as `POST /api/tunnels` (`1h`, `8h` default, `1d`, `7d`, or `never`). `400` for an unknown `expires_in`; `409` when the tunnel is not expired (`enabled` before expiry, `stopped_at_host`, or `disabled` for another reason). Like `enable`, requires the tunnel's creator or an administrator with a shell on both hosts, and moves `created_by` to the caller. Audit `tunnel_refresh` (`tunnel=3 web-01:15432 -> db-01:5432 expires=8h`).

**`DELETE /api/tunnels/forwards?login=ID&host=ID&target=127.0.0.1:22`** → `{"ended":N}`: ends the open connections of one group of `hnctl forward`. `hnctl` itself keeps listening; what stops it is ending that login on the Profile page. The login's owner and administrators may; for anyone else it is `404`, like an unknown login.

Other audit actions of tunnels, written by the server and not by a person's request: `tunnel_stop_host` (`tunnels=N`: the person at a host closed them, §3 `tunnel_stop`), `tunnel_disable` (`tunnel=3 … reason=…`, expiry included) and `tunnel_down` (a tunnel that was up for a while ended for another reason, with its duration and number of connections, and `reason=` when the agent gave one). The last two have no user: nobody did it. A tunnel that fails the moment it starts (a port in use) shows `error` on the page and writes no line, so a retry every minute does not fill the log. **There is no line per connection** (D-79).

#### The Watched list of the Services tab (M16, D-82, D-92)
Each host has a short list of **watched** services, kept in the table `watched_services` (`agent_id`, `unit`; it goes with the host), and turned into the `service_down` alert below. It is the server's, not the agent's, so it survives an agent restart.

**`GET /api/hosts/{id}/watched`** → `{"units": ["caddy", "ssh"]}`, sorted, `[]` when empty. **`PUT /api/hosts/{id}/watched/{unit}`** pins a service and **`DELETE`** unpins it; both answer `200` with the **whole list**. The role of a shell on the host, like the tab: `403` for a viewer, `404` for a host the user may not see. A unit is named without `.service`, by the rule of §4 `services` (`protocol.ValidServiceName`, the same one the agent applies): `400` otherwise. A host watches at most **50**: the 51st is `409`. Pinning what is pinned, or unpinning what is not, is not an error and writes no audit line; otherwise the audit actions are `service_watch` and `service_unwatch`, with `unit=<name>`.

After every change, and at every connection of the agent (an empty list too), the server sends the host's agent the whole list as `watch_set` (§3), if the agent said `services` in its `hello`; to one that did not it sends nothing.

#### Port labels (M18 Part 6, D-103)
An administrator can name a port of a host (`8085` → `orchestra-node`) so people who open the host can tell what runs behind another account's listener. Labels live on the server in `port_labels` (`agent_id`, `proto`, `port`, `label`; `ON DELETE CASCADE` to `agents`) and stay even when the port is closed.

- **`PUT /api/hosts/{id}/port-labels/{proto}/{port}`** `{"label": "orchestra-node"}` → `200 {"proto":"tcp","port":8085,"label":"orchestra-node"}`. Administrators only (`403` otherwise, `404` for an unknown host). `proto` is `tcp` or `udp`; `port` is `1` to `65535` (canonical decimal integer); `label` is trimmed and checked to be 1–40 characters with no control characters (`400` otherwise). Writing the same label again changes nothing and writes no audit line; otherwise audited as `port_label_set` (`port=<proto>/<port> label=<label>` or `label=<before> -> <after>`).
- **`DELETE /api/hosts/{id}/port-labels/{proto}/{port}`** → `204`. Administrators only (`403` otherwise, `404` for an unknown host, `400` for an invalid `proto` or `port`). Deleting a missing label is not an error and writes no audit line; otherwise audited as `port_label_delete` (`port=<proto>/<port> label=<before>`).
- Labels are returned inside the host object (`GET /api/hosts`, `GET /api/hosts/{id}`) as `port_labels` for users with `can_shell` on that host, whether the host is online or offline.

#### Alerts (M15, D-80, D-87)
The server looks at every host **every 30 seconds** and keeps one row per rule, host and subject for as long as something is wrong; it resolves by itself, nobody closes an alert. The rules are fixed; an administrator changes only their thresholds.

| `rule` | `severity` | Open when | `subject` |
|---|---|---|---|
| `host_offline` | `critical` | no control connection for `offline_minutes` (default 5), counted from the later of the last time the host was seen and the server's own start; a host that never connected has none | `""` |
| `disk_full` | `critical` | the system disk is at least `disk_percent` full (90) | `""` |
| `memory_full` | `warning` | memory is at least `memory_percent` full (95) for `memory_minutes` (10) | `""` |
| `tunnel_down` | `warning` | an enabled tunnel (§1, M14) whose two hosts are both online with 0.14.0 or later is not active after `tunnel_minutes` (5); `detail` has its ends and what it says (`error: bind: address already in use`). One that waits for an offline host is that host's alert, not this one. The alert belongs to the **source** host | the tunnel's id |
| `service_down` | `warning` | a **watched** service (M16, below) is not `active` for a whole minute in a row (not an administrator's setting: a minute rides out a restart); `detail` is `caddy is failed`. A unit the heartbeat does not mention is *unknown*, not down: the agent could not read the states, or has not heard yet that the unit was added | the unit's name |
| `agent_outdated` | `info` | the host's agent is older than the newest one in the server's agents folder; shown, **never sent** | `""` |

With no heartbeat (the host is offline, or has just connected) `disk_full` and `memory_full` have no answer, so an open one stays open and no new one is opened. The same for `service_down`, for the host and for each unit the heartbeat did not report. It resolves when the unit is `active` again **or when nobody watches it any more** (unpinned).

**`service_down` is only for people with the role of a shell on the host** (an operator of its group, or an administrator): the name of a watched service says what runs there, which a viewer is not told anywhere else (the listening ports, the states, D-77, D-82). So for this rule `GET /api/alerts`, the ack (`404` for a viewer, as for an alert that is not there) and the Telegram message all ask for that role instead of only seeing the host. Every other rule stays as it was.

**`GET /api/alerts[?all=1]`** → an array, open alerts first and then the newest: `{id, rule, severity, host, host_name, subject, detail, opened_at, resolved_at, acked_by, acked_at, muted_until}`. `resolved_at`, `acked_at` and `muted_until` are `null` when they do not apply; `acked_by` is a username or `""`. A user gets only the alerts of hosts they may see (`can(…, view)`, so a viewer too; `service_down` needs the role of a shell, below); an administrator gets all. Resolved alerts are kept for 7 days.

**`POST /api/alerts/{id}/ack`** → the alert. Anyone who may see the host; `404` for an alert that is not there or whose host the user may not see (the same answer), `409` for one that is resolved already. The first person to ack stays on record; acking again is not an error and writes no second line. The alert stays open until it resolves, and is shown muted. Audit `alert_ack`.

**`PUT /api/hosts/{id}/mute`** `{"hours": 1}` (1, 8 or 24; `400` otherwise) → `{"muted_until": "…"}`. The role of a shell on the host: an operator of its group or an administrator (`403` for a viewer, `404` for a host the user may not see). Nothing about the host is sent until then; alerts are **still recorded**. It asks for a length and not an end time, so the server's clock decides. **`DELETE /api/hosts/{id}/mute`** → `204`, also when it was not muted. Audit `host_mute` (`for=8h`) and `host_unmute` (only when there was a mute).

**`GET /api/settings/alerts`**, **`PUT /api/settings/alerts`** (administrators): `{offline_minutes, disk_percent, memory_percent, memory_minutes, tunnel_minutes}`. Every field is required (a missing one is `400`, not a quiet 0); minutes are 1 to 1440 and percentages 1 to 100. Audit `alert_settings` with the five numbers.

An alert is **sent** (to Telegram, below) when it is open, was not sent yet, is not acked, is not `info`, and its host is not muted. So an ack stops it for good, and a mute that ends lets through what is still wrong. A resolved alert is sent only if its "opened" message was, and not for an acked one or a muted host.

#### Telegram (M15, D-80, D-88)
The server talks to Telegram's Bot API (`https://api.telegram.org`) and nothing talks to the server: it **reads with long polling** (`getUpdates`, 30 seconds) and **sends with `sendMessage`**. No webhook, no new public route. It reads one thing, a private message `/start <code>` (also `/start@<bot> <code>`); every other update is ignored without an answer.

- **The bot token is write-only.** `PUT /api/settings/telegram` `{"token": "123456:ABC…"}` checks the shape and then asks Telegram (`getMe`) before keeping it; `400` says Telegram's own words when it refuses. It is kept in `<data folder>/telegram-token` (mode `0600`, written to a temporary file and renamed) and in no other place: not in the database, not in any answer, log line or audit line. `GET` says only `{"configured": true, "bot": "name", "public_url": "…"}`. `DELETE` removes it (`204`); the people who linked stay linked.
- **`public_url`** (the same `PUT`, alone or with the token): the address people open the dashboard at, `http://` or `https://`, a host, nothing after it (no user, query or fragment; at most 2048 bytes; a trailing `/` is dropped). Empty removes it. It is used for the link in a message, `<public_url>/#/hosts/<id>`; with none, a message has no link. Audit `telegram_url_set`.
- **`POST /api/settings/telegram/test`** (administrators) sends one message to the administrator's own chat. `409` says what is missing (no token, or the administrator has not linked their own chat), `502` that Telegram refused.
- **`GET /api/me/telegram`** → `{"available", "linked", "bot"}`; `available` is false while there is no token.
- **`POST /api/me/telegram/link`** → `{"url": "https://t.me/<bot>?start=<code>", "expires_at"}`. The code is 16 random bytes, kept only as a SHA-256 hash, **valid 10 minutes and once**; there is one per user, so asking again replaces it. `409` while there is no token. The person opens the address and presses Start; the server sees `/start <code>`, links that chat to the account and answers in the chat. A chat belongs to one account and an account to one chat: the newest link wins. A disabled user cannot link. Audit `telegram_link`.
- **`DELETE /api/me/telegram`** → `204`, also when nothing was linked. Audit `telegram_unlink` when it was.

**What is sent.** For an alert that is to be sent (see above), one plain-text message (no formatting, so nothing in a host name can break it) to every user who is linked, not disabled, and **may see the host at the moment of sending**:

```
[CRITICAL] Disk full: web-01
the system disk is 93% full
https://headnode.example.com/#/hosts/<id>
```

A resolved alert is `[RESOLVED] …`. Messages wait in a queue (256) and go one by one. A message that Telegram refuses is logged and **not** tried again; the polling (not the sending) backs off after an error, 5 seconds doubled up to 60. When there is no token, or the queue is full, the alert is not marked as sent and is offered again at the next look. Audit actions of this part: `telegram_link`, `telegram_unlink`, `telegram_token_set` (the detail is `bot=<name>`), `telegram_token_clear`, `telegram_url_set`.

#### Links to the other dashboards (M15, D-81, D-90)
**`PUT /api/settings/links`** `{"infra_url": "https://…", "orchestra_url": "", "factory_url": ""}` → all three as saved. Administrators only (`403` otherwise). All three fields are required (`400` when one is missing, so a form that sends fewer cannot erase the others); an empty text hides that link. An address must be `https://`, with a host, no user, query or fragment, no spaces, at most 2048 bytes (`400` otherwise); a closing `/` is dropped. They are three rows of the `settings` table (no row = none) and are returned to **every** user by `GET /api/me` as `infra_url`, `orchestra_url` and `factory_url` (`""` = none). The server only stores them: it never calls them. The page checks them again before it puts one in an `href`. Audit `dashboard_links`, with all three addresses.

**`POST /api/hosts/{id}/pull`**: `{"path":"/etc/app/app.conf"}`. Copies a file **or a folder** from a host to the server and stores it as an upload (a folder arrives as a zip archive named `<folder>.zip`, built as it is sent, exactly as for a folder download; the reply then has `"archive": true`, and it is sent on with `extract`) (the same as `POST /api/files`, so it is listed, can be sent with `POST /api/transfers`, and an admin can delete it). It is what "Send to hosts…" in the file manager uses. The bytes come over a `download` session and are streamed to disk while they are hashed. The user needs `files_read` on the host **and** the right to upload (`403` otherwise); `404` for a host they cannot see. The reply is the same as an upload's, plus `archive`: `201 {"id","name","size","sha256","archive":false}`. The audit log has `file_upload` with `from=<path>` (and ` (a folder, zipped)` for a folder), on that host.

| Status | When |
|---|---|
| 400 | No `path`, or a path over 4096 bytes. |
| 403 | No permission to read on the host, no right to upload, or a missing/foreign `Origin`. |
| 404 | The host does not exist or cannot be seen, or the file is not there. |
| 409 | The host is offline, or the file changed size while it was being copied (a log that is written to): nothing is stored. |
| 413 | Larger than 4 GB. |
| 502 | The host broke off in the middle: nothing is stored. |

**`GET /api/files`** (admin only, `403` for anyone else) returns an array (`[]` when empty) of every upload, newest first, at most 500. Uploads are never removed by the server itself.
```json
← 200 [{"id":"f_5a1c…","name":"k3s-manager","size":15728640,"uploaded_by":"alice",
        "created_at":"2026-11-20T09:00:00Z","in_use":false}]
```
`uploaded_by` is `null` if that user has been deleted. `in_use` is true while a transfer of the file is still waiting for a host.

**`GET /api/files/mine`** (M19, D-107): allowed for an admin and for anyone who is an operator in at least one group (`can_upload`, `403` otherwise). Returns the same shape as `GET /api/files` (newest first, at most 500), scoped to uploads where `uploaded_by` is the caller (or all uploads for an administrator), so operators can pick one of their own uploads in the Publish dialog while `GET /api/files` remains admin-only.

**`DELETE /api/files/{id}`** (admin only, and Origin-checked like every change) deletes one upload. The same bytes uploaded twice are two uploads that share one file on disk (`data/files/<sha256>`), so the file on disk is removed only when no other upload still points at it. Past transfers of it stay in the transfer list.

| Status | When |
|---|---|
| 204 | Deleted. The audit log has `upload_delete`, with the file name, the first 12 characters of its hash, and `blob=removed` or `blob=kept (another upload uses it)`. |
| 403 | Not an admin, or a missing/foreign `Origin`. |
| 404 | No such upload. |
| 409 | A transfer of this file is still waiting for a host (`{"error":"this file is being sent to a host right now: …"}`) **or** an active publish link references it (M19, D-107). Delete it after the transfer finishes and any active publish is revoked or expires. A transfer that has been unanswered for more than an hour no longer blocks. |
| 500 | The row was removed but the file could not be deleted from disk. The server log says why. |

Status is kept in the server's memory (D-03) for 24 hours. A host whose control connection drops while its transfer is pending is marked `error` with `"the host disconnected before it reported a result"`, since it can no longer report. The file may in fact have arrived. The audit log has `file_upload`, `transfer_start` (once, with the file, the first 12 characters of its hash, the destination and the number of hosts) and `transfer_result` (once per host).

#### Publishing files (M19, D-107)
Allowed for anyone who may upload (`can_upload`: global administrators and operators in at least one group; `403` for viewers). Operators see, create from, and revoke only their own uploads and publishes; administrators see and manage all.

A publish object:
```json
{"id":"p_8a4c…","file_id":"f_5a1c…","name":"mybin","size":15728640,"sha256":"9f86d081…",
 "note":"infra bootstrap","token":"<64 hex characters>","url":"https://headnode.example.com/pub/<token>/mybin",
 "created_by":2,"created_by_name":"alice","created_at":"2026-12-10T15:00:00Z",
 "expires_at":"2026-12-11T15:00:00Z","revoked_at":null,"downloads":3,"status":"active"}
```
- `status` is computed by the server: `"revoked"` when `revoked_at` is set, `"expired"` when `expires_at` is in the past, otherwise `"active"`. `expires_at` is `null` for `"never"`. `url` is built from `serverURL(r)` (with the same `Host` / `X-Forwarded-Proto` rules as `install.sh`).

- **`GET /api/publishes`** → JSON array (`[]` when empty), newest first (at most 500): the caller's own publishes, or everyone's for an admin.
- **`POST /api/publishes`** `{"file_id":"f_…","expires_in":"24h","note":"…"}` → `201` + the publish object. `expires_in` is `"15m"`, `"1h"`, `"24h"`, `"7d"`, or `"never"` (default `"never"`). `note` is optional (trimmed, ≤ 100 characters, no control characters). `400` for an unknown `expires_in` or bad `note`; `403` without `can_upload`; `404` when `file_id` does not exist or belongs to another user (for a non-admin); `503` if `filesDir` is disabled. Generates a 256-bit random hex token and audits `file_publish` (`file=<name> sha256=<prefix> expires=<expires_in>` — never the token).
- **`POST /api/publishes/{id}/revoke`** → `200` + the updated publish object (`status: "revoked"`). Creator or admin only (`404` if unknown or owned by another non-admin). `409` if already revoked. Audits `file_unpublish`.
- **`DELETE /api/publishes/{id}`** → `204`. Creator or admin only (`404` if unknown or owned by another non-admin). Removes a `"revoked"` or `"expired"` publish record; refuses with `409` while `"active"` (revoke it first).

#### Starting and stopping a host's VNC server (D-51)

`POST /api/hosts/{id}/vnc` with `{"enabled": true|false}` → `202 {"ok":true}` as soon as the agent has been told (the result shows in `heartbeat.vnc` a few seconds later). It needs the same permission as a shell (operator in the host's group, or admin). `404` for a host the user may not see, `403` without the permission, `409` when the host is offline or its agent does not report `vnc_control` (it has no VNC server it can control). Audited as `vnc_on` or `vnc_off`. See `vnc_set` in §3.

#### Host management and enroll tokens (M2, admin only)

| Request | Reply |
|---|---|
| `PATCH /api/hosts/{id}` | `200` + the updated host object. Body: `name` and/or `group_id`. See below. |
| `DELETE /api/hosts/{id}` | `204`. The host's secret stops working immediately and a live control connection is closed. `404` if unknown. |
| `POST /api/enroll-tokens` `{"group_id"}` | `201 {"token","expires_at","group_id","group_name","install_command"}` (`install_command` is `curl -fsSL <server>/install.sh \| sudo sh -s -- --token <token>`; `install_command_windows` is `& ([scriptblock]::Create((irm <server>/install.ps1))) -Token <token>`). `group_id` is a group id, or `null` or left out for **no group**. `404` if the group is unknown. The body must be a JSON object (`{}` is fine). |

`PATCH` body fields, both optional, at least one required (`400` otherwise):
- `"name"`: the display name, 1-255 characters, no control characters. The `hostname` the agent reported does not change.
- `"group_id"`: a group id moves the host there, `null` takes it out of its group (then only admins see it), and leaving the field out keeps it where it is. An unknown group is `404`, and a value that is neither an id nor `null` is `400`.

The request is checked completely before anything changes: a good `name` with an unknown `group_id` changes nothing.

The enroll token is shown **once**, in this reply. A host that enrolls with it joins the token's group, or has no group if the token was made without one (then only admins see it until an admin moves it). `group_id` and `group_name` in the reply are `null` in that case. Like every enroll token it is valid for 24 hours and can enroll many hosts. `install_command` is the command to run on the host. Until the installer script exists (M6) it is `headnode-agent enroll -server <this server> -token <token> && headnode-agent run`. The server address is taken from the request's `Host` header, with `https` when the request came in over HTTPS (see the cookie rules above).

Tokens made with `headnode token create` on the server's command line belong to no group, so those hosts start hidden from everyone but admins until an admin moves them.

**Client authentication:**
- The browser uses the `hn_session` cookie. Requests that change data (POST/PATCH/PUT/DELETE) **and** WebSockets must carry an `Origin` header equal to the server's origin.
- `hnctl` uses the header `Authorization: Bearer <token>`. It gets the token from `POST /api/login` with `{"client":"cli"}`: the reply then carries `"token"` (64 hex characters, shown once) and **no cookie is set**. The token is the same kind of session as a cookie (7 days, stored only as a hash), and `POST /api/logout` with it ends it.
- Bearer-token requests skip the `Origin` check, because that check protects credentials a browser adds by itself (a cookie goes along with every request to the site, including ones another website triggers), and a bearer token is only sent by code that was given it. For the same reason `POST /api/login` with `"client":"cli"` needs no `Origin`; any other login still does.
- A request that carries an `Authorization` header is judged on it alone. An unknown token, an empty one, or any other scheme (`Basic …`, lowercase `bearer …`) is `401`, even if a valid cookie is sent along.
- The browser WebSocket `/ui/sessions/{id}` accepts a bearer token too, in the `Authorization` header of the handshake. This is what `hnctl forward` uses.

#### Login, logout, me (M2, mandatory TOTP in D-71)

Every user must authenticate with a password **and** a 6-digit RFC 6238 TOTP code (HMAC-SHA1, 30-second period, ±1 step window). Every `/api/login` reply carries `Cache-Control: no-store`.

1. **Step 1 (password only)**: `POST /api/login` with `{"username":"admin","password":"…"}` (plus `"client":"cli"` for `hnctl`). Password and `disabled` status are checked first so wrong credentials never reveal whether TOTP is set up.
   - If the user has **not** enrolled an authenticator yet (`totp_enabled = 0`): the server generates and stores a 160-bit Base32 secret (reusing any pending secret until confirmed) and replies `200 {"totp_setup":true,"secret":"…","otpauth_uri":"otpauth://totp/headnode:<user>?secret=…&issuer=headnode"}` with **no cookie and no token**.
   - If the user **has** enrolled (`totp_enabled = 1`): the server replies `200 {"totp_required":true}` with **no cookie and no token**.
   - Step 1 does not penalize the login rate limiter, nor does it clear prior failed attempts.
2. **Step 2 (password + 6-digit code)**: `POST /api/login` with `{"username":"admin","password":"…","code":"123456"}` (plus `"client":"cli"` for `hnctl`). Spaces and dashes in `code` are ignored.
   - If the code is invalid, or its 30-second time step was already used (`totp_last_step >= step`), the server records a failed login attempt against the rate limiter, audits `login_failed` (never logging the code or secret), and replies `401 {"error":"invalid one-time code"}`.
   - For first-time setup, a valid code atomically sets `totp_enabled = 1` and `totp_last_step = step`, audits `totp_enabled`, and finishes login.
   - On success: `200 {"id":1,"username":"admin","is_admin":true,"display_name":"","totp_enabled":true}` (plus `"token":"…"` when `"client":"cli"`) and, for browser logins, a cookie:

```
Set-Cookie: hn_session=<64 hex characters>; Path=/; Max-Age=604800; HttpOnly; SameSite=Lax
```

`Secure` is added when the request came in over HTTPS, either directly or through a proxy on the same machine that sends `X-Forwarded-Proto: https`. On plain HTTP (development) it is left out, because the browser would otherwise drop the cookie.

| Status | When |
|---|---|
| 200 | Step 1 challenge (`totp_setup` or `totp_required`, no session issued) or Step 2 logged in. |
| 400 | Body is not valid JSON. |
| 401 | Wrong username or password (one message for both), or invalid/replayed one-time code. |
| 403 | The `Origin` header is missing or belongs to another site (browser logins). |
| 429 | Too many failed password or OTP attempts from this address. The `Retry-After` header says how many seconds to wait. |

`POST /api/logout` → `204`. Deletes the session on the server and clears the cookie.

`GET /api/me` → `{"id":1,"username":"admin","is_admin":true,"display_name":"","totp_enabled":true,"can_upload":true,"server_version":"0.1.0","server_started_at":"2026-11-20T08:00:00Z"}`. `can_upload` is true for an admin and for anyone who is an operator in at least one group; the page shows the Transfers link only to them. `server_version` and `server_started_at` feed the line under "headnode" at the top of the sidebar (`0.1.0 · up 3h 12m`): the server sends the moment it started and the browser counts the uptime, so nothing needs to be asked again.

`me` also has `"display_name":"…"` (empty when none, in which case the page shows the username) and `"totp_enabled":true`, and the login reply too.

#### The Profile page (M11, D-69)

Every user, for their own account only: none of these takes a user id, they act on whoever is logged in, so one user cannot reach another's.

| Request | Reply |
|---|---|
| `PATCH /api/me` `{"display_name"}` | `200 {"display_name":"…"}`. The name is trimmed; up to 64 characters, no control characters; `""` clears it. `400` otherwise, or if the field is missing. The username never changes. Audited as `display_name_set`. |
| `POST /api/me/password` `{"current","new"}` | `204`. Needs the current password. `400` if the new one is not 8-72 bytes or is the same; **`403`** if the current one is wrong (not `401`: the page takes that to mean "logged out"); `429` (with `Retry-After`) after too many wrong guesses, counted per user like a login's, so a stolen session cannot be used to guess the password. Afterwards every **other** login of the user, `hnctl` tokens included, is over; the one that made the request stays. Audited as `password_change` with `other_sessions_ended=N`. |
| `POST /api/me/totp/reset` `{"password","code"}` | `204` (D-71). Requires the current password **and** a valid, non-replayed 6-digit TOTP code (`403` if either is wrong, `429` after repeated wrong guesses). Clears the authenticator secret, ends **all** of the caller's logins and open WebSocket sessions, clears the browser cookie, and audits `totp_reset`. The user sets up a new authenticator on their next login. |
| `GET /api/me/sessions` | `[{"id":7,"client":"browser","ip":"203.0.113.5","created_at":"…","last_used_at":"…","expires_at":"…","current":true}]`, the user's own logins that have not expired, newest first. `client` is `browser` or `cli` (hnctl). `id` is only a handle for the next route, not the token. `last_used_at` is written at most once a minute. |
| `DELETE /api/me/sessions/{id}` | `204`. Signs out one of the user's own other logins. `404` for an unknown id **or somebody else's**; `400` for the session in use (that is logout). Audited as `session_revoke`. |
| `POST /api/me/sessions/revoke-others` | `200 {"ended":2}`. "Sign out everywhere else": every login of the user but this one. Audited as `sessions_revoke_others`. |

There is no profile picture upload: every user has the same placeholder, `/sadaharu.jpg`, a file of the web page like the logo.

Rules for every other `/api/*` request:
- No valid session → `401 {"error":"login required"}`. This also applies to paths that do not exist.
- `POST`, `PATCH`, `PUT` and `DELETE` need an `Origin` header whose host equals the request's `Host` header; otherwise `403 {"error":"bad origin"}`. A missing `Origin` counts as wrong. Login is checked first, so a request with no login always gets `401`.
- A session lasts 7 days from login. It is not extended by use.

**Login rate limit:** each client address gets 3 wrong passwords for free. Every further one in a row adds a wait: 1 s, 2 s, 4 s, … up to 15 minutes. A successful login clears the count, and an address with no failures for an hour starts fresh. While the wait is running even the correct password is refused with `429`. An attempt counts as a failure from the moment it is let through, before the password is checked, and a successful login takes it back (D-61): attempts sent all at once get the same 4 tries as attempts typed one by one. At most 4 password checks run at the same time; a login that has waited 10 seconds for its turn gets `503`. Behind Caddy the client address is the last entry of `X-Forwarded-For`, and that header is believed only when the request comes from this machine.

### For the agent

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/agent/enroll` | `{token, hostname, os, arch}` → `{agent_id, agent_secret}` |
| `GET` (WS) | `/agent/connect` | Control connection (§3) |
| `GET` (WS) | `/agent/sessions/{id}` | The agent's side of a session (§4) |
| `GET` | `/agent/files/{id}` | Download a file for `fetch`. Served only to an agent that has a pending transfer of exactly that file (`404` for anyone else, `401` without credentials). Supports `Range`. |
| `GET` | `/download/headnode-agent-{os}-{arch}` | The agent program for one platform. **No login**: see below. |
| `GET` | `/install.sh`, `/install.ps1` | The installer script for Linux / for Windows, with this server's address filled in. **No login.** |

Every agent endpoint except `enroll` and the installer downloads must carry `Authorization: Bearer <agent_id>.<agent_secret>`.

#### `GET /install.sh` (M6)

A POSIX shell script, `text/x-shellscript`, that a new host pipes into `sh`. It is what the dashboard's **Add host** command runs:

```sh
curl -fsSL https://headnode.example.com/install.sh | sudo sh -s -- --token <TOKEN>
```

**The screen (D-54).** After the service, the script prepares the machine's screen, unless `--no-vnc` is given: if a Wayland desktop is running for the agent's user it makes sure `wayvnc` is installed (with `apt-get`, when missing), if only X11 is running `x11vnc`, and if there is no desktop it says so and does nothing (a server needs no screen). It starts nothing: the screen is off until **Start VNC** in the dashboard (`vnc_set`), when the agent starts the program as the agent's own user on `127.0.0.1:5900` with no login of its own, and **Stop VNC** ends it. A VNC server already on port 5900 is left alone, with a hint if it is open to the network (Raspberry Pi OS's own does that: `sudo raspi-config nonint do_vnc 1` turns it off).

The server fills in its own address (`__SERVER__` in the script) from the request: the scheme comes from `X-Forwarded-Proto` behind Caddy and the host from the `Host` header. Because the client chooses the `Host` header, the address is checked against a strict pattern (a scheme, a host name or IP address, an optional port) and the request is refused with `400` if it does not match, so nothing can end the quotes the address sits in. The reply has `Cache-Control: no-store`. No login is needed, and the script holds no secret: the token is given on the command line.

What the script does, as root, on Linux with systemd (`amd64` or `arm64`): downloads `/download/headnode-agent-linux-<arch>` to `/usr/local/bin/headnode-agent` (through a temporary file and an atomic rename, so a running agent is never replaced by half a file); if `/etc/headnode/agent.json` does not exist, enrolls with `--token` and saves it there (folder `0700`, file `0600`); then runs `headnode-agent service install -user <name>`, which writes a systemd unit, enables it and restarts it. Run again **without** `--token` on a host that is enrolled, it only updates the program and restarts the service.

**Who the agent runs as (D-48).** Installing needs root, but the agent does not run as root unless asked: it runs as the account given with `--user NAME`, and without it as the user who typed `sudo` (`$SUDO_USER`); an update keeps the account chosen at install time (the unit's `User=` line; a unit with no such line, from before the choice existed, gets the default like a new install), and a script run from a root login with no `--user` runs the agent as root (the script says so). A terminal opened from the dashboard is that account's shell, and the file manager sees what that account may see. The credentials folder and file are owned by that account and private (`0700` / `0600`); the unit has `User=<name>` (`User=root` when root was chosen) and `WorkingDirectory=~` (the account's home folder). The user name is checked (`[a-z_][a-z0-9_-]{0,31}`) before it goes in the unit file, and the account must exist. All of it runs inside one function called on the last line, so a download that is cut short does nothing.

**Run as an app account (M13, D-73, D-74).** The script does not ask for these accounts and does not write the sudoers rule: that is `sudo headnode add app1`, run on the host whenever it is wanted. What the script does is **keep** what that command put there: `headnode-agent service install`, which it runs last, keeps the `-run-as` list of the unit that is already installed, and writes the sudoers rule again when the account the agent runs as (`--user`) or the program's place changed, because the rule names both (and fails clearly if the agent would now run as root, which has no other account to switch from). `sudo headnode add NAME…` lets an **administrator** open a terminal, the file manager, a download and a file send as one of those accounts. It needs root, and refuses a name unless it is a plain account name (`[a-z_][a-z0-9_-]{0,31}`) that exists and is not root (uid 0), not the account the agent runs as (the one the unit names, not the one root is running as), and not in the `sudo`, `wheel` or `admin` group; an account in the `docker` group is allowed with a warning, because Docker's group is root by another road. It then writes `/etc/sudoers.d/headnode-agent` (`root:root`, `0440`) with exactly two lines, through a temporary file that `visudo -cf` has accepted first:
```
Defaults!/usr/local/bin/headnode-agent !requiretty
<agent user> ALL=(app1,app2) NOPASSWD: /usr/local/bin/headnode-agent helper *
```
puts `-run-as app1,app2` on the unit's `ExecStart` (the unit is written again from what was read, then `daemon-reload`), and restarts the agent, because the agent tries every account once at start: terminals and transfers running at that moment end, and the host is back in a few seconds. The rule is written **before** the unit, and a rule that `visudo` refuses stops everything with the host as it was; every name is checked before anything is written, so one bad name changes nothing. `sudo headnode remove NAME…` takes accounts away (the last one removes the sudoers file too), and `headnode user` lists the unit's list (which of them work is in the agent's log, because that needs `sudo` to be tried). Adding what is already there changes nothing and restarts nothing. `headnode-agent service uninstall` removes the file as well. Without `sudo` or `visudo` the command stops with a clear message. It prints `<agent user> can act as: app1, app2`, and warns when the program or its folder is not root's, because then the agent keeps run-as off. `headnode` is the link to the agent that the script makes (D-67).

#### `GET /install.ps1` (M7)

The same for Windows hosts (D-47): a PowerShell script, served with this server's address filled in, checked and cached exactly like `install.sh`. The dashboard's **Add host** shows it as the Windows command (`install_command_windows` in the enroll token reply):

```powershell
& ([scriptblock]::Create((irm https://headnode.example.com/install.ps1))) -Token <TOKEN>
```

Run in PowerShell opened as administrator, on 64-bit Windows. It downloads `/download/headnode-agent-windows-amd64.exe` to `C:\Program Files\headnode\headnode-agent.exe` (through a temporary file; a running service is stopped for the moment of the replacement, because Windows cannot overwrite a running program); if `C:\ProgramData\headnode\agent.json` does not exist, restricts that folder to `SYSTEM` and `Administrators` and enrolls with `-Token`; then runs `headnode-agent service install`, which registers the Windows service `headnode-agent` (automatic start, restart after a failure) and starts it. Run again without `-Token`, it only updates and restarts. The script is one script block that PowerShell reads completely before running, so a download cut short is a syntax error and does nothing. It reports errors with `throw`, never `exit`, because it runs inside the person's own window.

After the service, it sets up the screen (D-50), unless `-NoVnc` is given: if nothing listens on port 5900 and no `tvnserver` service exists, it downloads TightVNC's MSI from tightvnc.com, requires a valid Authenticode signature from GlavSoft, and installs it silently as a service that accepts loopback connections only (no firewall rule, Ctrl+Alt+Del allowed), with VNC authentication on and a random first password (D-64; `-VncPassword` is ignored now). Each time the agent starts TightVNC it writes a new password to `HKLM\SOFTWARE\TightVNC\Server` (`Password`, `UseVncAuthentication` = 1) and makes that key readable by the system and administrators only. **The tray icon (D-57).** At the end, unless `-NoTray` is given, the script runs `headnode-agent service allow -sid <SID of the person running it>` (the permissions of the `headnode-agent` service get one extra rule for that user: query, start, and send the icon's control codes, SDDL `CCLCRPLOCRRC`; `service install` first resets them, and `tvnserver`'s to the Windows default, D-58). The icon talks to the agent's service with user-defined service control codes, local to the host and not part of the protocol with the server: `128` turn off (the agent sets itself to start by hand and stops), `129` start VNC, `130` stop VNC (the agent switches `tvnserver` as LocalSystem), `131` close all tunnels (M14, D-78: the agent closes its tunnel listeners and says `tunnel_stop` to the server, §3). Turning on is an ordinary service start; a started agent sets itself to start at boot, adds the per-user login entry `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` value `headnode-tray` = `"<program>" tray`, and starts `headnode-agent tray` hidden. The agent writes its connection state to the registry, `HKLM\SOFTWARE\headnode`, value `Status` (`connected <unix time>` or `disconnected <unix time>`, refreshed with every heartbeat; D-63, it was a file under `%ProgramData%` before) for the icon to read: local to the host, not part of the protocol with the server. In the same key, value `Tunnels` (a multi-line value, M14, D-78), the agent lists the tunnels that **start** at this host, one line each (`127.0.0.1:15432 → db-01:5432`), rewritten whenever a listener opens or closes, and removed when there is none; the icon shows up to five of them above its Close all tunnels item. The tunnels that end at this host are not listed (an ordinary `tunnel` session of one looks like a person's `hnctl forward`), but Close all tunnels ends those too.

If a TightVNC of version 4 or later is installed, which the browser viewer cannot log in to (D-53), it is left alone with a warning, unless `-ReplaceVnc` is given: then it is uninstalled (`msiexec /x`, by its product code from the uninstall registry key) first. It then checks that port 5900 listens on this machine only, and finally **switches the service off**: stopped, and start type manual (D-50). The screen is shared only after someone presses Start VNC in the dashboard (`vnc_set`, D-51). Run again, the script leaves an installed TightVNC as it is. A failure here is a warning and never undoes the agent.

#### `GET /download/headnode-agent-{os}-{arch}` (M6)

The agent program, as `application/octet-stream`, for a platform the server has: `headnode-agent-linux-amd64`, `headnode-agent-linux-arm64` and `headnode-agent-windows-amd64.exe` (the `.exe` is part of the name; D-12, D-47). It needs no login, because a host that is about to enroll has nothing to log in with, and the install command has to fetch it first. That is safe because the program holds no secret: a host belongs to this server only through its enroll token. `Range` is supported, and `Cache-Control: no-cache` makes sure a rebuilt program reaches the next install.

| Status | When |
|---|---|
| 200 / 206 | The program (or the part asked for). |
| 404 | The name is not one of the offered platforms (the list is fixed in the server, so a name can never reach another file), or the server has no agents folder, or that build is not in it (`scripts/build-agents` makes them). |

The server reads them from the folder given with `headnode -agents DIR` (default `dist/`). `scripts/build-agents.ps1` (Windows) and `scripts/build-agents.sh` build every platform into it, and write the version of what they built to `VERSION` in the same folder.

**`GET /download/VERSION`** (M10, D-67): that file, as `text/plain`, with no login (like the programs, it holds nothing secret): a version such as `0.11.0`. It is the one other name this endpoint serves. `404` if the server has no agents folder or no `VERSION` in it. The agent's `update` command reads it to see whether a newer program is on offer, and the Hosts page's "update available" comes from the same file (`update_available` in the host object, §1).

**The agent's own commands for this (D-67).** `headnode-agent version` prints the agent's version and nothing else. `headnode-agent update [-force]` replaces the installed program with the one on the server named in `agent.json` (see D-67 for the steps): on Linux it needs root, and `install.sh` makes `/usr/local/bin/headnode` a link to the agent, so `sudo headnode update` works; on Windows it needs an administrator and is started by the tray icon's **Update headnode…**.

#### `GET /pub/{token}` and `GET /pub/{token}/{name}` (M19, D-107)

Serves one published upload (`data/files/<sha256>`) without login or cookies, so fresh hosts can fetch binaries or bootstrap files with `curl`, `Invoke-WebRequest`, or `ansible.builtin.get_url` before `headnode-agent` is installed. `{name}` is optional/cosmetic so URLs end with the filename for `curl -O` and readable scripts.

- Repeated failed lookups per client IP are rate-limited (`429` with `Retry-After`) to slow token guessing.
- Unknown, revoked, and expired tokens all answer `404 {"error":"file not found"}` without distinguishing the reason.
- On a valid active token: atomically increments `downloads`, sets `Content-Type: application/octet-stream`, `Content-Disposition: attachment; filename="<name>"`, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-store`, and serves the blob with `http.ServeContent` (`Content-Length` and `Range` supported).

| Status | When |
|---|---|
| 200 / 206 | The published file (or requested byte range). |
| 404 | Unknown, revoked, or expired token (or missing `filesDir`). |
| 429 | Too many invalid token attempts from this IP address. |

#### `POST /agent/enroll`

The enroll token in the body is the only credential. The token is **not** consumed: it stays valid until it expires, so one token can enroll many hosts.

```json
→ {"token":"945e…","hostname":"web-01","os":"linux","arch":"amd64"}
← 200 {"agent_id":"a_1f3c9e0b7d2a4c58","agent_secret":"<64 hex characters>"}
```

| Status | When |
|---|---|
| 200 | Enrolled. The secret is sent only in this response. |
| 400 | Body is not valid JSON, `token` or `hostname` is missing, or a field is too long (`hostname` ≤ 255, `os`/`arch` ≤ 32). |
| 401 | The token is unknown or expired. The two cases are deliberately not told apart. |

The response carries `Cache-Control: no-store` because it contains the secret.

The agent saves the reply, together with the server URL, to `agent.json` (permission `0600`):

```json
{"server":"http://127.0.0.1:8080","agent_id":"a_1f3c…","agent_secret":"…"}
```

### Client-side WebSocket

| Path | Used by |
|---|---|
| `/ui/sessions/{id}` | Browser (shell, files, docker) and `hnctl` (tunnel) |

## 2. JSON message format (control connection)

Each message is one WebSocket **text frame** with an envelope:

```json
{"type": "heartbeat", "data": { ... }}
```

In Go, the envelope is decoded first into a struct with `Data json.RawMessage`, and then `data` is decoded according to `type`. No library or reflection tricks needed.

## 3. Control connection `/agent/connect`

The agent connects with `Authorization: Bearer <agent_id>.<agent_secret>`. Wrong or missing credentials get a plain HTTP `401` and no WebSocket is created.

After the upgrade, `hello` must be the first message and must arrive within 10 seconds. Otherwise the server closes the connection (1008, or just closes it if nothing arrives at all).

Only one control connection per agent is kept. If the same agent connects again, the newest connection wins and the older one is closed (D-17).

### Agent → Server

**`hello`**: the first message, required, sent once.
```json
{"type":"hello","data":{
  "protocol": 1,
  "agent_version": "0.1.0",
  "hostname": "web-01",
  "os": "linux", "arch": "amd64",
  "platform": "Debian GNU/Linux 12 (bookworm)",
  "kernel": "6.1.0-18-amd64",
  "cpu_model": "Intel(R) Core(TM) i5-12400", "cpu_cores": 12,
  "mem_total": 16523436032,
  "lan_ips": ["192.168.10.2"],
  "user": "hn-agent", "run_as": ["app1", "app2"], "run_as_docker": [],
  "services": true
}}
```
`services` (M16, D-82, agent 0.15.0) is `true` when the host booted with systemd (`/run/systemd/system` is a directory, the test `sd_booted()` makes), so the Services tab can work there. It is absent from an older agent's hello, from a Windows agent's and from a Linux host without systemd, which all read as `false`.

`service_control` (M17, D-93, agent 0.16.0) is the services a non-root agent may change through sudo: the names root put on the unit with `sudo headnode allow-service` **that passed the agent's own probe** (`sudo -n -l <systemctl> restart NAME.service`), never the raw list. It is absent from an agent that is root (it changes every service by itself), from one older than 0.16.0 and from a Windows agent. The server keeps the names that are one service's name (the rule of §4 `services`), once each, at most 50, and only for a host that said `services`; it passes them on as `services_control` in the host list and never as part of `info`.
`user`, `run_as` and `run_as_docker` (M13, D-73, agent 0.13.0, Linux only) are about running as an app account. `user` is the account the agent runs as. `run_as` is the accounts it can act as **right now**: not the `-run-as` list of its unit, but the ones of that list that passed every check at start (they exist; none is uid 0, the agent's own account or in the `sudo`, `wheel` or `admin` group) **and** a probe, `sudo -n -u NAME -- <agent program> helper ping`, which proves the sudoers rule works. The whole list is empty unless the agent program and the folder it is in belong to root and cannot be written to by group or others (the log says why when it is not). `run_as_docker` is the part of `run_as` that is in the `docker` group. All three are absent from an older agent's hello, and from a Windows agent's. The server cleans the lists (plain account names only, never `root`, each once, at most 32), keeps the `run_as` of the **open** connection in memory, and accepts a `run_as` in a session only if it is in that list (§4). This is additive, so `protocol` stays `1`.

If `protocol` does not match, the server closes the connection with reason `"protocol mismatch"`.
The agent does not send its WAN IP. The server reads it from the connection address on every connect and stores it (`wan_addr` in the host object, §1). The `X-Forwarded-For` header is trusted only when the request comes from Caddy on localhost, and then its **last** entry is used (the one Caddy added, not anything the client wrote).

A **Windows** agent (D-47) sends the same two messages with `"os": "windows"`. Its `platform` is the product name from the registry (`"Windows 11 Pro 23H2"`, with the usual "Windows 10" name of Windows 11 corrected from the build number), `kernel` is the system version (`"10.0.22631"`), and `cpu_model` is the processor name. In the heartbeat, `mem_used` is total minus *available* memory (like `MemAvailable` on Linux), the disk numbers are the system drive (usually `C:`), and `uptime_sec` is the time since boot. Nothing else in the protocol changes: the server and the dashboard treat it like any host, except that the page hides **Shell** and **Files** for `"os": "windows"` hosts, which have neither yet.

**`heartbeat`**: every 20 seconds.
```json
{"type":"heartbeat","data":{
  "cpu_percent": 2.4,
  "mem_used": 7516192768, "mem_total": 16523436032,
  "disk_used": 41000000000, "disk_total": 250000000000,
  "uptime_sec": 67240,
  "vnc": true, "vnc_control": true, "vnc_password": "Zx9Qw2Lm",
  "docker": "ok",
  "listeners": [{"proto":"tcp","addr":"127.0.0.1","port":5432,"name":"postgres"},
                {"proto":"tcp","addr":"0.0.0.0","port":22,"name":"sshd"}],
  "units": {"caddy": "active", "postgresql": "failed"}
}}
```
`vnc` is `true` when something accepts connections on `127.0.0.1:5900` on the host (the agent checks once a minute, D-50). The dashboard shows the VNC button and the Screen tab only for hosts where it is `true`. `vnc_control` is `true` when the agent can start and stop the host's VNC server (on Windows a TightVNC service is installed, D-51; on Linux a desktop session is running and `wayvnc` (Wayland) or `x11vnc` (X11) is installed, D-54): the dashboard then offers **Start VNC** and **Stop VNC**. An agent older than 0.8.0 sends neither, which reads as `false`. After a `vnc_set` the agent sends a heartbeat at once, outside the 20-second rhythm, so the new `vnc` value shows up in a few seconds. `vnc_password` (D-64) is the password of the VNC server the agent started: a new random one each time it starts it (TightVNC on Windows, x11vnc on Linux; wayvnc takes none, so it is absent there). It is sent only while `vnc` is `true`. The server keeps it in memory only, removes it from every heartbeat it hands out (the host list and the host page), and gives it only in the reply to a screen tunnel, below.

`docker` (M12, D-70) says whether the host has a Docker Engine the agent may use: `"none"` (no socket, or nothing answers on it, or the agent is not on Linux), `"no_access"` (the socket is there but the agent's user may not open it: it is not in the `docker` group) or `"ok"` (`GET /_ping` answered within one second). The agent checks on every heartbeat, so the dashboard learns within 20 seconds that Docker was installed, stopped, or that the user was added to the group (the agent must be restarted for a new group to count). An agent older than 0.12.0 does not send it, which reads as `"none"`. It is passed through unchanged in the `heartbeat` of the host objects (§1), and the Hosts page shows the Docker tab for `"ok"` and `"no_access"`.

`listeners` (M14, D-77) are the ports the host listens on, as the host itself knows them: **every TCP port in the listening state and every bound UDP port, on every address**, sorted by port (then protocol, then address), at most **200** (the lowest ports are kept). Each entry has `proto` (`"tcp"` or `"udp"`), `addr` (the address it is bound to: `127.0.0.1`, `0.0.0.0`, `::`, `192.168.1.5`…), `port`, and optionally `name` and `tunnel`. What can reach a port follows from its address; the agent only reports the address, and the server works out the rest. `name` is the program that owns the port, and is **left out when the agent may not look**: on Linux it comes from `/proc/<pid>/comm` of the process holding the socket, found through `/proc/<pid>/fd`, which an agent that is not root cannot read for another account's process (D-48), so such a port is listed without a name (this includes Docker's userland proxy, `docker-proxy`, which runs as root); on Windows it comes from the process list and the name is the program's file (`sshd.exe`). `tunnel: true` marks a port that is one of the agent's own `listen` sessions (§4), so a tunnel is not mistaken for a service. Linux reads `/proc/net/tcp`, `tcp6`, `udp` and `udp6`; Windows calls `GetExtendedTcpTable` and `GetExtendedUdpTable`. The list is **an empty array** for a host with no listening ports and **`null`** (or absent) for an agent older than 0.14.0, and the server never gives it to a user who may not open a shell on the host: it says which services run there.

`units` (M16, D-82, agent 0.15.0) are the states of the units the server asked this agent to watch with `watch_set` (below): for each, the word `systemctl is-active` prints (`active`, `inactive`, `failed`, `activating`, `deactivating`…; a unit that does not exist says `inactive`). One `systemctl is-active -- a.service b.service …` per heartbeat, limited to 5 seconds. The agent leaves `units` **out** when nothing is watched and when the answer cannot be trusted (`systemctl` did not run, or printed a different number of lines than the units asked): the server must read "absent" as "I do not know", never as "down", so that one failed look does not open an alert. Exit status 3, which `is-active` gives when some unit is not active, is the answer and not a failure.

The server treats the agent as **dead** if no message at all arrives within 60 seconds, and closes the connection. This is the only liveness mechanism. There is no separate ping/pong.

**`fetch_result`**: the outcome of a `fetch` command.
```json
{"type":"fetch_result","data":{"transfer_id":"t_9f…","ok":true,"error":""}}
```

**`file_change`**: what one `mkdir`, `rename` or `delete` in a `files` session did (D-37). Sent after the operation ran, whether it worked or not.
```json
{"type":"file_change","data":{"session_id":"s_3a7c…","op":"rename","path":"/root/a.txt","to":"/root/b.txt","ok":true}}
{"type":"file_change","data":{"session_id":"s_3a7c…","op":"delete","path":"/etc/shadow","recursive":false,"ok":false,"error":"permission denied"}}
```
`op` is `mkdir`, `rename`, `copy`, `chmod`, `write` or `delete`. `path` is the path acted on (for a rename or a copy, the old one). `to` is the new path and appears only for a rename or a copy. `recursive` appears only for a delete, and only when true. `mode` appears only for a chmod: the mode that was asked for, even when it was refused. `size` appears only for a write: how many bytes were sent to be written (the text itself is never reported or audited: a file can hold a password). `error` is short text and appears only when `ok` is false. The report says **what** happened and never **who** did it: the server finds the user from `session_id`, which it created for that user.

Not reported: reads (`list`, `stat`, `home`, `props`), and any change a read-only session refused (nothing was attempted). The server drops, with a warning in its log, a report whose session id is unknown, is not a `files` session, or was opened on a different agent. It keeps the owner of an ended `files` session for 5 minutes, because this message travels on the control connection and the session's traffic on another, so the last report can arrive just after the session ended. A report that cannot be sent is lost (the agent logs a warning); it never breaks the session. The server records each one as the audit action `file_mkdir`, `file_rename`, `file_copy`, `file_chmod`, `file_write` or `file_delete`, with `path=<path>` (a rename or a copy: `path=<old> -> <new>`, a recursive delete: `path=<path> recursive=true`, a chmod: `path=<path> mode=<mode>`, a write: `path=<path> size=<bytes>`) and, on failure, ` FAILED: <error>`.

**`docker_change`** (M12, D-70): what one change in a `docker` session did, sent after it ran, **whether Docker accepted it or refused it**. Exactly the role `file_change` has for the file manager.
```json
{"type":"docker_change","data":{"session_id":"s_3a7c…","op":"remove","command":"docker rm web","ok":true}}
{"type":"docker_change","data":{"session_id":"s_3a7c…","op":"remove","command":"docker rm web","ok":false,"error":"You cannot remove a running container 3f2a…. Stop the container before attempting removal or force remove"}}
```
`op` is `start`, `stop`, `restart`, `remove`, `remove_image`, `prune` or `stack`. `command` is the CLI form of what was done or tried (the same text the answer to the browser carries). `error` is Docker's own message (or the last lines of `docker compose`'s stderr, at most 200 characters here) and appears only when `ok` is false. The report says **what** happened and never **who** did it: the server finds the user from `session_id`, which it created for that user, and drops a report whose session id is unknown, is not a `docker` session, or was opened on another agent (it keeps the owner of an ended `docker` session for 5 minutes, like `files`). Not reported: reads (`containers`, `inspect`, `logs`, `images`, `volumes`, `networks`, `stacks`), and a request the agent refused **before** calling Docker (a bad name, an unknown stack): nothing was attempted. The server records each one as the audit action `docker_<op>` with `command=<command>` and, on failure, ` FAILED: <error>`.

**`service_change`** (M16, D-82): what one change in a `services` session did, sent after it ran, **whether systemd accepted it or refused it**. The same role `docker_change` has for the Docker tab.
```json
{"type":"service_change","data":{"session_id":"s_3a7c…","op":"restart","unit":"caddy","command":"systemctl restart caddy.service","ok":true}}
{"type":"service_change","data":{"session_id":"s_3a7c…","op":"stop","unit":"caddy","command":"systemctl stop caddy.service","ok":false,"error":"Failed to stop caddy.service: Unit caddy.service not loaded."}}
```
`op` is `start`, `stop` or `restart`; `unit` is the name without `.service`; `command` is the CLI form (the same text the answer to the browser carries); `error` is systemctl's own message (the last 4 KB of its error output) and appears only when `ok` is false. It says **what** happened and never **who** did it: the server finds the user from `session_id`. Not reported: reads (`list`, `status`, `logs`), and a request the agent refused **before** calling systemctl (a bad unit name, an agent that is not root, the agent's own unit): nothing was attempted. The server's side (the audit action `service_<op>`) is in §4 `services`.

**`tunnel_stop`** (M14, D-78): the person at the host asked for every tunnel on it to be closed (the tray's "Close all tunnels" on Windows, `sudo headnode tunnels stop` on Linux). It has no data: it is about the host that sends it.
```json
{"type":"tunnel_stop","data":null}
```
The server sets every **enabled** tunnel that has this host at either end to `stopped_at_host`, takes it down, and writes one audit line `tunnel_stop_host` with `tunnels=N` (no user: the person at the host is not a user of the dashboard). Only **Enable** (§1) brings such a tunnel back, so the person who closed it at the host is not overridden by the next look the server takes at its tunnels. A host that is offline cannot send it; the server does not ask for it.

What the agent does when the person asks (D-78, D-86): it records the stop and wakes its control connection, so `tunnel_stop` goes out **before** the next heartbeat, and then closes every listener of its own and every connection of theirs, the waiting ones and those that carry bytes. If the control connection is down at that moment, the stop stays **pending** and is the first thing sent on the next connection, so the server cannot bring the tunnels back in between; while it is pending, a new `listen` is refused (§4). The pending stop is kept in memory only: an agent that is restarted before it could say it forgets it, and the server then brings the tunnels back, as it does after a restart of the machine.

How the person asks, on a Linux host (local to the host, not part of the protocol with the server): `sudo headnode tunnels stop` runs `systemctl kill --kill-who=main --signal=SIGUSR1 headnode-agent`, and the agent treats `SIGUSR1` as the request. `headnode tunnels` (no root needed) lists the tunnels that start there, from the file `/run/headnode-agent/tunnels` (one line each, like the registry value on Windows), which the unit's `RuntimeDirectory=headnode-agent` makes for the account the agent runs as and systemd removes when the service stops. A host whose unit was installed before M14 has no such folder until `service install` runs again (`headnode update` swaps the program and does not rewrite the unit); `headnode tunnels` then says that no list is available, and `stop` works all the same.

### Server → Agent

**`open`**: asks the agent to open a session.
```json
{"type":"open","data":{"session_id":"s_3a7c…","kind":"shell","params":{"cols":120,"rows":32}}}
```
The agent then dials `wss://…/agent/sessions/s_3a7c…`. If the agent fails to start the session (for example, the path doesn't exist), it still dials and then immediately closes the WebSocket with the error as the reason. That way the browser gets a clear message.

**`fetch`**: asks the agent to download a file from the server.
```json
{"type":"fetch","data":{"transfer_id":"t_9f…","file_id":"f_12…","dest_path":"/root/cplane-manager","mode":"0755",
                        "sha256":"9f86d081…","size":15728640}}
```
The agent writes to `dest_path + ".part"` first, checks the sha256, then renames. That way a half-written file never appears at the target path.

In detail, the agent: (1) requires `dest_path` to be absolute and `mode` to be at most `0777` (no setuid, setgid or sticky bits); (2) downloads `GET /agent/files/{file_id}` with its own credentials; (3) writes the bytes to a temporary `.part` file in the same folder, named `<name>.<random>.part` and created `0600`, hashing them as they arrive (the random part means two transfers to the same path, or an attempt that was killed half way, never share a file); (4) compares the byte count with `size` and the hash with `sha256`; (5) flushes the file to disk, sets its `mode`, and renames it over `dest_path`. An existing file at `dest_path` is replaced, and because the replacement is a rename, a program that is running right now can be replaced too. If anything fails, the `.part` file is removed and `dest_path` is exactly as it was. The folder of `dest_path` must already exist.

**`fetch` with `"run_as": "app1"`** (M13, D-73): the file is saved as that account, so what is written belongs to it. Only the agent holds its credentials, so it still downloads `GET /agent/files/{file_id}` itself (step 2), checks the answer is `200`, and then runs `sudo -n -u NAME -- <agent program> helper put -dest PATH -mode MODE -sha256 HEX -size N [-extract]`, giving the downloaded bytes on its standard input. The helper never sees the agent's credentials or `agent.json`. It runs steps 1 and 3 to 5 itself, with the same code as an ordinary fetch (the `.part` file in the destination's folder, the byte count, the hash, the flush, the mode and the rename, or the unpacking with `extract`), and checks its arguments again. It exits with status 0 only when the file is in place. Otherwise it prints one short line on its error output, which becomes the `fetch_result` error (`"the file did not arrive intact (checksum mismatch)"`, `"permission denied"`), except that a download that broke off is reported as `"download: …"`. The agent refuses an account that is not in its own list, and an agent older than 0.13.0 ignores the field, which is why the server sends `run_as` only to a host whose `hello` listed the account.

**`fetch` with `"extract": true`** (a whole folder, D-43): the file is a zip archive and `dest_path` is an existing **folder**. Steps 2 to 4 are the same, with the temporary file inside `dest_path`; then, instead of renaming it, the agent unpacks the archive and removes it. The archive comes from outside the agent, so it is treated as hostile: every entry path is checked **before anything is written**, and one that is absolute, contains `..` or a backslash makes the whole archive refused (`"the archive is not safe to unpack…"`); links and special files are refused the same way; at most 100,000 entries and 16 GB, and the size is enforced while writing, not only trusted from the headers; modes are kept but only the nine rwx bits (nothing arrives setuid). Everything is unpacked into a staging folder inside `dest_path` first, and the top-level items are moved in only if **none of them exists yet** (`"\"project\" already exists in the destination folder"`): a refused or failed unpack leaves `dest_path` exactly as it was. Files that are in `dest_path` already and are not in the archive are never touched. An agent older than 0.6.0 does not know `extract`: it fails the transfer (it cannot rename a file over a folder).

Then it answers with `fetch_result`, whose `error` is short plain text (`"permission denied"`, `"the file did not arrive intact (checksum mismatch)"`, …). A transfer to a host that is offline is not queued: it fails at once with `"host offline"` (D-03).

**`vnc_set`**: start or stop the host's VNC server (D-51).
```json
{"type":"vnc_set","data":{"enabled":false}}
```
`enabled: false` stops the VNC service **and** sets it to start only by hand, so it does not come back at the next boot and use the resources again. `enabled: true` sets it to start at boot and starts it now. There is no reply: success or failure shows in the next heartbeat's `vnc`, and a failure is logged on the host. An agent without a controllable VNC server (`vnc_control` false) ignores the message with a warning in its log; an agent older than 0.8.0 logs "unknown message".

**`watch_set`** (M16, D-82): the units this host's owner wants watched.
```json
{"type":"watch_set","data":{"units":["caddy","postgresql","actions.runner.acme-web.runner-1"]}}
```
Unit names without `.service`. The list **replaces** the old one; an empty list stops watching. The agent drops a name that is not the name of a service (the pattern of §4 `services`), a repeat, and everything past **50**, because it trusts nobody, then sends a heartbeat at once so that the new `units` arrive in seconds. The list is kept in the agent's memory only, so the server sends it again after every connection (a restarted agent knows nothing). An agent older than 0.15.0 logs "unknown message".

## 4. Sessions

`POST /api/hosts/{id}/sessions` with `{"kind": "...", "params": {...}}` → `201 {"id":"s_…"}`. `"shell"` (M3), `"files"` (M4), `"tunnel"` (M5), `"docker"` (M12) and `"services"` (M16) exist so far. `"listen"` and `"rconn"` (M14) are kinds the agent serves but that no client asks for: the server opens them itself. A `files` reply also has `"readonly"`, see below. A `tunnel` reply whose target port is `5900` also has `"vnc_password"` when the host reported one (D-64): the dashboard's viewer logs in with it by itself. The reply is `Cache-Control: no-store`, and the password is never written to the audit log.

| Status | When |
|---|---|
| 201 | The session was created and the agent was told to open it (`open` on its control connection). |
| 400 | Unsupported `kind`, or a body that is not valid JSON. Also, for a `run_as`: the kind does not take one, the host is not Linux, or the host does not offer that account (§4 `shell`). |
| 403 | The user can see the host but their role does not allow this kind of session: a `viewer` gets no shell, no tunnel and no Docker session (`shell`, `tunnel` and `docker` need `operator`). Every role in a group may open a `files` session, so for `files` this only happens to someone with no role at all. Also: a `run_as` from anyone who is not a global administrator, an operator included (M13). |
| 404 | The host does not exist, or the user may not see it (same answer for both). |
| 409 | The host is offline: `{"error":"host offline"}`. |

Opening a session is audited (`session_open`), and so is its end (`session_close`, with the duration). Both are used for every kind of session, and the detail starts with `kind=<kind>`; the Audit page reads that to say "Terminal", "Files" or "Tunnel" opened or closed.

**Connecting the two sides.** After `POST`, two WebSockets must arrive:
- the browser's: `GET /ui/sessions/{id}`. It needs the login cookie **and** an `Origin` header equal to the server's. The id only works for the user who created the session (anyone else gets `404`, admins included), and only once.
- the agent's: `GET /agent/sessions/{id}`, with the agent's `Authorization: Bearer` header. Only the agent the session was opened on may attach (`404` for another agent), and only once.

The server pairs them and copies every message from one to the other without reading it: text stays text, binary stays binary. It sends a ping on both sides every 30 seconds, so a peer that vanished without saying goodbye (a sleeping laptop) is noticed and the session ends.

If the other side has not arrived 30 seconds after the session was created, the session is cancelled: whoever is waiting is closed with code `4000`. When one side closes, the other side is closed with the same code and reason. That is how "the shell exited" or "cannot start a shell: …" from the agent reaches the browser.

### `shell`
- params: `{"cols": 120, "rows": 32}`, and optionally `"run_as": "app1"` (M13, D-73).
- The agent runs the first available of `$SHELL`, `/bin/bash`, `/bin/sh` inside a PTY. On Windows: `powershell.exe` (later).
- **`run_as`** makes the shell the login shell of another account instead of the agent's own. The **server** accepts it only when all of these hold, and refuses with the status in §4's table otherwise: the user is a **global administrator** (`403` for everyone else, operators too: the action `run_as` is in no role); the host is Linux (`400`); the host is online (`409`); and the name is in the `run_as` list of the `hello` of the **connection that is open now** (`400`), never the stored copy. That last rule is also what keeps an agent older than 0.13.0 safe: it would ignore the field and open the shell as its own account, but it never lists accounts, so it is never asked. The session's permission, for as long as it lives, is `run_as` and not the user's role, so a user who stops being an administrator has the session ended at once, while an ordinary shell of the same user, which their role still allows, goes on. Both `session_open` and `session_close` carry ` run_as=app1` in the audit log.
- The **agent** asks again: it opens the session only if the name is in its own list (the `-run-as` of its unit, after its own checks), and starts `sudo -n -u NAME -- <agent program> helper shell` in the PTY (arguments always separate, never a shell). `helper shell` is this same program as the account: it sets `HOME`, `USER`, `LOGNAME`, `SHELL`, `PATH` and `TERM`, plus `XDG_RUNTIME_DIR` when `/run/user/UID` exists and `LANG` when sudo kept it, goes to the account's home (to `/` when it does not exist) and then **replaces itself** with the account's login shell (`argv[0]` starts with `-`). An account whose shell is `nologin` or `false` gets `/bin/bash` and one line in the terminal saying so. The helper refuses to run as root, and never reads `agent.json`.
- Closing the terminal hangs up the PTY (the kernel's SIGHUP), which `sudo` passes on. The agent cannot signal a process of another account, so the `SIGKILL` fallback reaches `sudo` only; restarting the agent's unit still ends everything, because the helper processes stay in its cgroup.
- **Binary frames**, both ways = raw terminal bytes.
- **Text frames**, browser → agent = control: `{"type":"resize","cols":140,"rows":40}`.

### `files`
- The browser asks with `{"kind":"files","params":{}}` and gets `201 {"id":"s_…","readonly":true|false}`. Any `params` it sends are ignored.
- The **server** decides what the session may do and tells the agent in `open`: `{"readonly":true}` when the user has the `files_read` permission but not `files_write` (a viewer). In a read-only session the agent refuses `mkdir`, `rename`, `copy`, `chmod`, `write` and `delete` with `"this session is read-only"`. This is how a role is enforced even though the relay never reads the requests (D-27, D-31). A user without `files_read` gets `403`.
- Text-frame request/response. `id` matches each response to its request. Binary frames are ignored.
- The relay never reads these requests, so the **agent** reports every `mkdir`, `rename`, `copy`, `chmod`, `write` and `delete` it ran to the server as a `file_change` message on the control connection (§3, D-37), and the server audits it under the session's user.
- **`run_as`** (M13, D-73): `{"kind":"files","params":{"run_as":"app1"}}` makes the file manager act as another account, under exactly the rules of the terminal's `run_as` (§4 `shell`): global administrators only, a Linux host that is online, and an account in the host's current `hello`. The reply is `{"id":"s_…","readonly":false}`: an administrator can always write, and the session's permission for as long as it lives is `run_as` (a user who stops being an administrator has it ended at once). The agent is told `{"readonly":false,"run_as":"app1"}`.
  - The agent starts `sudo -n -u NAME -- <agent program> helper files` (with `-readonly` when the session is read-only) and passes the session to it. The helper reads **one JSON line per request** on its input and writes **one JSON line per answer** on its output, using exactly the same code (`doFileOp`) as a session with no helper, so the account's own permissions decide what can be listed, read and written, and what is created belongs to it. It ends when its input closes. Before it starts, the helper sets `HOME` from the account, so the `home` operation answers with the account's own home folder.
  - The helper's output is **untrusted** (the account may belong to an app that was broken into). The agent never passes a line on as it is: it decodes the answer into a `FileResponse` and encodes it again (so nothing but the known fields gets through), refuses a line over 8 MB, requires the `id` to be the one it sent, and cuts an error message to 300 bytes. A request that is not valid, an operation the session does not know, and any change in a read-only session are answered by the agent itself and **never reach the helper**. The agent writes the request to the helper with its own encoding, so a line break inside the browser's frame cannot become a second request. If the helper's answer is not an answer, or it ends, the session is closed with that as the reason.
  - **`file_change` is made by the agent**, from the request it received and whether the helper's answer says `ok`, never by the helper (which has no way to talk to the server): the path, the operation and the size always come from the request. The server adds ` run_as=app1` to the audit line (`file_mkdir … run_as=app1`), taking the account from the session record, not from the report, and keeps it with the owner of an ended session like the user.

```json
→ {"id":1,"op":"list","path":"/root"}
← {"id":1,"ok":true,"entries":[{"name":"a.txt","is_dir":false,"is_link":false,"size":120,"mode":"-rw-r--r--","mod_time":"2026-11-19T10:00:00Z"}]}

→ {"id":2,"op":"mkdir","path":"/root/new"}
→ {"id":3,"op":"rename","from":"/root/a.txt","to":"/root/b.txt"}
→ {"id":4,"op":"delete","path":"/root/new","recursive":true}
→ {"id":5,"op":"stat","path":"/root/b.txt"}
← {"id":5,"ok":false,"error":"no such file or directory"}

→ {"id":6,"op":"copy","from":"/root/app","to":"/tmp/app (1)"}
→ {"id":7,"op":"chmod","path":"/root/run.sh","mode":"0755"}
→ {"id":9,"op":"read","path":"/root/app.conf"}
← {"id":9,"ok":true,"text":"port = 8080\n","version":"1763600000000000000-12"}
→ {"id":10,"op":"write","path":"/root/app.conf","content":"port = 9090\n","version":"1763600000000000000-12"}
← {"id":10,"ok":true,"version":"1763600100000000000-12"}
→ {"id":8,"op":"props","path":"/root/app"}
← {"id":8,"ok":true,"props":{"name":"app","is_dir":true,"is_link":false,"mode":"drwxr-xr-x","perm":"0755",
     "owner":"root","group":"root","mod_time":"2026-11-19T10:00:00Z","size":8123456,"files":120,"dirs":9}}
```
Paths are always absolute. The agent rejects relative paths (`"path must be absolute"`).

Details of each operation:
- `list`: entries are sorted by name. A directory with more than 2000 entries is cut off and the response has `"truncated":true`. For a symbolic link, `is_link` is true and `is_dir` says whether the link **points at** a directory, so `/bin` opens like one. A broken link is a plain entry.
- `stat`: `{"id":5,"ok":true,"entry":{…}}`. It describes a link itself, not its target.
- `home`: `{"id":6,"op":"home"}` → `{"id":6,"ok":true,"path":"/root"}`, the folder the file manager starts in.
- `mkdir` makes **one** level: a missing parent is an error. It fails if the path exists, with `"a folder with that name already exists"` or `"a file with that name already exists"`, whichever is in the way.
- `rename` fails with `"destination already exists"` instead of replacing a file.
- `delete`: a directory that is not empty needs `"recursive":true`. Deleting the root directory is always refused. A path that is not there is an error.
- `copy` copies a file, or a folder with everything in it, to a path that does **not** exist: like `rename`, it fails with `"destination already exists"` instead of replacing anything (the browser picks a free name such as `report (1).pdf` first). Modes are kept. Symbolic links inside a folder are copied as links, never followed. A folder cannot be copied into itself (`"cannot copy a folder into itself"`), devices, sockets and pipes are refused, and a folder with more than 100,000 entries is refused before anything is written, so copying `/` by mistake does nothing. If a copy fails half way, what it created is removed.
- `chmod` sets the permission bits of **one** file or folder, not what is inside it. `mode` is octal, three or four digits (`755`, `0755`), and at most `0777`: setuid, setgid and sticky bits are refused with `"mode must be at most 0777"`, like in a file send. An empty `mode` is refused too.
- `read` is a read (a read-only session may use it, to *view*): it returns `text` and a `version`, for the editor. Only a regular file of at most 512 KB (`MaxEditBytes`) that is valid UTF-8 and holds no NUL byte: anything else is refused (`"this is not a text file (it has binary data in it)"`, `"the file is too big to edit here (the limit is 512 KB): download it instead"`, `"is a directory"`). `version` changes whenever the file is written (it is made from the modification time and the size).
- `write` replaces the text of an existing file and needs the `version` that `read` returned. If the file is not at that version any more, it is refused with `"the file changed on the host since it was opened: close this window and open it again"` and nothing is written, so a change made on the host in the meantime is never lost. A missing `version` is refused, a path that does not exist is an error (it never creates a file), and `content` is at most 512 KB. The bytes are written into the file itself, not into a new file renamed over it, so the owner, the mode and links stay as they are; the price is that a crash in the middle leaves a half-written file. The answer has the new `version`, so a second save can follow.
- `props` is a read, so a read-only session may use it: `{"id":8,"ok":true,"props":{…}}` with `name`, `is_dir`, `is_link` (and `link_target`), `mode` (like `-rw-r--r--`), `perm` (octal, like `0644`), `owner` and `group` (names, or numbers when a name cannot be found; left out on a host where there is no owner), `mod_time`, and `size`. For a link it describes the link itself. For a folder, `size` is the total of the files inside, with `files` and `dirs` counted at any depth, links not followed, and folders it cannot read skipped. It stops after 100,000 entries and then has `"truncated":true`: the numbers are what was counted, so the real ones are higher.
- Errors are the operating system's own short wording ("no such file or directory", "permission denied"), or one of the messages above. An unknown `op` is `"unknown operation"`, and a frame that is not valid JSON gets `{"ok":false,"error":"invalid request"}`. A failed request never ends the session.

### `download`
- params: `{"path": "/var/log/syslog"}`
- Used only internally by `GET /api/hosts/{id}/download`: the **server** plays the browser's part and no browser ever attaches (its id is never sent to one). The agent's first text frame is `{"name":"syslog","size":12345}`. Binary frames with the file contents follow, in chunks of 64 KB, until the agent closes the connection normally (1000).
- **A folder** is sent as a **zip archive**, built while it is sent (never on the host's disk, and the agent holds one 64 KB chunk of it). The header is `{"name":"project.zip","size":-1}`: a size of `-1` means it is not known until the end, so the server sends the browser no `Content-Length` and the response is chunked. Everything is inside one folder named like the original (so unpacking never spills files), links and special files are not followed or stored, and anything that cannot be read (no permission) is left out and named in a `SKIPPED.txt` at the top of the archive. A folder with more than 100,000 entries fails. A failure after the first byte is a close with an error code, never a normal one, so the browser sees a failed download and not a short archive that looks complete.
- If the file cannot be read there is no header frame: the agent closes with code `1011` and the reason in its own words (`"no such file or directory"`, `"permission denied"`, `"is a directory"`, `"not a regular file"`, `"path must be absolute"`). Only regular files are sent, so reading `/dev/zero` cannot run forever.

**The HTTP side:** `GET /api/hosts/{id}/download?path=/var/log/syslog`. It needs the `files_read` permission, which every role in a group has, so a viewer may download.

**`run_as`** (M13, D-73): `&run_as=app1` reads the file, or zips the folder, as another account, with the rules of the terminal's `run_as` (§4 `shell`): global administrators only (`403` for anyone else, a viewer or operator included), a Linux host (`400`), online (`409`), and an account in the host's current `hello` (`400`). The server puts it in the `download` session's params, `{"path":"…","run_as":"app1"}`, and the session lives on `run_as` as its permission, so the download is cut off if the user stops being an administrator. The audit line `file_download` ends with ` run_as=app1`. `POST /api/hosts/{id}/pull` takes `"run_as"` in its body in the same way (the file manager uses both for the account it is showing), and its `file_upload` line ends the same way.
- The agent runs `sudo -n -u NAME -- <agent program> helper download PATH` (the path is absolute, so it can never be read as an option). The helper's output starts with **one JSON line**: `{"name":"syslog","size":12345}` (`size` is `-1` for a folder), or `{"error":"permission denied"}` when it cannot read the path; the bytes follow until the end of its output. It uses the same code as a download in the agent's own account, with the output where the WebSocket was. The agent passes the header and the bytes on as the frames above, and treats the helper as untrusted: the first line is bounded (64 KB) and checked (a name that is a single plain name, a size of at least `-1`), more bytes than the header's size ends the session, and the helper must exit with status 0, otherwise the session ends with code `1011` and a reason instead of a normal close, so a cut-off file never looks complete. When the size is known, fewer bytes than it said is an error too. A reason the helper gives is cut to 300 bytes and has no control characters.

| Status | When |
|---|---|
| 200 | The file is on its way. `Content-Length` is the file's size, `Content-Disposition: attachment; filename=…` makes the browser save it, `Content-Type` is always `application/octet-stream` with `nosniff`, so a file is never rendered as a page. The name is cleaned first: no folders, quotes or control characters. |
| 400 | No `path`, a `path` over 4096 bytes or with a NUL byte, or the agent refused it (`is a directory`, `not a regular file`, `path must be absolute`). The message is the agent's reason. |
| 403 | The user may not read files on this host, or the agent said `permission denied`. |
| 404 | The host does not exist or the user may not see it, or the agent said `no such file or directory`. |
| 409 | The host is offline. |
| 502 | The host closed the connection without a reason, or sent something unexpected. |
| 504 | The host did not answer within 30 seconds. |

The file is streamed: the server holds one chunk at a time and nothing is saved to disk, so memory use does not grow with the file. If the agent fails **after** the response has started, the server cuts the connection, so the browser reports a failed download instead of keeping a short file that looks complete. A browser that stops reading for a minute is dropped. The start of a transfer is audited as `file_download` with the path and size.

### `tunnel`
- The client asks with `{"kind":"tunnel","params":{"target":"127.0.0.1:22"}}` and gets `201 {"id":"s_…"}`. It needs the same role as a shell (`operator`): a tunnel reaches whatever the host can reach on its own loopback, which is as much as a shell does. A viewer gets `403`, and the host must be online (`409`).
- **The target must be on the host itself** (D-35): `localhost`, or a loopback address (`127.0.0.0/8`, `::1`), with a port from 1 to 65535. Anything else (another machine on the host's network, any other name, `0.0.0.0`, a link-local or metadata address) is `400` with the reason. The server checks it, and the agent checks it again before it dials.
- **A browser may tunnel to port 5900 only** (D-49). A request made with a **cookie** login (the dashboard) whose target port is not `5900` is `403` with `"the browser may only open a tunnel to a VNC server (port 5900): use hnctl forward for other ports"`; the host part is still limited to loopback as above. A request made with a **bearer token** (`hnctl`, D-36) may use any port. The dashboard's **Screen** page opens `{"kind":"tunnel","params":{"target":"127.0.0.1:5900"}}`, attaches its WebSocket to the session, and gives that WebSocket to noVNC, which speaks the VNC protocol (RFB) over it: the bytes are the same as for `hnctl forward 5900:…`.
- The agent connects to the target with a 10-second timeout and copies raw bytes both ways in binary frames, until either side closes. If it cannot connect it closes with code `1011` and the reason in the operating system's words (`"connect: connection refused"`), which `hnctl` prints.
- One TCP connection on the laptop = one `tunnel` session, so an `ssh` and an `scp` at the same time are two sessions.
- What flows is whatever the program on the laptop speaks. For `ssh` it is the SSH protocol, encrypted end to end between `ssh` and `sshd`: the tunnel, the server and the agent only move bytes. The audit log records `session_open` with `kind=tunnel target=127.0.0.1:22` and `session_close` with the duration.

`hnctl forward 2222:web-01:127.0.0.1:22` opens a listening port on the laptop (on `127.0.0.1` by default) and, for each connection, does exactly this: `POST /api/hosts/{id}/sessions` with its bearer token, then connects `/ui/sessions/{id}` and copies bytes between the local connection and the WebSocket.

### `listen` and `rconn` (M14, D-77)
A tunnel between two hosts (`web-01:8080 → db-01:5432`) is made of three kinds of session. The destination end is the ordinary `tunnel` session above, unchanged. The source end is these two. **Neither is ever asked for through `POST /api/hosts/{id}/sessions`:** the server opens them itself with `open`, like `download`, and plays the client side of their WebSockets, so no browser attaches. They need agent **0.14.0**; an older one answers `"unsupported session kind"`, so the server uses them only with an agent whose `hello` says 0.14.0 or later.

**`listen`**: params `{"port": 15432, "to": "db-01:5432"}`. `to` is optional and **only text for the person at this host** (D-86): where the tunnel goes, as the tray icon and `headnode tunnels` show it (`127.0.0.1:15432 → db-01:5432`). The agent never connects to it and never decides anything from it; the server fills it in from the tunnel.
- The agent listens on **`127.0.0.1:port` only** (D-35: a tunnel must not make a host listen to its whole network), port 1 to 65535. If it cannot, it closes the session with code `1011` and the operating system's own words as the reason (`"bind: address already in use"`, `"bind: permission denied"` below 1024 for an agent that is not root, D-48). A port out of range, or a host that already has **20** listen sessions, is closed the same way.
- The session **lives as long as the listener**: the agent keeps listening until the server closes the session, and the port is free again when it does. The server sends nothing on it; the agent reads only to notice the close.
- For every connection it accepts, the agent sends one text frame `{"type":"incoming","conn":N}`, with `N` counting from 1 for this listener. It then holds the connection for **at most 30 seconds**, waiting for its `rconn` session; when nobody comes, the connection is closed and `N` is gone.
- At most **64** connections of one listener are waiting or carrying bytes at once. One more is accepted and closed straight away, with no `incoming`: the program that connected sees a closed connection, like a full server.
- The agent's log has one line when a listener opens or closes.
- **After the person at the host closed the tunnels** (`tunnel_stop`, §3) and until the server has been told, the agent refuses a new `listen` with code `1011` and `"the tunnels of this host were stopped here"`: a listener opened in that moment would undo what the person just did.

**`rconn`**: params `{"listener": "s_…", "conn": N}`, where `listener` is the id of the `listen` session and `conn` the number of its `incoming` message.
- The agent hands that accepted connection to this session and copies raw bytes both ways in binary frames until either side closes, **exactly like `tunnel`**. One connection is one `rconn` session.
- A `conn` that is unknown, was taken already, or expired closes the session with code `1011` and `"that connection is unknown or already gone"`. A connection can be taken once. A listener that was closed takes its waiting connections with it; one that already carries bytes belongs to its `rconn` session, which the server ends.
- The agent's log has one line when a connection opens and one when it closes, with the port and the address it came from. The server's audit log has none (D-79): the log of the host is where a single connection can be found.

The server joins the two ends of a connection: for each `incoming` on the source's `listen` session it opens `rconn` on the source and `tunnel` on the destination (`127.0.0.1:dst_port`) and copies between them with the relay, which never reads the bytes (D-27).

### `docker` (M12, D-70)
- The browser asks with `{"kind":"docker","params":{}}` and gets `201 {"id":"s_…"}`. It needs the **same role as a shell** (`operator`, or admin): the Docker socket is root on the host, and even a read-only variant would leak every container's environment. A viewer gets `403`; the host must be online (`409`). Any `params` it sends are ignored. The audit log has `session_open` / `session_close` with `kind=docker`, and the Audit page says "Docker".
- **`run_as`** (M13, D-75): `{"kind":"docker","params":{"run_as":"app1"}}` runs the whole session as another account, with the rules of the terminal's `run_as` (§4 `shell`): global administrators only (`403` otherwise, an operator included), a Linux host (`400`), online (`409`), and an account in the host's current `hello` (`400`). The session lives on `run_as` as its permission, so it ends if the user stops being an administrator; the agent is told `{"run_as":"app1"}` and an agent older than 0.13.2 ignores it, which is why the server refuses it (`400`, "this agent is older than 0.13.2 … update it") for such an agent **even though it lists accounts** (it does from 0.13.0, for the terminal and the file manager): opened as its own account without a word, the session would show another account's compose files as missing. The version is the one in the `hello` of the open connection. A stack whose compose file exists but cannot be opened by the account the session runs as has it in `unreadable_files` (agent 0.13.3), not in `missing_files`, and the page says so. The reason it exists: `docker compose` reads the stack's compose file, and the files of an app account are not readable by the agent's account, which then says the file is missing; as the account that owns them it is not. The account itself must be allowed to use Docker (its own `docker` group membership, or its own rootless Docker): Docker's refusal is shown as it is. The audit lines `docker_<op>` end with ` run_as=app1`, taken from the session record.
  - The agent starts `sudo -n -u NAME -- <agent program> helper docker` and passes the session to it, one JSON line per request in and one per answer out, with the same code as a session in the agent's own account, so everything the tab does, the Engine API on the socket and `docker compose` included, is done as that account (`HOME` is set from it first). Unlike `files`, requests run at the same time, so answers come back in any order and the agent matches them by `id`. A line from the helper is an answer to a request the agent is waiting for, or the session ends: the agent decodes and encodes every answer again, bounds each line (8 MB), checks the request itself before passing it on (a bad name, an unknown operation, a bad `tail` are answered by the agent and never reach the helper, and a frame with line breaks cannot become two requests), and refuses an `id` that is still in use.
  - **`docker_change` is made by the agent**, from the request it remembered for that `id` and the answer, never by the helper. The helper marks the answers it refused before asking Docker (an unknown stack, a compose file that is gone), and those are not reported, as in a session with no helper. A change still running when the browser leaves is finished and reported when it ends (the helper is given up to 11 minutes), so closing the tab in the middle of a `compose down` loses neither the change nor its audit line.
- Text-frame request/response, exactly like `files`: `id` matches each answer to its request, binary frames are ignored, a frame that is not valid JSON gets `{"ok":false,"error":"invalid request"}`, an unknown `op` is `"unknown operation"`, and a failed request never ends the session. Requests are answered in the order they finish, not the order they were sent (a `stack` can take minutes while a `containers` should not wait for it), so the `id` matters; at most 8 run at once.
- **Every answer, success or refusal, carries `"command"`**: the CLI form of what was done or tried, for the page to show. The relay never reads the session, so the agent reports each **change** as a `docker_change` on the control connection (§3) and the server audits it under the session's user.
- The agent calls the **Docker Engine API** on the unix socket `/var/run/docker.sock` with plain `net/http` (no Docker SDK). It asks `GET /version` (unversioned) and uses the engine's `ApiVersion`, but no higher than `maxAPIVersion` (a constant in `agent/docker_api.go`: the newest version this code was written against), and never below the engine's `MinAPIVersion`. Every later call uses `/v<version>/…`. The version is chosen once, when the session opens.
- **Docker's refusals are passed on unchanged.** The Engine API answers a refusal with an HTTP error status and `{"message":"…"}`; the agent answers `{"ok":false,"error":"<that message>","command":"…"}`. Nothing is retried and nothing is ever forced: `remove` and `remove_image` send `force=false`, and there is no `force` field. A failing `docker compose` call answers with its exit status and the last lines of its output (at most 4 KB).
- On a host that is not Linux, or where the socket cannot be used, every request is answered `{"ok":false,"error":"…"}` with the reason (`"Docker is not supported on this system"`, `"Docker is not installed or not running on this host"`, `"this agent may not use Docker: add its user to the docker group …"`).

```json
→ {"id":1,"op":"containers"}
← {"id":1,"ok":true,"command":"docker ps -a","containers":[
     {"id":"3f2a…","name":"web","image":"ghcr.io/x/app:9c1e2d4","image_id":"sha256:…","state":"running",
      "status":"Up 3 hours","created":"2026-11-22T08:00:00Z","ports":["0.0.0.0:8080->80/tcp"],
      "project":"shop","service":"web","revision":"9c1e2d4…","network_mode":"shop_default"}]}
→ {"id":2,"op":"inspect","container":"web"}
← {"id":2,"ok":true,"command":"docker inspect web","inspect":{…}}
→ {"id":3,"op":"logs","container":"web","tail":200}
← {"id":3,"ok":true,"command":"docker logs --tail 200 web","logs":"…","truncated":false}
→ {"id":4,"op":"start|stop|restart|remove","container":"web"}
← {"id":4,"ok":false,"command":"docker rm web",
   "error":"You cannot remove a running container 3f2a…. Stop the container before attempting removal or force remove"}
→ {"id":5,"op":"images"}
← {"id":5,"ok":true,"command":"docker images","images":[{"id":"sha256:…","tags":["ghcr.io/x/app:9c1e2d4"],
     "size":84123456,"created":"…","used_by":["web"],"dangling":false}]}
→ {"id":6,"op":"remove_image","image":"sha256:<64 hex>"}
← {"id":6,"ok":true,"command":"docker rmi sha256:…","removed":["Untagged: …","Deleted: sha256:…"]}
→ {"id":7,"op":"volumes"}
← {"id":7,"ok":true,"command":"docker volume ls","volumes":[{"name":"shop_db","driver":"local",
     "mountpoint":"/var/lib/docker/volumes/shop_db/_data","anonymous":false,"used_by":["db"],"project":"shop"}]}
→ {"id":8,"op":"networks"}
← {"id":8,"ok":true,"command":"docker network ls","networks":[{"id":"…","name":"shop_default","driver":"bridge",
     "scope":"local","internal":false,"subnet":"172.18.0.0/16","project":"shop",
     "containers":[{"name":"web","address":"172.18.0.3","state":"running"}]}]}
→ {"id":9,"op":"prune","what":"containers|images|build_cache","all":false}
← {"id":9,"ok":true,"command":"docker container prune -f","removed":["3f2a…"],"space_reclaimed":1048576}
→ {"id":10,"op":"stacks"}
← {"id":10,"ok":true,"command":"docker compose ls","stacks":[{"project":"shop","working_dir":"/srv/shop",
     "config_files":["/srv/shop/compose.yml"],"missing_files":[],"services":["db","web"],"containers":["shop-db-1","shop-web-1"],
     "running":2,"total":2,"command":"docker compose -p shop --project-directory /srv/shop -f /srv/shop/compose.yml"}]}
→ {"id":11,"op":"stack","project":"shop","action":"down|up|restart|recycle","volumes":false}
← {"id":11,"ok":true,"command":"docker compose -p shop --project-directory /srv/shop -f /srv/shop/compose.yml down","output":"…"}
```

What each operation does, and what it checks (the agent checks everything the browser sends, because it should trust nobody):
- **Names and ids.** A container is a name or id matching `^[a-zA-Z0-9][a-zA-Z0-9_.-]*$` (at most 200 characters); an image is `sha256:` plus 64 hex characters, or the 64 hex characters alone; `tail` is 1 to 2000 (default 200); `what` is one of the three words; `action` one of the four. Anything else is answered `"ok":false` with the reason and **nothing is sent to Docker** (and nothing is reported as a change).
- `containers` lists every container (`docker ps -a`), sorted by name. `ports` are like `0.0.0.0:8080->80/tcp` (or `80/tcp` when not published). `project` and `service` come from the Compose labels (`com.docker.compose.project`, `com.docker.compose.service`) and are `""` for a container Compose does not own. `revision` is the image's `org.opencontainers.image.revision` label, which `docker/metadata-action` sets in CI: it answers "which commit runs here" (empty when the image has none). Since agent 0.16.2 `network_mode` is the container's `HostConfig.NetworkMode` from the same list (`host`, `bridge`, a network name, `container:<id>`; no extra call to Docker), which the Exposure tab uses to flag host networking; an older agent leaves it out and the page treats it as empty.
- `inspect` is `docker inspect` of one container, with **every environment value replaced by `(hidden)`** (`"DB_PASSWORD=(hidden)"`): the names show what is configured, the values stay on the host.
- `logs` is the last `tail` lines of stdout and stderr together, at most 1 MB (`"truncated":true` when the beginning was cut). The Engine API multiplexes the two streams with an 8-byte header per frame when the container has no TTY; the agent demultiplexes it (a frame may be split across reads), and with a TTY the stream is raw.
- `start`, `stop`, `restart` are `docker start|stop|restart <container>` (Docker's own default stop timeout, 10 s). A container that is already in that state is not an error (the Engine answers `304`).
- `remove` is `docker rm <container>` **without** `-f` and **without** `-v`: a running container is refused by Docker, and the container's anonymous volumes stay (the page says so).
- `images` lists the images, **biggest first** (what a multi-stage build saves is visible there); `used_by` names the containers that use the image; `dangling` is true for an image with no tag. `remove_image` is `docker rmi <id>` without `-f`: Docker refuses an image a container uses, and its message is shown.
- `volumes` says whether a volume is `anonymous` (its name is 64 hex characters) and which containers use it. `networks` lists which containers are on each network and their addresses, so it is visible who can reach whom by name. Since agent 0.16.1 each network also has `internal` (Docker's flag: no route out of the host), `subnet` (the first IPAM subnet, `""` when there is none) and `project` (label `com.docker.compose.project`, `""` when Compose does not own it), and each member has `state` (that container's state, from the same container list, so no extra call to Docker). An older agent leaves these out, and the page treats them as empty.
- `prune`: `containers` is `docker container prune -f` (stopped containers), `images` is `docker image prune -f` (dangling images only) or, with `"all":true`, `docker image prune -a -f` (**every image no container uses**), `build_cache` is `docker builder prune -f`. The answer has what was removed (`removed`) and `space_reclaimed` in bytes, as the Engine reports it.
- `stacks` finds Compose stacks from the labels of the containers that exist (`com.docker.compose.project`, `.project.working_dir`, `.project.config_files`), sorted by project. Compose is not part of the Engine API. `missing_files` lists config files that no longer exist on the host (a deleted compose file is shown, not hidden).
- `stack` runs the `docker compose` CLI, with separate arguments and never through a shell: `docker compose -p <project> --project-directory <dir> -f <file> … down | up -d | restart`. **The browser sends only the project name**, which must match a stack that exists right now; the directory and files come from the labels of its containers, and a missing file is answered with a clear error before anything runs. `recycle` is `down` and then `up -d`, with **no `-v`** unless `"volumes":true` was sent (then `down -v`, which deletes the stack's named volumes: the page says so): named volumes keep their data across a `down` without `-v`. `volumes` is refused with `up` and `restart`.

Anything beyond this is out of scope: no force, no redeploy with another tag, no rollback, no build or pull, no `exec`.

### `services` (M16, D-82, agent 0.15.0)
- **Opening it.** The browser asks with `{"kind":"services","params":{}}` and gets `201 {"id":"s_…"}`. It needs the **same role as a shell** (`operator`, or admin): the list of services and the logs say what runs on the host and what it prints, and a restart is a change, so there is no read-only variant for a viewer (`403`; `404` for a host the user may not see). Any `params` are ignored, and a `run_as` is `400` ("run_as is only for terminal, file and Docker sessions"): the agent changes services as itself or not at all. `409` when the host is offline; **`400` when it is online and cannot serve the tab**: its `hello` did not say `services` (no systemd, an agent older than 0.15.0, or a Windows agent, whose claim the server does not believe). The session lives on the role of a shell, so it ends if the user loses it. The audit log has `session_open` / `session_close` with `kind=services`.
- **Changes are audited by the server** from the agent's `service_change` (§3), as the session's user: `service_start`, `service_stop` or `service_restart`, with `unit=<name>` and, on failure, ` FAILED: <systemd's message>` (cut at 200 characters, control characters removed). The server drops a report whose session is unknown, is not a `services` session or was opened on another agent, one with an operation that is not a change, and one whose unit is not a service name (it keeps the owner of an ended session for 5 minutes, like `docker`).
- The session is for the **Services** tab: the host's systemd services, read with `systemctl` and `journalctl`, and started, stopped or restarted **only when the agent runs as root**. Text-frame request/response with an `id`, exactly like `docker` above: a frame that is not valid JSON gets `{"ok":false,"error":"invalid request"}`, an unknown `op` is `"unknown operation"`, a failed request never ends the session, answers come back in the order they finish, and at most **4** run at once. Every answer, success or refusal, carries `"command"`: the CLI form of what was done or tried. The agent reports each **change** as a `service_change` on the control connection (§3). No `run_as`, and the agent ignores any `params`.
- **Names.** A unit is named **without** `.service`, with the characters systemd allows in a service name: `^[a-zA-Z0-9][a-zA-Z0-9:_.@\\-]*$`, at most 200. It must not end in `.service` and must not be a template (`name@.service`; an instance such as `getty@tty1` is fine). Starting with a letter or a digit means a name can never look like an option. The agent adds `.service` itself, so only a service is ever touched, never a mount, a socket or a timer. Anything else is answered `"ok":false` with the reason, **nothing is run** and nothing is reported.
- **Commands** are run with separate arguments and never through a shell, with `LC_ALL=C`, no colours and no pager, so that the messages the agent looks for are the ones it gets. Reads are limited to 15 seconds, a change to 60.
- `list` is `systemctl list-units --type=service --all` **and** `systemctl list-unit-files --type=service`, merged by name and sorted: an inactive service is not loaded, so `list-units` alone hides most of a host's services. Each entry has `name`, `description`, `load` (`loaded`, `not-found`, `masked`, or `not-loaded` for a unit file systemd has not loaded), `active` (`active`, `inactive`, `failed`, `activating`…), `sub` (`running`, `exited`, `dead`, `failed`…) and `enabled` (the unit file's state: `enabled`, `disabled`, `static`, `masked`… or `""`). Template units are left out.
- `status` is `systemctl show` of one unit: the same fields as above plus `since` (when it entered its state, as systemd prints it, `""` when it never ran), `main_pid` (0 for none), `memory` (bytes; 0 when systemd does not account for it) and `unit_file` (the path). A unit that does not exist is `"there is no service named …"`.
- `logs` is `journalctl -u <unit>.service -n <tail> --no-pager -o short-iso`: `tail` is 1 to 2000 (default 200), at most 1 MB (`"truncated":true` when the beginning was cut; the newest lines are kept). An agent whose account may not read the system journal (not in `systemd-journal` or `adm`) gets nothing from journalctl but a hint, so the agent answers `"ok":false` with the fix: `sudo usermod -aG systemd-journal <user>`, then restart the agent.
- `start`, `stop` and `restart` are `systemctl <op> <unit>.service` **if the agent's effective user is root**. A **non-root** agent (M17, D-93) does them only for a unit in its `service_control` list (§3 hello), as `sudo -n -- <systemctl> <op> <unit>.service`, with `<systemctl>` the real path the sudoers rule names, and the answer's `command` says `sudo systemctl …`. For any other unit it answers `"ok":false` with `"this agent does not run as root, …"` and the command that allows it (`sudo headnode allow-service <unit>`), and runs nothing. The agent checks all this itself whatever the server believes. It also **refuses the agent's own unit** (`headnode-agent`): a stop would cut the host off from the dashboard, and a restart would kill the call that asked for it half way. systemctl's own refusal, and sudo's, are passed on unchanged and are reported as changes that were tried.

```json
→ {"id":1,"op":"list"}
← {"id":1,"ok":true,"command":"systemctl list-units --type=service --all","services":[
     {"name":"caddy","description":"Caddy web server","load":"loaded","active":"failed","sub":"failed","enabled":"enabled"}]}
→ {"id":2,"op":"status","unit":"caddy"}
← {"id":2,"ok":true,"command":"systemctl status caddy","status":{"name":"caddy","description":"Caddy web server",
     "load":"loaded","active":"active","sub":"running","enabled":"enabled","since":"Tue 2026-12-01 10:00:00 UTC",
     "main_pid":812,"memory":52428800,"unit_file":"/lib/systemd/system/caddy.service"}}
→ {"id":3,"op":"logs","unit":"caddy","tail":200}
← {"id":3,"ok":true,"command":"journalctl -u caddy.service -n 200 --no-pager","logs":"2026-12-01T10:00:00+0000 host caddy[812]: …","truncated":false}
→ {"id":4,"op":"restart","unit":"caddy"}
← {"id":4,"ok":true,"command":"systemctl restart caddy.service"}
```

## 5. WebSocket close codes

| Code | Meaning |
|---|---|
| 1000 | Normal (session finished, EOF) |
| 1008 | Rejected: auth / permission / protocol mismatch |
| 1011 | Error in agent or server; `reason` holds a short message |
| 4000 | The other side of the session did not arrive within 30 seconds |
