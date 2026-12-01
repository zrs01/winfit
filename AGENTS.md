# winfit — Agent Guide

Go CLI that sets the position and size of desktop application windows on
Windows 10/11 (x64, ARM64). Target by window title, application name, or
exact handle; with no target flag it moves the CLI's own console window.
Usage examples: [README.md](README.md). This file is the authoritative
record of semantics and decisions.

Positional shorthand for the root move command (`paths: flags.go, run.go`):
the first positional token is the implicit `--app` target, the rest are
edge values in slot order (top/right/bottom/left) — `winfit notepad 0
60% 0 0` ≡ `winfit --app notepad -t 0 -r 60% -b 0 -l 0`. A first token that
parses as a position value switches to the self-console form. Missing
trailing values stay nil; >4 values is an exit-2 usage error. It never
combines with position/size flags or selector flags (exit 2); `--monitor`,
`--topmost`, `-k` are allowed.

Non-goals: animations, virtual-desktop management, hotkeys, always-on-top
or any z-order changes, non-Windows platforms.

## Layout & boundaries

- `main.go` / `flags.go` / `run.go` / `get.go` / `pick.go` / `logging.go` —
  CLI assembly (urfave/cli/v3, flags use `Aliases:` for shorts) and
  orchestration: parse → resolve target (incl. the ambiguity prompt) →
  compute rect → apply → report the actual rect. `selectorFlags()` is shared by
  the root move and `get`; `get.go` is the read-only half (no geometry
  flags).
- `internal/place` — the ONLY place placement geometry is encoded (px/%
  parsing, derived sizes, keep-aspect, system-minimum clamps, and the
  frame↔drawn-bounds mapping `Insets`/`InsetsFromRects`). Pure numbers;
  never imports syscall.
- `internal/target` — pure selection rules (title/app matching, multi-process
  rooting, ambiguity policy) as pure functions over injected inputs
  (z-ordered window list, `Image`/`Parent`/`ForegroundPid` funcs). No
  syscalls here either.
- `internal/winapi` — all Win32 calls (`winapi_windows.go` via
  golang.org/x/sys/windows LazyProc; `winapi_other.go` stubs return
  "unsupported"). Policy-free: testable logic belongs in place/target.
  `FrameInsets` measures the invisible resize border (two rects in,
  `place.InsetsFromRects` judges them); `Restore` un-minimizes/un-maximizes.
- `internal/picker` — the bubbletea selection list for ambiguous matches.
  Renders rows handed to it; no Win32, no geometry. Key handling lives in
  `model.Update` so it is testable without a terminal.
- Diagnostics and errors are standard library only: `log/slog` on stderr
  so stdout stays parseable, and `errors`/`fmt.Errorf` with `%w` — `main`
  walks the cause chain at debug level instead of printing stack traces.
  `logging.go` picks the handler: `consoleHandler` for an attached console
  (no timestamps, `level:` tag colored red/yellow/cyan/dim, attributes as
  trailing `key=value`), slog's text format with `time=` when stderr is
  piped or redirected. Colors only after `winapi.EnableVT` turns on
  virtual-terminal processing for the handle (off on pre-Win10 conhost).
  Level comes from `LOG_LEVEL`: `error|warn|info|debug`, `trace` ≡ debug.

Invariant: `go build ./...` and `go test ./...` pass on Linux CI — keep the
non-Windows stubs in sync with the windows implementations.

## Commands

- `make` — build `bin/winfit.exe` (host arch; version from `git describe`).
- `make test` / `make fmt` / `make clean` / `make windows` (cross-build the
  release `windows_amd64` binary into `build/`).
- Releases: push a `v*` tag → `.github/workflows/release.yml` runs GoReleaser
  (`.goreleaser.yaml`) on ubuntu-latest, publishing zipped
  `windows_amd64`/`windows_arm64` binaries + `checksums.txt` + changelog to
  the GitHub Release. `main.version` comes from the tag
  (`-ldflags -X main.version=<tag>`), same stamp as the Makefile — the
  version is derived from the tag, never hand-edited into a source file.
  `CHANGELOG.md` carries the curated, consumer-facing notes (write the entry
  in the same change as the feature; the release body itself is generated
  from the commit list, with `^docs:`/`^test:`/`^chore:` filtered). Check the
  packaging locally with `goreleaser release --snapshot --clean` (output in
  gitignored `dist/`).
- CI: `.github/workflows/ci.yml` — `go build ./...`, `go test ./...`, gofmt
  check on Linux, plus `make windows` and a `GOARCH=arm64` build.
