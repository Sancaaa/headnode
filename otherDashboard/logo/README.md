# Node family logos

Visual identity for the companion dashboards in `otherDashboard/`: **`infra-node`**, **`orchestra-node`**, and **`workflow-node`** (was `factory-node`, OD-50).

> **Rename in progress (OD-50):** the artwork is unchanged. The files `factory-node-*.svg` (and the folder paths below) keep their current names until milestone FN-R, when they become `workflow-node-*.svg`. The tables below still list the current file names.

Each logo keeps headnode's hexagon mesh (`docs/logo/headnode-mark.svg`) as its base and replaces one host vertex — **bottom-right at `(52.78, 44)`** — with a colored **Special Node** badge and spoke.

![infra-node](infra-node-mark.svg) ![orchestra-node](orchestra-node-mark.svg) ![workflow-node](factory-node-mark.svg)

Open [preview.html](preview.html) in a browser to inspect all marks, overlays, standalone ("sole") special nodes, and sizes on light and dark backgrounds.

---

## 1. Concept: Headnode + Special Node

Every tool in the family follows headnode's "hub and six hosts" metaphor (`docs/logo/README.md`):

- **Center hub + 5 blue host nodes**: shared headnode platform identity.
- **Bottom-right host node (`(52.78, 44)`) + its spoke**: becomes the **Special Node**, accented in the dashboard's color and holding a domain glyph.
- **Cutout halo (`r = 11.2`)**: masked transparently out of the base hexagon ring and spoke so the special node floats cleanly over any background (`#ffffff`, `#f7f5f4`, `#1f1e1e`, `#181717`).

| Dashboard | Special node glyph | Meaning | Light accent | Dark accent |
|---|---|---|---|---|
| `headnode` (reference) | — | Remote host management | `#4b70cc` | `#4b70cc` / `#6c94ec` |
| `infra-node` | **Layers** (3 stacked planes) | Terraform + Ansible · infrastructure layers | `#7c4dd8` | `#a98bf5` |
| `orchestra-node` | **Shipping container** (ribbed box) | k3s · container & workload orchestration | `#0d9488` | `#2dd4bf` |
| `workflow-node` | **Git branch** (branch + nodes) | CI/CD DevSecOps · Actions, secrets, Git | `#e8590c` | `#ff9248` |

---

## 2. Files

All assets live in `otherDashboard/logo/` and come in three forms:

### A. Composite marks ("svg timpa" — full logo, ready to use)

Headnode mesh overlaid with the special node, using an SVG `<mask>` cutout so the gap is transparent on any surface. Same `0 0 64 64` `viewBox` as `docs/logo/headnode-mark.svg`.

| File | Dashboard | Use |
|---|---|---|
| [infra-node-mark.svg](infra-node-mark.svg) | `infra-node` | Favicon, sidebar logo, login card |
| [orchestra-node-mark.svg](orchestra-node-mark.svg) | `orchestra-node` | Favicon, sidebar logo, login card |
| [factory-node-mark.svg](factory-node-mark.svg) | `workflow-node` | Favicon, sidebar logo, login card |

### B. Overlay layers ("svg timpa" — layer only)

Aligned 1:1 to `headnode-mark.svg` (`viewBox="0 0 64 64"`), containing **only** the accented spoke `(32,32) → (52.78,44)` and the special node badge at `(52.78, 44)`. Useful when layering dynamically over `headnode-mark.svg` in CSS/SVG or design tools.

| File | Dashboard |
|---|---|
| [overlay/infra-node-overlay.svg](overlay/infra-node-overlay.svg) | `infra-node` |
| [overlay/orchestra-node-overlay.svg](overlay/orchestra-node-overlay.svg) | `orchestra-node` |
| [overlay/factory-node-overlay.svg](overlay/factory-node-overlay.svg) | `workflow-node` |

