# Skins: Platinum and another look

The record of the work toward a second look for the desk, CDE, beside
Platinum. It says what was measured, what was decided and why, each step
that landed, how each step was proven, and how to take each one back.
Keep it current: a step is written here in the commit that lands it.

Platinum stays the default and the law (`docs/platinum.md`). Nothing here
changes how Platinum looks: every step that touches the desk is compared
against the build before it, pixel for pixel.

## Where this began

- 2026-11-10: the mockup "exe on CDE", the desk as Solaris CDE/Motif with
  a 12-section design system, hub post 61c480e0 (page kept at
  `~/.exe/workspace/Artifacts/exe on CDE.html`). A mockup only.
- 2026-11-21: Livid liked it and asked how risky a switchable CDE skin
  would be, fearing that logic and look are not cleanly apart. The
  evaluation below was the answer. Livid then said to go ahead: take a lot
  of notes, keep every step safe to revert, and do the "don't repeat
  yourself" part first, which is worth having with CDE or without.

## The evaluation (2026-11-21, at 53a0738)

Two kinds of thing were weighed apart:

- **A CDE skin**: the same desk and the same behaviour, drawn in CDE.
  Moderate risk, and most of it is work, not tangle.
- **A CDE desk**: the Front Panel in place of the menu bar and the Control
  Strip, minimize-to-icon in place of collapse, the window menu,
  workspaces One to Four. High risk: that is new behaviour, split by skin.

What is already apart, and helps:

- Window behaviour is bound by class, not by place. `initWindow` finds
  `.tbox.close`, `.tbox.zoom`, `.tbox.shade` by name, so CSS can move and
  redraw them. The places even line up: Platinum's close box sits left and
  zoom and collapse right; CDE's window-menu button sits left and maximize
  and minimize right.
- Resizing from every edge exists (`.win-edge`); CDE's frame is that.
- Colours go through one layer. `internal/theme` turns every colour of
  every page the daemon serves into a variable, apps in other repos too
  (one origin, `page.go` injects into each page). A CDE palette would be
  a third set beside day and night. But its kinds are jobs (text, ground,
  line, bevel), and CDE's colour sets are places (active frame, text
  area, menus, Front Panel), so the mapping needs the selector too.
- The controls are shared: 26 of the 27 apps link one or more of the
  `/platinum/` blocks (tokens, controls, menu, popup, scrollbar, dialog,
  checkbox, combo), and 22 link `controls.css`, the button and the field.
  Activity, City, Planet, Writer and Easel do not link `controls.css`;
  City links no block at all.
- No inline-script policy on the desk page (no Content-Security-Policy),
  and no selector or script depends on the order of a title bar's parts.

Where the risk is, by part:

| Part | Risk | Why |
|---|---|---|
| Colours | low | the night's engine carries a palette; jobs ≠ CDE's sets |
| Window frame | low–medium | CSS can redraw it; the 40 written bars (step 1) |
| Shared controls | medium–low | five apps do not link the shared button and field |
| Bevels | **high** | Platinum is a 1px bevel inside a black line, Motif 2px shadows and no line; 84 `inset` bevels written in the desk's sheet, 136 in the apps'; colour cannot change a width, and without rewriting them CDE is "Platinum recoloured" |
| Type face | medium | layouts are fitted to Charcoal 12px: 20px buttons, 58px OK and Cancel, fixed-size windows, Chinese and Japanese |
| Canvas-drawn apps | medium | Solana, Tides, Activity, Welcome, Paint keep day and night sets; CDE needs its own |
| Icons | low | most of the ~620 colours in the desk's script are icon art and chart colours; icons can stay |
| Phone | keep Platinum | 95 `body.mobile` rules; CDE never had a phone |
| Emulated Mac pointer | low, a gate | the viewer measures its frame (`getBoundingClientRect`), no fixed numbers; `exe-macosx-pointer-test.js` must pass on any frame-geometry change |

The standing cost is the largest risk. In the 30 days before 2026-11-21
there were 121 `Desktop:` commits by two agents, all written to Platinum,
with `docs/platinum.md` (1,665 lines), CLAUDE.md and tests such as
`TestControlsAreShared` pinning one look. Every UI change would be checked
in two skins, by day and night, at three ratios, and on a phone. The night
stayed whole because `TestThemeNight` names a colour with no night; sizes
have no such net, and one is needed before a skin ships.