- `modd` (`modd.conf`) re-runs `go test ./internal/...` on Go changes.
- Never introduce sh-only syntax (inline `VAR=x cmd`, `||`, `2>/dev/null`,
  `rm`, grep/awk): the Makefile pins `SHELL=cmd.exe` on Windows because
  Trend Micro blocks Git's `sh.exe` from forking (see global AGENTS.md).

## Value semantics

- All position/size flags accept `<px>` or `<n>%`; `%` suffix required,
  fractions allowed (`33.3%`), negatives allowed on position flags.
  No keyword values on any flag (`100%` is how you fill).
- Positions are absolute: pixels (or % of the reference work-area extent on
  that axis) measured inward from the named edge of the work area (taskbar
  excluded). Flush-to-edge is `0`. There is no relative-nudge syntax
  (`+100`) anywhere.
- Offsets and sizes are measured to the **drawn bounds**, not to the frame
  rect `GetWindowRect`/`SetWindowPos` speak. Windows draws an invisible
  resize border inside the frame rect (~7 px at 100% scaling on
  left/right/bottom and 0 on top; ~8 px all round when maximized), so a
  frame-rect `0` leaves a hairline gap — the complaint Snap and maximize
  never earn. `--left 0` therefore lands the drawn window on the work-area
  edge and lets the border hang outside it. The mapping is `place.Insets`
  (`Visible`/`Frame`); `winapi.FrameInsets` measures it and falls back to
  all-zero — frame-rect semantics — when the window has no thick frame or
  the DWM answer fails the sanity policy in `place.InsetsFromRects`.
  Compensation is applied in physical px; only flag values go through
  `Spec.ScaleLogical`.
- One horizontal + one vertical value fully determine a position; an axis
  with no flag keeps that coordinate (one-axis moves work).
- Given both `--left` and `--right` without `--width`, the pair is a
  **derived size**: `width = workarea_width − left − right` (resolved to px
  first, so `--left 100 --right 20%` mixes fine). Same for top+bottom.
  Explicit `--width` wins over a derived width (warning logged).
- Sizes are absolute px or % of the reference work-area dimension; >100% is
  accepted (not capped at the work area). `100%` on both axes without position
  flags keeps the current corner and hangs past the work-area edge — pass
  `--left 0 --top 0` (or `--right 0 --bottom 0`) to fill it exactly (the
  drawn bounds fill it; the border overhangs) — never `SW_MAXIMIZE`; styles
  untouched; fills only its own monitor.
- Resize anchor (no position flag): top-left by default; the right/bottom
  edge is held (window grows leftward/downward) when requested via
  `--right`/`--bottom` in the same call or when the drawn bounds already
  touch that work-area edge (`anchorKeep` compares the visible rect, so an
  OS-snapped window counts as flush).
- The system minimum tracking size (`SM_CXMIN/CYMIN`) clamps the **frame**
  rect, because that is what `WM_GETMINMAXINFO` clamps; `Compute` restates it
  in drawn-bounds space (`min − insets`) before clamping, so the border
  counts toward the minimum.
- `--keep-aspect` (-k): aspect = current drawn w/h before any change. Both
  dims requested → largest size at that aspect fitting the requested box
  (contain-fit); one dim requested → the other scales by the aspect. A
  derived width counts as the width input. Applied before the system-minimum
  clamp.
- No position or size flags at all → help + exit 1 (nothing to do).
- Exit codes: 0 ok, 1 runtime error (target errors, API failure),
  2 usage error (cli/v3 convention).

## Reading (`get`)

- `winfit get` = `selectorFlags()` + `--json`, no geometry flags; it reads
  the window's own monitor (no `--monitor`) and does not refuse a
  cross-session target, since reading moves nothing.
- Reported numbers are the flag contract in reverse: `position` (left/top),
  `size` (width/height) and `from` (right/bottom) are logical px measured
  from the work-area edges to the **drawn bounds** — the same values
  `--left/--top/--right/--bottom/--width/--height` take — so `get` output
  pastes straight into a move and an OS-snapped window reads `0` at every
  edge. `rect` and `workArea` stay the raw physical px from `GetWindowRect`,
  so a flush window's `rect` overhangs the work area by the invisible border;
  `percent` is scale-invariant. `measure` in `get.go` assembles the blocks
  from `place.EdgeOffsetsFrom`, `place.PercentagesFrom` and
  `place.PhysicalToLogical` (inverse of `Spec.ScaleLogical`) — the
  conversions are never inline there.