> Note: Stacking `overlay/*-overlay.svg` directly on top of `headnode-mark.svg` covers the underlying blue dot and spoke, without the `1.7` unit transparent ring cutout. Prefer the composite `*-mark.svg` files in production HTML so the halo cutout stays crisp.

### C. Standalone special nodes ("each special node sole")

Each special node badge isolated on its own `viewBox="0 0 24 24"` canvas (`cx="12" cy="12" r="10.5"`), without the headnode hexagon. Useful for dashboard switcher pills, sub-nav badges, or compact UI indicators.

| File | Dashboard |
|---|---|
| [sole/infra-node-sole.svg](sole/infra-node-sole.svg) | `infra-node` |
| [sole/orchestra-node-sole.svg](sole/orchestra-node-sole.svg) | `orchestra-node` |
| [sole/factory-node-sole.svg](sole/factory-node-sole.svg) | `workflow-node` |

---

## 3. Geometry & Colors

### Geometry (`0 0 64 64`)

- **Base hexagon**: pointy-top, radius `24`, center `(32, 32)`, vertices `(32,8)`, `(52.78,20)`, **`(52.78,44)`** *(special node)*, `(32,56)`, `(11.22,44)`, `(11.22,20)`.
- **Outer nodes (5 regular)**: `r = 5`, filled with base blue.
- **Head node (center)**: `r = 8`, filled with base blue.
- **Spokes**: `stroke-width = 3`, `stroke-linecap = round`. Spoke 2 `(32,32) → (52.78,44)` uses the dashboard accent color.
- **Ring**: polygon `stroke-width = 2.5`, `stroke-linejoin = round`, `stroke-opacity = .3`.
- **Mask cutout**: circle at `(52.78, 44)`, `r = 11.2` (applied to the ring, spokes, and base nodes).
- **Special node badge**: circle at `(52.78, 44)`, `r = 9.5`, filled with the dashboard accent color.
- **Special node glyph**: drawn on a `24 × 24` local grid, `stroke-width = 2.6`, `round` caps/joins, transformed via `translate(46.53 37.75) scale(0.5208)` (12.5 × 12.5 px in the 64 × 64 grid).
- **Sole special node (`0 0 24 24`)**: circle at `(12, 12)`, `r = 10.5`; glyph transformed via `translate(5.1 5.1) scale(0.575)`.

### Adaptive light / dark colors

Every SVG ships light-theme colors directly as element attributes (for vector editors and non-CSS renderers) and overrides them inside `<style>` with `@media (prefers-color-scheme: dark)` so browsers switch automatically when loaded via `<img>` or `<link rel="icon">`:

| Role | Light | Dark |
|---|---|---|
| Base blue (`headnode` mesh) | `#4b70cc` | `#6c94ec` |
| `infra-node` accent | `#7c4dd8` | `#a98bf5` |
| `orchestra-node` accent | `#0d9488` | `#2dd4bf` |
| `workflow-node` accent | `#e8590c` | `#ff9248` |
| Glyph stroke inside badge | `#ffffff` | `#14121a` |

---

## 4. Usage & Integration

- **Where each mark goes when wired into the apps**:
  - `otherDashboard/infra-manager/web/static/` → copy `infra-node-mark.svg`
  - `otherDashboard/k3s-manager/web/static/` → copy `orchestra-node-mark.svg`
  - `otherDashboard/factory-node/web/static/` → copy `factory-node-mark.svg`
- **HTML**: keep `<img class="org-logo" src="/..." alt="">` and `<link rel="icon" type="image/svg+xml" href="/...">`. Write the app name (`infra-node`, `orchestra-node`, `workflow-node`) as normal lowercase UI text beside the mark (matching `docs/logo/README.md` §5).
- **Small sizes**: at `16 px` favicon size, the tiny glyph detail inside the badge becomes subtle while the colored bottom-right node and blue hex remain clearly distinct across all three tabs.
- **Rules**: keep the bottom-right `(52.78, 44)` position consistent across the entire family; do not rotate, add drop shadows, or mix accent colors between dashboards.
