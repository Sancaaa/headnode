# Decisions — other dashboards

The design decisions of the tools in `otherDashboard/`: k3s manager, and the drill trainer and infra manager when they are built. They are separate from headnode: headnode's own decisions are in `docs/decisions.md` at the root of the repository and are numbered `D-xx`. These are numbered **`OD-xx`**, so the two never get mixed up.

These tools follow headnode's way of working (its `CLAUDE.md`, `docs/principles.md` and `docs/design.md` are the style guide), and an entry here may point at a headnode decision for the reason behind a rule, as "headnode's D-22". A change to headnode itself is never decided here: the owner takes it to headnode.

Format of an entry: what, why, rejected, consequence. The newest entry is at the top.

**Reserved numbers** for the plans in `plans/`: OD-05 (Docker tab proposal for headnode). OD-02 (k3s show-command mode), OD-03 (drill trainer), OD-04 (infra manager v1), OD-06 (infra manager v2), OD-07 (infra manager, IM0), OD-08 (infra manager, IM1), OD-09 (infra manager, IM2), OD-10 (infra manager, IM3), OD-11 (infra manager, IM4), OD-12 (infra manager, IM5), OD-13 (infra manager, IM6), OD-14 (infra manager, IM7), OD-15 (infra manager, IM8), OD-16 (infra manager, IM9), OD-17 (k3s manager, K2), OD-18 (k3s manager, K3), OD-19 (k3s manager, K4), OD-20 (k3s manager, K5), OD-21 (k3s manager, K6–K7 plan) OD-22 (mandatory TOTP across `infra-node` and `orchestra-node`), OD-23 (how `infra-node` and headnode work together), OD-24 (the names `infra-node` and `orchestra-node`) OD-25 (`factory-node`, a panel for GitHub Actions across repositories), OD-26 (a self-hosted secret manager, later and unchosen), OD-27 (how backups are split between the tools) and OD-28 (`factory-node`'s hosting and first design choices) are written below. So is OD-29 (the shared `pipelines` repository, and `factory-node` as its control plane). So is OD-30 (the same shell details and security headers in every tool), and OD-31 (headnode's login card and user block in every tool). So is OD-32 (one `api()` in every tool), and OD-33 (the server line in `infra-node` and `factory-node`). So is OD-34 (links between the dashboards), and OD-35 (the Special Node logo family). So is OD-36 (the kit: one reference copy of the shared code, with a drift check). So is OD-37 (the kit's first regions: the web parts the tools already share). So is OD-38 (kit stage K2: one dialog, one login and one set of account pages). So is OD-39 (kit stage K3: the Go accounts layer as whole kit files, with a `tool.go` per tool). So is OD-40 (kit stage K4: `orchestra-node`'s back end and account pages onto the kit, its audit log copied into History). So is OD-41 (implementing OD-23's deep-links and Open in headnode in `infra-node`, plus `kit.json` folder paths). So is OD-42 (companion dashboards' Other dashboards links use each node's own logo badge, matching headnode's D-94 and D-95). So is OD-43 (`infra-node` Guided IaC Generator & Guardrails: Terraform Blueprints, Ansible Task Builder, Guardrails Engine, portable `.zip` export, and Admin sidebar cleanup). So is OD-44 (`gopkg.in/yaml.v3` approved as the 3rd dependency in `infra-node` for AST YAML guardrails and deterministic YAML rendering). So is OD-45 (`infra-node` Ansible UX, unified `Global → Group → Host` scoped Vault with one-way encryption, dedicated `#/code` page, SSH `apt-get -s upgrade` preview, and `infra-manager` → `infra-node` backend rename). So is OD-46 (`infra-node` Multi-Proxmox Targets, Resourcely-inspired Blueprint UX & Live HCL Preview, expanded `bpg/proxmox` capabilities, Mini Foundry & Policy Campaigns; GitOps PR workflow deferred to After the MVP). So is OD-47 (`infra-node` 3-abstraction provider-agnostic Provisioning sub-tabs — `Targets / Providers`, `Blueprints`, `Machines + Stacks + Topology` — and isolated Custom Terraform Stacks with static HCL guardrails). So is OD-48 (`orchestra-node` K7 live VPS verified, cleanup-first Stage K8 renaming `k3s-manager`/`cplane-manager` → `orchestra-node`, moving `Show commands` to `Settings`, and restructuring sidebar with collapsible groups before expanding Kubernetes features K9–K11; non-Kubernetes orchestrators explicitly excluded). So is OD-49 (`infra-node` Multi-Provider Expansion Stages 10–12: approved `github.com/hashicorp/hcl/v2` AST HCL guardrails and modular `github.com/aws/aws-sdk-go-v2`, provider-agnostic `provider_targets` with env-injected secrets, Cloudflare DNS via stdlib `net/http` + Terraform, and AWS Custom Stacks + Guided EC2 provisioning; GCP deferred to After the MVP).

---