- Monitor attribution (`monitorOf` in `get.go`): exact work-area match
  against `winapi.Monitors()`, then containment; index 0 = unknown.
- State notes come from `winapi.WindowState` (`IsIconic` + `WS_MAXIMIZE`):
  minimized ⇒ the rect is the restored geometry, and the border cannot be
  measured while minimized (`get.go` zeroes the insets and reports that rect
  as-is). `WS_MAXIMIZE` alone is not taken as evidence of a maximize —
  `SetWindowPos` can leave the bit set on a small window — so only drawn
  coverage ≥ `maximizedFillPct` of the work area is called maximized (a true
  maximize fills the work area; the border hangs outside it).

## Target resolution

Precedence: `--hwnd` → `--title` → `--app` → self.

- Candidate filter (all selectors, via `EnumWindows`): top-level, visible,
  **unowned** (`GetWindow(GW_OWNER)==NULL`), `WS_CAPTION`, non-empty title,
  not `WS_EX_TOOLWINDOW`/`WS_EX_NOACTIVATE`.
- `--title` / `--app` are both case-insensitive **substrings**. For `--app`
  the image basename is compared after trimming a trailing `.exe` from the
  pattern; candidates owned by the current PID are skipped.
- `--hwnd`: hex with or without `0x`, validated by `IsWindow` + the filter.
  Unique per live window but recyclable — stale handles error with a
  `winfit list` hint.
- Ambiguity (N>1 surviving windows): `target.Select` returns
  `*target.AmbiguousError` carrying the survivors in z-order, and
  `pick.go` renders them as a bubbletea list (`picker.Pick`): up/down or
  k/j move, typing filters over title/app/class/hex-HWND, esc clears the
  filter then cancels on the second press, ctrl-c cancels, enter picks.
  Cancel ⇒ error + exit 1 (nothing moved). `--topmost` (= first match in
  EnumWindows z-order, front→back, no extra API call) and a tightened
  pattern skip the prompt. Without a TTY on stdin AND stdout (scripts,
  CI) the prompt is skipped and the error keeps the `winfit list` →
  `--hwnd` / `--topmost` hint. Zero matches: error with selector echo +
  `list` suggestion. Never guess.
- Multi-process apps (`chrome.exe` × N), in order: (1) window-first — only
  PIDs owning filter-passing windows count, so helper/renderer children
  self-eliminate; (2) process-tree rooting via
  `CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS)` — prefer PIDs whose parent
  runs a different image (main processes are spawned by the shell; children
  by the same exe); (3) tie-break: PID owning the foreground window, then
  most candidate windows, then lowest PID; (4) still tied → ambiguity
  policy, never silent pick. Rooting narrows the PROCESS only: when the
  winning PID still owns several filter-passing windows, those windows are
  the ambiguity list (unless `--topmost`).
- Self (no selectors): `GetConsoleWindow()`, else attach the parent's
  console; walk `GetAncestor(GA_ROOTOWNER)` — under Windows Terminal the
  console HWND is a hidden conhost pseudo-console and this lands on the
  visible `WindowsTerminal.exe` window, moving **all tabs** (accepted).
  `list` hides this process's own console.
- Cross-user guard: `ProcessIdToSessionId` target vs own PID; windows in
  another session (hence another user) are refused with a clear error.
  Same-user elevated targets simply fail at `SetWindowPos` with the raw
  API error.
- Reference monitor: the window's own (`MonitorFromWindow`) or `--monitor`
  (1-based index or device name like `\\.\DISPLAY2`, via
  `EnumDisplayMonitors`). All px/% values resolve against the reference
  work area; `--monitor` with no position flags moves the window carrying
  its current edge offsets.
- `winfit list [--title|--app]` prints `HWND PID APP CLASS TITLE` in
  z-order; APP is the exe basename with `.exe` trimmed. It is the discovery
  half of `--hwnd`.

## Safety & boundary rules

- No screen-edge restriction: moves and resizes apply as requested — sizes
  may exceed the work area, positions may be negative — so a window may be
  placed partly or fully outside it. Sizes are clamped only up from the
  system minimum tracking size (`SM_CXMIN/CYMIN`, against the frame rect);
  there is no reachability floor and no corrective pass. A `0` edge
  deliberately puts the frame rect outside the work area by the border width.
