# LVM Manager TUI

This talks to your actual system LVM via `vgs`, `pvs`, `lvs`, and `lsblk`, and its action keys run
real, mutating `lvm2` commands (`lvcreate`, `lvextend`, `lvremove`, `vgremove`, snapshots). There is
no mock/demo data in this version.
<img width="1920" height="1038" alt="a4a97c28-e47f-451d-aae7-2b753361bcf7" src="https://github.com/user-attachments/assets/629d5e82-ef78-4474-9f34-a183607abe40" />

## Project structure

```
lvm-tui/
├── go.mod
├── cmd/
│   └── lvmtui/
│       └── main.go          — thin entrypoint: builds a ui.App and runs it
└── internal/
    ├── model/                — plain data types, no I/O
    │   ├── model.go          — VolumeGroup/PhysicalVolume/LogicalVolume/Job/LogEntry,
    │   │                       Status()/UsedBytes()/UsedPercent(), HumanBytes(), CapacityBar()
    │   └── model_test.go
    ├── lvm/                   — real system I/O (the only package that shells out)
    │   ├── lvm.go             — LoadVolumeGroups(): vgs/pvs/lvs/lsblk → []model.VolumeGroup
    │   ├── actions.go         — CreateLV/ExtendLV/RemoveLV/RemoveVG/SnapshotLV/... (mutating)
    │   ├── lvm_test.go
    │   ├── actions_test.go
    │   └── testutil_test.go   — shared fake-PATH-binary test helper
    └── ui/                    — tview layout, panels, forms, key bindings
        ├── app.go             — ui.New() / (*App).Run(); everything you saw rendered
        └── app_test.go        — tests for job/log tracking, selection, and keyboard focus
```

**Why this layout, and what depends on what:**
- `model` has zero dependencies beyond the standard library — it's just data plus pure
  formatting/derivation logic (`Status()`, `HumanBytes()`, etc.). Nothing here can accidentally
  shell out to a real command or touch a terminal.
- `lvm` depends only on `model` (and `os/exec`). It's the *only* package that runs real
  commands. If you ever want a different frontend (a web UI, a CLI that just prints a table, a
  Prometheus exporter), this is the package you'd reuse as-is.
- `ui` depends on `model` and `lvm`, and on `tview`/`tcell`. It has no idea *how* `lvm.LoadVolumeGroups()`
  gets its data — it just calls the function and renders what comes back. This is what made the
  earlier construction-order panic easy to isolate and fix, and it's why the job/log/selection
  logic in `app_test.go` can be tested without spinning up any actual terminal widgets.
- `cmd/lvmtui` is deliberately tiny (10 lines) — all it does is call `ui.New().Run()` and report a
  fatal error if the event loop exits abnormally. This is the standard Go convention: `cmd/` holds
  thin entrypoints, `internal/` holds everything an external project can't import.

This also means `go doc lvmtui/internal/lvm`, `go doc lvmtui/internal/model`, etc. each show a
focused, relevant API instead of one 700-line file's worth of unrelated exported names.

## Requirements

- Linux with `util-linux` (`lsblk`) and `lvm2` installed (`vgs`/`pvs`/`lvs`/`lvcreate`/etc. on PATH)
- **Root privileges** — LVM metadata and device nodes require this. Run with `sudo`.
- Go 1.21+ to build

## Build & run

```bash
git clone https://github.com/alilotfi23/LVM-Manager-TUI.git
cd LVM-Manager-TUI
go mod download
go build -o lvmtui ./cmd/lvmtui
sudo ./lvmtui
```

Running it without root will very likely fail to read anything (you'll see the error in the
header/status panel and Logs) — LVM commands need root even for read-only queries in most setups.

## Releases and GitHub Packages

