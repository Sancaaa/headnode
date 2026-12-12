# kit: one reference copy of the shared code (OD-36)

`infra-node`, `workflow-node` (was `factory-node`, OD-50) and `orchestra-node` are separate Go modules that share a lot of code, copied
on purpose (OD-04, OD-28). Copies drift. The kit holds **one reference copy** of what they share, and
`kitcheck` says where a tool differs from it, and can copy it back in.

The plan and its stages (K0 to K4) are in [`../plans/06-kit.md`](../plans/06-kit.md).

## The order: headnode → kit → tools

- The look and the UX follow headnode, the most mature of the dashboards.
- The Go accounts layer follows `infra-node` (three roles: viewer, operator, admin).
- headnode's files are only ever read, never changed from here.
- Logos are not in the kit (OD-35): each tool has its own mark from `../logo/`.

## Layout

```
kit/
  go.mod          module kit, so the kit is fenced off from headnode's module and the tools'
  kit.json        the manifest: the tools, and what is shared with which tool
  cmd/kitcheck/   the checker (stdlib only)
  _shared/        the reference files
```

`_shared` starts with an underscore because the go tool skips such folders. The kit's Go files are written
for the tools (`import "kitmodule/internal/store"`), not for the kit's own module, so they must never be
compiled here.

## What kit.json holds

```json
{
  "tools":   { "infra-node": { "dir": "../infra-manager", "module": "infra-node" } },
  "files":   [ { "kit": "_shared/web/sadaharu.jpg", "to": "web/static/sadaharu.jpg" } ],
  "regions": [ { "kit": "_shared/web/kit.js", "to": "web/static/app.js", "names": ["api"] } ]
}
```

- **`files`**: whole files.
  - Text files (`.go .js .css .html .svg .md .json .sh .sql`) are compared without line endings, and
    `kitmodule/` is filled in with the tool's module.
  - Anything else (a picture) is compared byte for byte.
- **`regions`**: named parts of a file that also holds the tool's own code. Both the kit file and the tool
  file mark them, in whatever comment the language uses:

  ```js
  // kit:begin api
  async function api(method, path, body) { ... }
  // kit:end api
  ```

  Only the lines between the markers are compared and replaced. The text after the name on a marker
  line is free (the tools say where the code comes from). A comment must never spell a marker out, or
  kitcheck takes it for one.
- **`tools`** (on a file or a region item): the tools it applies to. Empty means all of them.
- **`headnode`** (optional): headnode's stylesheet and the kit region that holds the tokens. kitcheck
  lists where the two part, under "headnode tokens". That list is information: it never changes the exit
  code, and headnode is never written to.

Paths in `kit.json` are relative to its own folder. Paths in `to` are relative to the tool's folder.

## Commands

Run them in `otherDashboard/kit/`:

```
go run ./cmd/kitcheck           report ok / DRIFT / MISSING per tool and item
go run ./cmd/kitcheck -sync     copy the kit into the tools where they differ, then report
go test ./...                   the checker's own tests
```

Exit codes:
- 0: everything matches.
- 1: something drifted or is missing.
- 2: the check itself could not run (a broken manifest, a broken marker, a missing kit file).

## Rules

- **Change a shared part in the kit, then sync.** Never edit a kit file or a kit region inside a tool: the
  next `kitcheck` reports it as drift, and `-sync` overwrites it.
- **A sync never touches a tool's own code.** Outside the markers nothing changes, and each file keeps its
  line endings.
- **Markers are put in by hand.** A region missing in a tool is reported as MISSING, never invented, because
  where the code belongs in a tool's file is that tool's choice.
- **A tool that needs something different** leaves the item: give the item a `tools` list without it, and
  say why in `../decisions.md`.
- **Every stage ends with no DRIFT and no MISSING**, plus `go test ./...` in each changed tool.