- Apply is ONE `SetWindowPos` (`SWP_NOZORDER|SWP_NOACTIVATE`; `SWP_NOSIZE`
  dropped when resizing): atomic move+resize, never steals focus,
  preferred over `MoveWindow`/`ShowWindow`. Iconic or maximized windows go
  through `ShowWindow(SW_RESTORE)` via `winapi.Restore` **before measuring**
  (`run.go`): a maximized window ignores the move outright, and measuring one
  would take its maximized rect and padded border as the placement base.
  `SetWindowRect` re-checks as a guard.
- After the call, re-read `GetWindowRect` (the window may refuse the size
  via `WM_GETMINMAXINFO`) and report the actual rect: the drawn bounds —
  which is what the flags mean — with the raw frame rect appended in
  brackets when the border makes the two differ.
- Reference frame: positions and size `%` values resolve against the
  reference work area (taskbar/app bars excluded), but windows are not
  confined to it.
- DPI: `winapi.Init()` sets per-monitor-v2 awareness at startup via
  `SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2)` (runtime call, no
  manifest; falls back to `SetProcessDPIAware()` pre-1607). Flag pixels are
  logical, scaled by `GetDpiForWindow(target)/96`; percentages are
  scale-invariant. `FrameInsets` returns physical px and is applied
  unscaled — it comes off the same API pair as the rect itself.
- `ImageName` tries `PROCESS_QUERY_INFORMATION` then
  `PROCESS_QUERY_LIMITED_INFORMATION`: UWP-era processes (Notepad on Win10
  19045) refuse the LIMITED mask. `GetConsoleWindow` lives in kernel32, not
  user32. Negative `GWL_*` indices need a runtime `uptr(int)` helper
  (compile-time `uintptr(-20)` overflows).

## Testing

- `internal/place`, `internal/target` and the `internal/picker` key model:
  table-driven unit tests, pure functions, no build tags, run anywhere; plus
  a property-style invariant: any resize request ⇒ output size at least the
  system minimum, checked against the frame rect with and without a border.
  These helpers also carry the read-back path used by `get`:
  `EdgeOffsetsFrom`, `PercentagesFrom`, `PhysicalToLogical` (round-trip
  pinned at 1.25/1.5/2× scaling).
- The invisible border is pinned with no live HWND: `Insets` Visible/Frame
  round-trip; `InsetsFromRects` rejects a border past `place.maxInset` or
  bounds that leave nothing visible; `Compute(..., insets)` pins that a `0`
  edge overhangs the work area by the border
  (`TestComputeFlushToEdgeOverhangsBorder`), the anchor fires on drawn-bounds
  contact (`TestComputeAnchorHeldWhenVisiblyFlush`), and the minimum clamps
  the frame rect (`TestComputeMinimumIsFrameSized`). `get_test.go` pins the
  same numbers out of `measure`, including a 150%-scaled flush window.
- Root tests (`pick_test.go`) pin that
  `*target.AmbiguousError` survives `%w` wrapping (else the picker
  never runs) and that a piped run keeps the non-interactive hint.
  `get_test.go` pins the stable `--json` key set, the flag-ready numbers in
  the human report, the three state notes, and `monitorOf`.
- The picker draws ASCII only (`>` cursor, `^ n above`, `v n more`):
  legacy conhost fonts rasterize box-drawing glyphs as `?`/`u`.
- Anything needing real HWNDs stays manual/live (`winfit list`, moving
  Notepad); no Windows-gated test binaries currently.
- Manual matrix when relevant: Win10/11, single/dual monitor, 100/150/200%
  scaling, conhost vs Windows Terminal. The border check: `winfit notepad
  -l 0 -t 0 -r 0 -b 0` must be indistinguishable from snapping the same
  window to the work area (no hairline gap), and `winfit get` must then read
  `0` at all four edges with a `rect` overhanging by the border.

Updated: 2026-12-01 — edge offsets and sizes now measure the **drawn
bounds**, not the frame rect: `place.Insets` + `winapi.FrameInsets` remove
the invisible resize border, so `0` lands flush like Snap and maximize;
`winapi.Restore` runs before measuring; `get`/`measure` and the move report
follow the same contract.

Updated: 2026-11-29 — removed the screen-edge restrictions: no ≥ 64 px
reachability floor, no work-area containment on resize, no corrective
containment pass; sizes are clamped only up from the system minimum. Earlier
same file: added `winfit get` (read position/size, `--json`), `place`
read-back helpers, `winapi.WindowState` (2026-11-21, with the GoReleaser
release pipeline). Sole semantics
source; ambiguous matches resolve
through the `internal/picker` selection list, `target.Select` reports them
as `*target.AmbiguousError`; logging/errors are stdlib `log/slog` +
`errors` with a human `consoleHandler`, `internal/logging` is gone).