The release workflow verifies the Go tests and builds the Linux amd64 binary.
Versioned binaries are available from the repository's [Releases](https://github.com/alilotfi23/LVM-Manager-TUI/releases).
The same binary and its LVM utilities are also packaged as an OCI image in
[GitHub Packages](https://github.com/alilotfi23/LVM-Manager-TUI/pkgs/container/lvm-manager-tui):

```bash
docker pull ghcr.io/alilotfi23/lvm-manager-tui:latest
```

Each successful main-branch publish has a `latest` tag and a commit-specific
`sha-<commit>` tag; semantic releases also get a version tag such as `v1.0.0`.
The native executable is recommended for managing host LVM. A container does not
automatically have access to the host's devices, and granting such access can
allow destructive changes to real disks. The package smoke test does not mount
or modify host devices.

## Keyboard navigation

- **Tab / Shift+Tab** — move forward / backward through Navigation, Volume Groups,
  Physical Volumes, Logical Volumes, Jobs, and Logs. The cycle wraps at either end.
- **↑/↓** — move within the focused table or list, or scroll the focused panel.
- The footer shows the active panel. Enter opens the selected navigation item. Active panels and selected rows use distinct highlight colors; navigation follows panel focus. Selecting a PV or LV updates Details and Metadata. Forms and confirmation dialogs retain their own
  keyboard navigation, and closing a dialog restores the previous focus.

## What's real here

- **Volume Groups / Physical Volumes / Logical Volumes panels** — populated by parsing
  `vgs/pvs/lvs --reportformat json --units b --nosuffix`, joined together in `internal/lvm/lvm.go`.
- **Filesystem type / mount point / used space per LV** — from `lsblk -J -b -o NAME,KNAME,FSTYPE,MOUNTPOINT,FSUSED,FSSIZE`,
  matched to each LV by resolving its device-mapper symlink (e.g. `/dev/vg_system/root`) down to
  its kernel device name (e.g. `dm-0`).
- **VG status (Healthy/Warning/Critical)** — computed from `vg_attr` (a `p` flag means a PV is
  missing → Critical) and free-space percentage (<10% free → Warning), with the partial flag in the fourth position of `vg_attr`.
- **Actions** (`n`/`e`/`s`/`x`/`X`/`c`) run real commands via `os/exec` (`internal/lvm/actions.go`):
  - `n` — Create LV: `lvcreate -y -n <name> -L <size> <vg>`
  - `e` — Extend LV: `lvextend -r -L +<size> <lvpath>` (`-r` requests filesystem resizing where supported)
  - `s` — Snapshot: `lvcreate -y -s -n <name> -L <size> <lvpath>`
  - `x` — Remove LV (confirmation required): `lvremove -y <lvpath>`
  - `X` — Remove VG (confirmation required): `vgremove -y <vg>`
  - `c` — Check VG: `vgck <vg>`
  - `r` — Refresh: re-runs `vgs`/`pvs`/`lvs`/`lsblk` from scratch
- **Jobs panel** — a real history of the actions you've run in this session and whether they
  succeeded or failed (not simulated progress bars).
- **Logs panel** — real log lines: what was loaded, what actions ran, and any command errors
  (stderr) verbatim.

## Testing

```bash
go test ./...          # run all tests
go test -v ./...       # verbose
go test -race ./...    # with the race detector (relevant since actions run in a goroutine)
go test -cover ./...   # coverage summary
```

Tests cover the three internal packages, including the keyboard focus regression tests.

**How the tests work without a real LVM system:** `internal/lvm` shells out to real binaries
(`vgs`, `pvs`, `lvs`, `lsblk`, `lvcreate`, ...). The tests never touch your real system — each test
prepends a temp directory of fake executable scripts onto `PATH` (see `testutil_test.go`), so:
- Read-path tests (`lvm_test.go`) feed the parser realistic LVM2 JSON (the same schema
  `--reportformat json` really emits) and assert VG/PV/LV joins, status thresholds, and error
  handling (command missing, nonzero exit, invalid JSON).
- Action tests (`actions_test.go`) use fake binaries that just echo their arguments back, so each
  test asserts the *exact* flags/arguments (e.g. `CreateLV` really invokes
  `lvcreate -y -n <name> -L <size> <vg>`) without ever running a real mutating command.
- `model_test.go` / `ui/app_test.go` cover pure logic: byte formatting, VG status derivation,
  job history, log buffer, and current-selection helpers — no fake binaries needed.
  The UI tests also construct tview widgets and exercise navigation without a real LVM system.

The UI regression tests cover Tab and Shift+Tab, wraparound, active-panel labels, arrow-key
pass-through, and modal focus handling. Terminal-specific rendering still benefits from manual
visual testing.

One real bug this test suite caught and fixed: `CapacityBar` capped the rendered bar width for
percentages over 100%, but printed the raw (uncapped) percentage text — e.g. `150.0%` instead of
`100.0%`. Now both are clamped consistently.

## Known limitations / things to sanity-check on your system

- `lvextend -r` requires `fsadm` (part of lvm2) and support for online resize of your filesystem
  (works for ext2/3/4 and XFS growth; XFS can't shrink).
- There's no `lvreduce` wired to a key yet (shrinking is riskier — the `ReduceLV` function exists
  in `internal/lvm/actions.go` if you want to wire it up, but I intentionally didn't bind it to a
  shortcut).
- `pvmove` and "change VG tag" functions exist in `internal/lvm/actions.go` but aren't wired into
  the UI — straightforward to add a form for them the same way Create/Extend/Snapshot are done in
  `internal/ui/app.go`.
- Destructive actions (`x`, `X`) require an explicit "Confirm" click/press in a modal first.
- Unassigned PVs are not yet shown as independent entries in the VG-centric interface.
- Jobs and logs are session-local. Use a disposable VG before trusting the application with real data.


## Extended storage management

| Key | Action |
| --- | --- |
| Enter | Open the selected navigation panel |
| Tab / Shift+Tab | Cycle panels |
| P | Initialize a blank block device as a PV |
| G | Create a VG using an unassigned PV |
| A | Add an unassigned PV to the selected VG |
| T | Create a thin pool |
| t | Create a thin LV in an existing pool |
| e | Grow the selected LV or thin pool |
| s | Create a classic or thin snapshot |

Select a PV or LV to inspect its attributes and metadata. Thin volumes report their pool, origin, data usage and metadata usage where available. PV status reflects LVM allocation flags, not SMART disk health.

### Read-only inspection

```sh
sudo env LVMTUI_READ_ONLY=1 ./lvmtui
```

Mutating actions are blocked in read-only mode, without root privileges, after a failed state load, or while another job is running. PV initialization refuses existing signatures; VG creation and expansion require an unassigned PV. These checks are not a substitute for backups or device verification.

### Release verification

Run `go test -race ./...`, `go vet ./...` and `go build ./cmd/lvmtui`. Before using on production storage, test navigation, classic volumes, thin pool creation and growth, thin snapshots, and device initialization on disposable VM disks. Manual Linux testing on a file-backed 8 GiB loop device confirmed PV initialization, VG creation, classic LV creation, and cleanup. The maintainer reported the remaining tested operations worked, but individual thin-provisioning results were not recorded here. Automated real-LVM integration testing and verification of subsequent commits are still required. Pool deletion, snapshot merge, filesystem formatting and shrink workflows are not supported by the new UI.

## Roadmap

- Show unassigned PVs independently and improve device selection.
- Refine focus colors, layout at small terminal sizes, and context-sensitive actions.
- Add regression tests for reactive Details/Metadata and simulated terminal rendering.
- Add automated disposable-device integration tests for classic and thin LVM, including failure paths.
- Expand safe storage workflows (PV removal, VG migration, snapshot merge, filesystem management).
- Publish updated release notes and verify packaged binaries; expand architecture coverage.
