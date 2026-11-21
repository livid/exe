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

## Next

- **The CDE spike** (not started): `data-skin="cde"` on the root, the
  Crimson palette, one desk window (Virtual Machines) and one simple app
  (Todo or Ping), on a scratch daemon in a detached worktree. What it is
  for: to see how far CSS goes, and how bad the bevel and type-face rows
  above really are. Platinum checked unchanged with the kit; the Mac
  pointer test run on the CDE frame.
- **More of the same kind of cleanup**, each worth having without CDE:
  the grow box (written 9 times), the status bar, the window frame
  (`.win-frame`) around the bar.