### OD-49 — `infra-node` Multi-Provider Expansion (`hcl/v2`, `aws-sdk-go-v2`, Cloudflare DNS & AWS Provisioning) · accepted as a plan · 2026-12-10 · asked for by the owner · roadmap `infra-node/docs/roadmap.md` · follows OD-44, OD-46 and OD-47
- **What:**
  - **Approved Dependencies (added to `otherDashboard/infra-node/go.mod`, bringing direct module families to 5):**
    1. **`github.com/hashicorp/hcl/v2`** (`hclsyntax` + `hclwrite`): replaces the hand-rolled lexical scanner + regex checks in `internal/tf/stacks.go` with official HashiCorp AST validation and formatting (`hclwrite.Format`).
    2. **`github.com/aws/aws-sdk-go-v2`** (modular sub-packages only: `config`, `credentials`, `service/sts`, `service/ec2`): handles AWS SigV4 signing, EC2 XML API discovery/lifecycle, pagination, and retries.
  - **Stage 10 — AST HCL Guardrails (`hcl/v2`) & Multi-Provider Target Foundation:**
    - Migrate `CheckTerraformContent` in `internal/tf/stacks.go` to `hclsyntax.ParseConfig` + `hclsyntax.VisitAll`, closing template-interpolation bypasses (such as `"${file(...)}"` inside strings/heredocs), blocking `provisioner` (including `dynamic "provisioner"`), `provider`, `terraform`, `module`, host filesystem functions, `local_*`/`external_*`, and enforcing resource/data type prefix rules matching the stack's bound provider.
    - Add `provider_targets` table (migration #37) for non-Proxmox targets (`kind IN ('cloudflare', 'aws')`, keeping `proxmox_targets` untouched for zero-risk backward compatibility) and add `provider_kind` (`proxmox` | `cloudflare` | `aws`) to `tf_stacks`.
    - Extend `tf.Runner` with non-logged secret `Env` injection (`CLOUDFLARE_API_TOKEN`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_DEFAULT_REGION`) so non-Proxmox credentials never appear in `.tfvars` or `var.*` and cannot be read/output by custom HCL; include all provider secrets in `streamSecrets()`.
    - Expand the existing **Targets / Providers** sub-tab (OD-47) with Proxmox VE, Cloudflare, and AWS target cards/dialogs (zero new sidebar entries).
  - **Stage 11 — Cloudflare DNS Provisioning (Target, Discovery, Custom Stacks & Guided DNS Records):**
    - Keep Cloudflare API calls on **stdlib `net/http`** (`internal/tf/cloudflare.go`: token verification + paginated Zone/Record discovery, `0600` secret file `secrets/cloudflare-<id>.secret`, no `cloudflare-go` dependency).
    - Support Cloudflare Custom Terraform Stacks (pinned `cloudflare/cloudflare`, locked `versions.tf`/`provider.tf`, AST `cloudflare_*` allowlist).
    - Add Guided DNS Records (`dns_records` table, migration #38, isolated `<data>/terraform/cloudflare/<target_id>/` workspace with `for_each = var.dns_records` and 30-deep state backups) for `A`, `AAAA`, `CNAME`, `TXT`, `MX` records, smart IP picker from existing `infra-node` Hosts/Machines, conflict & destructive guardrails, `Plan → Apply → Drift → Adopt → Export .zip`, and deferred UI module `web/static/dns.js`.
  - **Stage 12 — AWS Provisioning (Target, Discovery, Custom Stacks & Guided EC2 Blueprint):**
    - Add AWS Target management (`internal/tf/aws.go`, `secrets/aws-<id>.json` `0600`) using `aws-sdk-go-v2`: `sts:GetCallerIdentity` connection test + `ec2` discovery (VPCs, Subnets, Security Groups, Key Pairs, curated Debian/Ubuntu/AL2023 AMIs).
    - Support AWS Custom Terraform Stacks (pinned `hashicorp/aws`, locked `versions.tf`/`provider.tf`, AST `aws_*` allowlist, starter HCL templates including `output "enroll_hosts"`, shared `TF_PLUGIN_CACHE_DIR`, extended 10-minute init timeout for the large AWS provider binary).
    - Add Guided EC2 Blueprint (`aws_ec2`, migration #39, isolated `<data>/terraform/aws/<target_id>/` workspace with `for_each = var.ec2_instances`, managed `aws_key_pair` for `infra-node`'s `id_ed25519.pub`, optional SG & EIP), cost & security guardrails (`allowed_instance_types`, `max_ebs_gb`, billing warning, `0.0.0.0/0` sensitive-port policy), EC2 Start/Stop/Reboot & EBS Snapshots via `service/ec2`, and automatic post-create enrollment into **Hosts** + Ansible Template Config apply.
  - **Deferred (After the MVP):**
    - GCP provisioning (recommended later with `golang.org/x/oauth2` + stdlib `net/http` JSON) and non-EC2 AWS guided forms (RDS/S3/VPC/EKS stay in AWS Custom Stacks).
- **Why:**
  - Mirrors OD-44's lesson for YAML: regex/lexer HCL scanning cannot reliably inspect `${...}` string/heredoc interpolations or nested HCL expressions, and multi-provider stacks require strict AST-level provider prefix enforcement.
  - AWS EC2 discovery & lifecycle require SigV4 signing and XML response parsing, where modular `aws-sdk-go-v2` avoids hundreds of lines of fragile boilerplate without pulling a monolithic SDK.
  - Cloudflare's REST JSON API needs only 3–4 endpoints with a single Bearer token, so stdlib `net/http` avoids heavy third-party SDK churn while keeping the client simple and auditable (matching `proxmox.go`).
  - Passing cloud secrets via subprocess environment variables keeps custom stack HCL completely blind to credentials.
- **Rejected:**
  - Keeping regex-based `CheckTerraformContent` once Custom Stacks expand to external cloud/DNS credentials.
  - Adding `cloudflare-go` for 3–4 JSON endpoints, or replacing `internal/tf/proxmox.go` / SQLite queries / SSH / scheduler with third-party frameworks.
  - Implementing AWS SigV4 + EC2 XML parsing by hand in stdlib.
  - Building GCP provisioning in the same wave (kept optional under *After the MVP*).
- **Consequence:**
  - `otherDashboard/infra-node/docs/roadmap.md` adds **Stages 10–12** under `OD-49` and records `github.com/hashicorp/hcl/v2` and modular `github.com/aws/aws-sdk-go-v2` in its approved Dependencies section.
  - `go.mod` stays focused on 5 justified module families (`x/crypto`, `modernc.org/sqlite`, `yaml.v3`, `hcl/v2`, modular `aws-sdk-go-v2`) with `CGO_ENABLED=0` preserved.

---

### OD-48 — `orchestra-node` Cleanup-First Roadmap (K8 Tech Debt & `orchestra-node` Rename) Before Kubernetes Expansion (K9–K11) · accepted as a plan · 2026-12-06 · asked for by the owner · roadmap `orchestra-node/docs/roadmap.md` · follows OD-21, OD-24 and OD-40
- **What:**
  - **K7 live VPS verification marked done:** the owner confirmed K1–K6 work end-to-end on a live VPS.
  - **K8 — Cleanup & Tech-Debt First (prerequisite before new features):**
    - Rename remaining `k3s-manager` / `cplane-manager` identifiers (`go.mod`, `cmd/server/` → `cmd/orchestra-node/`, binary `/usr/local/bin/orchestra-node`, systemd unit `orchestra-node.service`, `/var/lib/orchestra-node`, `orchestra-node.db`, `start.sh`, `kit.json`) while keeping legacy upgrade detection for `cplane-manager` / `k3s-manager.db` so existing VPS installs migrate safely. Because `orchestra-node` contains no `"k3s"` substring, it still survives `k3s-killall.sh` / `k3s-uninstall.sh`.
    - Move the **Show commands** toggle out of `#sidebar-foot` into **Settings** (matching `infra-node`), and restructure the sidebar into `headnode`/`infra-node` order (`Overview`, `Nodes`, collapsible **Workloads** & **Resources** dropdown groups, `Other dashboards`, then `Admin` with `Cluster`, `History`, `Users`, `Settings`, preserving viewer/operator access to `History`).
    - Split large UI sections (`Deploy`, `Cluster`) into deferred JS modules (zero build step, strict CSP) and clean up legacy `audit_log` migration leftovers from OD-40.
  - **K9–K11 — Focused Kubernetes Expansion (after K8):**
    - **K9 (Deploy safety & batch workloads):** Manifest Guardrails (`privileged`, `hostNetwork`/`hostPath`, `:latest`, missing limits), real `kubectl diff` preview, and `Job`/`CronJob` management.
    - **K10 (Live observability):** streaming `kubectl logs -f` (POST SSE), optional audited interactive pod shell (`xterm.js`), and read-only Resource Topology (`Ingress → Service → Workload/Pod → PVC`).
    - **K11 (Cluster operations):** Helm releases viewer/safe upgrade, `k3s etcd-snapshot` backup management, and optional multi-context/remote `kubeconfig` switcher.
- **Why:**
  - Paying down naming drift (`k3s-manager` / `cplane-manager` vs `orchestra-node`) and sidebar/frontend bloat before adding K9–K11 prevents tech debt from compounding across Go packages and monolithic `app.js`.
  - Collapsible sidebar groups (`Workloads`, `Resources`) keep navigation tidy even though Kubernetes naturally has more resource types than `infra-node` or `headnode`.
- **Rejected:**
  - Adding non-Kubernetes orchestrators (Docker Swarm, Nomad, Mesos) to `orchestra-node`: single-host Docker/Compose is handled by `headnode`, VM/LXC + Ansible/Terraform by `infra-node`, and CI/CD by `factory-node`. Mixing unrelated orchestrators would dilute `orchestra-node` and complicate its `k3s`/root model.
  - Expanding K9–K11 features on top of legacy `k3s-manager`/`cplane-manager` names and the flat 13-item sidebar.
- **Consequence:**
  - `orchestra-node/docs/roadmap.md` puts **K8** as the immediate next milestone, followed by **K9–K11**.
  - When K8 is implemented, `otherDashboard/kit/kit.json` must update `orchestra-node`'s `"module"` (`k3s-manager` → `orchestra-node`) and `cmd/server/` paths (`cmd/orchestra-node/`) in sync so `kitcheck` stays at `0 to fix`.

---

### OD-47 — `infra-node` 3-Abstraction Provisioning Sub-Tabs & Custom Terraform Stacks (Raw HCL) · accepted as a plan · 2026-12-06 · asked for by the owner · roadmap `infra-node/docs/roadmap.md` · follows OD-43 and OD-46
- **What:**
  - **3-Abstraction Provider-Agnostic UI (`Machines` sub-tabs, zero new sidebar items):**
    - Avoid adding a vendor-specific `Proxmox` sidebar page (or one tab per cloud/DNS provider as `infra-node` scales). Keep a single provisioning entry in the main sidebar (**Machines**, expandable later to **Resources**) organized into in-page sub-tabs around three provider-agnostic abstractions:
      1. **`Targets / Providers`** (moved out of **Settings**): Proxmox Targets, Discovery, Global Defaults, and future non-Proxmox provider credentials.
      2. **`Blueprints`**: unified template catalog for built-in blueprints (`LXC`, `QEMU VM`), Custom Blueprints (Mini Foundry), and future provider blueprints.
      3. **`Machines` (Deployed Resources) + `Stacks` + `Topology`**: guided compute list (with Target/Type filtering, Start/Stop, Snapshots, Drift, and auto-enroll to **Hosts**) alongside **`Stacks`** for raw HCL and the read-only **Topology** view.
  - **Custom Terraform Stacks (Raw HCL escape hatch, parity with Ansible Custom Playbooks):**
    - Add `tf_stacks` table and run each stack in its own isolated directory (`<data>/terraform/stacks/<id>/`) with its own `terraform.tfstate` and 30-deep state backups, completely separated from managed `Machines` workspaces (`terraform/targets/<id>/`).
    - Lock `versions.tf` and `provider.tf` as `infra-node`-generated files bound to the stack's chosen Target (`secrets/proxmox-<target>.tfvars.json` `0600` + `var.ssh_public_key`), paired with a shared local Terraform plugin cache (`<data>/terraform/.plugin-cache`) so `terraform init` + `terraform validate -json` on save stays fast.
    - Add `CheckTerraformContent` static HCL guardrails (lexical scanner in Go, zero new dependencies) rejecting `provisioner` blocks (`local-exec`, `remote-exec`), `local`/`external` providers, host-reading functions (`file(`, `filebase64(`, `fileset(`, `templatefile(`), `terraform { backend ... }`, manual `provider` blocks, and direct references to `var.proxmox_token_secret`.
    - Support generic `Plan → Apply → Drift check → Destroy` via `plan.go`, forbid deleting a stack while state holds active resources (require Destroy or explicit *Unmanage*), provide **Clone to Custom Stack…** from Blueprint/Machine previews, and support an optional `output "enroll_hosts"` contract to enroll stack-created VMs/LXCs into **Hosts** via TOFU SSH.
- **Why:**
  - Keeps the sidebar compact and domain-driven (`Hosts` for SSH/Ansible, `Machines` for Terraform provisioning) even when `infra-node` adds Cloudflare DNS, Hetzner/cloud VPS, or object storage providers later.
  - Gives power users 100% of Terraform and `bpg/proxmox` capabilities (SDN, Firewall, Pool, HA, ACME, PCI/USB passthrough) without breaking the safety, state isolation, or simplicity of Blueprint-managed `Machines`.
  - Moving `Targets` out of **Settings** relieves crowding in **Settings** and puts Proxmox/Terraform administration in one place.
- **Rejected:**
  - Creating a separate top-level `Proxmox` sidebar tab (encourages 1-tab-per-provider sprawl as new Terraform providers are added).
  - Allowing raw `.tf` files inside the managed `Machines` workspace (`terraform/targets/<id>/`), where one mistake could destroy or taint Blueprint-managed VMs/LXCs.
  - Adding `hashicorp/hcl/v2` to `go.mod` immediately (keep stdlib-first lexical HCL guardrails + `terraform validate -json` + locked `provider.tf` unless a future requirement justifies a 4th dependency).
- **Consequence:**
  - Adds Stage 9 (`OD-47`) to `infra-node/docs/roadmap.md` while keeping **Settings** focused on global app policies (SSH key, Guardrails policy, Snapshots policy, Schedule, Links).

---

### OD-46 — `infra-node` Multi-Target Proxmox, Guided Blueprint UX, Expanded Terraform Capabilities & Deferred GitOps · accepted as a plan · 2026-12-06 · asked for by the owner · roadmap `infra-node/docs/roadmap.md` · follows OD-43 and OD-45
- **What:**
  - **Stage 6 — Multi-Proxmox Targets, Extended Discovery & Global Defaults:**
    - Move from a single Proxmox endpoint setting and shared `<data>/terraform/` workspace to named **Proxmox Targets** (`proxmox_targets` table, per-target `0600` token secret `secrets/proxmox-<id>.tfvars.json`, and isolated `<data>/terraform/targets/<id>/` workspace with automatic migration of the existing default target and per-target Terraform locking).
    - Expand Proxmox discovery (a local Knowledge Graph per target) to collect **Resource Pools** (`pool_id`), storage capabilities (snapshot support, thin/rootdir/images/snippets/import), bridge CIDR/VLAN hints, and next available VMID.
    - Add per-target **Global Defaults** (`default_pool_id`, `default_storage`, `default_vm_storage`, `default_bridge`, `default_dns`, `default_ssh_user`, `naming_prefix`, `default_tags`) to pre-populate machine forms consistently.
  - **Stage 7 — Redesigned Blueprints UX, Live HCL Preview & Expanded Terraform Capabilities:**
    - Reorganize `Create machine` into a clear, guided flow (**Target & Blueprint** → **Essential** fields → collapsible **Advanced** fields) paired with a **Live Terraform Preview & Guardrails** pane (mirroring Ansible Task Builder's live YAML preview) that renders HCL/`tfvars` and evaluates guardrails in real time as inputs change.
    - Expand `bpg/proxmox` support for LXC (`pool_id`, configurable `swap`, LXC `features` such as `nesting`/`keyctl`/`fuse`, extra `mount_point`s, `tags`, optional initial `password` alongside `ssh_public_key`) and QEMU VM (`pool_id`, multi-disk, multi-NIC with VLANs, `tags`, cloud-init `packages`/`user_data` snippets, serial console, guest agent options), keeping `Resize`, `Drift check`, `Adopt`, `Topology`, and `.zip` export in sync.
  - **Stage 8 — Custom Blueprints (Mini Foundry), Structured Guardrail Rules & Policy Campaigns:**
    - Add admin **Custom Blueprints** built from structured JSON schemas + constrained `LXC`/`VM` parameter mappings (locked vs editable fields with allowed ranges/options) and a live form + HCL simulator before publishing.
    - Add a **Structured Guardrail Rules** builder (`When [lxc/vm] → Field → Condition → Action [warn/block]`) evaluated live in the form and on the server, plus optional `operator` **Draft Machine Requests** awaiting `admin` approval.
    - Add **Policy Campaigns** extending Drift/Compliance scans to flag existing machines violating updated Guardrail rules or Global Defaults and generate a remediation plan.
  - **After the MVP (explicitly deferred):**
    - **GitOps PR workflow (GitHub / GitLab integration)** — automated commits, PR creation, CI plan/guardrail checks, and PR-based exception approvals — is recorded in `infra-node/docs/roadmap.md` under *After the MVP* and **not** scheduled for implementation now.
- **Why:**
  - Real-world Proxmox labs (such as university/shared environments requiring `pool_id` and custom `swap`/DHCP/tags) and managing more than one standalone Proxmox server cannot rely on a single global Proxmox endpoint or a cramped one-size-fits-all modal.
  - Resourcely's strongest UX ideas (guided forms, live `.tf` preview, discovery-backed dropdowns, global defaults, real-time guardrails, and policy campaigns) solve the usability gap directly while fitting `infra-node`'s zero-build vanilla JS + Go stdlib + SQLite architecture.
  - Deferring GitOps PR workflows preserves `infra-node`'s direct self-hosted `SQLite → preview → apply` loop without forcing external Git hosting/CI dependencies before the core multi-target and Terraform UX work is solid.
- **Rejected:**
  - Implementing a full `.tft` template parser, a web code IDE, or a custom `"Really"` DSL compiler (conflicts with `infra-node`'s zero-new-dependency and readability rules).
  - Building GitHub/GitLab PR automation right now (deferred to *After the MVP* per the owner's decision).
- **Consequence:**
  - Work proceeds cleanly in three vertical milestones (**Stages 6–8**) with zero new Go or frontend dependencies required, while `infra-node/docs/roadmap.md` keeps GitOps tracked under *After the MVP*.

---

### OD-45 — `infra-node` Ansible UX, Scoped Vault (`Global → Group → Host`), `Template Config`, Dedicated `Code` Page & Backend Rename · accepted · 2026-12-06 · follows OD-13, OD-24, OD-43 and OD-44
- **What:**
  - **Backend & service rename (`infra-manager` → `infra-node`):** memindahkan `cmd/infra-manager` ke `cmd/infra-node`, menyelaraskan binary (`/usr/local/bin/infra-node`), system user & systemd unit (`infra-node.service`), data directory (`/var/lib/infra-node`, `infra-node.db`), nama file sudoers (`/etc/sudoers.d/infra-node-<user>`), `start.sh`, `kit.json`, dan panduan deploy.
  - **Unified Scoped Variables & One-Way Vault (`Global → Group → Host`, migrasi #33):**
    - Menambah tabel `vault_vars` (`scope IN ('global', 'group', 'host')`, `scope_id`, `key`, `value`, `ciphertext`, `is_secret`, `updated_at`) dan memigrasikan isi `secrets`, `group_vars`, dan `host_vars`.
    - Mengganti halaman **Secrets** (`#/secrets`) menjadi **Vault** (`#/vault`, `/api/vault`, mempertahankan alias `#/secrets` & `/api/secrets` untuk kompatibilitas). **Vault** mengelola variabel global plain (`group_vars/all.yml`) sekaligus entri terenkripsi `ansible-vault` (yang juga mengekspor alias `secret_<name>` di `group_vars/all.yml` agar parameter role `secret:<name>` dan playbook `{{ secret_<name> }}` tetap bekerja).
    - **Variables…** pada **Groups** dan **Hosts** menampilkan variabel milik scope tersebut sekaligus tabel **Inherited** dari scope induk (**Group** mewarisi & meng-override **Global**; **Host** mewarisi & meng-override **Global** dan **Group**), lengkap dengan tombol **Override**, flag `keep_secret` saat menyimpan baris lain tanpa mengganti ciphertext, dan tombol enkripsi `ansible-vault` (`!vault |` langsung di `group_vars/all.yml`, `group_vars/<group>.yml`, dan `host_vars/<host>.yml`).
    - **Aturan enkripsi satu arah (*one-way*):** entri yang sudah dienkripsi — maupun override atas key induk yang terenkripsi — tidak dapat diturunkan kembali ke plain text (ditolak server `400` dan tombol kunci dikunci di UI; hanya bisa diganti nilainya atau dihapus).
    - Ekspor Ansible `.zip` (`internal/ansible/export.go`) menyertakan global plain vars di `group_vars/all.yml` dan meredaksi seluruh variabel terenkripsi di setiap scope menjadi placeholder `group_vars/all.yml.example`, `group_vars/<group>.yml.example`, dan `host_vars/<host>.yml.example`.
  - **Rename `Profile` → `Template Config` & filter role PVE:** mengganti istilah host/group *Profile* menjadi **Template Config** di UI, respons API, compliance scheduler, Audit log, dan README ekspor agar tidak rancu dengan halaman akun **Profile** (`#/profile`); bagian role `Proxmox VE` (`pve_*`) disembunyikan pada host non-PVE kecuali sudah ada role `pve_*` yang tercentang.
  - **Halaman `Code` (`#/code`) terdedikasi:** mengembalikan tab admin-only **Code** ke grup `Admin` di sidebar (`GET /api/code`, `ActionSettings`) dengan seksi lipat terpisah untuk **Ansible** dan **Terraform**, tombol **Expand all / Collapse all**, dan ekspor bundel `.zip`, menggantikan tombol modal **Preview / Export…** di `Machines`, `Groups`, dan `Playbooks` (ekspor `.zip` per playbook dan per machine tetap ada di menu baris masing-masing).
  - **Penyederhanaan UI Hosts, Groups, Playbooks, Add Host & Package Preview:**
    - **Hosts**: klik nama host membuka **Details**; menu baris `⋯` memakai `groupedMenu` berakordeon (`Host & Service`, `Ansible`, `Manage`); tombol **Open in headnode ↗**, **Ping with Ansible**, dan **Ansible facts…** dipindah ke toolbar **Details**; *I added the key myself* kini menampilkan perintah opsional `visudo -cf` untuk user non-`root`.
    - **Groups & Playbooks**: tabel **Groups** menampilkan jumlah host, klik nama group membuka **Template Config…**, daftar host berada di sub-menu lipat `Hosts (N)` yang melompat ke `#/hosts?q=`; tabel **Playbooks** menambah ikon mode/waktu serta tombol cepat inline `Run on…` dan `Edit…`.
    - **Package update preview (`POST /api/patch` `mode: "preview"`):** menjalankan `LC_ALL=C apt-get -s upgrade` langsung lewat Go SSH (`Remote.PendingUpgrades`) agar daftar paket yang akan di-upgrade (`pkg: old → new`) tampil nyata, alih-alih output kosong `ansible apt --check`.
    - Perbaikan parsing YAML ekspresi Jinja multiline di `internal/ansible/roles/pve_storage/tasks/main.yml` (`>-`) serta perbaikan rendering DOM `setContent()` di preview/command result.
- **Why:**
  - Memisahkan **Profile** (akun pengguna) dari **Template Config** (daftar role Ansible) menghilangkan kebingungan navigasi, sementara menyatukan variabel plain dan terenkripsi di `vault_vars` mengikuti model prioritas Ansible nyata (`all` → `group_vars` → `host_vars`) tanpa duplikasi antara halaman Secrets dan form Variables.
  - Menjadikan enkripsi satu arah mencegah secret yang sudah dienkripsi di induk atau di scope sendiri tidak sengaja terbocorkan sebagai plain text saat disunting.
  - Memusatkan inspeksi seluruh berkas generated ke satu halaman `#/code` yang terstruktur lebih nyaman dibaca daripada dialog modal sempit di tiga halaman berbeda.
  - Menjalankan `apt-get -s upgrade` via Go SSH memberi preview daftar paket konkret karena modul `apt` Ansible dalam `--check` tidak merinci paket per baris.
- **Rejected:**
  - Mengizinkan penurunan variabel terenkripsi ke plain text via UI (berisiko menurunkan level kerahasiaan key yang sudah ditandai rahasia).
  - Mempertahankan dua tabel terpisah (`secrets` vs `group_vars`/`host_vars`) tanpa pewarisan, yang memaksa admin meniru `secret:<name>` manual meski ingin menimpa satu nilai per group/host.
- **Consequence:**
  - Skema SQLite naik ke **33 migrasi** (19 tabel termasuk `vault_vars`; tabel lama `secrets`, `group_vars`, `host_vars` dibiarkan tetap ada demi keamanan migrasi).
  - Rute `#/secrets` dan `/api/secrets*` tetap dipertahankan sebagai kompatibilitas mundur di atas `vault_vars` (`scope = 'global'`).

---

### OD-44 — Add `gopkg.in/yaml.v3` as 3rd Go dependency in `infra-node` · accepted · 2026-12-05 · asked for by the owner · follows OD-06 and OD-43
- **What:**
  - Tambah `gopkg.in/yaml.v3` ke `otherDashboard/infra-node/go.mod` sebagai dependency ke-3 (bersama `golang.org/x/crypto` dan `modernc.org/sqlite`). Frontend tetap vanilla JS tanpa bundler dan ekspor `.zip` tetap memakai stdlib `archive/zip`.
  - Refaktor `internal/ansible/playbook_check.go` dan `internal/web/guardrails.go` untuk mem-parse playbook memakai `yaml.Node` AST (flow-style, quoted key, anchor/alias, list, dan mengabaikan komentar/teks non-kode, dengan fallback regex bila YAML bersintaks rusak agar error `--syntax-check` tetap informatif).
  - Refaktor rendering YAML di `internal/ansible/builder.go`, `generate.go`, dan `export.go` memakai `yaml.Node` + `yaml.Encoder` (`SetIndent(2)`), termasuk tag `!vault |` di `group_vars/all.yml`.
- **Why:**
  - Parsing berbasis regex per baris rapuh terhadap flow-style JSON/YAML, quoted keys, anchor/alias, dan komentar/string multiline; AST `yaml.Node` menghilangkan false-positive maupun celah bypass serta menjaga escaping/quoting output Task Builder dan vars tetap aman.
- **Rejected:**
  - Menulis parser YAML sendiri atau mempertahankan helper `stripYAMLComments`/`writeYAMLTextField` manual.
- **Consequence:**
  - `go.mod` memiliki tepat tiga direct dependencies (`golang.org/x/crypto`, `modernc.org/sqlite`, `gopkg.in/yaml.v3`).

---

### OD-43 — `infra-node` Guided IaC Generator & Guardrails (Blueprints + Task Builder + Guardrails) · accepted · 2026-12-04 · follows OD-06, OD-14, OD-36 and OD-42
- **What:**
  - **Tahap 0 (Navigasi & penutupan celah izin — selesai):**
    - `GET /api/code` dikunci dari `ActionOperate` menjadi `ActionSettings` (admin-only), karena output-nya memuat `custom/*.yml`, daftar nama secret & blok `!vault` di `group_vars/all.yml`, serta `im_access` SSH keys di `host_vars/*.yml`.
    - Tab `#/code` dihapus dari sidebar dan diganti dengan dialog **Preview / Export** khusus admin di halaman `Machines` (Terraform), `Playbooks` (Ansible), dan `Groups` (Ansible).
    - Sidebar `infra-node` diselaraskan dengan `headnode`: grup utama (`Overview`, `Hosts`, `Machines`), grup `Other dashboards`, lalu grup `Admin` (`.nav-label`, khusus `isAdmin()`: `Users`, `Groups`, `Access`, `Secrets`, `Playbooks`, `Audit log`, `Settings`). Ikon `Playbooks` dibedakan jelas dari `Audit log`.
  - **Tahap 1 (Ansible Guided Task Builder & Portable Export — selesai):**
    - Tambah kolom `builder_json` pada tabel `playbooks` (migrasi #31). Playbook hasil builder disimpan sebagai JSON terstruktur + YAML hasil render server-side (`content`), sehingga *editable round-trip* di UI, sementara playbook manual lama (`builder_json == ''`) tetap memakai editor YAML biasa (plus tombol satu arah *Switch to raw YAML…*).
    - Katalog 7 blok task idempoten terkurasi (`apt_packages`, `copy_file`, `systemd_service`, `ufw_rule`, `docker_compose`, `cron_job`, `controlled_shell`) dengan live YAML preview (`POST /api/playbooks/render`), handler otomatis (`notify_service`), serta `no_log: true` otomatis setiap kali referensi `secret:<name>` / `{{ secret_<name> }}` digunakan; seluruh output tetap melewati `CheckPlaybookContent()` + `ansible-playbook --syntax-check`.
    - Export bundle Ansible (`.zip`, stdlib `archive/zip`, `GET /api/playbooks/{name}/export` & `GET /api/ansible/export`) menyertakan `README.md`, `ansible.cfg` portable, `inventory.ini`, `playbooks/*.yml`, `group_vars/all.yml.example` (placeholder saja), serta `site.yml` + `roles/` untuk ekspor penuh — tanpa vault ciphertext, password vault, private key, atau path lokal server.
  - **Tahap 2 (Terraform Multi-Blueprint & Standalone Export — selesai):**
    - Tetap menggunakan **1 workspace Terraform** (`<data>/terraform/`) untuk menjaga kompatibilitas penuh tanpa migrasi state: `var.machines` tetap untuk `proxmox_virtual_environment_container.machine`, ditambah `var.vms` untuk `proxmox_virtual_environment_vm.vm` (`bpg/proxmox` `0.73.2`) + `output "vms"`, serta kolom `kind` (`'lxc'` | `'vm'`) dan `extra_json` di tabel `machines` (migrasi #32).
    - Blueprint `proxmox_vm` mendukung **dua sumber image**: Clone dari Proxmox VM Template (cloud-init, `clone { vm_id = ... }`) dan Cloud Image (`.qcow2`/`.img`/`.raw` via `disk { file_id = ... }`), `agent { enabled = true }`, VLAN tag opsional (`1–4094`), DNS opsional, serta `ssh_user` agar auto-enroll ke `Hosts` & Ansible berjalan mulus (dengan QEMU Guest Agent IP fallback). Proxmox discovery diperluas untuk storage `images`, VM template, cloud image (`import`/`iso`), serta power/agent API QEMU (`ListVMs`, `StartVM`, `StopVM`, `VMInterfaces`).
    - Lifecycle `Create`, `Resize`, `Rebuild (-replace)`, `Remove`, `Start/Stop`, `Drift check`, `Accept drift`, dan `Adopt` mengenali `kind` dan menargetkan resource address yang sesuai; UI Create machine di `web/static/blueprints.js` menyediakan pilihan blueprint (`Proxmox LXC Container`, `Proxmox QEMU VM (Cloud-Init)`) dan preset stack (*Web App Node*, *Database / State Node*).
    - Mode Export (`GET /api/terraform/export` & `GET /api/machines/{id}/export`, admin-only, stdlib `archive/zip`) menghasilkan proyek `.tf` standalone bersih (`README.md`, `versions.tf`, `provider.tf`, `variables.tf`, `main.tf`, `outputs.tf`, `terraform.tfvars.example`) tanpa Proxmox API token secret, state, backup, private key, atau path lokal server (diaudit sebagai `terraform.export` / `machine.export`).
  - **Tahap 3 (Guardrails Engine & Optional Read-Only Topology — selesai):**
    - Guardrails bersifat *hybrid* ringan: aturan keamanan inti (anti-control-plane execution, larangan plaintext secret, sanitasi export, konflik nama/IP) hardcoded di Go; kuota per-machine (`guardrail.max_cores`, `guardrail.max_memory_mb`, `guardrail.max_disk_gb`) dan kebijakan port publik sensitif (`guardrail.public_port_policy`: `warn` | `block`) dikonfigurasi lewat tabel `settings` (`GET/POST /api/settings/guardrails`, dicatat ke Audit log sebagai `guardrails.settings`).
    - Evaluasi terstruktur (`Pass` / `Warning` / `Blocked`) ditampilkan sebelum Terraform `Plan`/`Apply` dan Playbook `Run` serta saat preview Task Builder; peringatan level *Warning* (Terraform `replace`/`destroy`, port sensitif ke `0.0.0.0/0`, `controlled_shell` / shell mentah) mewajibkan konfirmasi eksplisit (`acknowledged_warnings`) yang dicatat ke Audit log.
    - Provisioning machine di v1 tetap **Admin-only** (`ActionManageMachines`); ditambahkan dialog **Topology** read-only (`GET /api/topology`, `ActionView`) yang memetakan `Proxmox Node → Machines → Groups → Roles`.
  - **Tahap 4 (Proxmox Snapshots before Risky Changes — selesai):**
    - `ProxmoxClient` (`internal/tf/proxmox.go`) mendukung `ListSnapshots` (memfilter entri `"current"`), `CreateSnapshot` (opsi `vmstate` khusus QEMU VM), `RollbackSnapshot`, dan `DeleteSnapshot` dengan menunggu UPID `waitTask`, validasi nama (`CheckSnapshotName`), dan pesan error bahasa manusia saat storage tidak mendukung snapshot.
    - Endpoint RBAC (`internal/web/snapshots.go`): `GET /api/machines/{id}/snapshots` (`ActionView`), `POST /api/machines/{id}/snapshots` (`ActionOperate`, `snapshot.create`), `rollback` & `delete` (`ActionManageMachines`, `snapshot.rollback` / `snapshot.delete`), serta kebijakan `snapshot.auto_before_risky` (`off` | `opt_in` | `required`) dan `snapshot.max_auto` (`1–20`, memangkas `im-pre-*` tertua saja) via `GET/POST /api/settings/snapshots` (`snapshots.settings`).
    - Pre-change snapshot gate berjalan sebelum Ansible `Apply`, `Patch`, Custom Playbook `Run`, dan Terraform in-place `Apply` (`im-pre-<action>-<YYYYMMDD-HHMMSS>`); kegagalan snapshot menghentikan aksi (*fail-safe abort*) sebelum mengubah host atau menghabiskan plan Terraform, sedangkan plan `replace`/`destroy` mengingatkan bahwa snapshot tidak bertahan melewati rebuild/destroy. UI dikelola di modul terpisah `web/static/snapshots.js` (zero `innerHTML`).
  - **Tahap 5 (Proxmox VE Itself as a Configuration Target — selesai):**
    - Deteksi host Proxmox VE otomatis saat pengumpulan fakta SSH (`pveversion` → `pve_version` di `FactsJSON`, tampil sebagai lencana `Proxmox VE <ver>` di **Hosts**, **Details**, dan **Topology**).
    - Guardrail tipe host (`internal/web/guardrails.go`, `config.go`, `configure.go`): role `pve_*` hanya dapat diberikan/diterapkan ke host yang terdeteksi sebagai Proxmox VE (ditolak di `setHostProfile`/`setGroupProfile` maupun diblokir saat `configure`), role `firewall` (`ufw`) atau `docker` pada node PVE memunculkan peringatan eksplisit wajib konfirmasi (`acknowledged_warnings`), serta proteksi `ssh_hardening` tetap menjaga akses `root` tidak terkunci.
    - Enam role embedded idempoten baru (`Category: "proxmox"`, nol collection eksternal, tanpa `shell`/`raw`): `pve_repo`, `pve_templates` (termasuk cloud image terpin SHA-256 via `get_url`), `pve_storage` (`dir`/`nfs`/`cifs` aditif, secret CIFS via `secret:<name>` + `no_log`), `pve_network` (`interfaces.d/im-bridges.cfg`, validasi `ifquery`, menolak keras `vmbr0`/interface uplink), `pve_backup` (`vzdump` deterministik via `pvesh`), dan `pve_access` (`pveum` least-privilege ACL tanpa token secret).
    - Integrasi UI: pengelompokan **Proxmox VE** di dialog Profile, pintasan **Enroll Proxmox node as Host…** dan **Test / Refresh discovery** di Settings (serta **Refresh Proxmox discovery** di Machines), dan tautan host/role PVE pada **Topology** (`GET /api/topology`).
- **Why:**
  - Pola *Blueprints + Guided Forms + Guardrails* jauh lebih cocok dengan arsitektur vanilla JS + strict CSP + Go generator di `infra-node` dibanding kanvas diagram *drag-and-drop* bebas, serta menjaga prinsip *pit-of-success* tanpa dependency baru di `go.mod` atau build step JS.
  - Mempertahankan 1 workspace Terraform menghindari migrasi state berisiko dan menjaga `tfMu`, 30 state backups, drift check, dan Adopt tetap utuh.
- **Rejected:**
  - Kanvas *drag-and-drop* 2D dua arah (butuh HCL/YAML two-way parser & editor graf kompleks).
  - Memecah workspace Terraform per stack di v1 (butuh migrasi state existing & menduplikasi provider cache).
  - Membuka self-service provisioning ke `operator` di v1 sebelum ada approval queue / group-scoped RBAC.
  - Mempertahankan tab `#/code` permanen di sidebar (duplikatif dengan preview/export kontekstual di `Machines`, `Playbooks`, dan `Groups`).
- **Consequence:**
  - Nol dependency baru di `go.mod` (memanfaatkan stdlib `archive/zip`, `text/template`, `encoding/json`) dan nol build step frontend; fitur UI baru ditempatkan di file `.js` terpisah dengan `<script defer>` (seperti `web/static/builder.js`) agar `app.js` tidak membengkak dan region `kitcheck` tetap bersih.

---

### OD-42 — Companion dashboards' "Other dashboards" sidebar links use each node's own badge (`headnode-mark.svg` and `*-sole.svg`), matching headnode's D-94 and D-95 · accepted · 2026-12-04 · asked for by the owner · follows OD-34, OD-35 and OD-36
- **What:**
  - `kit/_shared/web/kit.js` (`links` region): `otherDashboardLinks()` reads a third element `[key, label, logo]` from each tool's `OTHER_DASHBOARDS` and renders `<img class="nav-logo" src="<logo>" alt="">` instead of `icon(ICON_EXTERNAL)`.
  - `kit/_shared/web/kit.css` (`base` region): adds `.nav-logo { width: 16px; height: 16px; flex: none; }` and `.nav a[target="_blank"] { color: var(--text-muted); }`, matching headnode's `web/style.css`.
  - Each companion dashboard (`factory-node`, `infra-node`, `orchestra-node`) maps Headnode to `/headnode-mark.svg` (already embedded in `web/static/`) and the other two companions to `/<tool>-sole.svg` copied from `otherDashboard/logo/sole/`.
- **Why:**
  - Headnode already renders each companion's sole badge (`D-94`, `D-95`), while the three companions still showed the generic external-link icon for every entry.
- **Rejected:**
  - Putting the SVG files inside `kit.json`: OD-36 keeps logos outside the kit, and headnode already copies `sole/*.svg` into `web/` by hand (`D-94`).
- **Consequence:**
  - `kitcheck -sync` distributes the `links` and `base` changes to all three tools. Any update to `otherDashboard/logo/sole/*.svg` is copied to the tools that link to it, as in headnode.

---

### OD-41 — `infra-node` implements OD-23 deep-links (`#/hosts?q=`, `#/hosts/add`), lowercase name prefill, empty-state fallback, and Open in headnode · accepted · 2026-12-04 · asked for by the owner · follows OD-23 and OD-34
- **What:**
  - **Hash router (`parseHash` / `currentPage` / `route`):** splits `location.hash` into path segments and `URLSearchParams`, so `#/hosts?q=<name>` and `#/hosts/add?name=...&address=...&port=...` route to Hosts instead of falling back to Overview (`pages[0]`).
  - **Hosts filter & unmatched host UX (`hostsPage`):** adds a case-insensitive search bar synced with `#/hosts?q=` (via `history.replaceState`), skipping the 15 s auto-refresh while the search input is focused. When no host matches, an empty state offers **Show all hosts** and, for admins, **Add "<name>"…** prefilling `name` (normalized to lowercase).
  - **Prefilled Add host (`#/hosts/add`):** for admins, opens `addHostDialog` with `name` (trimmed and lowercased to match `remote.CheckName`), `address`, and validated `port` (`1`–`65535`, default `22`), then replaces the hash with `#/hosts` so submitting or refreshing does not reopen the dialog. Nothing is submitted automatically. Non-admins see Hosts with an admin-only notice.
  - **Open in headnode ↗:** when `me.links.headnode_url` passes `safeDashboardURL`, `hostRow` (row menu) and `detailsDialog` offer **Open in headnode ↗** pointing to `<headnode_url>/#/hosts?q=<host.name>`.
  - **Kit manifest paths:** `otherDashboard/kit/kit.json` updates `dir` for `infra-node` (`../infra-node`) and `orchestra-node` (`../orchestra-node`) after the owner renamed those folders (OD-24).
- **Why:**
  - headnode already sent both deep-links (`D-81`/`D-89`), but `infra-node`'s exact-string hash router dropped every query/sub-path into Overview.
  - Because the two apps share no host list (OD-23), a host present in headnode may not exist in `infra-node` yet; an explicit empty state with a one-click Add button avoids a dead end, and lowercase normalization avoids rejecting capitalized headnode host names.
- **Rejected:**
  - Auto-submitting `POST /api/hosts` from a URL (unsafe and skips SSH user/credential choice; OD-23 forbids it).
  - Stripping or mutating non-lowercase characters beyond `trim().toLowerCase()` (silent renames could surprise; `remote.CheckName` still validates on submit).
- **Consequence:**
  - Deep-links survive login + TOTP because `showLogin` preserves `location.hash` and `showApp()` calls `route()`.
  - `kitcheck` passes with 0 drift/missing items against the renamed `infra-node` and `orchestra-node` directories.

---

### OD-40 — Kit stage K4: `orchestra-node` takes the kit's accounts layer, its Audit becomes the kit's History without losing a row, and its own k3s handlers stay as they are behind one adapter · accepted · 2026-12-04 · plan `plans/06-kit.md` (K4) · follows OD-39
- **What:** `orchestra-node` now has the same kit files as the other two tools.
  - The Go files: `store` users, sessions, TOTP and History; `web` auth, users, profile, History, links, rate limit, security and answers; `cmd/server/password*.go`.
  - The `account` region of `app.js`: the History, Users and Profile pages.
  - Its own parts: `store/tool.go` (issuer `orchestra-node`), `web/tool.go` (cookie `orchestra_session`, its links), and `web/server.go`, the `Server` shape of infra-node's (OD-39 lists what the kit files need from it).
- **`audit_log` becomes `history` (migration 6):**
  - One transaction creates the kit's `history` table and copies every `audit_log` row into it, oldest first. The time becomes unix seconds, the user name finds its account (0 when there is none), `error` becomes `failed`, and each command becomes a line `$ command` under the detail.
  - `audit_log` stays in the database, read by nothing, until a later migration drops it on the owner's word.
  - The users and sessions tables needed no migration: their columns were already the kit's, so passwords and authenticators carry over unchanged.
- **The k3s handlers are unchanged** apart from the receiver (`Handler` → `Server`). One adapter, `audited()`, runs them from the kit's route table. It puts the person into the request, as before. For a POST or DELETE it writes one History line with the commands that ran, so show-command mode (OD-02) keeps its record. It reads the error sentence of a failed request back from the answer, because the kit's `writeError` knows nothing of the audit.
- **`confirmPassword`** (token, kubeconfig, worker script, uninstall) stays `orchestra-node`'s own. It now uses the kit's limiter key, so it shares one budget per person with the kit's password change.
- **The web pages:**
  - `orchestra-node` keeps its own `openDialog`: its result view and refresh-on-close serve 29 dialogs. Its `fields` parameter is now called `body`, as the kit calls it.
  - `submitting()` moved from the kit's `dialog` region to `api`, so a tool can take `account` without `dialog`.
  - The kit's pages draw themselves (`xPage(container)`). The router got a third kind of route, `page`, drawn once per visit into a detached box, never by the poll.
- **Changes people see:**
  - Everybody logs in once after the update: the cookie is now `orchestra_session` (was `cplane_session`). Say so in the release note.
  - Audit is now History (`#/history`). The text filter and offset paging are gone: the kit pages by "Load more".
  - Profile signs out all other sessions at once. Signing out one chosen session is gone.
  - The same-origin check is now the kit's, which compares with the Host header as Caddy passes it on.
- **Rejected:**
  - Rewriting the ~60 k3s handlers to the kit's `(w, r, me)` signature. One adapter keeps them unchanged.
  - Moving `orchestra-node` onto the kit's `openDialog`: it would change 29 callers for no gain.
  - Copying `audit_log` in Go code: plain SQL in the migration list keeps it one step like the others.
  - Taking the kit's `listen.go`: `orchestra-node`'s `-listen` flag works differently (`checkAddr`).
  - The OD-24 rename (`k3s-manager` → `orchestra-node`), left for a stage of its own.
- **Consequence:**
  - `kitcheck` now checks the three tools against one accounts layer.
  - A bug fixed in the kit is fixed in all three tools after `-sync`.

---

### OD-39 — Kit stage K3: the Go accounts layer becomes 19 whole kit files, and what differs per tool moves to one `tool.go` per package · accepted · 2026-12-04 · plan `plans/06-kit.md` (K3) · follows OD-38
- **What:** `kit/_shared/go/` holds `infra-node`'s accounts code, with `kitmodule/` in its imports. `infra-node` and `factory-node` take it as whole files.
  - `store`: `users.go`, `sessions.go`, `totp.go`, `history.go`, and the tests `users_test.go` and `totp_test.go`.
  - `web`: `answers.go`, `auth.go`, `history.go`, `links.go`, `profile.go`, `ratelimit.go`, `security.go`, `users.go`, and the test `totp_test.go`.
  - `cmd/<tool>`: `listen.go`, `password.go`, `password_unix.go`, `password_windows.go`.
- **What a tool gives the kit:** two small files of its own, so no kit file names a tool.
  - `internal/store/tool.go`: `TOTPIssuer`, the name authenticator apps show.
  - `internal/web/tool.go`: `sessionCookie`, and `otherDashboards`, the sidebar links in their order.
  - The web files also lean on the tool's `server.go`. They need the `Server` fields (`db`, `clock`, `started`, `loginLimit`, `checks`, `Version`), `s.now`, `s.record`, `s.recordCapped`, and `readJSON`, `writeJSON`, `writeError`, `serverError`, `remoteIP`, `clientIP` and `fromLocalProxy`. Both tools already had all of them.
- **Left out on purpose:**
  - `service.go`: it names the tool on almost every line (unit, user, folders). A template would be harder to read than two copies.
  - `store/settings.go`: only `infra-node` has one. `factory-node` keeps its settings in `store.go`.
  - `permissions.go`: the roles are shared, but each tool's list of actions is its own, and `can()` is six lines.
  - The migrations: each tool's schema is its own.
  - `links_test.go`: it names the tool's own settings keys.
- **Small changes people see in `factory-node`:**
  - The links body is read with `readJSON` (4 KB), as in `infra-node`, not 16 KB. Three addresses fit easily.
  - The last-admin message says "the dashboard" instead of "the tool".
  - The `-listen` error gives `127.0.0.1:8080` as its example.
- **Rejected:** generating the per-tool parts (a template, or `go generate`). A constant in a file of the tool's own is plain Go, and `kitcheck` stays a copy-and-compare tool.
- **Consequence:**
  - A tool that takes these files must have the `Server` shape listed above. That is K4's work for `orchestra-node`.
  - Moving the session cookie name into `tool.go` changes nothing for `infra-node` and `factory-node`: the names are the ones they already used.

---

### OD-38 — Kit stage K2: one `openDialog`, one login, one set of account pages · accepted · 2026-12-04 · plan `plans/06-kit.md` (K2) · follows OD-37
- **What:** three new regions in `kit/_shared/web/kit.js`, and two grown ones.
  - `dom` gains `input`, and `copy` gains `codeBlock`. Every tool gets both.
  - `login` (all three tools): `showLogin`, `showTOTPSetup`, `showTOTPCode` and their helpers.
  - `dialog` (`infra-node`, `factory-node`): `openDialog`, `KEEP_OPEN` and `submitting`.
  - `account` (`infra-node`, `factory-node`): the History, Users and Profile pages and their dialogs, with `notice`, `when` and `ROLES`.
- **What a tool gives the kit:** the kit names no tool, so a tool provides a few things of its own. The list is at the top of `kit.js`.
  - `leaveApp()`, called by `showLogin`. Each tool stops what runs while somebody is logged in:
    - `infra-node`: nothing.
    - `factory-node`: clears its banner.
    - `orchestra-node`: makes its page loop drop what it was fetching.
  - `detailCell(e)`, for the Details cell of a History line. `infra-node` shows the text as it is, and `factory-node` links a run on GitHub.
  - `ROLE_HELP`, `ACTION_TEXT` and `RESULT_CLASS` stay each tool's own words.
- **Which version won:**
  - `factory-node`'s login screens, the most factored of the three. The heading shows the tool's logo and name as read from its sidebar, so a logo change (OD-35) needs no change here.
  - `factory-node`'s account pages. They are `infra-node`'s with better hints, and `submitting` in every dialog.
  - `infra-node`'s `openDialog`, the superset: `wide`, `busyLabel`, `KEEP_OPEN`, and a Close button when there is nothing to submit.
- **Small changes people see:**
  - `orchestra-node`:
    - Back on the code step now empties the username.
    - The code field is no longer monospace.
    - Its secret-key boxes are the kit's `codeBlock`, which was already identical to its `commandBlock`.
  - Every tool trims spaces around a one-time code before it sends it.
- **Rejected:**
  - Moving `orchestra-node` onto the kit's `openDialog` now. Its dialogs take `fields`, can turn into a result view, and refresh the page when they close, so 29 callers would change. That waits for K4, where its back end moves to the kit anyway.
  - The account pages for `orchestra-node`: its users and audit back end is not the kit's yet (K4).
  - A hook object or callbacks passed to `showLogin`: one function the tool defines is simpler to read.
- **Consequence:**
  - A tool without `leaveApp()` breaks at logout, and a tool with the `account` region but no `detailCell` breaks on History. `node --check` does not catch this, the browser does.
  - K3 moves the Go side of the same pages (accounts, sessions, History) into the kit.

---

### OD-37 — Kit stage K1: the web parts the tools already share become kit regions, in `app.js` and `style.css` · accepted · 2026-12-04 · plan `plans/06-kit.md` (K1) · follows OD-36
- **What:**
  - `kit/_shared/web/kit.js` holds eight regions, each between a pair of markers that every tool's `app.js` has too:
    - `dom`: `h`, `icon`, `button`, `pageHead`, `sectionHead`, `field`, `th`, `emptyText`, `dot`;
    - `icons`: `ICON_COPY`, `ICON_CHECK`, `ICON_MORE`, `ICON_EXTERNAL` (the icons the kit's helpers draw);
    - `links`: `safeDashboardURL`, `otherDashboardLinks` (`OTHER_DASHBOARDS` stays each tool's own list);
    - `copy`: `copyText`, `copyButton`;
    - `menu`: `openMenu`, `closeMenu`, `rowMenu` and the two listeners that close a menu;
    - `user`: `PICTURE`, `roleLabel`, `userBlock`;
    - `api`: `api`, `sessionEnded`;
    - `server-line`: `formatDuration`, `renderServerLine` and its timer, for `infra-node` and `factory-node` only.
  - `kit/_shared/web/kit.css` holds four: `tokens` (light and dark), `base` (the rules from `*` to `.clipboard-helper`), `small` (the two small-screen queries) and `account` (the user block and the login card, OD-31).
  - `kitcheck` reads headnode's `web/style.css` and lists where its tokens and the kit's part, as information that never changes the exit code. Today: `--warn` (both themes) and `--terminal-text` are only in the kit.
- **Why:**
  - These parts were already the same, or nearly, in the three tools (the audit, OD-30). Marking them is what makes the next drift visible.
  - A region is the lines between its markers, so each tool's own code around it is never touched.
  - The functions were moved together inside each file to make the regions. A function declaration is hoisted, so its place in the file does not matter. The constants and listeners stay at the top level, above the code that starts the page.
- **Which version won:**
  - Where the three tools differed, `infra-node`'s version is the kit's:
    - `orchestra-node`'s `copyButton` was a full-size button; it is now `btn-small`, like the others.
    - Its `rowMenu` built its button with `iconOnly` and did not skip empty items; it now does both like the others.
  - `orchestra-node`'s comments on `h()` (a pod can be named `<img onerror=...>`) and on the clipboard (a dashboard on plain http) were better, so the kit keeps them, in words that fit every tool.
  - For the 18 CSS rules where headnode and the three tools differ, the tools' version stays. Each one serves a tool's page:
    - menus open at the right edge of a row (`.menu`);
    - a copy button sits inside a code block (`.code-block`);
    - several buttons share an action column (`.col-act`);
    - a message keeps its line breaks (`.dialog p`).
    - The plan's "headnode wins" changed no rule.
- **`factory-node`'s base:**
  - It had a trimmed copy of the base. It now has the whole `base` region, as the others do, so one copy is enough.
  - Two of its own differences stay, as rules after the region: `.tag` has its margin on the left, and a table has room above it.
  - The new rules that reach its pages:
    - a checkbox in `.check` loses its default margin;
    - several buttons in an action column get 4px between them;
    - its long-text box takes the monospace font of `textarea.input`.
  - Two rules of its own that the region now holds were removed: `.check` and `.dot.warn`.
- **`orchestra-node`:**
  - It keeps its own server line, `loadServerLine`, until K4.
  - Its Deploy page rules sat inside the base; they now follow the region, still after the rules they change.
  - Its two `.sidebar-foot` rules moved into the `account` region.
- **Rejected:**
  - One region per function: 30 pairs of markers instead of 8, for no gain. The regions follow what is used together.
  - A shared `kit.js` file loaded by every page: every tool would need a second script and its handlers in Go. It is still a copy, as OD-04 and OD-28 want, only now checked.
- **Consequence:**
  - A change to any of these parts is made in `kit/_shared/web/`, then `go run ./cmd/kitcheck -sync`.
  - A marker line says where the code comes from. A comment never spells a marker out, or `kitcheck` would take it for one.
  - K2 (one `openDialog`, the login screens, the Profile, Users and History pages) adds regions to the same two files.

---

### OD-36 — One reference copy of the shared code, `otherDashboard/kit/`, kept in step with each tool by a checker; the order is headnode → kit → tools · accepted · 2026-12-04 · asked for by the owner after the audit (OD-30 to OD-34), K4 included · plan `plans/06-kit.md` · answers what OD-04 left open
- **What:**
  - **The reference copy.** `otherDashboard/kit/` holds the code that `infra-node`, `factory-node` and `orchestra-node` share:
    - the look and the shell (CSS tokens and components, JS helpers, login, user block, server line, links);
    - the accounts layer in Go (users, sessions, TOTP, login limits, security headers, History, profile and users pages, password prompt, service install).
  - **Where each part comes from.**
    - The look and the UX follow headnode, the most mature of the four, and its `docs/design.md`.
    - The Go code follows `infra-node`. Its accounts model has three roles (viewer, operator, admin) where headnode has admin and user with groups per host. It already follows headnode's own rules: D-13 sessions, D-22 Origin, D-71 TOTP.
    - headnode itself is never changed by the kit. The checker only reads it, to report where the kit's CSS tokens differ from headnode's.
  - **The checker.** `kit/cmd/kitcheck` is a small stdlib program in its own module `kit`.
    - `kit.json` lists what is shared. Whole files are copied as they are. In `app.js` and `style.css`, parts are marked with `kit:begin NAME` / `kit:end NAME`, so each tool's own code around them is untouched.
    - Without flags it reports each item as ok, drift or missing, and exits 1 when anything is off. `-sync` copies the kit into the tools.
    - Go files keep `kitmodule/` in their imports, and it becomes each tool's module path.
    - The line endings of a tool's file are kept.
  - **The rule.** A shared part is changed in the kit, then synced. It is never edited inside a tool. A tool that needs something different takes it out of the manifest, with a reason in its decisions.
  - **Five stages**, K0 to K4 (`plans/06-kit.md`):
    - **K0:** the checker, with only the shared avatar picture in the manifest;
    - **K1:** the web parts that are already the same;
    - **K2:** unifying the parts that differ (dialogs, login, Profile, Users, History);
    - **K3:** the Go accounts layer;
    - **K4:** moving `orchestra-node`'s back end onto it (its `Handler`, `audit_log` and accounts code). K4 never loses data: the audit rows are carried over.
- **Why:**
  - The audit found the same code in three copies, already drifting apart. One example: `factory-node`'s `openDialog` had lost options that `infra-node`'s had, one day after it was copied.
  - OD-04 asked for this decision when a fourth dashboard came, and `factory-node` is the fourth.
  - A reference copy with a checker keeps what "copied, not shared" gave:
    - separate modules;
    - agents working on different tools at the same time;
    - each tool building on its own.
  - It also makes drift visible instead of silent.
- **Rejected:**
  - **A shared Go module** (with `replace`). It ties the tools together again, which OD-04 rejected. The JS and CSS would still have to be embedded by each tool.
  - **Generating the tools' files at build time.** A tool would no longer read as plain code, and this is a learning project.
  - **Taking headnode's Go accounts code.** Its model differs (no roles, `SameSite=Lax` for Telegram links, an 8-byte minimum password), and headnode is not changed from here.
- **Consequence:**
  - **Logos stay out of the kit.**
    - Since OD-35, each tool has its own logo from `otherDashboard/logo/`.
    - Shared code that shows the logo must therefore not hard-code a file name. This applies to the login heading from OD-31, which is fixed in K2.
  - **Module boundaries.**
    - `kit/` is its own Go module, so neither headnode's module nor a tool's ever compiles it.
    - Go files waiting to be copied live in `kit/_shared/`. The go tool skips folders that start with `_`, so their `kitmodule/` imports never reach a build.
  - Every stage after K0 ends with `kitcheck` reporting no drift.
  - The OD-24 rename changes only `kit.json`'s folder and module entries.

---

### OD-35 — Each companion dashboard keeps headnode's hexagon mesh and replaces the bottom-right host node with its own colored Special Node · accepted · 2026-12-04 · chosen by the owner from the logo design rounds
- **What:**
  - **Shared structure.** Every companion dashboard keeps headnode's `64 × 64` hexagon mesh (`docs/logo/headnode-mark.svg`) — center hub (`r = 8`), five outer nodes (`r = 5`), spokes, and faded ring — and turns the **bottom-right vertex `(52.78, 44)`** and its spoke into a colored **Special Node** badge (`r = 9.5` inside an `r = 11.2` transparent mask cutout).
  - **Per-tool identity.**
    - `infra-node`: **Layers** glyph, purple (`#7c4dd8` light / `#a98bf5` dark).
    - `orchestra-node`: **Shipping container** glyph, teal (`#0d9488` light / `#2dd4bf` dark).
    - `factory-node`: **Git branch** glyph, orange (`#e8590c` light / `#ff9248` dark).
  - **Where the design and assets live.** `otherDashboard/logo/`:
    - [README.md](logo/README.md) and [preview.html](logo/preview.html) document the geometry, colors, and usage.
    - Composite marks (`infra-node-mark.svg`, `orchestra-node-mark.svg`, `factory-node-mark.svg`) are the ready-to-use logos (`0 0 64 64`).
    - Overlay layers (`overlay/*-overlay.svg`) hold only the accented spoke and special node aligned to `headnode-mark.svg` (`0 0 64 64`).
    - Standalone special nodes (`sole/*-sole.svg`) isolate each special node badge on its own `0 0 24 24` canvas.
- **Why:**
  - Every dashboard looked identical in browser tabs and sidebars because all of them copied `headnode-mark.svg` verbatim.
  - Putting the accent inside one host vertex keeps headnode's "hub + hosts" visual signature intact while making each dashboard distinguishable at a glance.
  - Using an SVG `<mask>` cutout around `(52.78, 44)` keeps the gap transparent on both light (`#ffffff` / `#f7f5f4`) and dark (`#1f1e1e` / `#181717`) backgrounds, and `@media (prefers-color-scheme: dark)` inside each SVG lets `<img>` and `<link rel="icon">` follow the theme without extra variants.
- **Rejected:**
  - **Corner badge / label pill (`IaC`, `k3s`, `CI/CD`).** Sits outside the headnode metaphor and shrinks poorly below `28 px`.
  - **Replacing the center hub.** Visually breaks the shared "headnode" center across the family.
  - **Cube / helm wheel / anchor for `orchestra-node`.** Owner chose the ribbed **shipping container** glyph at the **bottom-right `(52.78, 44)`** position across all three tools.
- **Consequence:**
  - `otherDashboard/logo/` is the source of truth for the three companion marks, while `docs/logo/` remains headnode's own.
  - Wiring each dashboard simply replaces its `web/static/headnode-mark.svg` (or updates the icon/logo path in `index.html` / `app.js`) with its corresponding `*-mark.svg` from `otherDashboard/logo/`.

---

### OD-34 — Each tool links to the other dashboards of the installation, set by an admin in Settings, as headnode's D-90 · accepted · 2026-12-04 · the owner chose the D-90 pattern and left headnode out for now
- **What:**
  - **What each tool links to.** `infra-node`, `factory-node` and `orchestra-node` each link to the other dashboards, in a fixed order: headnode, infra-node, orchestra-node, factory-node, minus the tool itself. The links appear under the nav, below an "Other dashboards" label. They are external links that open in a new tab, as in headnode.
  - **Where the addresses live.**
    - They are global, one per dashboard, and only an admin changes them. They are stored as rows of a `settings` table under headnode's key names (`headnode_url`, `infra_url`, `orchestra_url`, `factory_url`). No row means no link.
    - `infra-node` already had that table. `factory-node` and `orchestra-node` get it in one new migration.
  - **How they are saved.**
    - With `POST /api/settings/links`, which needs the new admin action `settings.manage` (`infra-node` already had `ActionSettings`).
    - Every key is required, so a form that sends only one cannot erase the others. An empty text removes that link.
    - Each address must be `https://` with a host and nothing after it, at most 2048 characters. This is headnode's `cleanDashboardURL`, which stops a `javascript:` address from becoming a link.
    - All the addresses are saved in one transaction. The change is in History (`settings.links`), or in `orchestra-node`'s audit log through its POST middleware.
  - **How the page gets them.**
    - They come in `links`, in the `/api/me` and login answers, for every user. There is no read endpoint, because the admin's `me` already holds the values (as in D-90).
    - A failed read of the links is logged and answers `{}`: it never fails a login.
  - **The Settings form.** It has an "Other dashboards" section in each tool's Settings. `orchestra-node` gets its first Settings page (admins only) to hold it.
  - **The code** is copied from headnode's `server/links.go` and `web/app.js` and made generic over a list of keys. It is the same text in the three tools, except each tool's list.
- **Why:**
  - Moving between the four tools of one installation meant typing addresses.
  - D-90's reasons hold here too:
    - every user would type the same addresses;
    - the owner wants to change them from the dashboard, not over SSH;
    - a wrong address is only a broken link, never a call.
- **Rejected:**
  - **A flag in the systemd unit.** Changing it needs SSH and a restart, which is what D-81 rejected for headnode.
  - **An API between the tools to discover each other.** OD-23 rules that out.
  - **A link to `factory-node` from headnode.** That is headnode's code. The owner left it out for now; when wanted, it is a proposal taken to headnode, with headnode's own D-number.
- **Consequence:**
  - Each tool's admin types the addresses once, in each tool.
  - Adding a fifth dashboard means one more key in every tool's list, plus headnode's own change.
  - `infra-node`'s `headnode_url` is the headnode address that OD-23 asked for. Its **Open in headnode** button, when it is built, reads this key and needs no setting of its own.

---

### OD-33 — `infra-node` and `factory-node` show their version and uptime under their name, as headnode does · accepted · 2026-12-04 · the owner chose the version source
- **What:**
  - **The line.** Under the tool's name at the top of the sidebar there is one quiet line, `0.1.0 · up 3h 12m`. It is headnode's server line (design.md §5), copied with `formatDuration` and `renderServerLine`. It is empty while logged out.
  - **The version** is `var Version = "0.1.0"` in each tool's `main.go`. It is changed by hand when a release is cut, like headnode's `server.Version`, and `-X main.Version=...` would still override it. `main` passes it to the server as `app.Version`.
  - **Where the browser gets it.**
    - `/api/me` and a finished login answer with the user plus `server_version` and `server_started_at`, through one helper, `meAnswer`.
    - The browser counts the uptime from the start time and redraws it every 30 s, with no extra request.
  - **`orchestra-node` keeps its own line**, `v1.28.10+k3s1 · running`. It tells the state of the cluster, which is what that tool is for.
- **Why:**
  - Until now `Version` was always `"dev"`: no build passed `-ldflags` for it.
  - With the line, the person in front of the dashboard can see which build is running and whether it restarted, without opening a shell.
- **Rejected:**
  - **The git commit from Go's build information.** It needs no bump, but it depends on git on the VPS. It can also make the build fail when `sudo` builds a clone that another user owns.
  - **Uptime alone.** It cannot tell which build is running.
  - **Passing `-ldflags` in `start.sh`.** The number would then live outside the code.
- **Consequence:**
  - A release of either tool includes bumping `Version` in `main.go`.
  - The test for `/api/me` checks the two new fields.

---

### OD-32 — Every tool's `api()` answers in one shape: `data` is always an object, and `data.error` is always set on a failure · accepted · 2026-12-04 · asked for by the owner, after OD-31
- **What:**
  - `infra-node`, `factory-node` and `orchestra-node` share one `api()` in `web/static/app.js`, with the same text and comment in all three. It is `infra-node`'s version, which `factory-node` already had:
    - `data` is `{}` when the answer has no body or is not JSON.
    - When `ok` is false and the server gave no `error`, `data.error` becomes `Request failed (HTTP N).`.
    - A failed `fetch` answers `status: 0` with `Cannot reach the server.`.
    - A 401 on anything but `/api/login` ends the session.
  - Callers write `r.data.error` and `r.data.x` with no guard.
    - `orchestra-node`'s `errorText()` is deleted. Its 23 calls now read `.data.error`.
    - Its `r.data && r.data.x` guards are gone.
  - The helpers that call `fetch` themselves keep their own error line, because they read a stream or a file rather than JSON:
    - `orchestra-node`'s `streamTask` and its kubeconfig download;
    - `fetchJSON`, which throws for the page loop.
- **Why:**
  - The three tools needed three different habits for one thing. In `orchestra-node` a forgotten guard turned an empty answer into a `TypeError` instead of a message.
  - One shape means a caller copied between tools still works.
- **Rejected:**
  - Keeping `errorText()` as a helper in all three tools. It only existed because `data` could be `null`.
  - Changing headnode's `api()`, which reloads its router on a 401 and does not fill `data.error`. That is headnode's decision.
- **Consequence:**
  - `api()` is now the same text in three tools, like OD-31's code. A change to it is made in all three.

---

### OD-31 — Every tool uses headnode's login card and its user block at the bottom of the sidebar · accepted · 2026-12-04 · asked for by the owner, phase 2 of the audit after OD-30
- **What:**
  - **Where the code comes from.** `infra-node`, `factory-node` and `orchestra-node` take the login screen and the user block from headnode's `docs/design.md`. The CSS and JS are copied from headnode's `web/style.css` and `web/app.js`, and are the same text in all three tools. Each copy says where and when it came from.
  - **User block.**
    - It is the shared picture (headnode's D-69, `sadaharu.jpg` copied into each `web/static/`), the username and the role, all as one button.
    - The button opens a menu with **Profile** and, in the danger colour, **Log out**. The menu reuses each tool's existing `openMenu`/`closeMenu`, so only one menu is open at a time, and a click elsewhere or Escape closes it.
    - **Profile** leaves the nav, because it is in this menu now. `#/profile` still works.
  - **The Commands switch** of `infra-node` and `orchestra-node` stays at the bottom of the sidebar, above the user block. It is labelled **Show commands** in both.
  - **Login screen.**
    - It is a 360px card on the app background, with the logo and the tool's name on top. There is no description on the password step.
    - Two-factor setup uses a 460px card, with the secret and the URI under `login-label`s.
    - On both TOTP steps, **Back** sits above the error line and the primary button.
    - The buttons are **Log in**, **Verify and log in** (setup) and **Verify** (code).
  - Each tool keeps its own login flow (functions, held password, error handling). Only what is on screen changes.
- **Why:**
  - The four dashboards are used by the same person and showed the same two screens in four ways.
  - A Log out button that is always on screen can be hit by accident. design.md puts it behind a menu for that reason.
- **Rejected:**
  - **Putting the Commands switch inside the user menu.** It is a mode that is turned on and off often while working, and a menu would hide it.
  - **Copying headnode's whole `renderLogin`.** It ends by reloading headnode's own router, which the tools do not have.
  - **Display names.** The tools have none, so the block shows the username.
- **Consequence:**
  - What is still left from the audit:
    - the shape of `api()`;
    - the server line in `infra-node` and `factory-node`;
    - links between the dashboards;
    - the reference-copy question (see OD-30).
  - The login and user-block code is now the same text in three tools. If it changes, it must change in all three.

---

### OD-30 — The tools agree on small shell details and on their security headers · accepted · 2026-12-04 · asked for by the owner after an audit of the four dashboards
- **What:**
  - **Security headers.** `infra-node` and `factory-node` send the same headers as `orchestra-node`:
    - `Referrer-Policy: no-referrer`;
    - `Permissions-Policy: camera=(), microphone=(), geolocation=()`;
    - `Cache-Control: no-store` on every `/api/` answer.
    - Each CSP string stays as it was. A handler that sets its own `Cache-Control`, such as an SSE stream with `no-cache`, still overrides it.
  - **The page starts logged out.** In `infra-node` and `factory-node`, `<body>` starts with `class="logged-out"`, as it already does in headnode and `orchestra-node`. The empty sidebar no longer flashes before the login form.
  - **Tab titles.** `infra-node` and `factory-node` title the tab `<Page> · <tool>`, and `Log in · <tool>` on the login and TOTP screens, like headnode and `orchestra-node`. The title is set in `route()`, which every navigation passes through.
  - **Wording**, taken from headnode's `docs/design.md`:
    - The button that ends your own session says **Log out** in every tool. "Sign out" is kept only for ending *other* sessions ("Sign out everywhere else").
    - The field is **Username**, not "User name", in all three tools.
- **Why:**
  - The four dashboards had drifted apart in details that carry no meaning, so the same action looked different in each.
  - Two of the gaps were real problems:
    - the sidebar flashed before the login form;
    - API answers, which hold users, hosts and token state, could be kept in the browser's cache.
- **Rejected:**
  - Changing headnode here. Its CSP, its `SameSite=Lax` (D-13, kept for links from Telegram) and its 8-byte minimum password are headnode's decisions, and the owner takes them to headnode.
  - Choosing one minimum password length for every tool now. That is left to the owner.
- **Consequence:**
  - Each tool's security test also checks the new headers, and checks that a static file is not `no-store`.
  - The bigger differences found by the audit are later work, each needing a decision of its own:
    - the login screen and the user block at the bottom of the sidebar, which should follow `docs/design.md`;
    - the shape of `api()`;
    - the server line;
    - links between the dashboards;
    - whether the copied code becomes one reference copy with a drift check. OD-04 asked for that decision when a fourth dashboard appeared, and `factory-node` is the fourth.

---

### OD-29 — The pipeline lives in a public `Sancaaa/pipelines` repository of reusable workflows; `factory-node` becomes its control plane (FN7 to FN9) · accepted · 2026-12-04 · answers of the owner · plan `plans/05-pipelines-repo.md`, roadmap `factory-node/docs/roadmap.md` · follows OD-25, OD-28
- **What:**
  - **The pipeline.** The DevSecOps work lives in one public repository of reusable workflows, `Sancaaa/pipelines`. It holds `security.yml`, `container.yml` and `release-android.yml`, moved out of `conventions.md`'s examples.
    - Apps call these workflows, pinned by commit SHA, and Dependabot bumps the pin.
    - Tests and deploys stay in each app, because they differ per app.
  - **Rules for every pipeline workflow:**
    - actions pinned by SHA, scanners pinned by digest;
    - least `permissions:` per job;
    - no `${{ }}` inside `run:`;
    - `persist-credentials: false`;
    - timeouts on every job;
    - no `secrets: inherit`;
    - scripts inlined, so the pin covers them too.
  - **A critical finding fails CI.** `security.yml` takes `fail-on: critical` by default. It uploads its summary first, then fails the job.
  - **factory-node's place.** It stops at being the control plane over this pipeline. It shows what only a view across workflows and repositories can show, and never redraws GitHub's own job graph or logs. Three milestones follow:
    - **FN7:** failed jobs and their first error, on the card;
    - **FN8:** what's running where, and the trail of a commit;
    - **FN8b** (added on 2026-12-04): the commit graph, an SVG drawn by hand with no library.
      - It draws the last 30 commits of the default branch, plus up to 10 open and 10 recently merged PRs. Each PR is a side lane with only its head commit.
      - Nodes are coloured by pipeline status, and carry the environment badges.
      - The token gains *Pull requests: read-only*. Without it, only the main lane is drawn, with a hint.
      - Rejected: drawing every commit of a PR (one more call per PR), drawing branches without a PR, and zoom or pan.
      - Its value is the CI and environment layer that GitHub's network graph lacks.
    - **FN9:** compliance with `pipelines` versions, and a security gate on buttons, with an admin override that requires a written reason.
  - **factory-node does not manage self-hosted runners.**
  - **Tomo moves first.** It is an Android app with a containerised server.
  - **Added while writing FN7:**
    - Only a run with `status == completed` and conclusion `failure` or `timed_out` asks for more. Every other run costs no call.
    - The extra calls are the run's jobs (`per_page=100`) and the annotations of the first failed job (`per_page=50`), through the ETag cache. Logs are never fetched.
    - The token needs **Checks: read-only** for the annotations. Without it, a 403 that is not the rate limit shows the job chips with a hint, and the rest still works.
    - The error line is the first `failure` annotation that is not GitHub's generic "Process completed with exit code N." line. The generic line is used only when it is the only one. The line is cut to 300 characters and followed by "+N more".
    - The memory cache is keyed by repository, run id and `run_attempt`, because a re-run of failed jobs keeps the run id. Only complete answers are kept; a hint or an error is asked again, so adding the permission needs no restart. At 500 entries the map is cleared.
    - The failure is a `failure` field added to the runs the existing endpoints return (card, App page, dispatch), filled by one helper. There is no new route and no new browser timer. A failed lookup fills `failure.error` and never fails the page.
  - **Added while writing FN8:**
    - **Deploy runs.** A run is a deploy when the first word of its `display_title` is `deploy` (any case).
      - It is *known* when the next two words are a lower-case environment (`^[a-z0-9][a-z0-9-]{0,31}$`) and a version (`^v?N.N.N$`). The rest (`request_id`) is ignored, so a deploy started by `push` still counts.
      - Anything else is *unknown environment*, counted and never guessed. The old example's `Deploy staging <id>` is unknown.
    - **Where each version is.** Everything comes from one read of the last 100 runs, all branches, through the ETag cache. There is no new kind of call. An environment's version is its newest **successful** deploy run.
      - A deploy older than those 100 runs does not show, and the page says so.
      - "N behind" is the deployed version's position in the releases FN4 reads (the newest 10), after trimming one leading `v`. When the version is not among them, it is left out rather than guessed.
    - **Commit trail.** It shows the 10 commits of the default branch whose newest run is newest. Steps run oldest first, which is the order of the pipeline. A label that ran twice on one commit shows its newest run only.
    - **Routes.**
      - One new route, `GET /api/apps/{id}/versions` (`view`).
      - Releases that cannot be read do not fail it: it answers `releases_error`, and "behind" is left out.
      - The card reads the same 100 runs for its environment line. If that read fails, the line is left out and the card still answers.
    - **The example `deploy.yml`** now takes a checked `version` input and uses the run-name `deploy <env> <version> <request_id>`. Its image version label is the version. Its placeholder deploy step reads inputs through `env:`, never `${{ }}` in `run:`.
  - **Added while writing FN9** (FN8b was skipped by the owner's choice and is not started):
    - **Compliance.**
      - **Finding calls.** Calls to `Sancaaa/pipelines` are found by a line match on `uses:` (plain, `- uses:`, or quoted). A commented line never matches. The owner/repo is compared case-insensitively, and the file must be a plain `.yml`/`.yaml` name.
      - **Version state.**
        - `current` or `behind` is decided by the **sha**: the pinned sha is compared with the commit that the latest `pipelines` release tag points to (`releases/latest`, then `commits/<tag>`). The `# vX` comment is for display only, because it can disagree with the sha.
        - A ref that is not a 40-hex sha is `not-pinned`.
        - When the latest release cannot be read, pinned calls are shown as `pinned`, without current or behind.
      - **Flags.** An app is flagged when it calls no `security.yml`, including an app that has no workflow files.
      - **The page** is `view`. It loads when opened, with no timer and nothing written to History. One app's error does not fail the page.
    - **Security gate.**
      - **Storage.** One migration, `buttons.gated`.
      - **Where it runs.** On the server, after the permission, strong-confirm and asked-value checks, and before the double-press check and the dispatch. A press of a button that is not gated reads no summaries.
      - **What it refuses.** A gated press is refused (409, `button.gate.refused` in History) when:
        - no tool has a summary;
        - a summary is refused or stale (FN5's `staleAfter`);
        - a summary has critical findings;
        - GitHub cannot be read. This is **fail closed**, because "could not check" must never read as "all clear".
      - **Tools without an artifact.** A tool with no artifact is not a problem by itself, because not every app runs every scan. If a tool's artifact expires (retention is 14 days) while the others stay fresh, the gate does not see it; the 8-day stale mark comes first.
      - **Override.**
        - Only an admin can override (`can(me, ActionManageGitHub)`); an operator who sends a reason gets 403, recorded.
        - The reason is one line of 10 to 500 characters, with no control characters.
        - `button.gate.override` records who, the reason, a snapshot of each tool's summary (state, critical count, `scanned_at`, artifact id) and the problems.
        - The line is written before the double-press check, so a press that then loses that race still leaves its override in History.
- **Why:**
  - A dashboard that copies GitHub's run view adds nothing. The value is what GitHub cannot answer for one repository at a time:
    - which version is where;
    - where a commit stopped;
    - which apps follow the standard;
    - whether a press is safe now.
  - One versioned pipeline means a security fix is made once and reaches every app as a bump PR, instead of being copied by hand.
  - The repository is public because nothing in it is secret, since secrets stay in each app. This also makes its Actions minutes free.
  - Runners are left out of factory-node for three reasons:
    - managing them needs the token's *Administration: write*;
    - headnode already watches them (D-83);
    - a self-hosted runner on a public repository can run a fork's code.
  - The gate is kept even though CI fails on critical findings, because CI cannot see a summary that is stale or missing.
- **Rejected:**
  - A job graph and live logs in factory-node. GitHub already does this, and logs are "not here, ever".
  - Generic `test` and `deploy` workflows in `pipelines`. They would be a pile of `if`s across Go, Gradle and Node, and across different targets.
  - A private `pipelines` repository. It needs an access setting and spends minutes, for no secret to protect.
  - Pinning apps by tag, because tags can be moved.
  - Runner management in factory-node.
  - DORA metrics for now. They are only meaningful after weeks of data.
- **Consequence:**
  - `conventions.md` shrinks to "call `pipelines`" plus the conventions factory-node depends on:
    - `request_id`;
    - the summary format;
    - the ignore file;
    - from FN8, the deploy `run-name:` format.
  - FN8 and FN9 wait until Tomo uses `pipelines`.
  - FN9 adds one column, `buttons.gated`, as a new migration.

---

### OD-28 — `factory-node` is hosted like the other tools at `factory.sanca.site`, reads GitHub with one token per account, and sends APK downloads straight from GitHub · accepted · 2026-12-03 · answers of the owner · roadmap `factory-node/docs/roadmap.md` · follows OD-25, OD-22
- **What:**
  - **Hosting, as headnode, `infra-node` and `orchestra-node`:** the same VPS; `127.0.0.1:8100` only; one more block, `factory.sanca.site`, in the VPS's one Caddy, with HSTS; a systemd unit running as its own user `factory-node`; the program at `/usr/local/bin/factory-node`; data at `/var/lib/factory-node` (`0700`). A `start.sh` like `infra-node`'s (`install`, `admin`, `caddy DOMAIN`, `status`, `logs`), whose `caddy` appends to an existing Caddyfile after a backup.
  - **Dependencies:** `golang.org/x/crypto` (bcrypt) and `modernc.org/sqlite`, the same two as `infra-node` (OD-06). GitHub is reached with `net/http` and `encoding/json`, artifacts opened with `archive/zip`. No `gh`, `git` or shell is run.
  - **GitHub accounts:** an `accounts` table, one row per resource owner (user or organisation), each with its own fine-grained token in `secrets/github-<account>.token` (`0600`). An app's owner picks the token. Only the personal account is used today, private repositories included.
  - **APK downloads:** the server asks GitHub for the release file and redirects the browser to the short-lived address GitHub answers with. The file never crosses the VPS, and the token never leaves the server. Every download is in History.
  - **Code copied, not shared,** from `infra-node`: login, sessions, `can()`, `security.go`, `service install`, History, and TOTP. Each copied file says where and when it came from.
  - **TOTP** is OD-22 as written, which already matches headnode's D-71; issuer `factory-node`.
  - **Three roles**, through one `can()`: **viewer** (sees everything, downloads release files), **operator** (also presses buttons marked `operator`), **admin** (also buttons marked `admin`, apps, buttons, tokens, users). A tester without a GitHub login is a viewer. Each button says which of `operator` or `admin` may press it, and may ask for the app's name to be typed (production).
  - **Reading GitHub:** `ETag` on every GET, a 10 s in-memory freshness, and no background poller: the browser refreshes only while its tab is visible.
  - **Added while writing FN2:**
    - The token is made with all of OD-25's permissions at once, Actions **read and write** included, although FN2 only reads, so FN3 does not need a new token.
    - One admin action, `github.manage`, covers both GitHub accounts and apps.
    - A failed GitHub call is answered to the browser as `502`, never `401`, because the page reads a `401` as "your session ended".
  - **Added while writing FN3:**
    - The double-press check and the new dispatch row are one SQL statement (`INSERT … WHERE NOT EXISTS`), so two presses at the same moment cannot both pass.
    - `request_id` is always sent, and reserved whatever its case. A workflow that does not declare it is refused by GitHub (`422`), and the button editor warns about it beforehand.
    - A press writes two History lines: `button.press` when it is pressed, and `button.run` when its run is found or not found (with the run's address).
    - At start, every dispatch still marked `dispatched` becomes `not_found`, whatever its age: the goroutine looking for its run died with the old process.
  - **Added while writing FN4:**
    - The Release button is an ordinary button with an asked `version` input. The editor's "Release" preset only fills the form, so there is no new kind of button and no migration.
    - Downloading needs `view`, so a viewer (a tester) can download.
    - The server asks GitHub for the file without following the redirect. It passes the address on only when it is `https` on `github.com`, `*.github.com` or `*.githubusercontent.com`. A `200` with the file itself is refused, never streamed.
    - The signed address is a short-lived credential, so it is never written to History or the log, and the redirect is sent with `Cache-Control: no-store`.
    - The example `release.yml` passes the typed version through `env:` and never pastes `${{ inputs.version }}` into a shell line, so a typed value cannot run as a command. It checks the pattern again and refuses a tag that already exists.
  - **Added while writing FN5:**
    - The artifact zip is fetched in two steps. The first goes to the API with the token, and its redirect is not followed. The second goes to the storage address in a new request with no `Authorization` header. This is done explicitly, not left to Go's redirect rules.
    - Storage hosts change, and nothing secret is sent to them. So there is no host allow-list, only `https` with no user info.
    - Size limits: 1 MiB for the zip, checked against `size_in_bytes` before downloading and again while reading. 64 KiB for `summary.json` once unpacked, to stop zip bombs.
    - `summary.json` is parsed strictly:
      - every field is required, so a missing count is not shown as zero;
      - unknown fields and trailing data are refused;
      - `tool` must match the artifact's name.
    - Two kinds of failure:
      - A *refused* artifact (the artifact's own fault) is remembered for its id and logged once.
      - A GitHub or network *error* is not remembered, so the next view tries again.
    - The cache has one entry per repository and tool, replaced when a newer artifact arrives, so it stays bounded.
    - The Security page is read when it is opened, with no refresh timer, because summaries change nightly. One failing cell does not fail the page. Reading writes nothing to History.
    - *Stale* means `scanned_at` is older than 8 days. The page shows the branch the summary came from, because summaries from any branch are accepted (a test branch is expected to show its own count).
    - The example `security.yml` follows these rules:
      - No third-party actions: scanners run from their official images at a pinned version, with a note to pin them by digest.
      - Each job writes `findings.json` (`[{id, severity}]`). One shared script, `.github/scripts/security-summary.sh`, applies `security-ignore.txt` and writes `summary.json`.
      - Every line of the ignore file needs an expiry date and a reason. A bad line fails the job.
      - Findings do not fail the job, so the summary is always uploaded. Gating is left to each app.
      - Android lint is read from its XML report, because SARIF cannot tell Fatal from Error.
  - **Added while writing FN6:**
    - The Secrets page is admin only (`github.manage`), because secret names describe the infrastructure and rotating them is an admin's job. Viewers and operators get 403.
    - The only call is `GET /repos/{o}/{r}/actions/secrets?per_page=100`, through the ETag cache. There is no call that sets or deletes a secret or fetches its public key. The decoder declares only `name` and `updated_at`.
    - Only repository secrets are listed: no environment or organisation secrets.
    - There is no paging. Past 100 secrets, the page says "first N of M".
    - A 403 that is not the rate limit means the token lacks *Secrets: read-only*. It is shown as a hint on that app's row, and the rest of the tool works without that permission.
    - *Old* means `updated_at` is more than 180 days ago. Nothing is stored, nothing is written to History, and the page has no refresh timer.
- **Why:**
  - The same hosting as the other tools means one Caddy, one way to install, update and back up, and nothing new to learn or open in the firewall.
  - Supporting organisations from the start costs one small table and a token file per owner, while adding it later would change how every GitHub call picks its token.
  - A redirect costs the VPS no transfer for large APKs, and GitHub's address expires within minutes and grants only that one file.
  - Copying keeps the tools independent (OD-23's reasoning): a change to one never breaks another.
- **Rejected:**
  - Streaming APKs through the VPS (every download crosses the VPS twice, for an address that already expires on its own).
  - One token for every owner (a fine-grained token cannot span a user and an organisation).
  - A module shared by the tools for login and TOTP.
  - A background poller (calls GitHub when nobody is looking).
  - A separate *tester* role (a viewer already sees and downloads releases and changes nothing).
  - Roles scoped to one app, for now (can come later, as in headnode).
- **Consequence:**
  - FN0 can start.
  - The DNS record `factory.sanca.site` must point at the VPS before `start.sh caddy`.
  - An organisation added later must allow fine-grained tokens in its settings, and may have to approve the token.
  - Workflows in private repositories use the account's free Actions minutes and storage; the nightly rescan (FN5) is the main recurring use.

### OD-27 — Backups run on each host with a ready-made tool, are installed by `infra-node`, are watched by headnode, and are stored away from the machine; there is no backup app · accepted as a plan · 2026-12-03 · asked for by the owner · storage target and key rules decided the same day
- **What:**
  - **Running.** Each host backs itself up with a ready-made backup tool, started by a local **systemd timer**. restic is the example in this entry; Kopia or Borg would do the same job. Because the timer is local, backups keep running when the VPS or headnode is down.
  - **Installing.** `infra-node` gets a `backup` role, applied per group like its other profiles. The role installs the tool and writes the timer, the paths, the pre-hooks for dumps, and the retention (for example `forget --keep-daily 7 --keep-weekly 4 --keep-monthly 6`).
  - **What is backed up, and how:**
    - **Databases** are dumped by a pre-hook before the backup runs: `pg_dump -Fc`, `mysqldump --single-transaction`, or `sqlite3 app.db ".backup <file>"` (safe while the app is running). A database inside a container is dumped through `docker exec`. The folder of a running database is never copied as it is.
    - **App files and Docker volumes** are backed up by their path on the host.
    - **Config:** back up data, rebuild config. Config written by Ansible is rebuilt by running the playbook again. `/etc` is still backed up because it costs little, as a safety net.
    - **Whole filesystems** only for virtual machines and containers, through Proxmox `vzdump` (`infra-node`, already on its After the MVP list).
    - **k3s** (etcd snapshots, data on persistent volumes) belongs to `orchestra-node`.
  - **Storage, away from the machine** and away from the VPS that runs the dashboards.
    - Hosts may **add** backups but not **delete** them: either an append-only target, or credentials without the right to delete.
    - Pruning (`forget --prune`) runs from one trusted machine that holds the delete credentials.
  - **Target, decided:** the owner's **Google Drive (2 TB, already paid)** as the main off-site copy, plus **a USB disk** on an existing machine at home for the small, critical data. AWS S3, Backblaze B2, Cloudflare R2, a Hetzner Storage Box and a dedicated backup machine were discussed. The owner has few machines and they all run apps, and the Drive space is already paid for.
    - **Through one gateway, never directly.** One existing machine runs `rclone serve restic --append-only --private-repos` with one user and password per host (`--htpasswd`). Data goes straight on to Drive, so the gateway needs no disk of its own.
      - Hosts use `rest:` repositories and reach the gateway through a headnode tunnel between hosts (M14), so its port is never public.
      - **Only the gateway holds the Drive token.** A host can add to its own repository but cannot delete, and cannot read another host's repository.
      - Pruning (`forget --prune`) runs on the gateway only.
      - The gateway runs where most hosts are: a machine at home if they are at home (backups then do not cross the VPS twice), the VPS if they are VPSes. It is the one machine that can delete backups, so it is kept as carefully as the data itself.
    - **The Drive side:**
      - **A separate Google account** only for backups, added to the owner's Google One family so that it uses the 2 TB. A leaked token then touches neither the owner's mail nor their own files, and a locked backup account does not lock the owner out of theirs.
      - rclone is set up with the **`drive.file` scope**, so it sees only the files it made.
      - restic uses a bigger pack size (`--pack-size 64`), so Drive holds fewer files and its API limits are reached less often.
      - Drive's trash and version history (about 30 days) are a small extra net, not a plan.
    - **The USB disk** holds database dumps, config and encrypted secrets, not large media. It is filled by a weekly `restic copy` from the Drive repositories, or by the hosts directly. It is there for the day the Google account is locked or Drive is unreachable, and it restores fast.
    - Any future target speaking the S3 API follows the same "add, not delete" rule: its credentials may delete only under restic's `locks/` prefix, with versioning or object lock on the bucket.
  - **Large media** (for example a music library): backed up like any files, encrypted like everything else, but expect no savings, because audio is already compressed and backups are about the size of the library. Only new files are uploaded after the first run. A library whose originals also live somewhere else may be backed up less often, while the app's database is backed up daily. Media kept in object storage is copied with bucket replication or versioning to another provider, not wrapped in restic.
  - **Keys:**
    - restic always encrypts, with a **repository password** (symmetric; no GPG to agree on). A restore needs two things: access to the storage, and that password.
    - **One repository per host, or per app.** Whoever has a repository's password can read all of it, so a shared repository would let one broken-into host read the others.
    - **One password per host**, added with `restic key add` and kept in `infra-node`'s ansible-vault (or in the secret manager of OD-26, if there is one). It is revoked with `restic key remove` if that host leaks.
    - **One recovery password per repository**, known to the owner only and kept **offline** (a password manager, and paper). Losing every password of a repository loses its backups.
    - **Very sensitive dumps** (a database with users' data) are encrypted before restic sees them, with an **`age` public key**: `pg_dump -Fc app | age -r <public key> > app.dump.age`. The private key is kept offline by the owner. A broken-into host can then write such dumps but not read old ones. These files cannot be deduplicated, so this is for small dumps only, never for media.
  - **Watching** is headnode's job. Each host's backup service is pinned as Watched (headnode's M16, D-82), and headnode's M15 alerts when it fails.
    - That does not catch a backup that **never runs** (a timer that was disabled, or a new host without the role).
    - Candidate for headnode, decided there and not here: a *stale* rule. For a Watched unit started by a timer, the agent reports when it last finished successfully, and the server alerts when that is older than N hours (26 hours for a daily backup).
  - **Restoring** is done by hand, through headnode's terminal, following a runbook. `infra-node` gets a **restore test** playbook (`restic check --read-data-subset`, then a restore into a temporary folder), run on a schedule. A backup that was never restored is not known to work.
- **Why:**
  - Each tool already owns one part of the job. `infra-node` puts the same thing on many machines. headnode knows whether something on a machine is failing, and is the one place that notifies (OD-23). The backup tool, which already does encryption, deduplication and retention well, does the rest.
  - Backups stored on the machine they protect die with it (a broken disk, a lost VPS, or an intruder who deletes them). Append-only storage keeps a broken-into host from erasing its own history.
- **Rejected:**
  - Backups run by headnode's agent. The agent is not root (D-48) and cannot read everything; headnode would hold storage credentials, schedules and retention; and a dead VPS would stop every backup.
  - A backup app of our own. A tool, a timer, an Ansible role and headnode's alerts cover the job. If a web view of snapshots is ever wanted, a ready-made one (Backrest, for restic) is run and linked.
  - Copying a running database's folder.
  - Keeping the only copy on the same machine or disk.
  - Every host using Drive directly through rclone. Each host would hold a token that can delete every backup, and with a full scope, the owner's own files too.
  - The owner's main Google account for backups.
  - AWS S3, for now. It costs several times more per terabyte, and a restore pays for egress. Its cold classes (Glacier) do not suit restic, which reads its own index.
  - GPG for restic's repositories (restic has its own encryption). `age` is kept only for the dumps above.
- **Consequence:**
  - Nothing is built. `infra-node`'s roadmap gets the `backup` role and the restore test as candidates, and headnode's roadmap gets the *stale* rule as a candidate.
  - The VPS itself (headnode's and `infra-node`'s databases, and their data folders) is backed up the same way, as one more host.
  - headnode's deploy checklist still says to stop the service before copying its database. `sqlite3 ".backup"` would remove that step; that is a headnode change, for the owner to take there.

### OD-26 — A self-hosted secret manager may come later, as a ready-made service beside the apps; no product is chosen yet · accepted as a direction · 2026-12-03 · asked for by the owner · follows OD-25
- **What:**
  - **Now**, secrets live in three places, with no running service:
    - GitHub Secrets for CI;
    - `infra-node`'s ansible-vault for machines and the apps' runtime secrets (OD-13);
    - optionally SOPS with age, inside a repository.
  - **Later**, a self-hosted secret manager may be added. Candidates are only named here (OpenBao, HashiCorp Vault Community, Infisical). The choice, comparing licence, API compatibility, maturity and documentation, is made in a later entry, when the need is real.
  - **Rules, whichever is chosen:**
    - It is a ready-made service, not something built here, and not part of any of the apps.
    - It listens on the VPS's loopback only, never on a public address. `infra-node` reaches it on loopback. Self-hosted runners and the k3s cluster reach it through headnode's tunnels between hosts (M14). GitHub-hosted runners therefore cannot use it.
    - **headnode does not use it.** headnode keeps its own secrets in `0600` files, so it keeps working, and alerting, while the secret manager is down or sealed.
    - `factory-node` holds no secret values either (OD-25).
    - Its unseal or master keys and its first admin credentials are kept offline.
    - It is backed up as OD-27 says, and a restore is tested.
  - **When to start** (any one is enough):
    - the same secret is copied into several places and rotating it hurts;
    - something encrypted files cannot give is wanted: short-lived SSH certificates for `infra-node` (a change to OD-09), database credentials created per use, an internal certificate authority, or GitHub OIDC so that self-hosted runners need no long-lived token in GitHub Secrets.
  - **Order, if started:** first key-value secrets read by Ansible, then k3s through the External Secrets Operator, then OIDC for self-hosted runners, and SSH certificates last.
- **Why:**
  - A running secret store is a single point of failure: after a restart it can be sealed until someone unlocks it, and deploys and applies fail meanwhile. It also needs its own backups and an offline copy of its keys.
  - For a few apps, encrypted files do the job with nothing to keep running.
  - Naming the candidates without choosing leaves the comparison for when there is a concrete use to judge them by.
- **Rejected:**
  - Building a secret manager.
  - Keeping secrets in `factory-node` or headnode (OD-25, headnode's D-83).
  - Exposing it on a public address.
- **Consequence:** nothing is built or installed. OD-25's rejected list points here for a self-hosted secret store.

### OD-25 — `factory-node`: one panel to run and watch GitHub Actions across the owner's repositories, while GitHub stays the engine and the store · accepted as a plan · 2026-12-03 · asked for by the owner · name chosen by the owner · pairs with headnode's D-83
- **What:** a new tool in `otherDashboard/`, named **`factory-node`** by the owner (it turns code into releases, and keeps the `-node` names of OD-24), for the owner's apps (private GitHub repositories). It is a **control panel and a view**: GitHub Actions does every build, test, scan, signing and deploy, and GitHub keeps the code, the runs, the logs and the release files. The tool only starts workflows and shows their results in one place. It is built in three stages, each one usable on its own:
  1. **Run (test and deploy).**
     - One card per app, with **pinned buttons**. A button is a repository, a workflow file, a ref and preset inputs, for example "Deploy app A to production".
     - Each card shows the latest runs of that app, read from GitHub.
     - **Run** calls `POST /repos/{owner}/{repo}/actions/workflows/{file}/dispatches`. It passes a `request_id` input that the workflow puts in its `run-name:`, so the tool can find the run its button started.
     - Logs are not copied: a run links to its page on GitHub.
     - Two deploys at once are prevented by the workflow's own `concurrency:` group, not by the tool.
  2. **Releases (Android APKs, and other release files).**
     - Building, **signing** and uploading to a GitHub Release all happen in Actions. The signing keystore lives in the repository's GitHub Secrets only.
     - The tool lists each app's releases (version, date, notes) and has a **Release** button that dispatches the release workflow with a version input.
     - It can **pass an APK download through** to a logged-in user of the tool. A private repository's release files otherwise need a GitHub login, and testers may not have one.
  3. **Security summary.**
     - Scans run inside the workflows with free command-line tools: `gitleaks` (secrets), `trivy fs` and `trivy image` (dependencies and images), and Android lint.
     - Each scan job uploads a **small JSON summary** as a workflow artifact: counts per severity, plus a link.
     - The tool shows one table, repository × critical/high/medium, from the latest summary of each.
     - **Scheduled rescans.** A scan at build time only knows the CVEs published by then, and a release that is already running can be hit by a new one next week. So each repository has a workflow on `schedule:` (nightly, for example) that runs `trivy image` on its latest released image and uploads the same JSON summary. The schedule lives in GitHub, not in the tool, and the table shows how old each summary is.
     - **Triage as code.** A finding judged harmless, or a risk accepted, is written in the repository's `.trivyignore` or `.gitleaksignore`, each line with a reason and an expiry date in a comment. The decision is then in git history, is reviewed like any change, and is applied by CI by itself. The tool only shows the counts per repository ("3 ignored, 1 expires this week"); it never stores a triage decision of its own.
     - This is deliberately **not** full vulnerability management (a state per finding, owners, deadlines, merging the findings of several scanners). If that is ever needed, a ready-made tool (Dependency-Track, fed by the SBOM from `syft`) runs next to it, and the tool only links to it.
     - **Secret inventory (optional).** A table of each repository's GitHub Actions secrets by **name and `updated_at`** (the API never returns values), to flag the ones not rotated for a long time. It needs the token's *Secrets: read* permission, which sees names only.
- **Rules:**
  - **Token.**
    - A **fine-grained personal access token**, limited to the selected repositories, with Actions read/write, Contents read (release files) and Metadata read, plus Secrets read only if the secret inventory is used. Nothing else.
    - It is kept by this tool's server only (write-only in its settings, a `0600` file in its data folder), **never by headnode**.
  - **The tool holds no secret values**, apart from its own token.
    - Build secrets (keystore, deploy keys, registry credentials) stay in GitHub Secrets; the tool never reads or replaces them.
    - Runtime secrets on servers (`.env` files, database passwords) belong to `infra-node`'s ansible-vault (OD-13), or to SOPS with age inside the repository.
    - Leaked secrets are caught by `gitleaks`: in the workflow (stage 3), and as a pre-commit hook on the developer's machine so they are stopped before a push.
  - **GitHub is read by polling**, with `ETag` (a `304` answer does not count against the rate limit). There is **no webhook** and no GitHub App, so the tool has no public endpoint without a login: the same reasoning as headnode's D-80.
  - **What the tool stores** is only its pinned buttons, its users and its audit ("who pressed what, with which inputs, which run it started"). Everything else is read from GitHub when it is shown.
  - **Login and audit** follow `infra-node`: bcrypt, cookie sessions, roles through one `can()`, and mandatory TOTP (OD-22).
  - **No notifications** (OD-23: headnode is the one place that notifies). headnode's read-only **Builds** (D-83) sends the alert when a run on a default branch fails.
  - **Links:** headnode's sidebar gets a third **Other dashboards** link, Factory-node, when the tool exists (D-81, D-83).
- **Why:**
  - The owner has several apps whose test and deploy workflows are started by hand. GitHub has no page that runs and shows workflows across repositories; `workflow_dispatch` gives a form only inside each repository.
  - Releases of Android APKs and a security view are the next steps, and both need the same "across repositories" view.
  - Keeping the work in GitHub means the tool never rebuilds what GitHub already does well (runners, logs, secrets, storage), so it stays small.
  - A separate tool, not a part of headnode: the Actions write token can start a deploy, so keeping it out of headnode means a leak of headnode does not become a leak of deploys. It also keeps headnode about machines (D-83).
- **Rejected:**
  - Building it inside headnode (the write token, and a second subject in one app).
  - A webhook receiver or a GitHub App (a public endpoint, a private key and JWT signing, for data that polling gets).
  - Copying or streaming logs (GitHub shows them).
  - Rerun and cancel buttons in stage 1 (a click on GitHub does it; can be added later if missed).
  - Storing APKs in the tool (GitHub Releases already stores them).
  - SAST, SBOM and vulnerability tracking written by hand (free CLIs in the workflow, and a ready-made tool if more is needed).
  - Triage decisions stored in the tool (they would sit apart from the code they are about, and CI would not apply them).
  - Storing or setting secrets from the tool, or a secret store inside it. A tool that can replace the keystore lets anyone who breaks into it sign APKs as the owner. A self-hosted secret store, if ever wanted, is a separate ready-made service (OD-26).
  - The cheaper bridge of an `ops` repository whose one dispatch workflow starts the others with `gh workflow run`. It is fine to use **until stage 1 exists**, but it scatters the results across repositories and gives nothing for stages 2 and 3.
- **Consequence:**
  - Nothing is built yet; this entry is the plan. When work starts, the tool gets its own folder, `docs/roadmap.md` (stages 1 to 3 as milestones) and its port, decided then.
  - Each app's repository has to follow a few conventions for the tool to work: a `workflow_dispatch` trigger with a `request_id` input used in `run-name:`; a `concurrency:` group on deploys; release workflows that attach the APK to a GitHub Release; scan jobs that upload the JSON summary; a scheduled rescan workflow; and ignore files whose lines carry a reason and an expiry date.
  - Images pushed to GHCR carry the `org.opencontainers.image.revision` and `version` labels, which headnode's Deployments (D-83) reads to show what runs where.
  - Some of GitHub's own security features (code scanning, part of secret scanning, artifact attestations) need a paid plan for private repositories. Stage 3's free CLIs do not depend on them.

### OD-24 — The tools are renamed: infra manager becomes `infra-node`, k3s manager becomes `orchestra-node` · accepted · 2026-12-03 · asked for by the owner · names used since OD-22 and OD-23; the rename itself is done later by each tool's own work
- **What:**
  - The two tools are named **`infra-node`** (was `infra-manager`: Ansible, Terraform, Proxmox) and **`orchestra-node`** (was `k3s-manager`: k3s). New text, decisions and headnode's links (D-81) use these names from now on.
  - When a tool is renamed, the name changes everywhere a person or the system sees it:
    - the folder (`otherDashboard/infra-node/`, `otherDashboard/orchestra-node/`);
    - the Go module path and its imports, `cmd/<name>`, the program and its build outputs;
    - the systemd unit, the service user where the tool has one (`infra-node`), the default data folder (`/var/lib/<name>`) and the installed program (`/usr/local/bin/<name>`);
    - the page title and texts;
    - the README and the docs.
  - The default ports do not change.
  - Older OD entries keep the names they were written with; they are history.
- **How it is done:** by each tool's own work, as a step of its own roadmap, not by headnode's sessions. Two rules for whoever does it:
  1. **Migrate an existing install, never lose its data.** A VPS that already runs the old name has a unit, possibly a user, and a data folder with the SSH key, `known_hosts`, the vault password, the Proxmox token and the database (`infra-node`), or the kubeconfig and users (`orchestra-node`). `service install` of the new name must stop and remove the old unit, carry the data folder over (or keep using it, said plainly), keep its owner and its `0700`/`0600` modes, and print what it did. `docs/deploy.md` gets the manual steps too.
  2. **Work in the main checkout, not in a git worktree.** `otherDashboard/` is ignored by headnode's git, so a worktree of headnode does not contain it. A first attempt on 2026-12-03 ran in a worktree and was stopped by a guard on the main checkout's `otherDashboard/`.
- **Why:** the owner's naming. `-node` names say what each one is in the set (headnode, infra-node, orchestra-node) rather than how it was first built ("manager"), and `orchestra-node` no longer ties the name to one Kubernetes distribution.
- **Rejected:** renaming only the page titles (two names for one thing: the program, the unit and the folder would still say `infra-manager`). Renaming from a headnode session (each tool's changes stay with that tool's decisions and roadmap).
- **Consequence:**
  - Until the rename is done, the folders, programs and services keep their old names, and the docs say so where it matters.
  - State as of this entry: in `infra-manager/`, `go.mod` already says `module infra-node` and every Go import uses `infra-node/…` (changed by that first attempt; consistent, and nothing else was changed). The next step of the rename starts from there.
  - `k3s-manager/` is untouched, apart from its README title already saying `orchestra-node`.
  - An install's Caddy block points at the port, not the name, so it keeps working through the rename.

### OD-23 — `infra-node` and headnode stay two apps, joined by convention: headnode's tunnels give `infra-node` its SSH reach, and links go both ways · accepted · 2026-12-03 · asked for by the owner · needs headnode's M14 (D-77, tunnels between hosts) and M15 (D-81, the links)
- **What:** the two apps share no database, no API and no users, and each keeps working without the other. They split the work: **headnode** reaches and watches machines (terminal, files, screen, Docker, tunnels, alerts), **`infra-node`** changes them the same way at scale (profiles, patching, playbooks, Proxmox through Terraform). Rule of thumb: headnode for what a machine is doing *now*, `infra-node` for what it *should be*. They meet in three places only:
  1. **SSH through headnode's tunnels.** The VPS that runs both is enrolled in headnode as a host. For each machine that `infra-node` configures, a headnode tunnel between hosts carries its SSH: `VPS:122xx → <machine>:22`, with the tunnel's note set to `ssh for infra-node`. In `infra-node` that machine is added with address `127.0.0.1` and port `122xx`. The `122xx` range is a convention, nothing enforces it.
  2. **The same host name in both apps**, kept by hand. It is what the links match on; nothing is synchronised.
  3. **Links.**
     - headnode gets, per user, an `infra-node` URL and an `orchestra-node` URL on its Profile page (headnode's D-81). It then shows them in its sidebar, and on a host's page **Open in infra-node** (`<url>/#/hosts?q=<host name>`) and **Add to infra-node** (`<url>/#/hosts/add?name=<host name>&address=127.0.0.1&port=<tunnel port>`, offered for a tunnel whose source is the VPS).
     - `infra-node` gets a headnode URL in Settings, **Open in headnode** on a host row (`<url>/#/hosts?q=<host name>`), and an Add host dialog that can be **filled from those query values**. They only fill the form: nothing is sent until the person presses Add host, and every value is checked exactly as if it had been typed.
  - **Notifications live in headnode only**, because only headnode knows every machine's state from its agents' heartbeats. `infra-node` drops "Notifications (Telegram or email)" from its After the MVP list; its runs and refusals stay in its History.
- **Why:** the two reach machines in opposite ways. headnode's agent dials out, so it works behind NAT. `infra-node` dials in over SSH, so the VPS must reach every host's port 22, which its own docs left as "something to sort out" (a VPN, a firewall rule). A headnode tunnel removes that problem without one line of `infra-node` code changing: `infra-node` sees an SSH server on the VPS's loopback, and its trust on first use stores the key per `[127.0.0.1]:port`, so a port pointed at the wrong machine by mistake is refused as a changed host key. Keeping them apart keeps each one small enough to read, and keeps their decisions apart (D-xx and OD-xx). Links cost a URL and give the one thing a shared app would give day to day: moving from an alert to the fix in one click.
- **Rejected:**
  - Merging the two into one app (two ways to reach a machine, Terraform and Ansible inside headnode, one decision log for both).
  - One login for both (an identity provider or a shared user table is the coupling this avoids; sessions last 7 days in each, so it is one login a week per app).
  - `infra-node` creating its tunnels through headnode's API (an API between them, and credentials of one app kept by the other).
  - A WireGuard or other VPN between the VPS and every lab network (one more thing to run and break, for what a tunnel already carries).
  - Command presets and bulk commands in headnode (that is `infra-node`'s **Run a command** and playbooks).
- **Consequence:**
  - Until headnode's M14 is built, `infra-node` still needs direct SSH reach.
  - `infra-node`'s check every minute goes through the VPS's relay; it is small.
  - When a tunnel is down, the host is offline in `infra-node` too, and the alert comes from headnode.
  - Any process on the VPS can open those loopback ports, but it still needs `infra-node`'s key to log in.
  - Two logins, two TOTP codes.
  - A renamed host breaks its links until it has the same name in both.
  - The `infra-node` items above (the headnode URL setting, Open in headnode, Add host filled from the URL) are planned, not built; they are on its roadmap's After the MVP list.
  - The tool is called **`infra-node`** from here on. The folder, the program and the service are still named `infra-manager`, and renaming them is a separate change (a new data folder and unit name to migrate), decided in OD-24.

### OD-03 — Drill trainer (`drill-trainer`): drills as embedded JSON folders, stdlib only, read-only without `-lab` · accepted · 2026-11-28 · plan `plans/02-drill-trainer.md`
- **What:**
  - **A new Go module `otherDashboard/drill-trainer/`**, binary `drill-trainer`, default `127.0.0.1:8090`, no dependency outside the standard library (no `go.sum`).
  - **A drill is a folder** `drills/<id>/` (`drill.json`, `files/`, `broken/`, `solution.md`, optionally `scripts/`) compiled in with `go:embed`. `drill.json` is JSON read with `encoding/json` and `DisallowUnknownFields`, so a typo in a field name is a load error and not a check that silently passes. Every drill is validated at start and in a test (`TestEmbeddedDrillsAreValid`): id equals folder name, paths stay inside the workspace (no `..`, no absolute path, no `\` or `:`), only known tools in `requires`, only lab ports (18000–18999, SSH 12200–12299, each port in one drill only, so a mock exam of three drills never collides), hints in the roadmap order (status, config, network, logs), no shell (`sh`, `bash`, ...) as the program of a `run` step or check, `http` checks only to `127.0.0.1`/`localhost` on a lab port, `kube` checks must contain `get`, and a Compose file must say `name: drill-<id>`.
  - **Steps and checks are the kinds of the plan**: steps `copy`, `run`, `write`, `chmod`, `chown`, `script`, `remove_workspace` (plus `timeout_seconds` and `ignore_error`); checks `http`, `run` (with `twice` for idempotency), `file`, `kube`. The only addition to the plan is `wait_seconds` on `http` (a restarted container needs a moment). Commands come only from the embedded files, arguments always separate. The `script` step runs an embedded shell file as `bash -e -c <text>`; it exists because `go:embed` skips `.git` folders, so the Git drills must build their repository with a script.
  - **Read-only without `-lab`**: Start, Check, Reset and the mock exam answer 403 with the reason, and no workspace is created. Drills, symptoms and solutions can be read. With `-lab` a drill only touches `<lab-root>/<id>/`, `drill-<id>` Compose projects and namespaces, and its ports.
  - **One run at a time** (a mutex in `Trainer`, like k3s manager's tasks): a single drill or one mock exam. Start refuses while another run exists. The timer runs on the server and starts when the lab is ready, not when Start is pressed. The run is kept in memory: a restart of the trainer forgets it (Start and Reset clean a drill's leftovers first).
  - **Progress** is one JSON file (`<data>/progress.json`, written to a `.tmp` file, synced and renamed). A corrupt file is moved to `.bad` and the trainer starts empty. The solution of a drill is sent to the page only after a solve or a give-up (or always in read-only mode). Unsolved drills of a mock exam count as given up when the exam ends, so their solutions can be read.
  - **The UI is a copy of k3s manager's** (`style.css` tokens, `h()`, `runTask`/`streamTask`, `copyButton`, `sse.go`, `security.go`, the Commands switch), as the plans' README says: the apps are separate modules on purpose. Pages are drawn once per visit and after an action, never by a poll, because a poll would wipe the commands being copied; only the timer ticks. `security.go` is simplified (no reverse-proxy headers: the trainer is reached through an SSH tunnel).
- **Why:**
  - The exam is practical, and the drill is the thing to practise: a lab that breaks, an objective that a program can check, a timer, and hints that name a command but not the answer.
  - JSON in embedded folders keeps the program one file to copy to the VM, needs no YAML library, and makes every drill file testable without Docker.
  - A program that breaks things on purpose must be unable to break anything else: a fixed workspace, fixed names, fixed ports, and a read-only default.
- **Rejected:**
  - **YAML for `drill.json`:** needs a library (the plan asks for stdlib first), and JSON with `DisallowUnknownFields` already catches typos.
  - **An in-browser terminal in the trainer:** the exam is done in a real shell, so the trainer has none. The person uses SSH or headnode's Shell tab.
  - **Running drill commands through `sh -c`:** forbidden by the rules. The `script` step is the one narrow exception, with text that is part of the program.
  - **Persisting the run in progress:** a half-built lab after a crash is cleaned by the next Start or Reset anyway, so a second file would only add a way to get out of step.
- **Consequence:**
  - The first batch is the seven ★ drills (`nginx-502`, `db-host-localhost`, `ssh-key-refused`, `rollback-by-sha`, `playbook-always-changed`, `k8s-image-pull`, `git-merge-conflict`). The others of the catalog are added one folder at a time with no change to the engine, except where a drill needs a new kind of step or check.
  - Whether each drill can really be fixed by hand, and whether Reset leaves nothing behind, is checked on the VM (README, "Tests"); the Go tests cannot do it.
  - The Linux-only parts (file owner checks) sit behind a build tag with a Windows stub, so the program builds and its tests run on a Windows laptop.

### OD-22 — Mandatory RFC 6238 TOTP authentication for all users in `infra-node` and `orchestra-node` · accepted · 2026-11-24 · follows OD-08, OD-17, OD-21 and headnode's D-71
- **What:**
  - **Stdlib-only TOTP (`internal/store/totp.go` in both apps):** RFC 6238 HMAC-SHA1, 6 digits, 30 s step, ±1 step skew window, 160-bit unpadded Base32 secret (`crypto/rand`), constant-time code comparison, zero new Go dependencies. Issuers match the dashboard identities (`infra-node`, `orchestra-node`).
  - **Schema (SQLite migrations on `users`):** adds `totp_secret TEXT NOT NULL DEFAULT ''`, `totp_enabled INTEGER NOT NULL DEFAULT 0`, and `totp_last_step INTEGER NOT NULL DEFAULT 0`. `totp_secret` is never serialized in user/profile API responses or written to logs/audit.
  - **Mandatory two-step login on `POST /api/login` (`Cache-Control: no-store`):** after verifying username, enabled status, and bcrypt password (so wrong credentials never reveal OTP status):
    - Unenrolled users (`totp_enabled == 0`, including upgraded accounts, newly created accounts, and post-reset accounts) receive `{"totp_setup": true, "secret": "<BASE32>", "otpauth_uri": "otpauth://..."}` with no session cookie, enroll in any authenticator app using the copyable Base32 key or `otpauth://` URI (no QR code library), and submit a valid 6-digit `code` to activate `totp_enabled = 1`.
    - Enrolled users (`totp_enabled == 1`) receive `{"totp_required": true}` when `code` is omitted, then resubmit with `code`. Atomic SQL (`totp_last_step < ?`) rejects replayed codes within the same or older 30 s window. Wrong/replayed codes count against the per-IP login rate limiter; step-1 prompts (`code == ""`) undo only the current pre-check without clearing earlier failed attempts.
  - **Recovery & reset:** `POST /api/users/{id}/totp-reset` (admin only, refuses self with `409`), `POST /api/me/totp/reset` (any logged-in user, requires current password + current replay-checked code), and CLI recovery (`infra-manager user totp-reset` / `cplane-manager user totp-reset`). Every reset clears `totp_secret`/`totp_enabled`/`totp_last_step` and revokes all active sessions so the user re-enrolls on next login.
- **Why:**
  - Both dashboards sit on the public internet behind Caddy with root/infrastructure-control privileges; single-factor password login is insufficient if a password is leaked or phished.
  - Making TOTP mandatory for all users keeps the flow uniform (no separate "opt-in vs enforced" code paths) while first-login enrollment prevents locking out existing accounts or scripting `user create`.
  - Base32 secret + `otpauth://` URI works with every authenticator app without shipping a QR encoder or leaking secrets to third-party QR endpoints.
- **Rejected:**
  - **External auth proxy (Authelia/Authentik) in front of Caddy:** adds another moving service and RAM overhead on a small VPS, breaks standalone single-binary deployment, and causes double logins without trusted-header refactoring.
  - **Multi-code printed recovery sheets:** adds extra table/hashing complexity when VPS operators already have admin UI reset and SSH CLI `user totp-reset`.
- **Consequence:**
  - Existing users upgrading to this version are prompted once on their next login to add the Base32 secret / `otpauth://` URI to their authenticator app and confirm with a 6-digit code.
  - Because TOTP secrets are verified via HMAC on the server, database file permissions (`0600` inside `0700` data dir) remain the security boundary for `totp_secret`.

### OD-21 — `k3s-manager` K6–K7 plan: SQLite (`modernc.org/sqlite`), 3-tier RBAC while keeping `User=root`, Users/Profile UI, port `127.0.0.1:8085`, and `kubectl` stub tests · accepted · 2026-11-22 · roadmap `k3s-manager/docs/roadmap.md`, K6 & K7 · follows OD-17, OD-18, OD-19, OD-20
- **What:**
  - **SQLite persistence (K6):** approve adding `modernc.org/sqlite` (the same pure-Go driver used by `headnode` and `infra-manager`) to replace `auth.json` and size-rotated `audit.log` with `<data>/k3s-manager.db` (`WAL`, `busy_timeout(5000)`, `foreign_keys(1)`, `SetMaxOpenConns(1)`) holding `users`, `sessions`, and `audit_log`.
  - **Keep `User=root` + add 3-tier global RBAC (K6):** retain `User=root` on `cplane-manager.service` (needed for `systemctl`, `/etc/rancher/k3s`, and k3s install/upgrade/uninstall) and restrict access via a single permission table (`viewer < operator < admin`) matching `infra-manager`, plus web UI **Users** (admin) and **Profile** (self password + session revocation) pages.
  - **Ecosystem parity for `k3s-manager` only (K6):** bump `go.mod` to Go `1.27.4`, move from `log.Printf` to `log/slog`, add graceful `SIGINT`/`SIGTERM` shutdown, and move default `-addr` from `127.0.0.1:8080` to `127.0.0.1:8085` (leaving `headnode` untouched at `:8080` and `infra-manager` at `:8095`).
  - **Polling & testing without `client-go` (K7):** reduce Overview subprocess storm via endpoint consolidation / calmer polling cadence and add a lightweight stub `kubectl` test harness for `internal/k3s` and `handlers_kube.go`, followed by live VPS verification of K1–K6 (including `ProtectKernelTunables=true`).
- **Why:**
  - Moving `users`, `sessions`, and `audit_log` to SQLite removes cross-process CLI/server lost-update races without custom OS file locking, lifts the 1 MB scanner / 20 MB rotation limits on audit logs, and makes Users/Sessions/RBAC straightforward.
  - Keeping `User=root` avoids complex `sudoers` setups that add operational fragility while still exposing root via the installer; global 3-tier RBAC ensures viewers and day-to-day operators cannot touch host/cluster-root endpoints.
  - Moving `k3s-manager` to `:8085` prevents default port collision when running alongside `headnode` (`:8080`) and `infra-manager` (`:8095`).
  - Keeping `kubectl` CLI instead of `client-go` preserves exact Show-Command mode and keeps the codebase small and readable (YAGNI).
- **Rejected:**
  - **Keeping flat `auth.json` + `audit.log` with manual `flock`:** grows fragile once web UI user/session management and audit querying are added.
  - **Non-root service + custom `sudoers` rules:** extra deploy complexity for marginal boundary gain while k3s installer and `systemctl` remain inside the dashboard.
  - **Migrating to Kubernetes `client-go`:** huge dependency tree and breaks the 1:1 Show-Command transparency that `k3s-manager` is built around.
- **Consequence:**
  - `k3s-manager` gains one approved dependency (`modernc.org/sqlite`, already used in `headnode` and `infra-manager`), keeping `CGO_ENABLED=0` static builds intact.
  - Existing deployments upgrading to K6 will migrate default port references from `127.0.0.1:8080` to `127.0.0.1:8085` (in `Caddyfile`, systemd unit, and docs) and import existing `auth.json` users on first start.

### OD-20 — `k3s-manager` K5: `flannel-backend: wireguard-native` for public VPS + NAT workers, optional `--node-external-ip`, WireGuard status from node annotations, and TCP-gated SSH join · accepted · 2026-11-22 · roadmap `k3s-manager/docs/roadmap.md`, K5 · follows OD-19
- **What:**
  - **Public VPS install (`internal/k3s/install.go`):** **Install for a public server** now writes `flannel-backend: "wireguard-native"` alongside `node-external-ip`, `tls-san` (IP + domain) and `disable: ["traefik"]`. All cross-node pod traffic is encrypted in-kernel over a single UDP port (`51820/udp`), and workers behind NAT dial out to the VPS without opening inbound ports at home.
  - **Worker join script (`internal/k3s/install.go`, `web/static/app.js`):** adds optional `external_ip`. When set, the join script appends `--node-external-ip=<ip>`; when empty, it omits the flag and adds a clear note that the worker is behind NAT and dials out over `6443/tcp` and `51820/udp`. `ControlPlaneIP` now accepts a DNS domain name as well as an IP.
  - **Nodes page (`internal/k3s/nodes.go`, `web/static/app.js`):** `Node` includes `external_ip` (from `status.addresses`) and `wireguard` (`"up"` when `flannel.alpha.coreos.com/backend-type` is `wireguard`/`wireguard-native` and `flannel.alpha.coreos.com/backend-data` has a non-empty `PublicKey`, `"down"` when configured without a key, `""` otherwise). Displayed cleanly on the Nodes page.
  - **TCP-gated SSH join (`GET /api/workers/reachable`, `internal/k3s/ssh.go`, `web/static/app.js`):** `CheckSSHReachable` runs a 2-second TCP dial against the validated worker IP and SSH port. The Add worker dialog keeps **Join over SSH** hidden unless the worker's SSH port is reachable from the server; otherwise only the pasteable join command is offered.
  - **Documentation (`docs/deploy.md`):** adds a section for joining a home / Proxmox worker behind NAT (outbound `6443/tcp` and `51820/udp` are enough) and states the two-NAT-sites limit plainly.
- **Why:**
  - `wireguard-native` is built straight into k3s's Flannel and the Linux kernel (5.6+), requires no extra daemon or account, encrypts pod traffic across the public internet, and works across NAT when the control plane has a public `node-external-ip`.
  - Gating SSH join on a quick TCP probe avoids presenting a broken SSH form for home workers behind NAT that the VPS cannot reach.
- **Rejected:**
  - **VXLAN over the internet:** k3s's default VXLAN backend sends pod traffic unencrypted and requires `8472/udp` open in both directions, which fails for NAT-ed home workers and exposes cluster traffic.
  - **A separate VPN such as Tailscale:** adds another agent, account/coordination server and configuration step to install and maintain on every node when k3s already ships native WireGuard.
- **Consequence:**
  - Pods on two separate NAT-ed sites cannot talk directly to each other (neither has a public endpoint); each NAT-ed worker communicates with the VPS and its pods cleanly.
  - Proxmox LXC workers require the `wireguard` kernel module loaded on the Proxmox host (`modprobe wireguard`).

### OD-19 — `k3s-manager` K4: loopback `-addr` default, Caddy proxy trust limited to loopback, root service with minimal hardening, Caddy-or-Traefik public VPS install, and HTTPS-only SSH join · accepted · 2026-11-22 · roadmap `k3s-manager/docs/roadmap.md`, K4 · follows OD-17 and OD-18
- **What:**
  - **Listen address (`cmd/server/main.go`, `internal/service/service.go`):** replaced `-host`/`-port` with `-addr` (default `127.0.0.1:8080`), written into `/etc/systemd/system/cplane-manager.service`. Non-loopback bindings log a warning. Binary copy in `-service install` writes to a temp file and renames atomically so live upgrades never fail with "text file busy".
  - **Root systemd unit with safe hardening:** runs as `User=root` (needed for `systemctl` on k3s, `/etc/rancher/k3s` and the installer) with `PrivateTmp=true`, `NoNewPrivileges=true` and `ProtectKernelTunables=true`. `README.md` and `docs/deploy.md` state plainly that the login protects root on the VPS.
  - **Behind Caddy (`internal/web/auth.go`, `security.go`):** `X-Forwarded-For`, `X-Forwarded-Proto` and `X-Forwarded-Host` are believed **only** when the TCP peer is loopback (`127.0.0.1` / `::1`). `clientIP` feeds both the login rate limiter and `audit.log`; `sameOrigin` compares `Origin` against the public host name.
  - **HTTPS-only SSH join:** `POST /api/workers/ssh-join` checks `isSecureOrLocal(r)` and refuses (`403`) plain HTTP from anywhere except direct `127.0.0.1` / `::1` (and refuses proxied `X-Forwarded-Proto: http`).
  - **Caddy or Traefik, not both (`internal/k3s/install.go`, `cluster.go`, `web/static/app.js`):** **Install for a public server** writes `node-external-ip`, `tls-san` (both public IP and domain), `disable: ["traefik"]`, and forces Proxmox `LXC` off; the Install dialog lists the required firewall ports. `Status()` reads the DNS name from `tls-san` (`public_domain`) so **Download kubeconfig** offers the domain by default. The **Deploy** page adds `NodePort` mode (with the Caddy `reverse_proxy` snippet) and shows a notice + one-click switch to `NodePort` when Ingress is chosen while Traefik is off.
  - **Deployment files:** `deploy/Caddyfile` (reverse proxy + HSTS), `start.sh` (`install`, `admin`, `caddy DOMAIN`, `status`, `logs` copied and adapted from infra manager), and `docs/deploy.md` (VPS >= 2 GB RAM, DNS, firewall table, updating, removing).
- **Why:**
  - Listening on `127.0.0.1:8080` behind Caddy keeps the dashboard off the public interface and gives automatic TLS without managing certificates in Go.
  - Turning Traefik off on a VPS avoids a port 80/443 collision with Caddy while keeping app publishing simple (`NodePort` + one Caddy block).
- **Rejected:**
  - **Running the dashboard behind k3s's Traefik as an Ingress:** requires a selectorless Service pointing at the host and an in-cluster certificate manager, and breaks access to the dashboard when k3s is stopped or being installed.
  - **Strict `ProtectSystem=strict` / non-root service user:** would break k3s install, upgrade, uninstall and `systemctl` management.
- **Consequence:**
  - CLI callers previously using `-port` / `-host` use `-addr host:port` instead (`127.0.0.1:8080` by default).
  - Caddy must run on the same VPS (`127.0.0.1`) so `X-Forwarded-*` headers are trusted.

### OD-18 — `k3s-manager` K3: size-rotated JSONL `audit.log`, single middleware for POST/DELETE, task start/end via `sseWriter`, and the Audit page · accepted · 2026-11-22 · roadmap `k3s-manager/docs/roadmap.md`, K3 · follows OD-02 and OD-17
- **What:**
  - **Append-only JSONL log (`internal/audit`):** writes one JSON object per line (`time`, `user`, `ip`, `action`, `status`, `detail`, `commands`) to `<data>/audit.log` (mode `0600`). Rotates by size (`5 MB` per file, keeping `audit.log.1` through `audit.log.3`) under one mutex so the log cannot fill the disk. `Recent(limit, filter)` reads newest-first across `audit.log` and rotated backups with case-insensitive substring matching.
  - **One middleware for mutations (`AuditMiddleware`):** wraps `mux` inside `RequireAuth(Secure(AuditMiddleware(mux)))` with a small `auditWriter` implementing `http.Flusher` and `Unwrap`. Every `POST` and `DELETE` is logged automatically with its HTTP outcome and the sanitized `k3s.Commands` already collected by `writeResult` and `ExecPod`, without editing each handler.
  - **Tasks and auth events:** `stream()` logs a `(start)` entry when a task begins and an `(end)` entry when it finishes, capturing every sanitized `"$ ..."` command line that `sseWriter` already prints to the stream. `Login` logs `ok` and `refused` (never recording the typed username on wrong credentials, and skipping `429` rate-limited bursts so a flood cannot rotate out real entries); `Logout` logs `ok`.
  - **No secrets in the log:** request and response bodies are never logged; only sanitized `k3s.Commands` (Secret values replaced with `<value>`, join token replaced with `<token>`, no SSH password) and short error messages reach `audit.log`.
  - **API & UI:** `GET /api/audit?q=&limit=` (protected by `RequireAuth`) feeds the **Audit** page (`#/audit`) with newest-first entries, status dots, commands, client address, and a filter box.
- **Why:**
  - Reusing the sanitized `k3s.Commands` (OD-02) and `"$ "` task lines in one middleware and `sseWriter` guarantees every current and future mutation is audited and obeys the exact same secret-redaction rules.
  - Size-rotated JSONL needs zero external dependencies and is trivially inspectable with `jq` or `grep` on the VPS.
- **Rejected:**
  - **Adding SQLite for the audit log:** JSONL with size rotation matches K3's spec and avoids introducing a database dependency.
  - **Logging `429` rate-limited login retries:** a brute-force script could otherwise rotate legitimate entries off disk.
- **Consequence:**
  - Maximum disk usage is bounded (~20 MB across active log + 3 backups); entries older than that are pruned on rotation.

### OD-17 — `k3s-manager` K2: JSON user/session file, default-deny `/api/*` middleware, copied infra-manager login & limiter, and password re-check for token and kubeconfig · accepted · 2026-11-22 · roadmap `k3s-manager/docs/roadmap.md`, K2 · follows OD-01, OD-02 and OD-08
- **What:**
  - **Users and sessions (`internal/auth`):** stored in one JSON file, `<data>/auth.json` (`-data`, default `/var/lib/cplane-manager`, folder `0700`, file `0600`), written to a temporary file and atomically renamed. One role: everyone logged in can manage the cluster. Accounts are managed from the CLI (`cplane-manager user create`, `user passwd`, `user disable`, `user list`), asking for the password twice on a terminal without echo (same stdlib `stty` / `SetConsoleMode` helper as OD-08, no `x/term` dependency), or reading one line from a pipe. Passwords are 10 to 72 bytes, hashed with `golang.org/x/crypto/bcrypt` (already in `go.mod`). Every store call reads from disk under a mutex so CLI `user passwd` and `user disable` take effect immediately in an already-running server without a restart.
  - **Sessions and cookie (`internal/web/auth.go`):** `POST /api/login`, `POST /api/logout`, `GET /api/me`. Random 256-bit token in cookie `cplane_session` (`HttpOnly`, `Secure` always, `SameSite=Strict`, same as OD-08); only its SHA-256 hex digest is stored in `auth.json`. Absolute 7-day lifetime, no renewal; `user passwd` and `user disable` immediately delete all sessions for that user.
  - **Default-deny middleware (`Handler.RequireAuth`):** one middleware wraps the whole router (`RequireAuth(Secure(mux))`). Every `/api/*` request except `POST /api/login` — including tasks and unknown `/api/*` paths — answers `401` without a valid session cookie. Placing `RequireAuth` outside `Secure` ensures unauthenticated curl calls without an `Origin` header still answer `401`, while `POST /api/login` and all authenticated mutations still go through `Secure`'s same-origin check. Static files outside `/api/` pass through so the browser can render the login form.
  - **Brute-force protection (`internal/web/ratelimit.go`):** copied from infra manager (OD-08): per client IP, 3 free wrong passwords, then 1 s doubling to 15 minutes (`429` with `Retry-After`), dummy bcrypt for unknown users, at most 4 concurrent bcrypt checks. Reused keyed by `"user:<name>"` on password re-checks.
  - **Re-authentication for cluster-admin credentials:** `POST /api/cluster/token` and `POST /api/cluster/kubeconfig` take the current user's password in a JSON body (moved from `GET` so passwords never appear in URLs or logs) and verify it via `confirmPassword`. A wrong password returns `403` (not `401`) so the browser keeps the session open and displays the error inside the dialog.
  - **UI (`web/static/`):** centered login form (sidebar hidden via `body.logged-out`), username and **Log out** button in the sidebar footer, and any `401` from `api()`, `fetchJSON()`, `streamTask()` or kubeconfig download returns immediately to the login form and stops background polling.
- **Why:**
  - A single JSON file with atomic temp-file rename avoids adding SQLite (`modernc.org/sqlite`) to `k3s-manager` when there are only a handful of CLI-managed users and sessions and no concurrent write-heavy tables (K3's audit log is append-only JSONL).
  - Reading `auth.json` on each store call keeps CLI `user passwd` / `user disable` in sync with the running server without IPC, reloads, or file watchers.
  - Copying infra manager's `auth.go`, `ratelimit.go`, and `password*.go` keeps `k3s-manager` an independent Go module with zero new dependencies.
- **Rejected:**
  - **Adding SQLite (`modernc.org/sqlite`):** unnecessary dependency and schema migration machinery for a small user/session list.
  - **Keeping `GET /api/cluster/token` and `GET /api/cluster/kubeconfig` with a password header or query string:** passwords in query strings leak into logs and browser history; `POST` with JSON is standard and already protected by `Secure`'s same-origin check.
  - **Refusing root in `user create` (unlike infra manager OD-08):** `cplane-manager` runs as root on the control plane (it manages `k3s` and `/etc/rancher/k3s`), so root is the expected user.
- **Consequence:**
  - `GET /api/cluster/token` and `GET /api/cluster/kubeconfig` are now `POST` endpoints requiring `{"password": "..."}` (and `"server"` for kubeconfig).
  - The login rate limiter lives in memory and resets on restart; trusting `X-Forwarded-For` from Caddy comes in K4.
  - Existing deployments must run `cplane-manager user create <name>` before anyone can log in.

### OD-16 — `infra-manager` IM9: nightly profile compliance check via `--check --diff`, unified scheduler in `RunMonitor`, and the full Overview with one Next step card · accepted · 2026-11-22 · roadmap IM9 · follows OD-04, OD-11 and OD-15
- **What:**
  - **Compliance check** (`POST /api/compliance/check`, operator+; plus nightly in `RunMonitor`): runs `ansible-playbook site.yml --check --diff` under `ansibleMu` against every host whose profile is applied and has sudo. Any host with changed tasks becomes `configDrifted` (`"drifted"`) with the exact per-role task list and file diffs attached, shown on **Hosts** and **Overview** with a **Fix** button (reusing the existing `POST /api/configure` `apply` flow, which clears the host's drift on success).
  - **Scheduler** (`GET /api/schedule`, viewer+; `POST /api/schedule`, admin): `RunMonitor` tracks last run, next run, running state and last result for all three background checks (`health` every minute, `drift` every 15 minutes, `compliance` nightly at the `HH:MM` local time saved in `settings` under `schedule.compliance_time` and `schedule.compliance_enabled`, default `03:00`). Changing the time in **Settings** immediately re-arms the compliance timer via `schedWake` and writes `schedule.update` to History.
  - **Full Overview** (`GET /api/overview`): adds profile drift count + diffs, Proxmox drift count + sentences, scheduled checks (last/next run), recent operational runs (filtered from `history`), and one **Next step** card computed by a pure, unit-tested `pickNextStep` function (security alerts → unreachable hosts → failed config → profile drift → Proxmox drift → pending machine changes → waiting config → failed services → reboots → updates → all clear). Both kinds of drift sit at the top of the page above the fold.
- **Why:**
  - Keeping compliance drift in memory (like `lastDrift` in OD-04/OD-15) and storing the nightly time in the existing `settings` table avoids new SQLite migrations while surviving restarts for configuration.
  - Filtering `history` for `last_runs` avoids duplicating run records in a second table.
  - Putting the nightly timer inside `RunMonitor` keeps all background scheduling in one loop without a cron dependency.
- **Rejected:**
  - **A separate Fix endpoint:** Fix is just applying the host's profile (`POST /api/configure` `mode: "apply"`), so reusing it keeps one audited live-log path.
  - **Persisting compliance diffs in SQLite:** drift describes the current state of the host right now; a stale diff from days ago would mislead after a restart.
- **Consequence:**
  - Compliance drift resets on service restart until the next nightly or manual check runs.
  - Written without being compiled or run by the assistant: `go vet ./...`, `go test ./...`, and the manual edit + Fix check in `docs/roadmap.md` are the owner's verification.

### OD-15 — `infra-manager` IM8: drift check via `plan -refresh-only`, rebuild via `-replace` with audited key trust, zero-change `import` blocks for Adopt, and 30-deep state backups with `-state` restore preview · accepted · 2026-11-22 · roadmap IM8 · follows OD-04 and OD-14
- **What:**
  - **Drift check** (`POST /api/terraform/drift`, operator+; plus a 15-minute ticker inside `RunMonitor`): runs `terraform plan -refresh-only -var-file=<secret> -out=<tmp>` under `tfMu`, reads `resource_drift` from `terraform show -json`, and turns each drifted resource into a sentence (`"web-1 was changed outside the dashboard (memory 1024 → 2048)"`). Kept in memory (`lastDrift`, like OD-04) and shown on **Machines** with **Put it back** (normal plan & apply) or **Accept** (`POST /api/machines/{id}/accept-drift`, admin: backs up state, runs refresh-only plan + apply to sync state, writes the drifted CPU/RAM/disk into SQLite, audited).
  - **Rebuild** (`POST /api/terraform/plan` with `{"replace": "<name>"}`): passes `-replace=proxmox_virtual_environment_container.machine["<name>"]` through the existing plan/apply flow. After apply, because the dashboard made the container itself, `reconcileAfterApply` trusts the fresh SSH host key automatically, writes an audited `host.trust_key` History entry with old and new fingerprints, updates facts/health, and re-applies the host's profile.
  - **Adopt** (`POST /api/machines/adopt/preview`, admin): plain form taking the existing container's node, VM ID and settings, writes a temporary `imports.tf` (`import { to = ...; id = "<node>/<vmid>" }`) plus the candidate machine into `machines.auto.tfvars.json`, and runs `terraform plan`. **Adopt is allowed only when `len(plan.Changes) == 0`**; any mismatch is returned to the dialog and `imports.tf` is deleted immediately. When ready, applying the saved plan via `POST /api/terraform/apply` imports the container into state, deletes `imports.tf`, saves the machine row, and enrolls it as a host. `main.tf`'s `lifecycle.ignore_changes` includes `description`, `operating_system[0].template_file_id` and `initialization[0].user_account` (creation-only fields Proxmox does not read back) so Adopt only checks real hardware and network config.
  - **State backups & Restore** (`GET /api/terraform/backups`, `POST /api/terraform/backups/{id}/preview`, `POST /api/terraform/backups/{id}/restore`, admin): before every apply (and before every restore), `terraform.tfstate` is copied (`0600`) to `<data>/terraform/backups/<YYYYMMDD-HHMMSS>.tfstate` and pruned to 30 snapshots. Preview runs `terraform plan -state=<backup>` without touching the live state so the admin sees the exact plan restoring that backup would lead to before confirming.
  - **One Terraform job at a time:** every new Terraform path (manual and scheduled drift check, accept-drift, adopt preview, restore preview, restore) acquires `s.tfMu`.
- **Why:**
  - Reusing `POST /api/terraform/plan` for Rebuild and `POST /api/terraform/apply` for Adopt keeps one single-use 15-minute plan/apply path and one SSE log dialog.
  - Previewing restore with `-state=<backup>` guarantees cancelling a restore leaves the live `terraform.tfstate` completely untouched.
  - Putting the 15-minute drift check into the existing `RunMonitor` loop avoids extra background goroutines before IM9's full scheduler.
- **Rejected:**
  - **Allowing Adopt when the plan shows changes:** risks accidentally resizing or recreating a hand-made container during import.
  - **Storing drift history in SQLite:** drift describes the current gap between Proxmox and the dashboard; in-memory state cleared on apply/restore is enough (OD-04).
- **Consequence:**
  - An adopted hand-made container that does not yet have the dashboard's SSH key is added to **Hosts** with status *Key refused* and a note to Edit it with its password (or add the key by hand).
  - Written without being compiled or run by the assistant: `go test ./...` and the three Proxmox checks in `docs/roadmap.md` are the owner's verification.

### OD-14 — `infra-manager` IM7: Proxmox containers via generated Terraform (`for_each = var.machines`), token secret isolated in `secrets/proxmox.tfvars.json`, single-use 15-minute plans, `ignore_changes = [started]`, and automatic host enrollment · accepted · 2026-11-22 · roadmap IM7 · follows OD-04, OD-06 and OD-13
- **What:**
  - **Proxmox settings & discovery** (`/api/proxmox`, `/api/proxmox/test`, admin): endpoint, API token ID (`user@realm!tokenname`) and TLS self-signed flag live in `settings`; the token secret is **write-only** and stored exclusively in `<data>/secrets/proxmox.tfvars.json` (`0600` in a `0700` folder), never in SQLite, `terraform/`, logs, History or API answers. **Test connection** uses stdlib `net/http` (`Authorization: PVEAPIToken=...`) against `/api2/json/version`, `/nodes`, `/storage` (filtering `rootdir` and `vztmpl`), `/storage/{s}/content?content=vztmpl` and `/network?type=bridge`, caching the discovered lists in `settings` for the Create machine dropdowns.
  - **Generated `terraform/`** (`internal/tf/generate.go`): `versions.tf` (pinned `bpg/proxmox` `0.73.2`), `provider.tf` (reading `proxmox_endpoint`, `proxmox_token_id`, `proxmox_token_secret`, `proxmox_insecure`, `ssh_public_key`), `main.tf` (`proxmox_virtual_environment_container.machine` with `for_each = var.machines`, putting the dashboard's SSH public key into `initialization.user_account.keys`, `started = true` with `lifecycle { ignore_changes = [started] }`, and `output "machines"`), and `machines.auto.tfvars.json` (rendered with `encoding/json`, omitting machines marked `pending_delete`). Only these four files are managed by `Write` and shown on **Code**; `.terraform/`, lock files, state files, `plans/` and `secrets/` are never touched or shown.
  - **Desired against real** (`machines` table, migrations 26–27): every create, resize or remove edits SQLite first and clears any saved plan. Comparing desired spec against `applied_spec` plus live Proxmox container status (`/nodes/{node}/lxc`) yields the five states (*will be created*, *running*, *stopped*, *will change*, *will be removed*). Discarding a never-created machine deletes the row immediately; reverting an unapplied resize or cancelling a removal restores `applied_spec`.
  - **Review changes & Apply** (`POST /api/terraform/plan`, `POST /api/terraform/apply`, admin): `tfMu` allows one Terraform job at a time (409 when busy). Plan auto-runs `terraform init` if `.terraform/` is absent, runs `terraform plan -var-file=<secrets>/proxmox.tfvars.json -out=<data>/terraform/plans/<id>.tfplan`, reads it with `terraform show -json`, turns changes into plain English ("1 container will be created", "will be changed in place", "will be destroyed and created again", "will be destroyed"), and stores the plan in memory with a SHA-256 snapshot of the desired state. Apply streams `terraform apply <planfile>` over Server-Sent Events **only for that exact plan ID, once, within 15 minutes, and only if the desired snapshot still matches**, then deletes the plan file immediately.
  - **Automatic host enrollment & configuration**: after Apply succeeds, `terraform show -json` reads each container's `vm_id` and `ipv4` (falling back to Proxmox `/lxc/{vmid}/interfaces` for DHCP). Each new container is enrolled over Go SSH as `root` with the dashboard's key (`tofu: true`), linked via `machines.host_id`, placed in its groups, and (when "Configure it after creation" is ticked) configured with `site.yml` in the same live log. A destroyed container removes its linked host and forgets its SSH host key.
  - **Ownership guard & roles**: editing the address of a Terraform-owned host on `/api/hosts/{id}/edit` is refused (`409 Conflict`, and disabled in the UI), while SSH user and port remain editable (so an admin can switch from `root` to `deploy` for SSH hardening). **Start / Stop** act directly through the Proxmox API (`ActionOperate`, operator+); viewing Machines is `ActionView` (viewer+); create/resize/remove/plan/apply are `ActionManageMachines` (admin).
- **Why:**
  - Keeping the token secret in `secrets/proxmox.tfvars.json` outside `terraform/` lets **Code** show every generated Terraform file safely without filtering secrets, and lets admins edit the endpoint or TLS setting without re-entering the token secret.
  - `lifecycle { ignore_changes = [started] }` keeps operator Start/Stop from fighting Terraform: stopping `web-1` will not silently start it again when `web-2` is created or resized.
  - Saving `applied_spec` in SQLite makes "will change" instant and lets admins revert a resize or cancel a removal before applying without touching Proxmox.
  - Storing only `machines` in `machines.auto.tfvars.json` (and omitting `pending_delete` rows) uses `for_each` naturally so removing `web-2` destroys only `web-2` without `-target`.
- **Rejected:**
  - **Using `-target` for Remove:** `-target` leaves configuration out of sync with state and is discouraged by Terraform; omitting the machine from `var.machines` lets `for_each` destroy only that instance cleanly.
  - **Putting the token secret in `machines.auto.tfvars.json`:** would expose it in View code or require redaction.
  - **Locking the whole host row from editing on Hosts:** admins still need to change SSH user (e.g. from `root` to `deploy`) before applying `ssh_hardening`; locking only `address` matches the machine's ownership.
  - **Putting group names in Proxmox `tags`:** changing Ansible group memberships on the Groups page would otherwise dirty Terraform state and make machines show *will change*.
- **Consequence:**
  - Requires Terraform installed on the VPS (`docs/deploy.md` §5) and network reachability from the VPS to Proxmox `:8006` and the created containers' port 22. Without Terraform, the rest of the dashboard keeps working and says how to install it.
  - Assumes LXC templates ship with `openssh-server` enabled and root key login allowed (true of Proxmox's standard Debian and Ubuntu templates). If SSH does not answer within 60 s, the host is still added as *Offline* with a warning so the 60 s health check picks it up.
  - Written without being compiled or run by the assistant: `go test ./...` (including the stand-in `terraform` + `ansible-playbook` + `remotetest` + fake Proxmox end-to-end test) and the real Proxmox checks in `docs/roadmap.md` are the owner's verification.

### OD-13 — `infra-manager` IM6: rolling written into the playbooks, updating that is always rolling, access as keys the dashboard remembers it installed, secrets that go to ansible-vault on standard input and are never read back, and custom playbooks checked before they are saved · accepted · 2026-11-22 · roadmap IM6 · follows OD-06, OD-11 and OD-12
- **What:**
  - **Rolling** is `serial: N` and `max_fail_percentage: 0` written into the generated playbooks (`site.yml`, `patch.yml`, `access.yml`) by `Render`, from a number the dashboard checks (0 to 50), never a command-line option or text from outside. Ansible then goes through the hosts N at a time and stops after the batch in which a host failed or was unreachable. `POST /api/configure` takes `serial`; 0 is all at once. A host a rolling run **never reached** is reported as `not_reached`: it is neither a success nor a failure, nothing is written to its configuration record (it stays *never applied* or *applied*, as it was), and the recap says so. Without `serial`, a host missing from the recap is still "Ansible stopped before it reached this host", a failure, as in IM5.
  - **Update packages** (`POST /api/patch`, `patch.yml`): `apt update`, then `upgrade: safe` (never removes a package). It is **always rolling**: 0 means the default, 1; a bigger number is a choice. Operators may run it, like Apply. After a real run the dashboard looks at each host that was updated (`Probe` with the update count) and the answer lists `reboot_needed`. **Reboot one by one** (`POST /api/patch/reboot`, Server-Sent Events) reboots the hosts in the order given; the next is touched only when the last has answered again with a short uptime (`waitForReboot`, which `watchReboot` of IM3 now also uses), and the sequence **stops at the first host that does not come back**, leaving the rest alone. One sequence at a time; each reboot is in History as before, with who asked.
  - **Access** (`/api/access/*`, admin): a person's public key with a name (the comment of the key is dropped; the name says whose it is) and an optional account on the hosts (empty: the user the dashboard logs in as). Keys are granted to groups and to single hosts (`access_grants`); granting changes no host. **Apply** (Preview first) runs `access.yml` on the hosts that have something to change, with `ansible.posix.authorized_key`: first `state: absent` for what the dashboard put there and is no longer wanted, then `state: present` for the whole wanted list. What was put on each host is written down after a run that worked (`access_installed`: key text, account, name), so **Revoke everywhere** (which clears a key's grants and runs only the taking away, at once) and deleting a key both really remove it, even after the key's row is gone. "Pending" is the difference between what is wanted and what is installed. A failed or unreached host keeps its old record.
  - **Secrets** (`/api/secrets`, admin): a name (`[a-z][a-z0-9_]{0,31}`) and a one-line value. The value is sent to `ansible-vault encrypt_string --stdin-name` **on standard input** (not in an argument, so not in the process list or in the command a page shows), the vault password is generated once into `<data>/secrets/vault_password` (0600, folder 0700, `O_EXCL`, never replaced), and only the ciphertext is stored (`secrets`). There is no way to read a value back: the list has names, when they were set and where each is used. Ansible reads the vault password from `ansible.cfg` (`vault_password_file`) and each secret is `secret_<name>` in `group_vars/all.yml` as a `!vault` value. A setting marked `Secret` in the library (the nginx proxy token) takes only a reference `secret:name`, as does a variable's value; the reference must name an existing secret when it is saved, a secret that something uses cannot be deleted, and setting a secret again changes the fingerprint of the roles that use it (they show *changes waiting*). The nginx role writes a site file that holds a token as 0600 with `no_log`.
  - **Custom playbooks** (`/api/playbooks/*`, admin): text of at most 128 KB, in the database, generated into `custom/<name>.yml`. **Save** writes the text into the generated folder and runs `ansible-playbook --syntax-check`; only if it passes is it stored, and the folder is written again from what is stored. Run (plan, preview, apply) goes through the same path as the profiles' runs: `--limit` to the chosen group or host, so a playbook's own `hosts:` can only be narrowed, and a rolling choice.
  - **One path for every run**: `configure`, `patch`, `access` and a custom playbook all go through `execute` (plan, dry run, streamed apply, the one-run-at-a-time gate, the recap, History); only the playbook, the hosts and what is written down afterwards differ. `check_again` stays for the profiles.
  - **Who may:** Update packages and Reboot one by one: operator. Access, Secrets and Playbooks, to look at as well as to change: admin (`access.manage`, `secrets.manage`, `playbooks.manage`). A custom playbook runs as root on any host, so it is as powerful as "run a command".
  - **History** records names, never values: `secret.set secret NAME` with "the value is not shown anywhere", `access.key.add` with the key type, `playbook.save` with the size.
- **Why:**
  - Writing `serial` into the playbook keeps the command a person would type identical to the one the dashboard runs, and a number that the dashboard wrote cannot carry anything else.
  - Remembering what was installed is the only way a removal can be exact: removing "everything but the keys that are wanted" from `authorized_keys` would remove the dashboard's own key, and removing "keys that are not wanted" needs a record of which are the dashboard's.
  - Standard input, not an argument, because the arguments of a running program are visible to every user of the machine.
- **Rejected:**
  - **`ansible.builtin.lineinfile` for keys** (OD-12's choice for the `users` role): it can add and remove an exact line too, but the roadmap names `authorized_key`, and it also handles options and comments of a key. `exclusive: true` is never used.
  - **A way to read a secret back, or a "show" button:** the point of write-only is that nothing can be asked to reveal it. A forgotten value is set again.
  - **Encrypting the whole generated directory or the database:** the dashboard's own key and database are protected by file permissions (IM0); secrets are different because they are used on other machines and copied into variables.
  - **"All at once" for updating packages:** that is how an update takes a whole group down. It can be had with a group of size 1 or a large `serial`.
  - **Checking a custom playbook for danger:** impossible in general. It is admin-only, previewed first, and in History.
- **Consequence:**
  - `community.general` and `ansible.posix` collections are needed (the Debian and Ubuntu `ansible` package has both); the first Preview of Access says so if one is missing.
  - A custom playbook that prints a secret (`debug`, `-v`) shows it in the log of its run: use `no_log: true`. The dashboard cannot know the values to hide them.
  - A key removed by hand from a host is not put back by Apply unless something else changes on that host; a key put there by hand is not known to the dashboard and is not removed.
  - A `--syntax-check` does not run anything, so a playbook that parses can still fail on a host; that is what Preview is for.
  - Test stand-ins (a shell script for `ansible-playbook` that reads the generated files and edits a file per host for access; one for `ansible-vault`) are used where `sh` exists; they are now found on `PATH` by their plain names, which also fixes the commands shown in their tests. The real Ansible has **not** been run against these playbooks by the assistant: how `serial` treats an unreachable host, and the exact output of `ansible-vault encrypt_string --stdin-name`, are what the owner checks first.
  - Written without being compiled or run by the assistant.

### OD-12 — `infra-manager` IM5: roles embedded in the binary and described in Go, profiles merged per host, "changes waiting" from fingerprints, a dry run read into plain words, a streamed apply, and SSH hardening that is refused where it could lock the dashboard out · accepted · 2026-11-22 · roadmap IM5 · follows OD-06 and OD-11
- **What:**
  - **The library** is seven Ansible roles under `internal/ansible/roles/`, embedded with `go:embed` and written to `<data>/ansible/roles/` with everything else (View code shows them): `base`, `users`, `ssh_hardening`, `firewall` (ufw), `nginx`, `docker` (Docker's own apt repository, for the compose plugin), `node_exporter` (the distribution's package). Every task is a module (a test refuses `ansible.builtin.shell` and `raw`); `nginx -t` is the one `command`, in a handler, with `changed_when: false`. Services are restarted or reloaded only by handlers.
  - **Their settings are described in Go** (`library.go`): key, label, help, type (bool, string, choice, int, list), default and a pattern. That one description draws the form and checks the values on the server (`Param.clean`), because every value ends up in a file on a host: package names, a time zone, a user name, an SSH public key (no options in front of it, no second line), a port, a server name, a folder, an upstream URL. A test feeds each role hostile values. A second test checks that every setting is read by some file of its role, and that the defaults pass the role's own checks.
  - **A profile** (`profile_roles`: a list of roles with the settings somebody set) belongs to a group or to one host (migrations 13 to 17). Only what differs from the role's default is stored, so a default that changes in a later version flows through. A host's plan (`BuildPlan`) is its groups' profiles in the order of the groups' names, then its own, merged setting by setting, a later one winning; the roles come out in the order of the library, which is the order they are applied (base, users, ssh_hardening, firewall, nginx, docker, node_exporter).
  - **The generated files** grow: `site.yml` (one play, each role `when: '<role>' in im_roles` and tagged with its name, so `--tags nginx` runs one role), `group_vars/all.yml` (`im_roles: []`), and in each host's `host_vars` file `im_roles` and **every** setting of its roles, defaults included, so the file says what really applies; a variable set by hand on the host wins over a setting of the same name (a key twice would be invalid YAML). `im_roles` is reserved. `roles/` is now managed completely: a file the dashboard no longer has is removed.
  - **Dry-run dependencies:** a task that needs what an earlier task installs (nginx's site folder, ufw, chrony, docker's service) is skipped in a dry run while the package is still to be installed (`when: not (ansible_check_mode and x is changed)`), or the preview would fail on a fresh host.
  - **"Changes waiting"** is a comparison, not a run: each role of a plan has a fingerprint (the role's files in this version of the dashboard, and its resolved settings); a successful run stores them per host and role (`applied_roles`); a host whose current fingerprints differ from the stored ones has changes waiting. A new version of the dashboard with a changed role therefore shows it too. A run that fails marks nothing as applied. Applying one role alone marks only that role. The states: *none*, *never applied*, *applied*, *failed*, *changes waiting*, *invalid* (stored settings that no longer pass the checks).
  - **Preview** is `ansible-playbook site.yml --limit <hosts> --check --diff`. The output is read (`ParsePlaybook`, which now also keeps the diff block that comes before a `changed:` line, and the `msg` of a failure) and turned into plain words: for each host, the changes grouped by role, each with its file diff folded; failures with a sentence from `Explain`; unreachable hosts. The tasks are named as short sentences ("Install the nginx package", "Write the nginx site /etc/nginx/sites-available/app"), and the role comes from Ansible's own `role : task` prefix. A preview records nothing and is not in History.
  - **Apply** (`POST /api/configure`, `mode: apply`) answers with Server-Sent Events: a line for each line of Ansible's output (the first is `$ ansible-playbook …`), one `result` with a table per host, then `done` or `error`. It is a POST and does not stop when the window is closed. **Check again** (`mode: check_again`) is a second real run: it records the verdict (idempotent or not) and names the tasks that changed again. One Ansible run at a time for the whole dashboard (the gate of IM4). Python is told not to buffer, so the log is live. `mode: plan` answers without running anything: who gets what, who is left out and why, and the two commands, for the confirm dialog ("Will run").
  - **Who is configured:** the hosts of the target that have a profile, and where the dashboard can become root (root itself, or sudo that works without a password). The others are listed as left out, with the reason.
  - **SSH hardening** is the one role that can lock a person out, so it is guarded twice. A host the dashboard logs in to as **root** never gets "no root login" (and the role has the same `assert` as the last line of defence). And before a real run, a host that is to get the role is **logged in to with the dashboard's key, right then**; if that fails, the role is left out of that host for this run (and said so). The role writes a drop-in file, `sshd_config.d/10-infra-manager.conf`, checked with `sshd -t` before it is put in place, and makes sure the main file includes that folder first; sshd is reloaded, not restarted.
  - **Who may:** Preview, Apply and Check again are an operator's. Changing a profile is an admin's (`groups.manage`); an operator may read a profile's settings (like variables). History records the apply and the check (target, hosts, failures, changes, roles) and which roles a profile has, never their settings.
  - **Hosts, Groups and Overview** show the state (with a ✓ when Check again found the host idempotent); the Overview counts the hosts failing and the hosts with changes to apply.
- **Why:**
  - Embedding the roles keeps installing the dashboard one file, and writing them to the generated folder lets a person read exactly what runs, which is the point of a learning tool.
  - A fingerprint comparison answers "has this been applied?" instantly and without touching hosts; the price is that it cannot see changes made on the host by hand, which is IM9's compliance check.
  - Reading the dry run into plain words, with the diff one click away, is what makes Preview usable by someone who does not read Ansible's output.
- **Rejected:**
  - **Role defaults in the roles' own `defaults/`:** two places for the same value. Go writes every setting into `host_vars`.
  - **Collections for everything:** only `community.general.ufw` is used (there is no ufw module in core); the Debian and Ubuntu `ansible` package has it. A missing collection is explained in a sentence.
  - **`ansible.posix.authorized_key`:** another collection, and replacing the whole file would remove the dashboard's own key from a user it logs in as. `lineinfile`, one key per line, never does.
  - **Marking a host applied after a partial run:** a failure in the middle would hide what did not run.
  - **`ssh_hardening` through Ansible's own check of the connection:** Ansible connects the same way the dashboard does, so it cannot tell a working second way in from none.
  - **Streaming the preview:** a dry run is short, and its result is a document, not a log.
- **Consequence:**
  - **Debian and Ubuntu only** (a play-level `assert` says so). On a Proxmox LXC container, ufw needs iptables permissions the container may not have, and Docker needs nesting enabled.
  - The roles have been checked for syntax by a test **only where `ansible-playbook` is installed**; their behaviour on a real host is the owner's check. A task written wrongly will show up in the first Preview.
  - A host's profile cannot undo what a role did: removing a role from a profile stops applying it, and leaves the host as it is. (Revoking people's keys is IM6's Access.)
  - Pending-changes detection does not notice a host changed by hand; that is IM9.
  - Written without being compiled or run by the assistant. The real Ansible has not been run against these roles by the assistant.

### OD-11 — `infra-manager` IM4: groups and variables in the database, Ansible's files written from them right before every use, and Ansible run as a separate program under the dashboard's own config · accepted · 2026-11-22 · roadmap IM4 · follows OD-06 and OD-10
- **What:**
  - **Data:** `groups`, `group_hosts` (several hosts added and removed in one transaction, all or none), `group_vars`, `host_vars` (migrations 9 to 12). A variable's value is text. A group and a host may not share a name, checked both ways, because Ansible cannot tell which one "web" means. Deleting a group or host takes its memberships and variables with it.
  - **Files** (`internal/ansible/generate.go`): `Render` makes `ansible.cfg`, `inventory.ini`, `group_vars/<group>.yml` and `host_vars/<host>.yml` from the data and nothing else, deterministically (sorted); `Write` puts them in `<data>/ansible` (0700, files 0600) through a temporary file and a rename, leaves a file alone when its text did not change, and removes the variable files of groups and hosts that are gone. They are **written again right before every use** (a run, View code), never read back, so they cannot be stale and nothing has to be hooked into every place that changes a host.
  - **`ansible.cfg`** points `private_key_file` at the dashboard's key and `ssh_args` at its own `known_hosts` (`-o UserKnownHostsFile=… -o StrictHostKeyChecking=yes -o IdentitiesOnly=yes -o BatchMode=yes`), sets `host_key_checking = True`, and uses relative `inventory = inventory.ini`. Each host line has `ansible_host`, `ansible_port` and `ansible_user`. Ansible is started with `ANSIBLE_CONFIG` set to this file, so it never reads another one.
  - **Values in YAML:** whole numbers (no leading zero, up to 15 digits) and `true`/`false` are written bare, everything else as a double-quoted string (`strconv.Quote`), which also keeps YAML 1.1's `yes`, `no`, `on`, `off` from becoming booleans. A variable name is letters, digits and underscore; the connection settings the dashboard writes itself (`ansible_host`, `ansible_port`, `ansible_user`, `ansible_password`, the key and ssh-argument variables, …) are refused, because a variable would silently win over them. Group names are `[a-z][a-z0-9_]*` (Ansible dislikes dashes), and `all` and `ungrouped` are Ansible's.
  - **Ping with Ansible** and **Facts** run `ansible <host or group> -m ping|setup -o` with the arguments passed one by one (`internal/run`), in the generated folder, one run at a time (a second answers 409), for at most two minutes. `-o` is marked as an extra (shown muted: leave it out when typing the command). The one-line output is read with `ParseOneline`; an error that is a known one gets its sentence (`ansible.Explain`). Facts are flattened to `path → value` for a search box in the browser (at most 5000).
  - **Without Ansible:** `GET /api/ansible` says whether it is installed (`LookPath`, then `ansible --version`, cached five minutes); the pages show one sentence with `sudo apt install -y ansible openssh-client`, a run answers 503 with that sentence, and everything else works, View code included.
  - **Show commands:** a switch at the bottom of the sidebar, off by default, remembered in `localStorage`; when on, a result shows the command that ran under "Ran". (Confirm dialogs get "Will run" with the first action that has one, in IM5.)
  - **Who:** looking at who is in a group: everyone. **Variables and View code: operator and up**, because a value may not be for every viewer (secrets arrive in IM6, write-only). Ping and Facts: operator. Groups, members, variables: admin (`groups.manage`). History records each change; for variables it writes the names, never the values.
  - **Hosts table** gets its Groups column.
  - **Tests** use a stand-in `ansible` (a shell script) that reads the generated `inventory.ini` and answers in the `-o` format, so the inventory is really parsed by something; the real Ansible is only used in the owner's check.
- **Why:**
  - Generating right before use is simpler and safer than keeping files in step with the database: there is one writer, and a failure to write cannot leave a half-updated state that a later run trusts.
  - Quoting every non-number as a string means a value never changes meaning by looking like another YAML type.
  - The dashboard's own `known_hosts` and key in `ansible.cfg` mean Ansible trusts exactly the hosts that were added and logs in as the dashboard, with no stored password and no `sshpass`.
- **Rejected:**
  - **Writing the files after each change:** many places change hosts, groups and variables; one forgotten call gives a stale inventory.
  - **Reading the inventory back** to fill the pages: the database is the truth (OD-06).
  - **Typed variables** (number, list, map) in the form: text covers what a role parameter needs, and a role's own schema (IM5) will say what it expects. Lists and maps can come when a role needs them.
  - **Nested groups** (children): not asked for, and the rule "a host's profile is its groups' profiles" is clearer with flat groups.
  - **Variables readable by viewers:** see above.
  - **Ansible's JSON callback or `ansible-inventory`:** the one-line `-o` output is enough and streams.
- **Consequence:**
  - A `-data` path with a space or a quote in it cannot go in `ansible.cfg`; generation fails with a sentence saying so.
  - The Ansible run needs the `ssh` program, Python on the host, and (from IM5) `become`; the Ping says which is missing in a sentence when it is a known one.
  - One Ansible run at a time is for the whole dashboard; IM5's Apply uses the same gate.
  - Written without being compiled or run by the assistant. The real Ansible has not been run against this by the assistant.

### OD-10 — `infra-manager` IM3: a check every minute that leaves broken hosts alone, a reboot that is waited for by a goroutine, quick actions as fixed commands, one free-text action for admins, and test stubs that cannot touch the test machine · accepted · 2026-11-22 · roadmap IM3 · follows OD-09
- **What:**
  - **The check every minute** (`Server.RunMonitor`, started by `serve`): every host that is due, at most 4 at a time, runs one script over SSH (`healthScript`, a constant): load, memory, the root disk, uptime, failed systemd units, whether a reboot is needed. The result is stored as JSON in `hosts.health`, with `last_seen`. A host that does not answer is *offline*; its last health and last-seen time stay. **Pending updates** (`apt-get -s upgrade`, slow) are counted every 10 minutes, and the last count is kept in between. The first round runs 5 s after the start.
  - **Reboot needed** is true when `/var/run/reboot-required` exists, or a newer `/boot/vmlinuz-*` is installed than the running kernel: plain Debian never writes that file for a kernel update.
  - **A host that refused the key, or showed a different host key, is tried again only every 10 minutes**: each try is a failed login on that host, and a few in a row can get the VPS banned by fail2ban.
  - **Reboot** (operator): the command is sent, the answer is `202`, the host shows as *Rebooting*, and `watchReboot` (a goroutine) waits: 10 s, then a look every 5 s for up to 10 minutes. The host is back when it answers **with an uptime shorter than the time since it was told** (plus 15 s): a host that answers with a long uptime has not shut down yet, or never will. It ends in a line of History, attributed to whoever asked: back after N s, or did not come back, or never rebooted. The check every minute skips a host that is being waited for.
  - **Quick actions are fixed commands**: restart (`systemctl restart -- <unit>`, then `is-active`), logs (`journalctl -u <unit> -n 200 --no-pager`), reboot (`systemctl reboot`), through `sudo -n` unless the user is root. The unit name is checked against a strict pattern and quoted; it is picked from the host's own list (`systemctl list-units`) in the page, and re-checked on the server. A host without sudo is refused with a sentence, and the refusal is in History.
  - **Run a command** (admin, `hosts.run`) is the one free-text action: the shell on the host reads it as typed, optionally as `sudo -n sh -c '<quoted>'`; at most 1000 characters; a timeout of 1 to 120 s, after which the connection is closed (that ends the command); output capped at 200 KB. History gets `$ <command>` in full (`sudo $ …` as root) and the exit code; the line limit of History went from 300 to 2000 characters for this.
  - **Details** (`GET /api/hosts/{id}/details`, any role) reads the host now: facts, health with updates, and the listening ports (`ss -H -tlnp`, with sudo when the dashboard has it). Nothing is stored; an unreachable host answers 502 and the page shows the last stored data.
  - **Overview** is computed from what the check stored, with no connection of its own: hosts online / total, with failed services, with updates waiting, needing a reboot, and a list of what needs attention. A host that is down counts only as down.
  - **The pages draw again every 15 seconds** (Overview and Hosts) unless a menu or a dialog is open.
  - **Test stubs** (`remotetest`): every test host gets `sudo` (which only drops its options and runs the command, never becoming root), `reboot`/`shutdown`/`poweroff`/`halt` that refuse, a `systemctl` that refuses reboot, poweroff and the like, and an `apt-get` that finds nothing. Tests add their own (`systemctl`, `journalctl`, `ss`, `cut` to set the uptime).
- **Why:**
  - Offline within two minutes needs a check at least every minute; one failed check is enough to call a host offline, because a second would make it "within three".
  - Waiting for a reboot cannot be an open HTTP request (it takes minutes, and the page may be closed); a goroutine keeps it simple, and the only state is a map of host ids in memory. A restart of the dashboard mid-reboot leaves the status *Rebooting* until the next check overwrites it.
  - The stubs exist because the test hosts run commands **for real** with `sh`: without them, `sudo -n systemctl reboot` through a test would reboot the developer's computer on a machine with passwordless sudo.
- **Rejected:**
  - **Running the full details script every minute** (ports, a fresh facts read): more load on every host for data nobody looks at each minute. Details reads it when someone opens it.
  - **Counting a host offline after two failed checks:** slower to notice, and the point of the check is to notice.
  - **A "Check now" or Details that writes to History:** they change nothing.
  - **Polling the dashboard's own API from the browser every few seconds:** the data changes once a minute; 15 s is enough.
  - **Restarting any service by typing its name:** the list from the host is what exists, and typing invites typos; the free-text path is Run a command.
- **Consequence:**
  - A host is offline for up to a minute before the page says so, and *Rebooting* hosts are not checked.
  - **Updates are counted from the host's own package list** (`apt-get -s upgrade`): the dashboard does not run `apt update`, so a list that is old gives an old count. Hosts without apt show "not known".
  - Only systemd hosts have services, logs and reboots from the page; others show an error sentence.
  - Viewers can open Details, which makes one SSH connection each time. That is read-only, but it is load a viewer can cause.
  - The sudo rule writer of IM2 is still not run by a test; the reboot, restart and logs paths are tested with stubs, not on a real systemd.
  - Written without being compiled or run by the assistant.

### OD-09 — `infra-manager` IM2: a host is added with a password that is used once; Go's SSH client, the OpenSSH `known_hosts` format, trust on first use bound to a fingerprint, and scripts that read their values as `$1` · accepted · 2026-11-22 · roadmap IM2 · follows OD-06 to OD-08
- **What:**
  - **`internal/remote`** does everything over SSH with `golang.org/x/crypto/ssh` (approved in OD-06), not the `ssh` program: no host name or password is ever part of a local command line.
  - **The dashboard's key** is an ed25519 key made on the first start in `<data>/keys/id_ed25519` (new file, then rename; an existing key that cannot be read is an error, never replaced). Settings shows the public half.
  - **Add host** (`POST /api/hosts`): validate every field, refuse a taken name or address before connecting, then `Enroll`: log in with the password (when given), run the constant `installKeyScript` (adds the key unless the exact line is already in `authorized_keys`; adds a newline first if the file lacks one), log in again **with the key alone**, look at sudo, read the facts. Only then is the host saved. The password is a field of the request, a parameter of `Enroll` and the SSH login; nothing writes it anywhere. If any step fails, the host key saved by that attempt is taken out again.
  - **Host keys** are kept in `keys/known_hosts` in OpenSSH's format, so Ansible can use the same file in IM4. Trust on first use: only Add host (and an Edit that moves the host to a new address) may save an unknown key; every other connection is strict. A different key is `HostKeyChangedError`, the host shows **Host key changed**, and only an admin can choose **Trust the new key**: the page sends back the fingerprint it showed, the server connects again, and saves the key only if it is that same fingerprint (`TrustNewKey`). The action is in History with both fingerprints. The client is told to ask for the key types already saved for that address, or a host offering ecdsa first would look like a changed key.
  - **Remote commands:** the scripts are constants that read `$1`, `$2`, run as `sh -c '<script>' sh '<value>'...`; every value is first checked (`CheckName`, `CheckAddress`, `CheckPort`, `CheckUser`) and then quoted by `ShellQuote`, which is tested against a real shell with hostile values. The facts script takes no value at all.
  - **sudo:** `sudo -n true`. If it asks for a password and the person ticked the option and gave a password, the script writes the rule to a temporary file, `visudo -cf` checks it, and `install` puts it in `/etc/sudoers.d/infra-manager-<user>` with mode 0440. The dots of a user name become underscores in the file name, because sudo ignores any file with a dot in its name. `host.sudoers_installed` remembers that the dashboard wrote it, so **Remove** (with "Also take the key off the host") deletes it too.
  - **Hosts page:** name, address, status, OS, CPU · RAM · disk; row menu Details, Check now (operator), Edit, Trust the new key, Remove (admin). Edit can install the key again with a password, because a reinstalled machine has lost it. **Check now** connects once and records the result; there is no timer until IM3.
  - **Actions:** `operate` (operator and up: Check now), `hosts.manage` and `settings.manage` (admin) join `can()`. A test now walks the route table and the role table together and requires 403 below the action's role on every route.
- **Why:**
  - A password stored, even encrypted, is a secret at rest that opens a machine; used once and replaced by a key the dashboard owns, nothing is left to leak, and Ansible needs no `sshpass` (OD-06).
  - Checking the key login before saving means a host in the table is a host the dashboard can really manage.
  - Binding "Trust the new key" to a fingerprint means the admin agrees to a specific key, not to "whatever answers next".
  - The key line is added only if not present (`grep -qxF`), because a second Add host, or a retry after a failure half way, must not fill the file with copies.
- **Rejected:**
  - **The `ssh` binary with `sshpass`:** the password on a command line or in the environment, and a second program to depend on.
  - **Storing the password, encrypted, for later re-installs:** the point of OD-06.
  - **A Groups column in the Hosts table:** groups come in IM4; an always-empty column now would be noise. It is added there.
  - **Letting Edit and Check change the host key silently:** that is the one thing a changed key must never do.
  - **Logging "Check now" in History:** it changes no setting; the health check of IM3 would write a line per host per minute.
  - **`HostKeyCallback: ssh.InsecureIgnoreHostKey()` for the first connection and checking later:** the password would go to an unverified key either way; trust on first use at least saves the key it saw, so a later change is caught.
- **Consequence:**
  - **Trust on first use means the first connection can be attacked.** The password goes to whatever answers at that address the first time. Add hosts from the network the VPS shares with them, and compare the fingerprint in **Details** with `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the host if it matters.
  - After a host is reinstalled the sequence is: Trust the new key, then Edit and give the password to install the key again.
  - A host added through a jump or forwarded port is its address and port; two hosts with the same address and port are refused.
  - Hosts must have a POSIX `sh` and, for the facts, `awk`, `df`, `uname`; a host without `ip` shows no addresses. `sudo` and `visudo` are needed only for the sudo rule.
  - `tools.go` is no longer needed: `x/crypto/ssh` is imported for real. **Delete it.**
  - The SSH-server tests (`internal/remote/remotetest`) run the real scripts with `sh`, and skip where there is none. The sudo rule writer is not run by any test (it needs root); it is reviewed and checked by hand on a VPS.
  - Written without being compiled or run by the assistant.

### OD-08 — `infra-manager` IM1: login with bcrypt and cookie sessions, roles by rank through one `can()`, the last-admin rule inside the SQL, History for refusals too, and a password prompt without `x/term` · accepted · 2026-11-22 · roadmap IM1 · follows OD-06 and OD-07
- **What:**
  - **Accounts** (`internal/store`): `users` (name, bcrypt hash, role `viewer`/`operator`/`admin`, disabled, created), `sessions`, `history`, as migrations 2 to 4. A user is disabled, never deleted. A password is 10 to 72 bytes (bcrypt reads 72), a name is `[a-z0-9._-]{1,32}`, lowercased.
  - **Sessions** are headnode's D-09 and D-23: a random 256-bit token in the cookie, only its SHA-256 in the database, **7 days from login, no renewal**. The cookie is `infra_session`, `HttpOnly`, **`Secure` always**, **`SameSite=Strict`** (headnode uses Lax). The user's role and disabled flag are read from `users` on every request, so a role change or a disable acts at once; disabling and resetting a password also delete the sessions.
  - **`can(user, action)`** (`internal/web/permissions.go`): each action has the lowest role that may do it, roles are ranked, and anything unknown is refused. Three actions exist: `self` (any role: own password and sessions), `view`, `users.manage` (admin). Later milestones add theirs to the one table. The route table in `server.go` gives each route its action, so `api()` is the only way to register a route, and a test walks the table (401 without a login, 403 for a viewer and an operator on every admin route).
  - **Login limiter and constant-time answer** are headnode's (D-61): per address, 3 free wrong passwords, then 1 s doubling to 15 minutes; a dummy bcrypt for an unknown name; at most 4 bcrypt checks at once. The same limiter, keyed by user, guards the current-password check of Profile.
  - **The last-admin rule is part of the `UPDATE`** (`SetRole`, `SetDisabled`): the statement changes nothing when the target is an enabled admin and no other enabled admin exists. On top of it the handlers refuse an admin acting on themselves (role, disable, password reset) with 409.
  - **History** has one row per change, refused ones included: role refusals (`403`), the self and last-admin refusals, failed and refused logins, and every request without a login. The typed user name of a failed login is not stored. Rows for requests nobody is logged in for pass an in-memory cap of 60 a minute. A viewer may read History (roadmap).
  - **`user create --admin NAME`** asks for the password twice on a terminal, or reads one line from a pipe. It refuses to run as root.
- **Why:**
  - `Secure` always, because Caddy speaks plain HTTP to the server, so the server cannot see HTTPS, and headnode's way (trust `X-Forwarded-Proto`) would add one more header to trust. Chrome and Firefox keep a `Secure` cookie for `127.0.0.1` and `localhost`, so trying it out locally works.
  - Strict, not Lax, because nothing in this app needs a login to survive a click from another site, and the dashboard holds the key to every host.
  - The rule inside the `UPDATE` because a check made before the change would let two admins demote each other at the same moment and leave nobody in charge. The self-refusal alone would not stop that.
  - The 401 for every unknown `/api/` address (a catch-all route), so a visitor without a login learns nothing about which addresses exist. That also made the static handler be registered without a method: `GET /` and the method-less `/api/` would clash in Go's mux.
  - Refusing root in `user create`: SQLite creates the `-wal` and `-shm` files owned by whoever opens the database first, and a root-owned one makes the service fail with an error that does not say why.
- **Rejected:**
  - **`golang.org/x/term` for the password prompt** (headnode uses it): a new dependency that needs your approval for one call. The prompt uses `stty` on Linux and macOS (fixed arguments, no shell) and `SetConsoleMode` on Windows, both standard library, about 60 lines. If you prefer `x/term`, replace `hideInput` and the two `password_*.go` files by `term.ReadPassword`, and approve it here.
  - **Logging the anonymous 401s without a cap:** anyone can write to History that way.
  - **Sliding session lifetime, "remember me":** more rules to explain, and a longer life for a stolen cookie.
  - **Per-user-name login lockout:** it lets anyone lock the admin out by typing their name.
  - **Roles as a list of permissions per user:** three ranked roles are what the roadmap asks for, and a ranked table is readable in one look.
- **Consequence:**
  - A restart forgets the login limiter (in memory).
  - Viewers see the whole History, including addresses and the names of users who tried to log in to a disabled account.
  - `tools.go` now keeps only `x/crypto/ssh` (bcrypt is imported for real). Delete it in IM2.
  - Written without being compiled or run by the assistant: `go test ./...` and the checks in `docs/deploy.md` are the real tests.

### OD-07 — `infra-manager` IM0: one data directory, numbered migrations that add a table only when a feature needs it, a service user that is not root, and no `/api` before the login · accepted · 2026-11-22 · roadmap `infra-manager/docs/roadmap.md`, IM0 · follows OD-06
- **What:**
  - **One data directory** (`-data`, default `/var/lib/infra-manager`) holds everything: `infra-manager.db` now, the SSH key and secrets later. `internal/store` creates it `0700` and only **warns** when an existing one is open to other users (and never on Windows, which has no such bits). The installer, being root, sets mode and owner itself.
  - **Migrations** are headnode's idea: a list of SQL strings, run once each in a transaction, counted in SQLite's `user_version`; a database from a newer version is refused. IM0 creates one table, `settings` (name → text). Users and sessions come with IM1, hosts with IM2, and so on.
  - **`service install`** creates the system user `infra-manager` (no shell, no password), the data directory (`0700`, `chown -R` to that user), copies the program to `/usr/local/bin` (a new file, then a rename), writes the unit with headnode's hardening, then enables and restarts it and checks that it stayed up. **`service uninstall`** removes only the unit: the program, the user and the data stay, and the command to remove them is printed.
  - **`-listen`** takes only `ip:port` or `localhost:port`. Anything but loopback prints a warning.
  - **No `/api` route exists in IM0.** The roadmap's rule is that every `/api/*` route checks the session, and no session exists before IM1, so the empty page is static and the "No hosts yet" text is drawn by `app.js`.
  - **Kept** from v1: `internal/run` (whole), `internal/web/sse.go` and `security.go`, `tf/plan.go` and `tf/explain.go`, `ansible/explain.go`, and from `ansible/parse.go` the recap, the `-o` lines and the facts helpers (IM4's Ping and Facts need them). **Deleted:** the folder flags, `tf/workspace.go`, `state.go`, `parse.go` (validate), `lint.go`, `ansible/dir.go`, `inventory.go` and `ParseInventory` (the inventory is generated and never read back), the handlers, `overview.go` with `NextStep`, the Lab, and v1's pages. The `Server` with its one-task-at-a-time gate went with them; IM4 builds the gate again for what it runs.
- **Why:**
  - A table's columns are decided when its feature is built, and a migration that has shipped cannot be edited, only followed by another. Guessing the columns of hosts, groups, profiles and machines now would mean correcting them with `ALTER` later, for nothing.
  - The service holds the key to every host from IM2 on, so a bug in it should reach as little as possible. That is why a user of its own, a private data directory, `UMask=0077` and the hardening lines.
  - The installer fixes ownership recursively because the likely mistake is a test run of `serve` as root before `service install`: a database the service user cannot open fails with a message that does not say why.
  - Copying the program as a new file and renaming it is how a running program is replaced: writing over it fails with "text file busy".
- **Rejected:**
  - **Creating every table of the architecture picture in migration 1:** see above.
  - **A health or `/api/info` route for IM0:** an unauthenticated `/api` route, against the rule. `systemctl status` and the page itself show that it works.
  - **Changing the permissions of an existing data directory from `serve`:** it is somebody else's folder until the owner says otherwise; a warning with the exact command is enough.
  - **A new package for the systemd installer:** it is one file in `package main`; a package needs a second user first.
  - **Deleting `internal/run`'s Output and Stream with the rest:** they are the "arguments one by one" runner that IM4 and IM7 need, and they work.
- **Consequence:**
  - `tools.go` (build tag `tools`) imports `x/crypto`'s `bcrypt` and `ssh` only so that `go mod tidy` keeps the dependency approved in OD-06 until real code uses it. **Delete it when IM1 imports `bcrypt` and IM2 `ssh`.**
  - `go.mod` says `go 1.27.4` like headnode, whose `x/crypto` and `modernc.org/sqlite` versions these are. `go.sum` comes from `go mod tidy`.
  - The unit's hardening is the headnode set. A later milestone that makes the service run `ssh`, `ansible` or `terraform` must check that it still works under `ProtectSystem=strict` and `ProtectHome=true` (the service user's home is its data directory, which stays writable).
  - `otherDashboard/` is not in git, so the deleted v1 code cannot be brought back from history. Copy the folder before deleting, if you want to keep a reference.
  - Written without being compiled or run by the assistant: `go test ./...`, one run of `serve`, and the VPS check in `docs/deploy.md` are the real tests.

### OD-06 — `infra-manager` v2: manage hosts, not folders; the dashboard owns the infrastructure as data, with login and roles, on a VPS · accepted as a plan · 2026-11-22 · asked for by the owner · roadmap `infra-manager/docs/roadmap.md`
- **What:** infra manager is planned again, in stages IM0 to IM9.
  - **Hosts are added with a form.** For an existing machine that is address, user and password; Proxmox containers come from a form too.
  - **Configuration is ticking roles** (profiles) for a group or a host.
  - Terraform and Ansible run underneath, on files the dashboard **generates from its own data**. The owner never picks a folder.
  - It runs on a VPS behind Caddy, with users and three roles (viewer, operator, admin) and a History of every change.
  - This supersedes OD-04's model (folders given with flags, files written by hand). OD-04's rules that still fit stay: apply only the reviewed saved plan, one terraform job at a time, commands off by default, errors as sentences, ANSI stripped.
- **Why:** the owner, after using v1 and its redesign:
  - "a tutorial page, but fancy"
  - "we can't change the config, can't add a host"
  - "it should be EASY to add a host, just add a host"
  - "for Ansible, just add the SSH credentials"

  k3s manager is the yardstick: adding a node there is one dialog, and the dashboard writes the config. A management dashboard has to own the thing it manages. For Terraform and Ansible, that thing is their files.
- **How, in short:**
  - **The password typed in Add host is used once** to install the dashboard's own SSH key, then forgotten. Ansible and the dashboard's SSH use that key, so no credential is stored, and Ansible needs no `sshpass`.
  - **Host keys are trusted on first use**, kept in the dashboard's own `known_hosts`, and a changed key is refused until an admin trusts it.
  - **Terraform without an HCL parser:** `main.tf` is written once with `for_each = var.machines`, and every later change edits `machines.auto.tfvars.json` (which Terraform reads by itself) with `encoding/json`.
  - **Ansible files are only written, never read back:** the inventory, group_vars and site.yml are generated from the database.
  - **Status and quick actions use Go SSH, not Ansible:** a 60-second health check through Ansible would be slow and heavy, and Ansible is kept for configuration.
- **Rejected:**
  - **Projects and folders (a first idea in this conversation):** still a folder to think about. The owner said, "I don't want to pass any folder".
  - **Storing the SSH password:** a secret at rest, plus `sshpass`.
  - **Editing arbitrary HCL from forms:** needs an HCL parser dependency, and breaks on hand-written files. Adopt (IM8) brings hand-made containers in through `import` instead.
  - **No login:** the app holds a key to every host and the Proxmox token, and it lives on a VPS.
  - **Building everything at once:** the owner asked for stages to audit one at a time.
- **Consequence:**
  - **Two dependencies, approved by the owner on 2026-11-22:**
    - `golang.org/x/crypto`, for ssh and bcrypt.
    - `modernc.org/sqlite`, as storage: pure Go and the same as headnode. Users, sessions, History and concurrent writes need a database. JSON files with a mutex were rejected.
  - **This is the first otherDashboard app with a login,** so the "no login, 127.0.0.1" rule of `plans/README.md` does not apply to it.
  - **Remote SSH commands go through the remote shell,** so every value in one is validated and quoted with one tested function. Only the admin's Run a command is free text, and it is audited.
  - **Most of v1's code is deleted in IM0.** The pieces kept are the ones listed in the roadmap.

### OD-04 — `infra-manager`: Terraform and Ansible in one dashboard, function first with commands as a quiet helper, one terraform read at a time, and Ansible's plain output · accepted · 2026-11-22 · plan `plans/03-infra-manager.md` · redesigned the same day (see "Redesign" at the end)
- **What:** a new program in `otherDashboard/infra-manager/` (its own Go module, standard library only), run on the owner's control machine with `-terraform-dir` (one or more) and `-ansible-dir`, listening on `127.0.0.1:8095`. Terraform page: Init, Format check, Validate, Plan as a table of resources and attributes, Apply of the saved plan, Plan destroy, Drift check (`plan -refresh-only -detailed-exitcode`), State, Outputs, and warnings for a secret written in a `.tf` file and for files git does not ignore. Ansible page: inventory, Ping, Facts, Ad-hoc, and per playbook Check, Run and the Idempotency test. Make inventory builds `inventory.ini` from Terraform's outputs. A Lab page follows day 29 of the roadmap step by step. Every button shows its command (`internal/run` keeps each command in the form a person types it, with the arguments the dashboard adds only to read the answer marked as extra and shown muted); task logs print `$ command` lines.
- **Why:** the parts that are hard to read in a terminal are exactly what the exam asks about: what an apply will destroy or replace, what changed outside Terraform, which task makes a playbook not idempotent, why a host is unreachable. **Apply takes only the saved plan on screen**, by its random id, once, and not after 15 minutes, so what was looked at is what changes. Plan files hold every variable's value, so they live in the data folder (`0700`) and are deleted after use; sensitive values are shown as `(sensitive)` from Terraform's own masks. **Ansible's default text output is read**, not the JSON callback the plan suggested: the JSON callback prints nothing until the play ends, so the live log (which is what teaches) would be lost, and it needs the `ansible.posix` collection; the default callback's `TASK [...]`, `changed: [host]` and `PLAY RECAP` lines have kept their shape for years and give both the recap and the per-task changes. `ANSIBLE_STDOUT_CALLBACK=default` in the environment overrides whatever `ansible.cfg` says (the owner's says `yaml`). Ad-hoc commands use `-o`, one line per host, which is simple to read. When `ansible.cfg` names the inventory, no `-i` is passed, so the shown command is the one the owner would type. Make inventory reads two shapes of output (a map `inventory`, or `<group>_ip(s)`), keeps the old file's `[*:vars]` sections word for word, and saves the old file as `.bak`; the browser never sends the file's text, the server builds it again from the outputs. Pages are drawn on open and after each action, not polled: each refresh runs terraform or ansible, and nothing here changes by itself. One task runs at a time, for the whole program.
- **Copied, not shared:** `sse.go`, `security.go`, the answer helpers, the CSS and the JS helpers come from k3s manager. The dashboards are separate programs and separate Go modules, and agents work on them at the same time; a shared module would tie them together for some 300 lines. If a fourth dashboard needs them, extracting them is worth a new decision.
- **Rejected:** the JSON callback (above). Terraform's `-json` streaming output for plan (machine events, not the text a person reads; the saved plan's `show -json` gives the table). Applying without a saved plan, or `-auto-approve` (the page would show one thing and apply another). Asking for a vault password in the page (it would sit in this program's memory and in a request); `ANSIBLE_VAULT_PASSWORD_FILE` works as in a terminal. Editing `.tf` files or playbooks in the browser (the editor is where they are learned). A login (the program is for one person on their own machine; 127.0.0.1 by default instead).
- **Consequence:** without a login, anyone who can reach the port can apply and destroy, so listening on another address prints a warning. The recap depends on the default output's format; if a future Ansible changes it, the table is empty and the live log still shows everything. Ad-hoc output of modules other than the common ones may show only the raw line. The program was written without being compiled or run by the assistant (the owner runs the Go commands): `go test ./...` and a first plan against a real folder are the real check.
- **Redesign (2026-11-22), after the owner's first use:** the first version "blindly poisons the web's workflow with annoying commands, the UI is so packed and I can't comprehend what is happening". It was a wall of `terraform` subcommands with a "Ran" block under every section. Now it is built like k3s manager, **function first**:
  - **Pages by purpose, not by tool.** Overview (is it OK, what next), Infrastructure (the resources Terraform manages), Hosts, Playbooks, Lab. Each page has one primary action in its head; rare actions are in a ⋯ menu; forms and confirmations are dialogs; long jobs are the log window.
  - **One next step.** The Overview's card is picked by the server (`NextStep`, a pure function with a test) in the order the work is done: Terraform installed, initialized, valid, readable, plan waiting, drift, nothing created yet; then inventory, unreachable hosts, never pinged, never run, last run failed, idempotency not proven. One button, not a toolbar. Server side so that the order lives in one tested place.
  - **Commands off by default.** When the switch is on: one folded "By hand" block per page, and "Will run" in confirm dialogs. Always: the `$ command` first line of a job's log, and a button's tooltip. The "Ran" blocks under results and the big lists are gone. The command is still the point for learning, but in the place where it explains something, not on every surface.
  - **One terraform read for the state and the outputs:** `terraform show -json` gives the resources with their attributes (for the table, and Details) and the outputs, in one process. The page used to read `state list` and `output` in parallel. Two terraform processes on one `terraform.tfstate` lock each other out, and on Windows the second failed with "another process has locked a portion of the file". On top of that, **each folder has a mutex**. Jobs wait for it. Reads use `TryLock` and answer "Terraform is busy in this folder" instead of hanging during a ten-minute apply. Two tabs cannot collide either. The `/state`, `/state/show` and `/outputs` routes are gone; Make inventory reads the same state.
  - **Errors as sentences:** `tf.Explain` and `ansible.Explain` recognise the frequent ones (state lock, not initialized, API login refused, endpoint unreachable, SSH key refused, sudo password, unknown host key, name not resolved, host down). The answer is `{error: sentence, detail: raw}`, and the page folds the raw text under "What the tool said". Every command gets `-no-color`, and `internal/run` strips ANSI escapes from all output anyway (tested), because some provider errors arrive coloured regardless.
  - **Results remembered in memory:** the last drift check per folder, the last ping per host, the last run per playbook, and the Lab steps. They feed the Overview, the Hosts status column and the Playbooks "last result". Nothing survives a restart, on purpose: they describe this session, and a stale "reachable" from yesterday would mislead.
  - **Without Ansible** (normal on Windows) the Hosts and Playbooks pages show one sentence about running the dashboard in WSL or Linux. The `/api/ansible` routes answer 404 with `missing: true`. The Terraform half works as usual.
  - **Rejected in the redesign:** polling the Overview (each refresh is several terraform and ansible processes; a Refresh button instead); keeping both a state list and a show call (two processes for one question); computing the next step in the browser (the order is the important logic, and Go tests are where it can be checked); keeping the results on disk (see above).

### OD-02 — `k3s-manager`: show-command mode, and the Kubernetes topics of the study roadmap's days 24 to 26 · accepted · 2026-11-22 · plan `plans/01-k3s-show-commands.md`
- **What:** every page, dialog and result shows the command behind it: **By hand** under each page title (what filled the page, then a few related commands), **Will run** in every dialog that changes something, **Ran** in every result, and `$ command` lines in task logs. A **Commands** switch at the bottom of the sidebar hides them (remembered in `localStorage`). Answers carry `"commands"`: lists `{items, commands}`, actions `{output, commands}`, errors `{error, commands}`. New features, each with commands from the start: rollout **History**, **Undo** and **Change image** (each followed by `kubectl rollout status --timeout=120s` as a task); a **Config** page for ConfigMaps (values on request) and Secrets (key names only); a **Storage** page for PVCs and PVs, with delete; **Run a command** in a pod (`kubectl exec … -- argv`, with DNS, Service, env and ls presets); on the Deploy page, `envFrom` from a ConfigMap and a Secret, CPU and memory requests and limits, and a local-path volume.
- **Why:** the owner learns Kubernetes with this dashboard for an exam done in a terminal; a click that hides `kubectl` teaches nothing, a click that shows it teaches the command. The commands are collected by the handler passing a `*k3s.Commands` down to the Manager method, which hands it to every `kubectlRun`. That kept every method's result as it was, and records the commands at the one place where commands run, so the list cannot drift from what ran; returning the commands from each of 30 methods would have doubled every signature. A nil `*Commands` records nothing (the status poll). `kubectlLine` writes what a person types: always `kubectl` (also for `k3s kubectl`), without `-o json` and `--no-headers`, quoted like a shell so it can be pasted; `-A` replaced `--all-namespaces` in the real calls for the same reason. The previews in dialogs are built in the browser by one function, `previewCommand`, mirroring the server's arguments by hand, with the server's **Ran** block as the truth; a shared generator for two places is not worth it (rule of three). Secrets are created with a JSON manifest on kubectl's stdin, never `--from-literal`, because a command line is visible to every user of the machine while it runs; what is shown is the usual `kubectl create secret generic … --from-literal=key=<value>` form, with values replaced. The SSH join log prints the script it runs with the token replaced by `<token>`. Exec splits on spaces with no shell (a person who needs one types `sh -c`, and that shell is the pod's), at most 16 words and 4 KB, first word not starting with `-`; a command that fails in the pod is a 200 with its exit code, because its output is the answer. A volume makes the Deployment `strategy: Recreate`, because a ReadWriteOnce local-path volume cannot be used by the new pod while the old one still holds it.
- **Rejected:** showing the real `kubectl create -f - < manifest` for ConfigMaps and Secrets (true, but it teaches nothing). An interactive `kubectl exec -it` terminal (it needs a WebSocket and a terminal in the page; headnode's Shell tab does that). Editing objects as YAML in the browser. Deleting a Deployment's volume claim together with it (data loss by surprise: the delete dialog says the claim is kept, and the Storage page deletes it). Offering Kubernetes' own Secrets (service account tokens, Helm releases) on the Deploy page: only `Opaque` ones are offered.
- **Consequence:** the server's arguments and `previewCommand` must be changed together; the **Ran** block shows when they differ. Every Manager method that talks to the cluster takes `cmds *Commands` first. The answers of the token and kubeconfig endpoints carry no commands. Written without being compiled or run by the assistant: the owner's `go test ./...` and a look at each page on a real k3s are the check.

### OD-01 — `k3s-manager`: the k3s dashboard from the zip, redone in headnode's style, with no login yet and its own safety rules · accepted · 2026-11-21 · asked for by the owner · moved here from headnode's decisions (was D-70) on 2026-11-22
- **What:** the standalone k3s dashboard that came as `k3s-kubernetes.zip` is now a source tree in `otherDashboard/k3s-manager/`, a Go module of its own (so the headnode build never sees it) with the same dependency it already had (`golang.org/x/crypto`, for SSH). Its UI is headnode's: the tokens of headnode's `docs/design.md` copied into its `style.css`, headnode's logo (`headnode-mark.svg`, copied as it is), a sidebar, tables without boxes, native `<dialog>`s, light and dark, vanilla JS built with `h()` and no `innerHTML`, a strict CSP with no inline code, polling with redraw only on change (every 5 s, because each poll runs `kubectl`). New to manage: Overview, pod logs, scale, restart, cordon / uncordon / drain, namespaces, services and ingresses, events, upgrade, kubeconfig download, service start / stop / restart, dry-run validation (the README lists them, with the API). Its text is English, like headnode (headnode's D-14).
- **Why:** the zip was one 65 KB HTML file with Tailwind from a CDN and a Go program that built `sh -c` lines out of request data. Rebuilding it to headnode's rules costs little more than restyling it, and a dashboard that can uninstall a cluster should not have a shell injection in it. The same helper (`kubectlCommand`) now runs everything with separate arguments, names are checked against the Kubernetes name rules first (which also rules out a leading `-`, so a name is never read as a flag), and the kind of a workload comes from a short list. The installer is downloaded by the program and given to `sh -s -`, with the version in the environment: `curl | sh` hid a failed download (sh runs an empty script and says success), and a version typed in a browser was part of the command line. The `{"items", "error"}` shape for lists makes a stopped k3s a message on the page, not a broken page. Tasks (install, upgrade, drain, switches, SSH join) stream their output; they are POSTs read with `fetch`, because they used to be GETs, which any web page on the internet could start through an image tag, and `EventSource` cannot POST. `Secure` applies the idea of headnode's D-22: a POST or DELETE marked cross-site is refused, and it must carry an `Origin` equal to the host (a GET is let through, since nothing that changes anything is a GET and another site cannot read the answer; a link to the dashboard from a chat must still open it). `node-ip` moved from the installer's arguments to `config.yaml`, so that an upgrade (which runs the installer again, and rewrites the unit) keeps it; for an install made by the old version, the upgrade first copies the flag from the unit file into `config.yaml`. The kubeconfig is written with mode `0600` (it was `0644`: any local user was cluster-admin); the dashboard runs as root and does not need it open.
- **Rejected:** adding accounts and sessions now (it would be a copy of headnode's D-23, D-69 and the user table, which is a project of its own; the README says in plain words that there is no login and what to put in front of it). Using `client-go` (a big dependency for what `kubectl` does, and `kubectl` is what people paste when they ask for help). A YAML library for `config.yaml` (the dashboard writes a handful of top-level lists; `configfile.go` reads and replaces only those, and is tested). Showing the kubeconfig in the page (a download is explicit, and the file is never in a page that someone may screenshot). Editing `config.yaml` in the browser (a typo stops k3s from starting; the two switches cover what the first version could change). Keeping the Tailwind CDN (the CSP, and headnode's D-06).
- **As built, after the first run:** `kubectl` is not run at all when there is no kubeconfig (`KUBECONFIG`, `/etc/rancher/k3s/k3s.yaml` or `~/.kube/config`). Without one, kubectl falls back to `http://localhost:8080`, which is this dashboard's own default port, and reported the dashboard's 404 as "the server could not find the requested resource". The klog lines kubectl prints to stderr (`E1121 … memcache.go …`) are dropped from error messages, so the real message is the one shown.
- **Consequence:** anyone who can reach the port has cluster-admin until a login exists. The SSH join does not check the worker's host key (`InsecureIgnoreHostKey`, as before): someone able to answer on the worker's address during a join would receive the cluster token; it is meant for a trusted lab network. The program was written without being compiled or run by its author's assistant (the owner runs the Go commands): the owner's `go test ./...` and a look at each page are the real check. A cluster installed by the old version keeps working; its `config.yaml` mode stays as it was until it is reinstalled.