Measured that day: `ui/index.html` 16,148 lines (146 KB of sheet, about
920 rules; 704 KB of script, 535 functions). 27 apps: 14 system apps (Mac
OS X Intel among them, which an ARM host does not show, so spark's desk
lists 26) and 13 from six folders (`/www/exe-apps`, `/www/exe-city`,
`/www/exe-planet/apps`, `/www/exe-easel/apps`, `/www/exe-projects/apps`,
`/www/exe-vnc/apps`). Their HTML, CSS and JS hold about 36,400 lines and
1,959 colours written out. (The first count, told to Livid, said 20 of 26
apps, about 40,000 lines, and Solana among the five; a path with a space,
World Clock, was missed and City's folder held more than the app.)

## Decisions (2026-11-21)

1. Build the skin, not the desk: the desk window chrome and the shared
   blocks in CDE; apps take the CDE palette through the colour engine;
   the phone stays Platinum. The Front Panel waits until the skin has been
   lived with.
2. First the preparation that helps Platinum too, each a step of its own
   that ships on `main`:
   - one function makes the window title bar (step 1, done);
   - variables for bevel width, title-bar height and button height, so a
     skin changes numbers, not rules (with the spike, not before);
   - a `data-skin` on every page, carried as `data-scheme` is (with the
     spike).
3. Everything CDE is tried on a scratch daemon in a detached worktree and
   shown to Livid before any of it comes to `main`.
4. Out of scope unless Livid says: the hub's public pages, the homepage
   (`internal/server/site/`), stats; these carry Platinum of their own.

## Step 1: one function makes every title bar (done, 2026-11-21)

Base: 53a0738. The commit: 0af9b15, "Desktop: every window's title bar
is made by one function". Built and restarted on spark the same day; not
pushed.

Before, the title bar was written out 40 times in `ui/index.html`, all
the same parts: 28 in the page's markup, 8 in `innerHTML` template strings
(`openAppWin`, `openFinderWin`, `openIconEditor`, `openEditorWin`,
`openPageWin`, `openImageWin`, `openMovieWin`, `openHostTermWin`) and 4
built with `el()` in the Claude Code window (Get Info, Prompts, Search,
New Session). A 41st, the Stickies' bar (`stickyShow`), is a note's:
glyph boxes, no stripes, no title. It stays as it is.

Now:

- `tbFill(bar, spec, title)` and `titleBar(spec, text)` live in a small
  `<script>` placed after the page's windows and before the main script,
  between `// titlebar-builder:begin` and `// titlebar-builder:end`. The
  same script fills every `.titlebar[data-tb]` in the page and removes the
  attribute, so the DOM after it is what the page held before. It runs
  as soon as the page's windows are parsed, before the main script.
  On a slow link a frame can come between the two. Measured with the
  network at 750 kbit/s: one frame drew Virtual Machines' bar with its
  title alone, at its full 17 px, then whole (the old build: none). It is
  the only page window shown at load. Nothing moves. The same desk then
  waits about 13 s for its main script, still in English and with its
  windows where the markup puts them, so that frame was left as it is.
  The builder's own comment in 0af9b15 says "the bars are whole before
  any paint", which overstates it. Correct it the next time the builder
  is changed, and list that commit in "Taking step 1 back" below.
- spec: words, `close`, `zoom`, `shade`; `close:<id>` gives the close box
  an id; `""` a bar with stripes and title only; `alert` the alert's bar.
- A bar in the markup keeps its `.title` (text and id), so `l10nDom` and
  the catalog test see the same text nodes as before.
- `internal/server/titlebar_test.go` (`TestTitleBarsAreBuilt`) fails on a
  stripe, a title-bar box or a `titlebar` written outside the builder, on
  a page bar without `data-tb`, and when fewer than 28 page bars say
  `data-tb`. Proven to fail on a hand-written bar before it was committed.
- `docs/platinum.md`, "Chrome the desktop draws", says the recipe.
- The builder's script starts with its comment, and `"use strict"` comes
  after it. `TestUITextTranslated` (l10n_test.go) reads the desk's main
  script from the first `<script>` followed by `"use strict"`; with the
  directive first, it read the builder instead and panicked. A comment
  ahead of the directive leaves strict mode on.

Not changed by step 1, and each a copy of its own: `ui/offline.html`,
`site/index.html`, `site/badge.html`, the Hub app's alert, and title bars
inside the apps Planet, Writer, Easel and Projects. They are other
documents and do not run the desk's script.

How it was proven: the build before (`exe-old`, 53a0738) and after
(`exe-new`) ran on two scratch daemons, :7796 and :7797, and
`~/tools/exe-skins/` compared them (its README says how to run it again):

- every `.titlebar` in the DOM, structure and text: the same;
- the six kinds the script makes, old code against new: the same;
- 31 to 33 windows opened alone, each: window x, y and width, the bar's
  box and each part's box, the bar's pixels: the same. Opened were the
  page's windows, the dialogs on their veils, an app (Activity Monitor), a
  Workspace folder and the Icon Editor. The editor, page, picture, movie
  and Terminal windows and the four Claude Code dialogs were compared as
  markup only (old code against new, as built): their bars are the same
  markup, `titleBar("close zoom shade")` and the rest;
- at ratios 1, 1.5, 2 (desk) and 3 (phone), by day and by night: 786 to
  789 checks a run (the count moves with a window or two the desk opens
  by itself), 0 differences. English on the final build; Chinese on the
  build just before, which differed only in where a comment stood;
- zoom, shade, unshade and close clicked on Configuration and an app
  window, every id on a bar part present: the same on both;
- `go test ./...` passed.

The emulated Mac pointer test was not run: no box moved by a pixel.

### Taking step 1 back

Take back the code and keep these notes. Do not run `git revert` in this
shared tree: it goes through the shared index, and it would also delete
this file, which later commits change. Reverse the step's code files in
the working tree and commit them with `agent-commit`:

```sh
cd /www/exe && git status    # leave the other agent's files alone
F="internal/server/ui/index.html internal/server/titlebar_test.go"
git show 0af9b15 -- $F | git apply -R    # the 40 bars come back, the builder goes
# by hand: delete the docs/platinum.md bullet "A desk window's title bar is made by one function"
deploy/agent-commit -m "Desktop: title bars are written out again (reverts 0af9b15)" $F docs/platinum.md
export PATH=$PATH:/usr/local/go/bin && make build
XDG_RUNTIME_DIR=/run/user/1000 systemctl --user restart exe
```

Then say here why it was taken back. A desk page reloads itself when it
hears the new build. `git apply -R` refuses, and changes nothing, when a
later commit changed the lines a hunk touches or stands next to; then edit
by hand with the table below. The reverse is
clean only while no later commit calls `titleBar()` or writes a `data-tb`
bar. After one does, take step 1 back and then write each later bar out by
hand (the test goes with the step, so nothing stops that).
The builder's output, exactly (a page bar keeps its own title element):

| spec | markup |
|---|---|
| `close zoom shade` | `<div class="titlebar"><button class="tbox close"></button><div class="stripe"></div><div class="title">…</div><div class="stripe"></div><button class="tbox zoom"></button><button class="tbox shade"></button></div>` |
| `close shade` | the same without `<button class="tbox zoom"></button>` |
| `close` | `<div class="titlebar"><button class="tbox close"></button><div class="stripe"></div><div class="title">…</div><div class="stripe"></div></div>` |
| `close:sum-x` | as `close`, the box `<button class="tbox close" id="sum-x"></button>` |
| `""` | `<div class="titlebar"><div class="stripe"></div><div class="title">…</div><div class="stripe"></div></div>` |
| `alert` | `<div class="titlebar alert-bar"><div class="stripe"></div></div>` |

For a script-made bar the Prompts dialog's close box also gets
`aria-label` (`L("Close")`), set after `titleBar()`.

## The CDE spike (2026-11-21, on a trial daemon, not on main)

Livid said go. The spike is commit 31445dd in a scratch worktree over
0edde60, kept as `~/tools/exe-skins/cde-spike.patch`; nothing of it is on
`main`. It runs on a trial daemon of its own for Livid to try: user unit
`exe-cde-trial`, folder `~/.local/share/exe-cde-trial` (its own home, an
API token, copies of seven apps, no VMs), on the Tailscale address, port
7809. It was stopped and its folder removed on 2026-11-22, once the CDE
desk was on `main`.

What the spike adds:

- `internal/server/platinum/cde.css`, served at `/platinum/cde.css` as it
  is written (no night). Every rule holds under `:root[data-skin="cde"]`.
- `internal/theme/page.go`: `SkinScript` in a `<script>` of its own after
  the engine's style, and the sheet's `<link>` just before `</head>`, in
  every page the engine dresses: the desk and each app.
- The desk: Special → CDE Look (or Platinum Look), with its Chinese and
  Japanese lines. `?skin=cde` or `?skin=platinum` on the address does the
  same. The choice is per browser (`localStorage` `exe-skin`), and the
  desk and its apps hear it at once.

How it works, and what was learned:

- **The night engine is the colour seam.** The served desk no longer says
  `var(--g400)`: the engine has turned each of its 688 colour uses into a
  job variable (`--b-ddd` a ground of #ddd, `--l-262626` a black line,
  `--s-fff` a white bevel). The skin redefines those variables. Apps get
  the same names from the same engine, so one map serves all.
- **The map must be said on each region.** A custom property that says
  `var(--bg)` is worked out where it is declared and inherited as a
  colour, so the map is declared on the root and again on each region
  (window, client area, menu bar, menus, dialogs, fields, lists); each
  region says only its colour set (`--bg`, `--ts`, `--bs`, `--sel`,
  `--fg`). Regions: window frame set 2, the front window set 1, client
  area set 5, menus and dialogs set 6, fields and lists set 4, the desk's
  backdrop and the Control Strip set 8 (Crimson, from the CDE sources).
- **The tests pin the engine's head byte for byte** (`TestPage`,
  `TestThemedPages`). With the skin script inside the engine's `<script>`
  both failed; in a tag of its own they pass. `go test ./internal/theme
  ./internal/server` passes on the spike.
- **With the skin off, Platinum is unchanged.** Old (main) and new (the
  spike) on scratch daemons from empty homes: the title-bar kit, 786
  checks, 0 differences; the whole desk and the Todo window, at 1, 1.5
  and 2, day and night, identical but for a blinking caret.
- The first try drew the desk's stipple behind the app pages too; the
  backdrop is now the desk's alone (then `:has(#menubar)`, now the
  desk's `data-desk`: step 15).

What is CDE in shape, what is only recoloured, what is untouched:

- CDE in shape: the window frame (raised edge, 4px frame, notches, sunken
  line), the title bar (window-menu button, title, minimize, maximize),
  the menu bar and menus (raised item, etched separators), push buttons
  and the default button's recessed frame, fields, lists, table headers,
  tabs, group boxes, scroll bars (sunken trough, raised slider), the
  desktop icons' labels. Type: Lucida Sans first, DejaVu Sans on Linux.
- Only recoloured: the Control Strip; the emulated Mac windows, any
  `.fits-display` window and the Stickies (their frames stay Platinum in
  shape, for the pointer and the note; since 2026-11-22 they are CDE
  windows too, see the desk below); the phone; whatever an app draws
  in its own CSS shapes. (This said the scroll arrows stayed stacked in
  apps because the app's sheet won there. They stayed stacked everywhere,
  the desk too, because CDE's arrow rules never matched: step 18.)
- Untouched: a page that has its own night (`theme.Own`) gets no skin.
- Behaviour is unchanged: the left box closes on one click (CDE's opens
  the window menu), minimize collapses the window to its title bar (CDE
  puts an icon on the backdrop), maximize is zoom. No Front Panel, no
  workspaces.
- Appearance: under CDE the page keeps its day colours (`data-scheme`
  held at light, `exeDark()` says false): the palette is the appearance.
- Not run: the emulated Mac pointer test (the trial has no guest). It
  gates any change to those windows' frames; the spike does not change
  them.

Livid's answer (2026-11-22, after trying the trial): **the full CDE desk,
go ahead.** It comes to `main` in two steps, each shipped alone with CDE
off by default and Platinum checked unchanged: the look (step 2 below),
then the desk (step 3).

Dropped: the size variables (bevel width, title-bar height, button
height) that the evaluation wanted first. The spike showed the CDE rules
naming their own sizes in one sheet, scoped to the skin, so Platinum's
rules need no variables, and Platinum's numbers stay where
`docs/platinum.md` explains them.

## Step 2: the CDE look on main (2026-11-22)

Base: 52d06af. The commit: 6453ec9, "Desktop: a CDE look beside Platinum, in Special".
Built and restarted on spark the same day.

What it is (the spike, finished):

- `internal/server/platinum/cde.css`, served as written at
  `/platinum/cde.css`, its hash in the desk's build stamp so a new sheet
  reloads the desks.
- The colour map covers every colour the desk's page and the shared
  blocks use: 116 answered, 81 kept by name (status colours, links, the
  notice's note, glyph pixels, pictures). `TestCDEAnswersEveryColour`
  fails on a colour with neither, and on a kept name nothing uses;
  `TestCDESheetIsServedAsWritten` fails on a rule outside the skin.
- The skin script (`theme.SkinScript`) holds CDE's twelve palettes (the
  mockup's, from the CDE sources) and works out each set's shadows,
  select tone and words by the mockup's rule; `exeCdePalette(name)`
  chooses one (`localStorage` `exe-cde-palette`), and the desk and its
  apps change at once. `--cta` is a list's ground: set 4, or set 5's top
  shadow when set 4's words are another colour than the window's
  (Charcoal).
- Special → CDE Look / Platinum Look; the manual's "The look: Platinum or
  CDE"; `NOTES.md`.

How it was proven: main's build against this one on scratch daemons, each
script from empty homes (a home with history opens other windows, which
reads as a difference): the whole desk and the Todo window at 1, 1.5 and
2, day and night, identical but for a blinking caret; the title-bar kit,
783 checks, 0 differences; zoom, shade, close and the ids, the same. Under
CDE: Crimson and Charcoal on the desk and in Todo, the palette reaching
the app at once. `go test ./...` passes.

Taking step 2 back: reverse its code files (as for step 1) and delete the
`docs.md`, `docs/platinum.md` and `NOTES.md` lines it added:

```sh
cd /www/exe && git status
F="internal/server/platinum/cde.css internal/server/cde_test.go internal/server/server.go internal/server/webui.go internal/theme/page.go internal/server/ui/index.html internal/server/ui/i18n/zh-Hans.json internal/server/ui/i18n/ja.json"
git show 6453ec9 -- $F | git apply -R
```

## Step 3: the CDE desk (2026-11-22)

Base: 6453ec9. The commit: fa8e16b, "Desktop: the CDE desk, Front Panel, window menu, icons and
workspaces". Built and restarted on spark the same day; the live desk was
then loaded read-only (writes, the Terminal list and WebSockets stubbed)
in Platinum and with `?skin=cde`: both came up with the real windows and
VMs and no page error.

`internal/server/ui/cde.js`, a script of its own after the desk's, loaded
on every desk and doing nothing until the reader chooses CDE on a
computer (`data-skin="cde"`, not `IS_MOBILE`). The design rules it keeps:

- **Inert under Platinum.** It adds no element, listener or replaced
  function until CDE is on, and takes them all away on the way back
  (`exe-skin` on the root, from the skin script).
- **A way back that cannot break.** The Front Panel is built first; only
  then does `body.cde-desk` hide the menu bar. A fault while it is built
  is caught and leaves the menu bar, Special → Platinum Look with it.
  Tested by breaking an icon on purpose.
- **Out of sight, still open.** A minimized window, or one in another
  workspace, is hidden by `visibility` (`.cde-iconic`, `.cde-away`),
  never by `hidden` (the shared layout would close it on every desk) nor
  by `display` (a Terminal or an emulated Mac would lose its size). Focus
  in it is let go.
- **One reconcile pass.** Windows open, close and move through many paths
  (the layout put back at load, another browser's layout, a menu): after
  any of them `reconcile()` sets each window's classes and icon, gives a
  new window the current workspace, and keeps the front on a window the
  reader can see. `openWin` and `focusWin` are replaced while CDE is on
  (a window the reader opens leaves its icon, or switches to its
  workspace; the front never lands on a window out of sight); the test
  proves a call from inside the desk's own code reaches the replacement.
  A window the desk puts back is not the reader opening it: while the
  layout is applied (`winApplying`), and for the first seconds of a desk
  (`settling`, until the saved layout and the Terminals are back), the
  replaced `openWin` leaves icons and workspaces as they were. A window
  is forgotten (its icon, its workspace) when it is hidden or taken out of
  the desk (a Terminal is, as it closes).
- **Per browser.** Workspaces and minimized windows are
  `localStorage` `exe-cde-desk`, like the look; the layout the desk shares
  is untouched, so a Platinum desk elsewhere sees the windows open. One
  exception: a title bar the reader drags under the Front Panel is moved
  up above it, and that position is shared as any drag is.
- Every window is a CDE window (Livid, 2026-11-22: under CDE, no
  exceptions). The emulated Macs, Solaris, a `.fits-display` window and
  the Stickies take the frame and the window menu like the rest; a
  Sticky's bar shows its note's first line as the title. A dialog on its
  overlay has a dialog's window menu, Close alone live. The menu's Close
  and the double click run the window's own close box, so a Sticky still
  goes off the desk as its box takes it, and a dialog says it is done. A
  window fitted to its screen stops above the Front Panel (`deskCovered`
  in index.html; before, a Mac's screen reached 21px under it at a
  900px-high desk). The Mac pointer test passes under CDE as on Platinum,
  but for the one target over the magnifying Dock, which Tiger's own
  reading shows exact; the settle test passes under both looks.

What it has: the Front Panel (clock, date, This Computer, Windows,
Workspace, Terminal, My Apps, the workspace switch with its light and
Search, Special, Style Manager, Help, Trash), whose subpanels are made
from the menu bar's menus as they stand, so all 25 items are there and a
new one comes by itself; the window menu (Restore, Move and Size shown
disabled, Minimize, Maximize, Lower, the workspaces, All Workspaces,
Close; a double click closes); minimized windows as icons at the bottom
left; workspaces One to Four with the mockup's backdrops; the Style
Manager (the twelve palettes, OK and Cancel, Platinum Look). The Control
Strip stands on the Front Panel with all its modules. Show Desktop (the
desk menu's) minimizes the windows of this workspace and, again, brings
them back; Show All Windows opens the Windows subpanel. Close Window,
Show Desktop and Show All Windows are functions held by the menu bar's
action table and the desk menu's, not names: CDE swaps them there while
it is on, and puts them back after.

Also in this step: under CDE the Chinese and Japanese desks keep their
own faces after Lucida (the sheet's `--font` had overridden the desk's
`:lang()` stacks). And Save a Screenshot draws a window in the look it has.
The copy is drawn inside an `<svg>`, which is `:root` there, so the
skin's rules missed it and the picture came out Platinum; the `<svg>`
now carries the page's `data-skin` and palette when a skin is on.

How it was proven:

- `~/tools/exe-skins/cde-desk-test.js` on a scratch daemon from an empty
  home, 53 checks (the last run from the kit, on the build of the
  follow-up commit):
  the window menu (one click opens, a second closes, a double click
  closes the window), Minimize (out of sight, still open, its icon, the
  front moves), the icon's double click, the minimize box, the replaced
  `openWin` reached from the desk's own code, the four workspaces and All
  Workspaces, every menu bar item in a subpanel, the Style Manager (a
  palette applies at once, Cancel puts it back), Save a Screenshot in
  CDE, Platinum Look (menu bar back, nothing left out of sight, the skin
  off), a fault in the Front Panel keeping the menu bar, a phone (CDE
  colours, no CDE desk), no page errors; and Close Window (the front
  window, never one put away), Show Desktop and Show All, Restore on a
  window collapsed under Platinum, a title bar dragged under the Front
  Panel, no writes while a window only changes inside, a reload (with a
  window from the page, an app window in Two and a Terminal minimized,
  both rebuilt from the saved layout), a Terminal put in Two and closed
  being forgotten, a second tab, another browser in Platinum closing and
  opening windows, and the Mac OS 9 window (no CDE frame) staying in
  sight in every workspace.
- Every window kind under CDE on one sheet (Workspace with files, My
  Apps, Newsfeed, Trash, About, Icon Editor, Terminal, Configuration, New
  VM, Notes, Weather, the manual, the desk menu), and a load with the
  service worker in charge.
- Pictures at 1440 and 1024 wide, ratios 1, 1.5 and 2.
- With the skin off, against main, on step 3's build: the whole desk and
  the Todo window identical at 1, 1.5 and 2, day and night; the title-bar
  kit, 783 checks, 0 differences; the click test the same. Each from
  empty homes.
- Not run: the emulated Mac pointer test, which needs an installed guest
  on a scratch daemon. The CDE desk does not change those windows'
  frames; with the menu bar gone they stand 20px higher, and the viewer
  measures where its frame is.

Taking step 3 back: reverse its code files and delete the manual's "The
CDE desk", its `docs/platinum.md` bullet and the `NOTES.md` wording. To
take back both steps, reverse step 3 first, then step 2: they change the
same files. Proven on 2026-11-22 on a scratch worktree at fa8e16b: step 3
then step 2 reversed gave back 52d06af's code byte for byte, the new files
gone, and it built with `go test ./internal/server ./internal/theme`
passing.

```sh
cd /www/exe && git status
F="internal/server/ui/cde.js internal/server/platinum/cde.css internal/server/ui/index.html internal/server/l10n_test.go internal/server/ui/i18n/zh-Hans.json internal/server/ui/i18n/ja.json"
git show fa8e16b -- $F | git apply -R
```

Still open from the plan Livid approved (its third part, the gaps):

- Scroll arrows: Motif puts one at each end; under CDE both still sit at
  the end of the bar, in the desk and in the apps. The sheet's rules for
  the start buttons do not take in Chromium; not found why yet.
- Five apps draw their own buttons (Activity, City, Planet, Writer, Easel)
  and are only recoloured.
- The emulated Mac pointer test has not been run with CDE on.

## Step 4: the Control Strip on the Front Panel (2026-11-22)

Livid asked how the Control Strip should become CDE and picked A of four
mockups (hub reply 4147517c in thread 61c480e0): each module a Front Panel
control, its menu a subpanel. The others were B, status cells beside the
workspace switch; C, one Status control whose subpanel lists the modules;
D, the strip kept above the Front Panel, drawn as a Motif tool panel.

How it is built (`ui/cde.js`, `STRIP`): the strip goes on doing every
module's work, out of sight (moved off the screen with visibility hidden,
still laid out, so its activity chart keeps drawing and its tiles keep
their sizes). After the workspace switch, five controls: Activity,
Cloudflare, Tailscale, Solana, Agent usage. Each mirrors its tile's icon
(`.cs-ico`) and figure (`.cs-txt`); Tailscale's tile has no figure, so its
control shows the machines online from the tile's tip; Activity's chart
is copied from the tile's canvas each second. A control, or its arrow,
clicks the module's own tile, so the menu is the module's own with all it
does; `csMenuAt`, which every module calls to place its menu, is replaced
while CDE is on and puts the menu above the control, in the Front Panel's
colours. A second click closes it. Appearance is not on the Front Panel:
the palette is the look. A narrower screen gets narrower controls, and
below 1080px no date and no handles (the panel is 1173px wide at 1440,
865px at 1024).

Also fixed: under CDE a menu row's left room was the sheet's, so in a menu
with icons (the Apple menu's windows, Solana's, Activity's) the icon stood
on the word. The sheet now sets only a row's height.

Checked: the CDE desk test, 60 checks (the five controls in order, the
strip out of sight, the Solana figure matching the strip's, its menu
above its control and closed by a second click, the chart drawn, the strip
back in its place under Platinum); the panel and two menus at 1440, 1280
and 1024 wide.

## Step 5: the grow tile (2026-11-22)

The grow tile, the 15px corner that resizes a window, kept Platinum's
hatched drawing under CDE, recoloured. Livid picked A of four mockups (hub
reply 2f715943): the corner plain, as a Motif scrolled window draws it.
The others were B, a small frame corner with notches; C, three diagonal
ridges; D, a raised button with a small raised square.

One rule in the sheet does it for every window: the desk's tiles are
`svg.grow-box`, every app draws its own `svg#grow` in its frame. Under CDE
the tile's drawing is hidden and the tile is see-through, and the pointer
turns to `se-resize` on it, as dtwm's frame corners did, since nothing
else marks it now. The drag handler is on the `<svg>` itself, so it still
resizes. The Stickies keep their own size box.

First it was painted in the region's ground (`var(--bg)`). Livid saw the
fault in a window with a status line (Claude Code): the painted square
covered the status line's last 15px and cut its etched top edge short of
the frame, so the corner looked like something was missing. See-through,
the status line runs on to the frame, and a scroll bar's corner or the
window's ground shows as it is; in a window with a tile, a status line's
words stop 23px short of the edge, so none runs under the corner.

Checked (`~/tools/exe-skins/grow-check.js`): Log Viewer's and Todo's tiles
are plain in the frame's colour with the resize pointer; dragging each
resizes its window (640x501 to 700x541, 340x473 to 400x513); Platinum
draws the tile as before; no page errors.

## Step 6: the workspace buttons in their colours (2026-11-22)

Livid noticed that the mockup's workspace buttons have colours and the
desk's did not. Each button now wears its workspace's colour set, the set
of its backdrop: One set 8, Two set 5, Three set 6, Four set 7; pressed,
its set's select tone. Looked at in Crimson and Charcoal, pressed and not.

## Step 7: no Icon Editor on the CDE desk (2026-11-22)

Livid: the CDE look does not need the pixel-based Icon Editor. Under CDE
its action does nothing (`ACTIONS.winicons` and the desk menu's, swapped
with the others), it is not in the Windows subpanel, and its windows
(`win-icons`, `win-ic-…`) are kept out of sight rather than closed, since
closing them would close them on every desk sharing the layout. Back in
Platinum it is as it was. Checked with `~/tools/exe-skins/ie-check.js`.

## Step 8: the frame's notches where dtwm has them (2026-11-22)

Livid saw the corners of a CDE window not line up (at 150%). Two faults:
the notches stood at a fixed 22px from the corner, while dtwm's corner
pieces are as long as the frame and the title bar together, so a notch
carries on the window-menu button's edge (27px in) on the top and the
title bar's bottom edge on the sides; and they were background gradients,
which smear between device pixels at a fractional ratio and ran a pixel
into the inner line (and broke the rule that a 1px line is a border on a
box of its own). Now cde.js puts eight small boxes in each window that can
be resized (`winResizable`; dtwm gives a fixed window no corner pieces),
each a dark border beside a light one, 3px across the frame up to its
inner line, placed by cde.css. Looked at zoomed at 1, 1.5 and 2.

## Step 9: the status line meets the lower notches (2026-11-22)

Livid: the status line at the bottom must line up too. A notch carries on
the title bar's bottom edge at the top; at the bottom the status line's
etched top edge stood 21px up and the notches 26–28px. The mockup's
notches are 25px from every corner and its message line about as tall as
the title bar, so under CDE (not on a phone) the status line is 22px: the
desk's windows' `.statusbar` and every app's `#status`, both from cde.css.
Its dark and light lines are then the notch's own rows (checked at 1 and 2;
at 1.5 both blur alike where a window's bottom falls on half a device pixel).
Two apps placed things by the old 15px and say 22px for CDE in their own
sheet: the Hub's Join panel and Notes' board (exe-apps CLAUDE.md has the
rule). Platinum's grow tile ran two 2px strips past the client area over
the frame's inner line; under CDE they are gone. Checked with
`~/tools/exe-skins/status-all.js` (17 windows and apps: height, top edge 28px
above the frame's bottom, nothing reaching under) and `status-shot.js`.

## Step 10: CDE's two faces, Go and Go Mono (2026-11-22)

Livid: the mockup used a CDE-like face; make the look closer to real CDE
and leave Platinum untouched. CDE has a system font for labels, menus and
titles and a user font of fixed width for what you type; on Solaris both
were Lucida by Bigelow & Holmes. The mockup carried Go and Go Mono, the
same designers' later faces. The look had used whatever Lucida the
machine has (DejaVu Sans on Linux) and Platinum's fixed-width face.

Now the daemon carries Go, Go Bold and Go Mono 2.010 (golang.org/x/image
v0.45.0, converted to WOFF2 with every glyph; `platinum/fonts/LICENSE`)
and serves them at `/platinum/go-*.woff2`, cached a year (a new face
comes with a new `?v=` in cde.css). Only cde.css names them: its
`--font` starts with Go and its `--mono` with Go Mono under
`:root[data-skin="cde"]`, and text fields and text areas take `--mono`
there, as CDE's did. The size stays 12px, which the layouts are fitted
to (the mockup's 13px would widen every label). Chinese and Japanese keep
their own faces after Go. Terminals keep MesloLGS NF: their prompts need
its symbols, which Go Mono lacks.

Platinum: a Platinum desk with five apps and four windows open fetches no
font (`~/tools/exe-skins/plat-nofont.js`), and desk-compare and
titlebar-compare find it the same as the build before. Under CDE no
window or Front Panel label clips (`font-fit.js`, before and after).

## Step 11: terminals in Go Mono (2026-11-22)

Livid picked A of four terminal faces (hub 761df1b5: Go Mono; B&H
Lucida Typewriter, dtterm's bitmap; Sun Gallant, the SPARC console; X11
fixed). Under the CDE look every terminal (Terminal, Claude Code, Codex,
a VM's console) draws in Go Mono, with the desk's own face after it for
the symbols and box corners Go Mono lacks; the daemon carries Go Mono
Bold for bold text. It follows the look, not the desk, as fields do.

cde.js wraps `newTerm()`, which makes every terminal, to know them all,
and sets the face on the look's change. xterm measures its cells when
its face is set; set before Go Mono has loaded it measures the face
before it and keeps those cells. So cde.js loads Go Mono as soon as the
look is on (restored terminals then open in it), sets it on a terminal
only once it is here, says it once more a frame later for one that was
open before it came, and refits the window (its pty hears the size).
Checked with `~/tools/exe-skins/termfont-check.js` (Go Mono cells 7x14,
a round trip to Platinum and back, Platinum fetches no Go face) and
`late-font.js` (Go Mono held back 4 s: the terminal opens in MesloLGS,
then measures again in Go Mono). The mockup tools are in
`~/tools/exe-skins/termfont/`.

Livid then saw the Claude Code and Codex windows keep their face across a
switch of look while Terminal windows changed. A window the page
restores as it loads (an agent's, from this browser's note) makes its
terminal while the page's script runs, before cde.js has wrapped
`newTerm`, so cde.js never knew it. Now the page keeps every terminal in
`liveTerms` (newTerm adds each), cde.js reads that, and under CDE it
gives Go Mono at once to any terminal made before it ran. Checked with
`~/tools/exe-skins/agent-font.js`: a Claude Code window restored by a
reload is Go Mono (7x14) under CDE, MesloLGS in Platinum, and Go Mono
again.

## Step 12: CDE's own icon set (2026-11-22)

Livid: "do not reuse Platinum's pixel art icons"; seven designers (Opus,
one drawing five anchors, six the rest to match them) drew 60 icons in
130 drawings, each at 32 and 16 and the Front Panel's at 48 too, in
symbolic colours that follow the palette. Livid approved the set (hub
2927114b). The guide, the catalog and the brief are in `docs/cde-icons/`;
the drawings are `internal/server/ui/cde-icons/<name>.<size>.svg`, the
source of truth; the kit that renders and checks them is
`~/tools/exe-skins/icons/` (render.js, grid.js).

- The daemon serves them as one bundle, `/ui/cde-icons.json`, gzipped
  (30 KB), and only the CDE look fetches it; each drawing's rects go in
  merged into a path to a run of one paint (step 15). `TestCDEIcons` holds each
  file to what it is drawn with (`<svg>` and whole-pixel `<rect>`, the
  classes and named colours), since it goes in through innerHTML, and
  checks every catalog icon has each of its sizes.
- cde.js puts an icon in as one `<svg class="cde-ic">` on a 32 grid
  holding its drawings as groups; cde.css shows the one the root's width
  asks for (16 up to 24, 48 from 40 where there is one, else 32), so the
  desk's `sizeSvg` picks the drawing as it sets the size. The colours by
  job and the accents are the icon's own (the desk's `--red` is not
  touched); a lamp that follows a state reads `--state`, set on that
  icon's root from the desk's own tables (`SCREEN_COLORS`, `CF_LAMP`,
  `TS_LAMP`).
- The desk reads its icons from globals that `applyIconOverrides` sets
  through `ICON_DEFS` and repaints with. cde.js wraps it: after each run
  under CDE (the first paint, icons.json loading, a sync) it dresses them
  in CDE art. Leaving CDE, Platinum's own run puts its art back, Livid's
  repaints with it; `iconOv`, `iconCustom` and `ICON_FACTORY` are only
  read. `macIcon`, `miniMacIcon` and `appIcon` are wrapped too; the strip's
  menus, which read `iconCurrent` (a const), get their rows swapped as
  `showCtxMenu` opens them, by the Platinum icon's markup. About shows the
  workstation. The Front Panel's launchers show the 48 drawings, a blank
  of that size until the set has come (Platinum's only if it cannot), and
  its Trash follows what the Trash holds (`trashPaint`, wrapped).
- Not CDE art, on purpose: the Solana control's coin until step 13 (it says which
  token the price is of); the menus' check marks and arrows, the clock
  and date, the Search button (glyphs, not icons); an app's own pictures
  inside its window; Configuration's node icons. (Four apps without a
  drawing and the Activity menu's five rows had stand-ins until step 13.)
- Checked on a scratch daemon with `~/tools/exe-skins/icons-check.js`:
  the nine launchers each show their 48 drawing alone; all 36 CDE icons
  on the desk show the drawing their size asks for; the Workspace
  window's icons, a strip menu's rows, a minimized window are CDE art;
  Cloudflare's lamp is in the tile's state, a stopped VM's in its colour;
  a full Trash shows on the panel and the desktop; a repainted Platinum
  folder survives a trip to CDE and back, and a late icons.json load
  keeps CDE art; Platinum never fetches the set. Save a Screenshot draws
  the icons in their colours. The CDE desk test passes 61 checks (its
  fault check now breaks L, since a launcher's Platinum art is no longer
  read with the set there); a phone under CDE has the icons, no errors.

## Step 13: both looks in Special, the current one checked (2026-11-22)

Livid: after the CDE Style Manager's Platinum Look, Platinum's Special
menu still offered Platinum Look (408e134 fixed it: the menu now follows
the root's exe-skin event, for every way of switching). The item whose
name flipped was the harder design: "Platinum Look" could read as where
you are or where you go. Livid picked the other: Special lists Platinum
Look and CDE Look at all times and checks the one this browser is in,
as OS 9's Application menu checks the active program (`.dd-item.chk`);
choosing the checked one changes nothing. The CDE Front Panel's Special
subpanel lists the same two and shows the current one in bold, as it
shows the front window. Checked with `~/tools/exe-skins/skinmenu-check.js`.

The last nine icons are drawn (Livid's "do not reuse Platinum's art",
same designer brief, slice 7): Agent Setup, Extras, Mount Workspace and
Welcome, which had CDE's application diamond, and the Activity menu's
CPU, memory, GPU, network and disk rows, which all had the Activity
icon. The set is 69 icons in 148 drawings.

Then the ticker's coins (Livid: "add big versions for coin for CDE"):
PUMP, MET, SKR, SPCX and ANT, on the SOL coin's body (the Solana icon),
each its face colour and one emblem drawn as an object (a pill, a comet,
a phone, a rocket, a spark), not the brand's mark. The Solana control
now shows the coin of the token it prices at 32, as the other controls
show theirs, where it showed Platinum's 16px coin; its menu's rows are
the CDE coins at 16. No icon on the CDE desk is Platinum art now: what
is not CDE art is a glyph (the menus' arrows and check marks, the clock,
the Search button). 74 icons in 158 drawings; 75 in 160 once Solaris had
its own (2026-11-22): a SPARCstation 5 whose screen shows CDE, a purple
backdrop with a window and the Front Panel, where This Computer's shows
the desk's ground.

## Step 14: the Front Panel's Trash, after Solaris's (2026-11-22)

With Solaris 9 running in exe (the Solaris app), its Front Panel showed
our Trash was not CDE's: Solaris's is a small slim pedal bin sitting
low in its cell, ours a round ribbed can as big as the folder. Four
designers drew four directions (hub 43f55fd3: A Solaris's bin in its
fixed greys, B the bin with depth, C an office wastebasket, D our can
quieter); Livid picked B. The pedal bin in three-quarter view, as CDE
drew its file drawer and printer: a lit lid seen from above, a shaded
side, a pedal at the foot; full, the lid stands open on its hinge with
papers rising out. All symbolic classes, so its metal follows the
palette. The other three are kept in `~/tools/exe-skins/icons/mockups/`.

## Step 15: what the CDE look cost (2026-11-22)

Livid felt the desk heavier under CDE. An investigation measured it in
headless Chromium on scratch daemons, on a standard desk (Virtual
Machines, a folder, a Terminal, Activity Monitor, Notes), against
Platinum and against the build before CDE (53a0738). Platinum was as it
had been; CDE cost about twice its work, and most of that was one
pattern. The fixes, in the order of their cost:

- **The desk restyled whole at every change.** Four rules knew the desk
  by `:root:has(#menubar)`. That makes `<html>` the subject of a
  `:has()`, and Chromium then restyles every element of the page at any
  change anywhere in it: a clock's tick, a strip tile's figure, a line
  in a Terminal, a key typed. The desk's page now says what it is,
  `<html lang="en" data-desk>` (the language swap in `webui.go` keeps
  the attribute), and the rules read `:is([data-desk], #menubar)`: the
  id matches no root and only keeps the weight the rules had, so the
  cascade is what it was. On the real build, one 30 s run each: idle,
  the style work went from 230 to 6.6 ms; with a Terminal printing 20
  lines a second, from 2,926 to 107 ms, and the page's CPU from 7.4 to
  3.8 s, Platinum's level. Platinum's desk (18 shots) and CDE's desk
  and six windows at 1, 1.5 and 2, in Default and Charcoal: identical.
  Select the desk by `[data-desk]`; never by what a page holds.
- **The icons tripled the page.** Each icon holds all of its drawings
  (16, 32, 48), and the files draw a pixel run as a rect of its own: the
  desk held 17,700 elements under CDE against 5,800 under Platinum. The
  files stay as they are, the source; the bundle now carries each run of
  rects in one paint, in the file's order, as one path, a rect a subpath
  (`cdeMerged`): 9,336 rects became 902 paths, the bundle 751 KB to 186
  KB (42 to 30 KB gzipped). `TestCDEIcons` paints both on the grid and
  holds them equal pixel for pixel. Every icon at nine sizes from 12 to
  96 px at 1, 1.5 and 2, and the desk and six windows: identical. The
  desk went from 17,712 elements to 6,356, a workspace switch from 35 to
  13 ms of style work, the Windows subpanel from 27 to 13 ms.
- **A switch to CDE measured every Terminal three times.** `refaceAll`
  sets Go Mono and refits, and `remeasure` then set the face twice more
  and refit again, for every Terminal at every switch; each measuring
  pays a restyle. `remeasure` is for a terminal that was waiting for Go
  Mono (step 11), so it now runs only when the face was not here as the
  switch began. A switch to CDE with three Terminals: 263 style passes
  to 133, 57–117 ms to 54–56 ms of main thread (before the first fix it
  was about 1.1 s). `late-font.js`, `termfont-check.js` and
  `agent-font.js` pass as they did.
- **An icon repaint asked for every open folder twice.** Under CDE,
  Platinum's `applyIconOverrides` runs (it keeps `iconOv`, `iconCustom`
  and the art CDE does not draw) and `dress()` follows it. Both asked
  each open folder and My Apps for their listings again. Platinum's
  requests are still on their way when `dress()` has set CDE's art, so
  they draw in it: `dress()` after Platinum's run no longer asks, and at
  a change of look it draws each folder again from the listing it holds
  (`renderFinder`). With three folders open, a repaint fetches 3
  listings, not 6, and a switch to CDE none, not 3; the folders are in
  each look's art after every repaint and switch. The desk's own icons
  are still drawn twice in a repaint (6–15 ms with the fixes above).
- **cde.css came whole at every load.** Every themed page links it, in
  either look (`theme/page.go`), and it went out `no-cache` with no tag
  and unzipped: 44 KB at each load of the desk and of each app, under
  Platinum too. It now has a tag from its hash, so a current copy is
  answered 304, and a full copy goes out gzipped, 10 KB
  (`TestCDESheetServed`).
- **Activity Monitor never rested** (not CDE's: Platinum's too). It
  draws its fan and lamps 60 times a second while its window is open,
  rolled up, minimized or on another workspace alike, about 3–4 % of a
  core. The desk told an app only of a close (`"hide"`), which most apps
  take as one (Agent Setup starts over, Dict stops speaking). An app
  window now tells its app `{exe:"unseen"}` when it is open but cannot
  be seen and `{exe:"seen"}` when it can (`appSight`, by an observer of
  the window's class and `hidden`; only a change, nothing while closed,
  told again to a page that loads anew). Platinum counts a rolled-up
  window; cde.js adds its icons and other workspaces by wrapping
  `winUnseen`. Activity Monitor stops its motion on "unseen" and keeps
  fetching. `~/tools/exe-skins/sight-check.js`: 0 frames a second rolled
  up, minimized, on workspace Two, closed, and reloaded minimized; 60
  again when seen.

- **The Front Panel's strip controls asked for the page's style every
  second.** `mirror()` (a 1 s interval, and each change in the strip)
  read each module's computed display, which forced a restyle (the
  whole desk's, before the first fix), and copied the activity chart's
  canvas every time, a frame a second with nothing to show. A module is
  hidden by its `hidden` attribute alone, so that is what it reads; the
  chart is copied when the strip has drawn it (`monStripPaint`,
  wrapped) or the copy is new. Idle without Activity Monitor, 20 s:
  commits 73 to 58 (Platinum's 59), frames 106 to 71.

The checks, in `~/tools/exe-skins/`: `cde-compare.js` (the CDE desk and
six windows, base against fix, pixel for pixel), `icon-sheet.js` (every
icon at nine sizes), `dress-check.js` (the folders' art after repaints
and switches, and the listings fetched), `sight-check.js`,
`mirror-check.js` (the panel's chart is the strip's, and keeps up).

## Step 16: notices, and the Front Panel on a whole pixel (2026-11-22)

A notice kept Platinum's note under CDE: Kaleidoscope's yellow paper, its
10px strip and its black frame. Four designers drew four directions (hub
cdfca38e: A CDE Calendar's reminder window, B a Motif message box, C one
"Notices" Front Panel subpanel, D the note's own parts drawn in Motif).
Livid picked D, standing on the Front Panel's left end as C did.

- **The note in Motif** (cde.css, under `body.cde-desk`): a raised panel
  in set 8 with no outline or cast shadow; down its left dtwm's
  window-menu button (one press closes), the Front Panel's grooved handle
  (three `<i>` in `.nt-grip`, which `noticesDraw` now makes; empty under
  Platinum) and dtwm's minimize button (it folds, and stays in while
  folded); the words in a set-4 text area sunk into the panel. Folded, it
  is the strip alone at its full height, as before. A phone keeps the
  note, so no cde-keep entry goes.
- **On the Front Panel's left end**: `#notices` takes `left:
  var(--cde-fpl)`, which cde.js says.
- **The Front Panel on a whole device pixel.** Centred by
  `translateX(-50%)`, an odd width put the panel's edge on half a CSS
  pixel, and at ratios 1 and 1.5 every line of the panel smeared over two
  device pixels; nothing could line up with that edge. cde.js's
  `placePanel` now gives the panel a left in px that is a whole device
  pixel, and says it again (with `--cde-fph`, which was said once) when
  the panel's size or the window's changes: a ResizeObserver on the panel
  and the window's resize event.
- **A fold measured again as the look changes.** A folded notice keeps
  the height it had open, measured as it folded, and the two looks draw
  a notice at two heights (a title-only one is 29px folded in Platinum,
  46px in CDE). cde.js draws the notices again when the CDE desk turns on
  and off, so a fold made in one look, or saved in this browser, fits the
  other.

Checked on scratch daemons (`check.js`, kept with the mockups in
`~/tools/exe-skins/notice-mockups/`): at ratios 1, 1.5 and 2 and widths
1280, 1281, 1600 and 1103, the panel is centred on a whole device pixel
and the notices' edge is the panel's edge, in the panel's top-shadow
colour; so after the panel widens, the window is resized and the look goes
to Platinum and back. Real clicks fold, unfold, close (a DELETE) and open
Solana from the PUMP notice's words. Under Platinum the notices are the
same pixels as before at 1, 1.5 and 2. `fold.js` (kept beside it): a
reload with folds saved in either look, and folds carried from CDE to
Platinum and from Platinum to CDE, at 1, 1.5 and 2, each the height of a
fold made in that look. `cde-desk-test.js`: 60 of 61 on
this build and on the one before; the same one fails on both (the Mac
OS 9 window does not stay in sight in workspace Three).

The way back: `git show <sha> -- internal/server/platinum/cde.css
internal/server/ui/cde.js internal/server/ui/index.html | git apply -R`.

## Step 17: a second scan of the desk's cost (2026-11-22)

A second investigation looked over the whole desk, both looks, after
step 15: apps at rest and out of sight, polling, loads, busy apps, a
12-minute soak, painters. Step 15's fixes held, and nothing came near
the `:has()` restyle; the largest each cost about a second of renderer
CPU a minute, and only in some states. Fixed, each measured before and
after on scratch daemons:

- **Under CDE a Terminal out of sight drew on.** A window minimized or
  on another workspace is `visibility: hidden` (it keeps its size), and
  xterm pauses only when its screen leaves the view, which a hidden
  element does not. cde.css also moves such a window off the screen,
  leftwards, by `translate` (style and offsets, what the layout and the
  saved places read, stay); xterm rests, and comes back at the same
  cols × rows and face, after a reload too. A busy Terminal with
  Activity Monitor on workspace Two: 2.32 to 1.04 s of renderer CPU a
  minute.
- **Activity Monitor asked for 60 frames a second** to draw its die and
  lamps each tenth; only a turning fan moves between tenths, and the
  GB10 shows none. With no fan turning, the next tenth comes by a 100 ms
  timer: the same 10.4 drawings a second, 9.9 frames asked for, 2.7–3.3
  s to 1.7–2.0 s a minute. With a fan turning (an answer rewritten to
  have one), 60 again. `sight-check.js` now counts the motion's
  drawings (its `draw()`), not frames.
- **The text went out whole and unzipped.** `serveText` (textserve.go)
  tags what it sends and gzips it: the Platinum blocks (which had no
  tag at all: every app window fetched 35–60 KB of them, and real
  browsers fetched them 2,944 times in a day), the desk's page (953 KB,
  284 gzipped), `/ui/` scripts, the apps' pages, sheets and scripts,
  and `/v1/apps`; `/v1/tailscale` is gzipped, untagged (its
  `checked_at` moves). A cold desk with two apps: 1.77 MB to 516 KB; a
  reload: 173 to 36 KB (`TestTextServed`).
- **Every Notes save had every desk read the whole document** to place
  its stickies (213 KB with 300 notes). `GET /v1/stickies` is the notes
  on the desk, with what a sticky shows: 222 KB to 263–351 bytes a save
  (`TestStickies`).
- **Any Workspace write re-listed every open folder.** A change now
  reads the window on its folder and each above it, and each at or
  under it (a folder moved or trashed). Twelve writes into Notes/ with a
  400-file folder open: 833 ms of main thread and 428 KB to 181 ms and
  37 KB.
- **CDE kept every closed Terminal's xterm** (only a look switch pruned
  `liveTerms`). A terminal leaves the set as it is disposed: forty
  opened and closed leave none, heap and listeners flat.
- **The strip's painters wrote the same icon every few seconds.**
  `csArt` writes one only when it is another: 42 strip mutations in 20 s
  to 12. Paint's marching-ants timer (exe-apps) runs only while a
  selection stands.

Not done: Activity Monitor and the strip both poll the monitor every
2 s while Activity is open (the strip without `detail`, Activity with,
and Activity can show a peer); sharing one poll would save 30 small
requests a minute.

**xterm's WebGL renderer, tried: a browser's own switch, off.** The
busiest state left is a visible Terminal at work, 2.5–6 s of renderer
CPU a minute in xterm's DOM renderer. `xterm-addon-webgl` 0.16.0, the
release made with xterm 5.3.0 (vendored byte for byte under a header
that names its integrity), draws the cells on a canvas instead.
`?termgl=1` on the desk's address turns it on in that browser
(localStorage `exe-term-webgl`) and `?termgl=0` off; only then is the
addon fetched. At most 12 terminals draw so (past 16 contexts Chrome
takes the oldest), a lost context falls back to DOM rows at once, a
software WebGL (SwiftShader, llvmpipe, WARP) is refused, and a face
that lands late has the glyph texture drawn again. Measured headless on
the GB10 (ANGLE on GL-EGL, ratio 1, three runs each), per minute:

| Turn | Renderer CPU s, DOM → WebGL | Renderer + GPU s | Style + layout ms |
|---|---|---|---|
| Platinum, agent redraw | 2.93 → 2.44 | 4.71 → 5.35 | 525 → 213 |
| Platinum, scrolling | 5.68 → 2.87 | 9.29 → 8.05 | 832 → 20 |
| CDE, agent redraw | 3.12 → 2.13 | 4.96 → 4.57 | 512 → 192 |
| CDE, scrolling | 5.67 → 2.81 | 8.76 → 6.47 | 893 → 26 |

The renderer's part halves while scrolling, but the GPU process takes
most of it back: the sums overlap in every pairing. And the look moves.
WebGL's cells are whole device pixels, so at 150 % a cell is 6.67 px
where DOM rows give 7.22 (an 820 px window 108 → 117 columns): the
glyphs crowd, text carries LCD colour fringes, an underline is one
device pixel, and turning the switch on resizes Terminal windows. Each
desk holds a session's cols × rows in its own cells, so two desks on
one Terminal, one on each renderer, settle at once (one layout write a
drag, tmux unmoved). `termfont-check` at 1.5 with it on fails on the
6.67 cell. So it stays off and unoffered until it is measured in a real
browser (Chrome on Windows at 150 %, Safari). With it off the desk is as
before: no request for the addon, the font gates pass at 1, 1.5 and 2,
and the Platinum desk and title bars are identical (18 pictures, 783
checks). Untested: the VM console, Safari and iPad, Firefox.

## Step 18: scroll bars, each look its own (2026-11-24)

Livid asked, after a doubled scroll bar line in a short Claude Code window,
for the logic and the view of the two looks to be kept apart, so that
neither affects the other. The scroll bars were the place where they did
not.

What was found:

- **CDE's arrows never matched.** Every rule of the sheet's scroll bar
  block was written `:root[data-skin="cde"] ::-webkit-scrollbar-…`. With
  `:root` in an ancestor, a rule for a part in a state (`:vertical`,
  `:start`, `:decrement`, `:disabled`, `:active`) matches nothing, in
  Chromium and in WebKit. `html[data-skin="cde"] …` matches, and so does a
  guard on the scroller itself. Only the plain part rules held: the
  trough's colour, the slider, the buttons' faces. 24 selectors went
  unused from the sheet's first day (6453ec9, 2026-11-21).
- **So the bars were Platinum's in shape.** Under CDE the desk's and the
  shared sheet's rules still applied wherever the skin did not outrank
  them: both arrows stacked at the end, the borderless second arrow of
  the flush bars, the #777 press, the #888 line of an empty bar. The
  approved design (the CDE mockup's map, hub 61c480e0) says "Scroll bar,
  one arrow at each end".

What changed:

- Every scroll bar rule of the desk's sheet and of
  `/platinum/scrollbar.css`, and `.has-vbar`, carries a guard on its
  scroller: `X:where(:root:not([data-skin="cde"]) *)` (the shared sheet's
  also names the root, for a page that scrolls its document). The guard
  adds no weight, so Platinum's cascade is as it was.
- `cde.css` says the whole bar, with the skin on the scroller,
  `:where(:root[data-skin="cde"], :root[data-skin="cde"] *)::-webkit-scrollbar…`:
  the trough, the slider, a button face, an arrow at each end, and the
  black triangle it showed before (grey with nothing to scroll), now its
  own picture. It no longer names Platinum's merge classes to outrank
  them.
- `TestCDESheetIsServedAsWritten` takes that form for a scroll bar part.
  `TestScrollBarRulesCanMatch` fails a rule in either sheet or the desk's
  page that puts `:root` before the scroller of a part in a state (it
  finds the 24 in the old sheet).

How it was checked, through `theme.Page` and the served sheets, by day at
1, 1.5 and 2, each scroller at its start and end (Configuration's body, the
Claude Code window's list and terminal, a two-way `.doc-scroll` with and
without something to scroll, a `.listbox`, a `.log-pane`, Chat's list
with `.has-vbar`, the Todo app): Platinum identical to the pixel, by night
too; in CDE every changed pixel is in a scroll bar. The Todo app in
WebKit: Platinum identical, CDE one arrow at each end. A look switched
live draws the bars as a fresh load does.

Still Platinum under CDE, in other repos: Planet (`#sites`), Easel
(`#studios`, and `.scroller`'s borderless second arrow) and Projects
(`#projects`) give a track a line of their own, by an id, which outranks
`cde.css`.

## Next

- **More of the same kind of cleanup**, each worth having without CDE:
  the grow box (written 9 times), the status bar, the window frame
  (`.win-frame`) around the bar.
