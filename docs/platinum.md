# Building exe's Platinum UI

exe's web UI is Mac OS 9's Platinum look, and so is every app that opens in
it. This is the shared knowledge: where the truth comes from, the numbers,
the colours, the blocks to copy, and the rules Livid has asked for by name.
The reference copies live in code — copy them verbatim rather than
restyling: `internal/server/ui/index.html` (the desktop),
`/www/exe-apps/Tides/index.html` and `Notes/index.html` (apps),
`internal/server/sysapps/bluepencil/index.html` (the pop-up menu button).

## Where the truth comes from

- The Mac OS 8 Human Interface Guidelines, mirrored at
  https://dev.os9.ca/techpubs/mac/HIGOS8Guide/ (chapters are `thig-N.html`,
  figures under `graphics/`). This is the authority. Download a figure and
  pixel-sample it (PIL) for exact colours and spacing; do not approximate.
  thig-12 default buttons (fig. 2-3 `HIG_CG-105.gif`), thig-14 pop-up menu
  buttons (fig. 2-7 `HIG_CG-081.gif`), thig-51 dialog spacing, thig-52
  control layout, fig. 3-4 `HIG_CG-070.gif` the movable alert.
- What the HIG does not picture, a real Mac OS 9 does: macos9.app (Infinite
  Mac) boots OS 9 in the browser. Drive it headless, read the canvas with
  `toDataURL` (never `getContext`, it blanks the emulator), dump pixels as a
  text map. `~/tools/playwright/ref/os9-control-strip/mac9d.js` is the
  worked example; the Control Strip was rebuilt from it pixel for pixel.
- macthemes.garden's Platinum values are where the window chrome came from.

## Pixels at every scale

- Livid tests on Windows at 150 percent (device pixel ratio 1.5). Verify at
  1, 1.25, 1.5 and 2 with an 8x nearest-neighbour zoom and look.
- Every 1px line is a CSS border on a box of its own (an element or a
  pseudo-element). Borders paint as exactly one device pixel at any scale;
  background gradients and sprite rows come out 1 or 2 pixels tall by
  turns, and small triangles grow tails at the apex.
- Guest framebuffers are bitmap art: choose whole **device-pixel** scales,
  dividing by devicePixelRatio for their CSS size. A whole CSS scale becomes
  uneven pixels at Windows' 150% setting. Keep the viewer's input scale in
  sync, refit on density changes, and compare rendered pixels with the raw
  framebuffer, not just the window chrome. Shrink only if 1× cannot fit.
- Bitmap art in a bordered box (the Hub app's drawings, `docs/hub-drawing.md`):
  give the picture a whole number of device pixels a source pixel, its CSS
  size rounded **up** to the next 1/64px — layout keeps sixty-fourths and
  cuts the rest, and 256 pixels at 125 percent came out 255.996 wide. A
  panel centred on a veil is then moved onto the device grid (the canvas's
  rect times the density, rounded; the veil is fixed at the frame's corner
  and the browser sets a frame on a whole device pixel, so the frame's own
  place is left out). In a scrolling list the box can still stand between
  two device pixels: the picture's pixels are even blocks, its outermost
  rows and columns blend with the border. Neither of these is a way out:
  Chromium takes any border width under 1px as 1px, and an outline lies
  half over the picture. Measure on a screenshot of the whole viewport; one
  clipped to an element that stands between device pixels is resampled and
  shows blends the screen does not have.
- Bitmap art that moves (the Welcome window's header, a night sky over a
  row of Macs): draw it small on a canvas of its own and blit it, smoothing
  off, onto a canvas that holds one device pixel a cell (`width` and
  `height` the CSS box times the density, rounded; `image-rendering:
  pixelated`). An art pixel is 2 CSS pixels, so 2, 3 or 4 device pixels at
  100, 150 and 200 percent, and the nearest whole number at any other
  scale. Lay the scene out for the width it gets rather than scaling it,
  and stand it on the box's last row, so a row cut by an odd height is the
  sky's first. With the window half a device pixel off the grid the
  picture is still cell for cell; only its outermost column blends with
  the frame. The band's colour is the canvas's own background, so nothing
  flashes before the first frame. Ten frames a second on a fixed clock
  (`setInterval`, a step of 0.1s, so a frame is the same frame every
  time); stop on the bridge's `hide` and on a hidden tab; with
  `prefers-reduced-motion` draw one settled frame and start no timer.
  `~/tools/playwright/exe-welcome-test.js` reads the canvas back and
  compares it with the screen.
- Live figures as bitmap art (Activity Monitor, `sysapps/activity`): every
  picture is a canvas at whole device pixels a 2px art pixel, as above,
  laid out for the width it gets (a CPU's tiles take the columns that fit)
  and drawn again on each sample. A display is a dark well (`#16162e`)
  sunk into the window by the Control Strip's two Ls, `#808080` top and
  left, white bottom and right. A figure with a top is a meter of 2-pixel
  segments lit from the left, green, amber past 60 percent and red past
  85, as a level meter is; a figure whose top is no alarm (a clock) lights
  in one colour, `#33bbdd`. A figure over time is a row or a column a
  sample, newest at the right, coloured on a ramp from idle violet through
  blue and green to red — never stretched to fill a wider window: a wider
  window shows further back. A column that stands for a while (an hour's
  average) has the while's peak behind it, its colour taken 60 percent of
  the way to the display's. The scale is a plain pop-up (Activity
  Monitor's "Each pixel"): the shared block around a button, the menu's
  check mark beside the chosen item, an item that cannot be had greyed.
  The words beside the art are the page's own type, never pixels drawn
  in the picture.
- Where two bevels of different colours meet at a corner, the browser
  splits the corner pixel; when the original leaves that pixel as face
  colour, give each L its own box (the Control Strip's wells and tiles).
- Pseudo-elements are content-box: the global `* { box-sizing: border-box }`
  does not reach `::before` and `::after`. Say it explicitly.
- Only glyphs are art: SVG with `shape-rendering: crispEdges`, and under
  `@media (min-resolution: 1.01dppx) and (max-resolution: 1.99dppx)` a
  `geometricPrecision` copy so the apex stays a clean point.

## Palette and type

- Root values, the same in the desktop and every app:
  `--black #262626; --g200 #eee; --g300 #ddd; --g400 #ccc; --g500 #bbb;
  --g600 #999; --g700 #808080; --g800 #666; --hl #333399; --lav #ccf;
  --green #1f9e33; --red #cc3333`, with `--font` and `--mono`.
  Highlight is `--hl` with white text. The desktop is Mac OS 9's Mac OS
  Default pattern on `#ccf`, or the one Apple → Appearance sets (below,
  Controls). An app does not say them: it links
  `<link rel="stylesheet" href="/platinum/tokens.css">` first, before the
  other shared sheets and its own `<style>`
  (`internal/server/platinum/tokens.css`, the desktop's values name for
  name; `TestTokensAreShared` holds the two together and fails a system
  app that says one again), and keeps on its `:root` only what is its own
  (Solana's `--up` and `--down`, a phone's safe edges). Every app said
  them itself until 2026-11-19, and three had come apart: `--red` was
  `#7a1010` in the three wizards, `--mono` was three stacks with four
  more written out where they were used. The night of each is the
  theme's, which knows them by name (`internal/theme`, `root`;
  `TestRootIsTheTokens`).
- Two reds. `--red` (`#cc3333`) is a face: a button armed to delete, an
  alarm. Words that say something went wrong are `#7a1010`, written out,
  dark enough to read at 11px: a refusal in a wizard, a dialog's line for
  what failed, a status line's error (the Hub app's, Blue Pencil's and
  Dictionary's were the bright red).
- Three greys for words that are not the main text, as the desktop has
  them: `#555` for words there to be read (a note, a hint, a legend, a
  label), `#777` for words you may pass over (a count, a time, an id, a
  placeholder, "none", an empty state, a pending or untitled row), and
  `#999` for the faintest 10px bits beside those (a "+N", a profile's
  id). `#888` is a control that is off: a menu's item, a checkbox's
  label, a disabled field's words. The greys between (`#666`, `#808080`)
  are not text colours; fifteen rules in four apps used one for these
  jobs and were folded in.
- Type is `12px/1.45 "Charcoal", "Chicago", "Geneva", "Lucida Grande",
  "Lucida Sans", Geneva, Verdana, sans-serif` (`--font`). An id, a path
  or code is `--mono`, `"Monaco", ui-monospace, SFMono-Regular, Menlo,
  monospace`, never a stack written out; the Hub app says Berkeley Mono
  first on its own root until Livid says which face every app has. Bold for menu titles, window
  titles and buttons. 11px for status lines and icon labels, 10px for
  secondary meta. Never 13px, never a system font stack. There is one line
  of display type: the Welcome window's heading, 18px bold on a 22px line,
  beside its 64px icon. Dict's welcome page is an exception requested by
  Livid: its daily word is italic serif display type, up to 46px (38px on
  a narrow phone), smaller for long words. It sits directly on the window's
  grey, with a small ornament and date, no pane or section separators,
  and no visible scrollbar. Recent words form two columns below it.
  Touch, wheel and keyboard can still scroll a short window.
  The star ornament is a keyboard-accessible button with a larger invisible
  hit area. Pressing it briefly brightens the star and fades small pixel
  sparkles around it while another saved word loads; reduced motion skips
  the animation. Keep the word and recent list in place during the request.
- On a Mac that stack lands on Geneva, which has one weight: a browser
  only thickens it a little, and a bold heading reads as the text under
  it. The public site (`site/site.css`) and the Platinum site template
  give Geneva a bold with two `@font-face` rules, `local("Geneva")` for
  normal and `local("Lucida Grande Bold")` for bold; where neither face
  is installed they come to nothing. The desktop does not have them yet.
  Linux and Windows fall through to a face with a bold of its own, so
  weight is judged on a real Mac, not in headless Chromium.
- In Chinese and Japanese (Configuration → General, the html element's
  `lang`) Han and kana come from the language's own system face after
  the Latin ones: PingFang SC, Microsoft YaHei, Noto Sans CJK SC; Osaka
  (what Mac OS 9 drew Japanese in), Hiragino, Yu Gothic, Meiryo, Noto
  Sans CJK JP. `lang` picks the face, so a Han character is drawn the way
  each language writes it.
- The desktop's text is written in English and translated where it is
  drawn: `L("Save")`, and `` L`${n} items` ``, whose key is `{0} items`, in
  the script; the markup's own text and tips by `l10nDom` at load (and on
  an `innerHTML` window body, after it is set). The lines are in
  `internal/server/ui/i18n/<lang>.json`, English text to translation; the
  daemon puts the configured one into the page. A new string gets its
  line in every catalog in the commit that adds it: `go test
  ./internal/server` (TestUITextTranslated) names any it cannot find.
  Code never compares displayed text with English: it keeps the word it
  means in a `data-` attribute or a variable (a VM's state is
  `data-state`, its `vmStateText` what is drawn).
- Chrome is `user-select: none; -webkit-user-select: none; cursor:
  default`. Safari (WebKit 26) reads only the prefixed property: without
  it the whole desk is selectable there, and an iPad trackpad's title-bar
  drag paints Safari's blue selection over everything it crosses. Every
  `user-select`, `text` ones too, has its `-webkit-` twin. OS 9 had no pointing
  hand and no hover states: a control changes only while pressed (`:active`),
  menus alone highlight under the pointer (and, asked for by name, the
  Show All Windows tile under it). Livid also requested hover feedback for
  Dict's tab close X: a 15px circular hit area with a subtle dark wash and
  a 120ms background-color fade. The X stays fixed; pressing darkens the
  circle immediately, and reduced motion removes the fade.
  Opening Dict's first tab from its welcome page slides the entire panel
  (tab strip and content together) up in 150ms with a slight spring settle.
  Closing the last tab slides that whole panel down over the same time
  before returning to welcome. Clip the moving panel between the toolbar
  and status line. Other tab changes and
  restored tabs do not animate; reduced motion skips both slides.

## Appearance: day and night

Livid asked for it from a live mockup (hub thread 35362804, 2026-11-12):
the desk dark as well as light, a switch, and Auto, which follows the
reader's system.

- **Three choices: Light, Dark, Auto.** Auto is the default and needs no
  script: the stylesheet turns dark when the system is
  (`prefers-color-scheme`) and follows it while the desk is open. A choice
  of Light or Dark is the browser's own (`localStorage`, `exe-scheme`),
  said on the root as `data-scheme` before the first paint. It is not a
  line of config.json: a phone at night and a monitor by day are two desks
  of one node. The desk and each app in its frame are one origin, so one
  choice is all of theirs, and a frame hears it as it is made.
- **The switch is a Control Strip module**, Appearance, the leftmost: a
  press opens a Platinum menu on the strip with Light, Dark and Auto, a
  16px icon on each (a sun, a moon, a disc half day and half night) and a
  check mark on the one in force. The module wears that one's icon. The
  three icons are in `ICON_DEFS` (`look-light`, `look-dark`, `look-auto`).
- **Sheets stay written as Platinum says them:** `#ccc`, `var(--g400)`,
  `#262626`. Nobody writes the night in a sheet. The daemon reads every
  page on its way out (`internal/theme`): the desk's page as it starts, an
  app's page or stylesheet as it is asked for, the shared blocks under
  `/platinum/`. It puts a variable where each colour stands and, in the
  page's head, defines the variables by day (the literal it replaced) and
  by night, with the script that keeps the choice.
- **A variable is named for the colour's job and the colour**: `--t-666`
  is `#666` as text, `--b-fff` white as a ground, `--s-999` the shadow
  edge of a bevel. The job is in the name because one Platinum grey does
  several, and each wants another night. The kinds: `t` text, `b` ground,
  `l` border or outline, `s` box-shadow, `f` a glyph's fill, `g` a
  gradient's stop, `i` a picture drawn inside the sheet. The name may end
  with where the colour stands: `-p` a button held down or a glyph on a
  chosen row, `-etch` an etched line, `-ink` white on a ground of ink,
  `-float` a white box that casts a shadow, `-box` a scroll box, `-grow`
  the grow box, `-well` the strip's scroll arrows, `-tri` the disclosure
  triangle, `-glint` the white on
  gold, `-bevel` the shadow edge of a bevel drawn with borders, `-note` a
  note's paper, its ink and a notice's two boxes.
- **Where a colour stands is read from the rule, not only the selector.**
  A side border in `#999` with a white line beside it (the opposite
  border, or `inset 0 1px 0 #fff`) is a groove: shadow over light by
  night too, not two light lines. A white box with a shadow cast on the
  page (`2px 2px 0 rgba(0,0,0,.35)`) is a menu of the page's own and is a
  step lighter than the page it floats on (`#2b2b2b`). A ground of ink
  (`background: var(--black)`, the chosen tool of a palette) turns light
  by night, so the white written on it, in that rule or inside it
  (`.tool.on svg { fill: #fff }`), turns dark. A white glyph on a chosen
  or hovered row (`.sel`, `:hover`) stays white, for the highlight is
  under it.
- **The night of a colour** is `internal/theme/night.go`'s when the table
  has it. Every colour of the desk's own sheet and of the shared blocks
  must be there: `go test ./internal/theme ./internal/server` names one
  that is not (`TestDeskNight`, `TestThemedSharedBlocksNight`), so a rule
  written with a new colour gets its night in the commit that writes it.
  An app's own colours need no line: a night is worked out from the colour
  and its job (`auto.go`): text turns light, a light ground dark, a
  bevel's white a mid grey, and a hue is kept. A word in a light grey
  (`#bbb`) is a dim word and stays one. A line or a glyph in a hue too
  dark to see on the night's frame is lifted, and its pale tint stays the
  fainter of the two (a chart's line and its unfinished tail).
- **The night's palette** keeps the bevels, lit from the top left, on
  darker greys: a window `#3b3b3b`, a button, a strip and a dialog
  `#4a4a4a`, the white frame `#1c1c1c`, a menu and a tab's pane `#2b2b2b`,
  text `#e2e2e2`, a link `#a9a9ff`, a bevel's lit edge `#6c6c6c`, outlines
  black, the highlight `#3d3dad`. A button held down is darker than its
  strip. The desktop's tile is the same picture at a third of its light.
- **A note is yellow ink on dark paper by night.** A toast (`#ffffc9`) and
  a notice (`#ffff99`) are yellow paper with black words by day. The night
  of a light ground keeps its hue, and a dark yellow is olive: the notice
  was a khaki slab with grey words, and the toast another olive. So by
  night the yellow is the ink, `#f4ef98`, and the paper is `#1f1e0f`, the
  white frame's night with the yellow's warmth. Any rule whose ground is
  one of the two yellows is a note, its `color: #000` with it, so the
  toasts that Blue Pencil and Hub copied need nothing. A notice's frame
  and well are bevels drawn with borders (`border-color: #fff #999 #999
  #fff`): the `#999` there is the shadow edge, `#191919` by night as a
  box-shadow bevel's is, where `#999` as a line is `#5c5c5c` and left the
  frame a flat ring. The notice's two boxes are drawn by the script, so
  the sheet says each of their greys again (`.nt-box [fill="#999"] { fill:
  #999; }`) and the table has one ramp for them: the ring `#000`, the
  bevel `#222` and `#6c6c6c`, the face `#303030` to `#6c6c6c`, and a
  pressed well `#0c0c0c` to `#464646`, darker than the face as by day.
  Until then they kept the day and were the brightest thing in the note.
- **A scroll box is graphite by night.** By day it is Platinum's lavender
  ramp, `#eee #ccf #99f #66c #339 #006`: the ridge's tip, the lit edge, the
  body, the dark edge, the ridge's shadow, and one step down for a box that
  is dragged. By night the same six steps are `#9a9a9a #7a7a7a #5c5c5c
  #3c3c3c #1c1c1c #0c0c0c` (`boxNight` in `night.go`): no colour, the box
  told from its track by its bevel and its ridges. Livid's pick of five
  (hub 699ce8ab; the mockup's kit is `~/tools/exe-scrollbar-night`): the
  body had kept the day's `#9999ff` and was the brightest thing in a dark
  window. Any rule whose selector says `scrollbar-thumb` gets it, so an
  app that copied the block needs nothing. The track, the arrows and the
  empty bar have the night of their greys.
  `~/tools/playwright/exe-scrollbox-night-test.js` reads a real box's
  pixels by day, by night and pressed.
- **The disclosure triangle has a night of its own.** The Finder list
  and the Claude Code window's days draw one triangle (`FL_SHUT`,
  `FL_OPEN`), whose fills the script writes, so the sheet says them again
  for `.fl-tri` and `.sess-tri` and they take the `-tri` ramp. By night
  its outline is the text's `#e2e2e2`, for black is lost on `#1c1c1c`; its
  lavender is the scroll box's graphite, `#7a7a7a #5c5c5c #3c3c3c`; and
  its two-step shadow is `#0c0c0c` and `#141414`, darker than the frame
  it falls on. Pressed, the body is `#262626` and the shadow `#000` and
  `#060606`. Until then it kept the day: the outline was lost, and the
  grey shadow read as a lit edge. `~/tools/playwright/exe-disclosure-night-test.js`
  reads each fill by day and by night, at rest and pressed.
- **Pictures keep the day:** icons, photographs, the memory bars, a
  status lamp, a terminal. A picture drawn inside a sheet in the chrome's
  greys (a tab's shape, a scroll box, an arrow) has a night of its own; in
  the open tab's shape (`.tab.active`) the white face is the page it opens
  onto and takes the white ground's night. A PNG that tiles a ground (the
  desktop's pattern, the Notes corkboard) is dimmed to a third of its
  light; one shown once (`no-repeat`) is a picture.
- **A glyph in ink follows the text, wherever it is written.** Every page
  gets a rule for it, as for the grow box: an inline SVG whose every fill
  and stroke is ink (`#262626`, `#000`, `black`) is a glyph and turns
  light by night, in the markup or built by a script. A second colour
  makes it a picture, which keeps the day. The rule weighs nothing
  (`:where`), so a page's own rule wins.
- **Any other fill in the markup has no night until the sheet says it.**
  An inline SVG's `fill="#555"` is said again in the sheet, the same
  colour, as the Control Strip's scroll arrows are
  (`.cs-well [fill="#555"] { fill: #555; }`). So is a picture's outline
  that would be lost on a dark row (Weather's icons:
  `.icon [fill="#000000"] { fill: #000000; }`), or both colours of a dial
  (World Clock). The grow box needs nothing from a page: every page gets
  its rule, which knows the box by the path of its two black lines.
- **A line that must be seen is ink, not an outline.** Outlines are black
  by night, and black is lost on the white frame's night (`#1c1c1c`). A
  chart's axis, a marquee, a box that stands on a list: `color:
  var(--black); border: 1px solid currentColor`. The line is then the
  text's colour, by day and by night.
- **A colour that keeps the day is said through a variable of the rule's
  own.** Ink on paper that stays white (Paint's text field over the
  painting) is `--ink: #262626; color: var(--ink)`: only a variable on
  the root is read as a colour. A QR code carries its own white square.
- **A page's own colour on its root is read too.** `--red: #7a1010` on
  `:root`, used as `color: var(--red)`, gets the night of that red as
  text, the way `var(--g400)` gets the night of `#ccc`. A variable that
  another rule sets again, or that the page's scripts or style attributes
  name (they may set it), stays the page's own business.
- **What a script writes is not read.** A script that sets a colour
  (`el.style.color = "#666"`, a string of CSS, a canvas) writes the day.
  Give the element a class and the colour a rule; or write the variable
  (`var(--t-666)`, which stands once any rule of the page uses it); or,
  for a canvas, keep the colours twice, a day set and a night set from
  the palette above, take the one `exeDark()` names and draw again when
  the root hears `exe-scheme` (Solana's and Tides' charts, City's whole
  window, the desk's Stickies). A picture the daemon draws is asked for
  in the page's scheme (Ping's graphs, `dark=1`). A frame with no page in
  it is given `<meta name="color-scheme" content="light dark">` as its
  document, or the browser paints it white.
- **A page with a night of its own** is left as written: one that says
  `prefers-color-scheme` or `color-scheme`, or carries
  `data-exe-scheme="own"` on its root.
- **By day nothing changes.** A variable's day value is the literal it
  replaced; `TestDay` puts the colours back and compares every sheet to
  the byte.

## A second look: CDE

Platinum is the look this guide describes, and the default. A reader can
choose CDE instead (Special → CDE Look; the record is `docs/skins.md`).
What that asks of every change:

- CDE is one sheet, `internal/server/platinum/cde.css`, every rule under
  `:root[data-skin="cde"]` (`TestCDESheetIsServedAsWritten`), and the
  skin script in `internal/theme/page.go`. Nothing in a Platinum rule
  changes for it, and with the skin off the desk is pixel for pixel what
  it was.
- **A new colour needs a CDE answer.** internal/theme names each colour by
  its job (`--b-ddd`, `--l-262626`); the sheet's map gives each one a CDE
  colour set, or keeps it by name in its `cde-keep` list (a status
  colour, a glyph's pixels). `TestCDEAnswersEveryColour` names one that
  has neither. Map a ground to `var(--bg)`, a line to `var(--bs)`, a light
  bevel to `var(--ts)`, words to `var(--fg)`.
- **A new shape is Platinum's under CDE** until the sheet draws it: no
  test sees a shape. A new kind of window chrome, control or menu wants a
  rule in `cde.css` beside it; look at it with `?skin=cde`.
- The title bar is made by `titleBar()` (above), so its CDE shape is one
  set of rules for every window.
- The CDE desk (`ui/cde.js`) builds its Front Panel's subpanels from the
  menu bar's menus as they stand: a new menu item shows there by itself.
  Something new on the menu bar outside the menus (a button like Show
  Desktop) needs a place on the Front Panel, or a line in `docs/skins.md`
  saying why it has none. So does a new Control Strip module: the CDE
  desk shows the modules as Front Panel controls (`STRIP` in `ui/cde.js`),
  each mirroring its tile's `.cs-ico` and `.cs-txt` and opening its menu
  through `csMenuAt`.

## Controls, with the HIG's numbers

- The push button and the text field are one shared block,
  `internal/server/platinum/controls.css`, served at
  `/platinum/controls.css`. An app links it before its own `<style>`,
  `<link rel="stylesheet" href="/platinum/controls.css">`, never copies
  it, and says after it only what is its own: a width, a place in a row.
  Every app carried a copy until 2026-11-19, and the copies had drifted:
  four disabled buttons (Solana's kept a pale bevel, Ping's only greyed
  its word, four apps had none), two sunken frames, a Hub app field 25px
  high with no focus ring. `TestControlsAreShared` fails a system app
  that says the block again. A textarea is not in the block: one is as
  often a page to write on (a note, a post) as a framed field, and the
  app says which.
- Push button (`button.ghost`): 20px high, `#ddd` face, 1px `#262626`
  border, 3px radius, bold 12px, padding `2px 13px`, its label on one line
  and its own width in a row. Bevel: `inset 1px 1px
  0 #ddd, inset -1px -1px 0 #777, inset 2px 2px 0 #fff, inset -2px -2px 0
  #aaa`. Pressed: `#666` face, white text, bevel `#444 / #888 / #555 /
  #777`, and `.open` keeps that look while the button's menu is up.
  Disabled: `#777` text, `#888` border, no bevel, whatever else the button
  is. The block has `.danger` (`#7a1010` text) and `.armed` (red, the
  two-click delete), the `.sm` × of a list row, and `.on` (a depressed
  segment, `#888`).
- Default button: only the one Return triggers wears the ring, `.default`:
  `outline: 2px solid #262626; outline-offset: 1px; border-radius: 4px`
  (the HIG's 2px black ring 3px out around a bevelled gap), `#888` while
  the button is disabled.
- Where the keyboard is: a button the Tab key reached wears a 2px
  `#9999fe` ring 1px out (`:focus-visible`; a click leaves none, and the
  default button keeps its black ring). The block says it, so no app
  shows the browser's own ring.
- Layout (dialog guidelines): buttons 20px high; OK and Cancel 58px wide, one
  width per set; 12px between buttons and 12px from any window edge; the set
  at the lower right, default rightmost, Cancel to its left; 4 to 6px between
  items in a group, 16px between groups; a checkbox is a 12px box with 5px to
  its label; pop-ups are 20px high with 6px between stacked ones.
- Static dialog text: the [HIG control layout guidelines](https://dev.os9.ca/techpubs/mac/HIGOS8Guide/thig-52.html)
  specify 16px fields for 12-point Chicago. Use a 16px line height for compact
  dialog copy; keep the standard button dimensions and margins.
- Text field (`input[type=text]`, and `input[type=password]` the same,
  in the same block): white, 1px
  `#262626`, no radius, 20px, padding `2px 5px`, the sunken frame as
  shadows outside the border, `#999` over the top and left and `#fff`
  under the bottom and right, three shadows each (`-1px -1px`, `-1px 0`,
  `0 -1px`) so the corner pixel of each pair is drawn; focus is `outline:
  2px solid #9999fe` at offset 0; disabled it is `#eee` with `#888` type.
- Pop-up menu button: one shared block, `popup.css` in
  github.com/livid/exe-stats (from HIG fig. 2-7: 19px rounded black
  outline, white top and left, `#aaa` bottom, a 21px arrow well on the
  right with its own bevel and two 7px triangles, and a transparent native
  `<select>` inside). The figure is one row short: the HIG's layout
  chapter gives the pop-up the push button's 20 pixels, and a real Mac
  OS 9 draws 20 rows (the Monitors panel's Show pop-up, sampled from
  `~/.exe/mac-os9/modes-control-panel.png`, 2026-09-24: black, white,
  sixteen of face, `#aaa`, black, the triangles on rows 5–8 and 11–14).
  The hub sizes its menu to 20 (`.popup.lang`, triangles at `4px 3px`)
  beside its 20px buttons; the block itself is due the same move, for
  Weather and Blue Pencil. Apps and sysapps link it, `<link rel="stylesheet"
  href="/platinum/popup.css">` (Weather's units menu, Blue Pencil's
  options), and the hub's pages take it as `{{popup}}`, the way both take
  the chrome; the host gives the span its width. Never copy the block,
  never a bare select: the Mac apps' sheet carried a copy whose white
  highlight ran one pixel over the arrow well's line, the `::before`
  having no `box-sizing` of its own (2026-11-19).
- A pop-up whose items carry icons (Analytics' host menu, each host
  beside its favicon; Activity Monitor's node menu, each node in its icon,
  greyed as a Mac greyed what could not be used while the node does not
  answer): a native select cannot draw a picture in an
  option, so the shared block keeps its frame and well around a `button`
  in the select's place (the select's box said again for the button: the
  16px icon, then the name, ellipsised), and the list is the shared
  Platinum menu ("Menus in an app", below) with its
  `.dropdown.icons` columns: the 10px check mark 5px in beside the chosen
  item, the 16px icon at 17px, the text at 40px. It hangs 2px under the
  button at its left edge, at least as wide, clamped inside the window,
  scrolling past its foot. One row is inverted at a time, `.on`, moved by
  the pointer and the arrow keys alike; Return or a click picks, Escape,
  a press elsewhere or the window losing the keyboard puts it away. Every
  icon slot is 16px from the first paint, a stand-in glyph until the
  picture arrives. Pictures scale smoothly (a 180px touch icon at 16);
  glyphs of our own are pixels at whole scales and `geometricPrecision`
  between 1x and 2x.
- Menus in an app: one shared sheet and one shared script,
  `internal/server/platinum/menu.css` and `menu.js`, served at
  `/platinum/menu.css` and `/platinum/menu.js`. An app links both (the
  sheet before its `<style>`, the script before its own), never copies
  either, and keeps only what is its own: what the rows are and what a
  pick does. Seven apps carried the block until 2026-11-19 and six a
  script of their own to work it: an item that cannot be had was `#bbb`
  in one, `#777` in another and `#888` in the rest, Blue Pencil's and
  Notes' menus had no arrow keys, and some lit a row by `:hover` where
  others lit it by script. `TestMenuAndCheckboxAreShared` fails a system
  app that says the block again. The menu is the Finder's contextual
  one: `.dropdown`, `#ddd`, a 1px line, white and `#bbb` inside, a hard
  2px shadow; `.dd-item` rows of 24px; `.dd-sep` the groove; `.dd-chk`
  the 10 by 8 check mark 5px in; `.dropdown.icons` for rows with a 16px
  `.dd-ico`. What the script does for every menu: one menu is up at a
  time; one row is lit at a time, `.on`, the pointer's or the arrow
  keys', and never a `.dis` one (`#888`); the pointer leaving the menu
  leaves no row lit; a press and release on a row picks it, and so does
  a release on a row after a press held from elsewhere on the menu or
  from the button that showed it (`drag`), as a Mac's menus pick. A
  press let go on the row it began on is picked by its click and not by
  its release: a menu put away at the release let a finger's click
  through to the page beneath (a tap on Notes' board menu opened the
  note under it; found by Projects' phone test, 2026-11-19), and a
  release that does pick is followed by no click the page can hear;
  ArrowDown and ArrowUp walk the rows and stop at the ends, Home and End
  go to them, Return picks; Escape puts the menu away and nothing under
  it hears that Escape; a press anywhere else and the window losing the
  keyboard put it away; the caret stays where it was. `platinumMenu(el,
  opts)` gives `under(box)` for a list hung 2px under a pop-up button
  (at least as wide, kept inside the window, scrolling inside past the
  window's foot) and `at(x, y)` for a contextual menu; with `button` it
  wires the button too. A menu over words being written says `keys:
  false` (the Hub app's, under a marked word): the arrows and Return stay
  the composer's. The script's head is the reference. Dictionary's list
  of words under its field wears the sheet and is worked by the field's
  own keys, as a combo box is. The desktop's own menus (the menu bar's,
  the Finder's contextual menu with its submenus) are the desk's and are
  not this script.
- Checkbox: one shared block, `internal/server/platinum/checkbox.css`,
  served at `/platinum/checkbox.css` and linked, never copied (Extras,
  Welcome, Blue Pencil's options and Darkroom's Compress each carried
  one; two had no keyboard ring and two no disabled state). Markup
  `<label class="check"><input type="checkbox"> Words</label>`: a white
  12px box, a 1px `#262626` line, `#999` inside the top and left and
  white outside the bottom and right, 5px to its words; checked, the
  10px pixel check mark; the 2px `#9999fe` ring where the keyboard is
  (`:focus-visible`); disabled, flat `#eee` with an `#888` line, and
  `.off` on the label greys the words `#888`. A radio button has no
  Platinum drawing yet: the Hub app's Draw dialog and the desktop show
  the browser's, tinted `#333`.
- A dialog in an app: one shared block,
  `internal/server/platinum/dialog.css`, served at
  `/platinum/dialog.css`, and `/platinum/dialog.js` beside it; an app
  links both and never copies the block. Seven apps carried it until
  2026-11-19, and the copies had drifted: 14px inside the panel in the
  Hub app, Blue Pencil and Darkroom where the HIG and the desktop say 12;
  three shadows; no tint under Notes' and Paint's; a Darkroom panel 8px
  from a phone's edges; a Cancel 67px wide beside an OK of 58.
  `TestDialogIsShared` fails a system app that says the block again.
  Markup: `<div class="veil"><div class="dlg" role="dialog"
  aria-modal="true"><h2>Title</h2> … <div class="btns"><button
  class="ghost">Cancel</button><button class="ghost
  default">OK</button></div></div></div>`. `.veil` covers the window with
  12% black at `z-index: 10`, above the page and its grow box and under
  a toast (20) and a menu (30); `.on` shows it. The panel `.dlg` stands
  in the middle by its own auto margins and never nearer than 16px to an
  edge; in a window too small for it the margins give way and the veil
  scrolls, so the buttons can always be reached. The panel is `#ddd`
  with a 1px line, white and `#999` inside and a soft 2px shadow, 330px
  wide unless the app says another width (Darkroom's Compress 380, the
  Mac apps' Setup details 520), 12px inside every edge; its `h2` is bold
  12px with 10px under it; `.btns` is the row at the lower right, 12px
  over it and 12px between buttons, `.left` in it a second action at the
  lower left. A button in the row is 58px wide, Cancel and OK alike (one
  width for the set, as the HIG asks), and a longer word keeps 8px at
  each side. The script keeps the keyboard in the dialog: while a veil
  is up, Tab and Shift-Tab go round the panel's controls and a Tab from
  outside lands on the first. Only the Mac apps did this before, and
  where Tab walked out, Paint's and Notes' dialogs stopped hearing
  Escape. Return (the default button) and Escape (Cancel) stay each
  dialog's own code. What an app keeps: its rows, a width, and a place
  when it has a reason (Notes' question hangs 56px down, under the
  toolbar and clear of a phone's keys; the Hub app's drawing pad takes
  the window to 4px of its edges). The Hub app's alert, the desktop's
  movable alert box with the red-striped bar, stands on the same veil
  and is not this panel.
- Combo button (Notes' Corkboard): a push button whose right end is an
  arrow part. A click on the body does the button's own function; a press
  on the arrow part shows a menu of more functions. Mac OS 9 has no such
  control (its bevel button with a menu shows the menu wherever it is
  pressed), so this one was drawn for exe, and Livid chose its seam and
  its press from live mockups (hub thread ae88c75a). One shared block,
  `internal/server/platinum/combo.css`, served at `/platinum/combo.css`
  and linked like the pop-up's, never copied; the markup is `<span
  class="combo"><button class="cb-body">Name</button><button
  class="cb-arrow" aria-haspopup="menu"></button></span>`. One 20px
  push-button face with the bevel round the whole of it. The separator
  runs from the top border to the bottom border: a 1px `#888` line (the
  arrow part's left border) with a 1px white line at its right. The body
  is bold 12px, 13px in from the left and 10px short of the separator;
  the arrow part is 19px (31px under a finger), its 7 by 4 triangle 4px
  from the white line and 4px from the bevel. Each part goes down by
  itself and only as far as the separator, and nothing stands between a
  pressed colour and the separator: the body's `#666` ends at the `#888`
  line, which does not change; the arrow part's starts at the line, the
  white line goes, and the line takes `#444`. `.open` keeps a part
  pressed (the arrow part while its menu is up; a body that is a switch,
  as Corkboard is, while it is on), `.default` is the Return ring round
  both parts, `.dis` the flat grey state. The menu is the Platinum
  contextual block, 2px under the button from its left edge and at least
  as wide; a press shows it at once, so a drag to an item and a release
  choose it, and a click leaves it up. A label's width is a fraction of
  a pixel: the host gives the body whole pixels so the separator stands
  on one.
- A field with autocomplete (Dict): the Platinum menu block, 2px below
  the field, at least 170px wide and clamped inside the app's safe area.
  Two to eight candidates appear after 600ms without input; a lone match
  shows no list. Typing again hides the list and restarts that wait.
  Only text edits start the wait, including a completed IME composition;
  restoring or switching tabs and focusing the field never start it.
  The page stays in place. The caret
  stays in the field; arrows move the menu's single inverted row, Return
  opens that row or looks up the typed text when none is selected, and
  Escape dismisses. A click or tap opens a candidate without blurring the
  field. The list scrolls above the status line when a phone keyboard
  leaves less room. Use combobox/listbox roles and an active descendant.
- A field that grows with its text (the Hub composer, `fitField`): it
  opens at its shallow height and takes whole lines as the writing needs
  them, up to a limit cut from the window (half its height, a whole number
  of lines), where it scrolls as any field does; it gives the lines back
  the same way, and whatever empties it from script fits it again. Read
  the height from the field itself, laid out shallow with `overflow-y:
  hidden` for the moment of the reading — a scroll bar there narrows the
  lines and asks for one too many — and keep `hidden` while the text fits,
  so no bar flashes as a line is added. Fit on the window's `resize` (a
  narrower window rewraps; a phone's keyboard lowers the limit), never
  from a ResizeObserver on the field itself. The writer's own keystrokes
  moving the edge under the field is the thing asked for, not a layout
  jump; nothing else may move.
- Marks in a text field (the Hub composer's blue pencil): the textarea
  stays the field; a mirror div laid over it (`#marks`: the field's type,
  padding and `pre-wrap` wrapping, sized to the textarea's client box so a
  scrollbar rewraps both alike, scrolled with it, `pointer-events: none`,
  transparent words) shows only a 2px `--hl` `border-bottom` on an inline
  box round each marked stretch: a border, so it is crisp at 150 percent
  and sits in the line's leading without moving anything. A click is
  matched to a mark by the marks' client rects. What a mark offers floats:
  the shared Platinum menu (`/platinum/menu.css`, `keys: false`) hung 2px under
  the word, opening with a `.dd-head` line that never inverts, and never
  taking the focus from the field. A composer's "@" list (Hub's `#at`,
  `.at-item` rows: the 14px picture, the name, the id in 10px mono) is the
  same block on a layer of its own, hung 2px under the "@" as found in
  the field's mirror; its one inverted row is `.on`, moved by the arrows
  and the pointer alike, never `:hover`, so two rows never invert at once. A menu line that shows more (Show
  Rewritten Sentence) puts a second layer of the same kind at the same
  left edge but under the field's bottom edge, so the text it is compared
  with stays uncovered; its head is `.dd-head.wide` (360px at most, never
  wider than a phone), set 10px left of the rows so a sentence's choices
  hang under it; such a layer is pinned where it opens (`.dropdown.pin`)
  and scrolls inside itself past the window's foot. A count that opens a
  layer is a push button in the button row (the composer's `#sugg`: the
  pencil glyph and the figure, laid out as Find… is — a word there was
  the row's one long label and wrapped in a narrow window): it wears the pressed
  look (`button.ghost.open`) while its layer is up, as a pop-up's button
  does, toggles it, and never takes the caret. It comes and goes inside
  the row's flexible text slot, so no other button moves. The pass mark
  in that slot (`#c-status.ok`, "Proofread") is the check box's 10px
  check in `--green #1f9e33` on the text's baseline, the word in
  `#0f6b20`: the bright green is 3:1 on `#eee`, too faint for 11px type.
  A grey "nothing found" reads as a shrug; say a pass as a pass.
- Status bar: 15px total, a 1px black top border and a 14px `#ddd` face,
  11px `#333` text, `inset 1px 1px 0 rgba(255,255,255,.6), inset -1px -1px
  0 #aaa`, and `overflow: clip`. The clip is not decoration: on the body's
  1.45 line height the text's line box is 16px, taller than the face, and
  hangs a pixel past the bar and the window. In an app iframe that pixel
  is scrollable overflow of the page — a `scrollIntoView` or a focus then
  scrolls the page up a pixel while the fixed grow box stays, and the
  status line no longer meets the tile (a doubled black line over the Hub
  window's corner). Clipped, the overhang counts for nothing, and the text
  keeps its pixels: a `line-height` that fits the face moves the text down
  a pixel, out of line with the desktop's own status bars. Text only.
  Buttons never sit on a status line; they get a row of their own in the
  content area, laid out as above.
- Status line figures wider than their room (a terminal window's usage
  on a phone, or in a narrow window) sit in a clip and glide: held 3s at
  their start, 20px a second to their end, held 3s there, and back, the
  end a whole device pixel so it holds as crisp as the start. Figures
  that fit get no transform at all, and under reduced motion nothing
  moves. New figures retime the glide, never restart it, or it would
  never reach the end. The status word at the left keeps its whole room;
  the figures yield. On a phone a terminal window's "connected" is a 6px
  `--green` dot breathing over 3s, centred in the bar; the session
  column's dot pulses at 1.2s, because there it means still working.
- Grow box: the 15px SVG sampled from OS 9, at the window's bottom right;
  its black top row lands on the status bar's line. An app streams
  `{exe:"grow", dx, dy}` through the bridge and the desktop resizes. The
  desktop tells the frame from `grow-start` and holds it until `grow-end`,
  never from each grow's `source`: Safari on iPadOS stamps messages posted
  from a pointer-captured pointermove handler with the desk's own window as
  their source, not the app frame (the trackpad grow moved nothing there
  until 2026-09-26, `exe-app-grow-source-test.js`). A fixed-size window needs no grow box: if the window cannot be resized
  (a dialog, an About box, a guest display shown at whole-number scales
  like the Mac OS 9 and Mac OS X apps) it has no tile, and an app says `"grow": false`
  in app.json so the desktop adds no edge grips either. Such a window has
  one size, the one its app.json names: the desktop applies no size the
  saved layout holds for it, and its zoom box, which switches a resizable
  window between two sizes, puts it back at that one (Welcome was once
  stretched to 1100px by its zoom box, saved so, and had no grow box to be
  dragged back by; `exe-zoom-onesize-test.js`). On a phone every
  app hides its grow box; the window fills the screen there.
- Tab control (`.tabbar` of `.tab`s over a `.tabpanel`, as Configuration,
  the VM window and the Log Viewer draw it): the active tab runs 3px down
  into the pane, over its border and bevel. A scroller inside the pane
  (the Log Viewer's printouts) is framed like `.listbox`: always a bar,
  the frame's right border dropped because the bar's black edge is that
  line, its last arrow the 14px borderless cell on the frame's bottom
  line. Tabs whose panes should keep their scroll place stack the panes
  in one box and hide the others with `visibility: hidden` — Chrome drops
  a `display: none` element's scroll offset. A printout that fills while
  it is read never moves the reader's line: an append goes below it; a
  trim of the oldest lines takes the height it removed off `scrollTop`
  (exact, since everything removed sat above the reader); a reconnect,
  which empties the printout and takes the backlog again, remembers the
  topmost line in view (with the two after it, as a log repeats itself)
  and how far down it sat, and finds it again as the backlog streams in.
  Only a wholesale change of content — a new filter — goes to the tail.
- A control panel with one thing to do (Apple → Software Update…,
  `#win-update`, after Mac OS 9's panel of that name, sampled from the
  QEMU guest on 2026-10-10): bold words on what it does at the top; one
  large bevel button centred under them, 52 by 50 — a black outline with
  square corners, inside it one row of `#ddd` then two of white at the top
  and left, one of `#777` then two of `#aaa` at the bottom and right, a
  32px icon on the `#ddd` face — with its name in bold 7px under it; a
  status of one or two 16px lines, centred; then an etched group
  (`.join-group`) around a sunken box, and a foot row with the "last
  checked" line at the left and a push button at the right. The large
  button is the panel's one action and its name says which (Update Now,
  Restart Now); pressed it takes the push button's dark face, and dead it
  loses its bevel and fades its icon. Every state draws in the same 400 by
  470: the status keeps its two lines and says only short things, and
  whatever is long — why an update stopped, what the installer said — goes
  in the box, which scrolls. Between the button's name and the status a
  12px slot holds OS 9's barber pole while exe is at work and how far
  along it is cannot be known: slanted bands of the scroll thumb's blues
  (`#ccccff`, `#6666cc`) in a sunken well, a 16px tile stepping its own
  width in eight steps a second, standing still under
  `prefers-reduced-motion`. It is the third motion on the desktop.
- A control panel that picks from a list (Apple → Appearance,
  `#win-appearance`, after the Desktop tab of Mac OS 9's Appearance panel,
  sampled from the QEMU guest on 2026-11-25): at the left a small screen,
  191 by 142, black outline and a push button's 3px corners, that tiles
  the chosen pattern at 1:1 from its inside top left corner under a menu
  bar of four lines (white, `#ddd`, `#888`, black); under it the name and
  the size as the panel says them ("128 × 128, 16K": whole K, cut down,
  so 17,110 bytes is 16K). At the right the bold legend and the list,
  eight 16px rows, always a bar, its bottom on the screen's bottom, the
  field's `#9999fe` ring while it has the keys; Set Desktop at the bottom
  right, a plain push button as the panel's is. A click previews, the
  arrows walk the list, Set Desktop or a double-click applies. The
  patterns are the guest's own, every one the panel lists, read off its
  disk by `docs/os9-patterns.py` (`ppat` resources and the themes' `scen`
  collections) into `ui/patterns/`; Mac OS Default is the sheet's tile
  byte for byte. The choice is the node's (`desktop_pattern`): the daemon
  draws it into the page's head as a rule over the sheet's
  (`deskpattern.go`), its night the sheet tile's night (`theme.Dim`), and
  the layout stream tells open desks, which write the rule themselves.
  The desk's script picks the night tile with `exeDark()` and
  `exe-scheme`, never a media query: a page that says
  `prefers-color-scheme` has a night of its own (`theme.Own`) and would
  lose the daemon's. CDE keeps its backdrop.
- A diamond says something wants attention, as it did in the Application
  menu: 7px, in a menu item's left gutter where the dot of a current
  choice goes (`.dd-mark.dia`), and right of the Apple in the menu bar,
  inside the title's own padding so the bar does not shift when it comes
  (`#apple-dia`). Stepped pixels at whole scales, geometry between them.
  Software Update wears both while a newer release is waiting.
- A manual of pages (Help → exe Documentation…, `#win-docs`): the paper
  shows one page at a time, the contents first — the manual's opening
  words, then its chapters as a numbered list of links, two columns where
  the window has the room (`columns: 2 200px`) and one on a phone — and
  after it a chapter each, under its name as the page's one `h1`. Under
  the paper a button row of its own (`#docs-nav`, the held row's
  construction: a 1px black top line as its seam with the paper, 12px all
  round, the status bar under it keeping its own line): Contents at the
  left, Previous and Next at the right, 72px each. All three are there
  from the first paint and go grey where they lead nowhere, and say where
  they lead in their tooltips, so nothing moves from page to page. Every
  page starts at its top. A chapter is a `## ` heading of `docs.md` and is
  named in an address as the website names it (`docSlug` is `mdSlug`, a
  Go test holds every heading to that), so one chapter refers to another
  by the website's address and the link turns the page in the window.
  `openDocsWin(name)` opens a chapter by its heading. The paper's default
  height is the contents page's own, so every chapter's name shows and the
  scroll bar has nothing to do. It is measured (`docsFit`, into
  `--docs-h`), not a figure in the CSS: no font ships with the desk, so
  the page is as long as its words run in the reader's own face at the
  window's own width. The window is open at once and drawn when that page
  is on it (`.unread`, a second at most), so it never changes height in
  view. A height it was dragged to is the reader's and is over the
  measured one; the snapshot keeps it as `dh`, and only then — a window
  whose height is its content's saves none, as Virtual Machines does.
  Over the paper a search bar (`#docs-find`): the Search window's query
  bar, one rule for both — 8px round a field as wide as the frame, a 1px
  black bottom line as its one seam with the paper — there from the first
  paint, its field dead until the manual has come. Words in the field
  narrow the contents to the chapters that hold every one of them, in any
  case and inside longer words: the page's `h1` says in how many, and the
  chapters keep the contents' own numbers in one column
  (`ol.docs-found`), each with its name, the count of its found words in
  11px `#777` beside it, and up to three of its paragraphs as a line each
  — some 180 letters round the first found word, cut at spaces, a
  heading's line in bold, a line a link in the text's own colour. Every
  found word wears the Hub's yellow (`mark`, `#ffff66`, the text's
  colour), in the list and on any chapter turned to while the field holds
  words; a mark changes no measure of its line. A name opens its chapter
  at the top; a line opens it with that word a quarter of the way down the
  paper, a found heading at the top. While the field holds words, Contents
  and Return lead back to the found chapters; emptied — Escape does it, as
  in the Log Viewer's filter — the field gives back the page the search
  was begun from, where it was being read, or leaves a found chapter on
  the paper without its marks. While the field holds anything a clear
  box stands at its right end (`#docs-x`): a 13px disc of `--g700` with a
  white cross of seven pixels a stroke, 5px in from the field's edge in a
  box 23px wide and the field's height, and the field keeps that room
  clear of its text whether the disc is there or not, so no letter moves
  when it comes. Pressed it goes to `--black`; a press empties the field
  as Escape does and leaves the keyboard where it was, in the field or
  out of it (no keyboard rises on a phone, where a finger has 8px more
  round the box). It is off the Tab round: Escape is its key. Stepped
  pixels at whole scales, a copy in geometry between 1x and 2x, where a
  one-pixel diagonal smears. The window never changes height for any of
  it, and the default height's limit gives up the bar's own, so a short
  screen's window ends where it did.
  A chapter's page wears, left of its name, the icon of what it is about
  (`docsIcon`, `DOCS_ICONS` by the chapter's name in an address): the
  desktop's own art at 16px as the Windows lists show it (`sizeSvg`, the
  `.dd-ico` rule's declarations) — the VM's Mac for Virtual machines, the
  folder for the Workspace, a system app's own icon for its chapter. It
  stands in the name's left margin, 22px that are there before the art
  is, 2px down so that it sits in the middle of the name's first line; a
  name that wraps runs on beside it. The art is read when it is drawn, so
  a repaint in the Icon Editor shows on the open page, and a page drawn
  before the app list came gets its app's art when it does. Five chapters
  had nothing on the desktop to wear and got icons of their own, drawn on
  the 32 grid and registered like any other: a pop-up menu with a line
  chosen (`deskmenu`), a brass key (`sshkey`, the palette's key-brass),
  Software Update's Mac with its arrow turned upward (`publish`), two
  Macs on one cable (`join`) and a control panel with two sliders
  (`config`). A chapter the list does not name wears the document, and
  `TestManualChaptersHaveIcons` holds the list and the manual's chapters
  to each other. The contents and the found chapters wear none. A manual's
  heading still reads as the chapter's name alone: the art is hidden from
  assistive readers and carries no text.
- A pad of pages (Notes, `/www/exe-apps/Notes`): Mac OS's Note Pad,
  sampled from the guest's Apple Extras. A white sheet flush with the
  frame, its bar running down to the grow box; under the sheet's bottom
  line two page edges, `#eee` then `#444` twice, then `#eee`; the page
  number centred on the window's width with its baseline on the grow box's
  top line; at the bottom left a 23px dog-ear under a black top line and a
  black right line that stops one row short, the flap's real pixels above
  the fold and the next page's `#eee` below it, a vector copy at
  fractional scales. The flap turns forward, below the fold turns back.
  Its notes are never a list: the toolbar's Corkboard button (pressed
  while up) shows every note as a sheet pinned to cork, a 64px tile in the
  system palette's cube colours, pixels whole (OS 9 shipped no cork
  pattern). A sheet is white with a 1px black edge and a hard 2px shadow
  at 35% black, nudged whole pixels off the grid and never rotated, its
  13px pixel pushpin (vector between 1x and 2x) and nudge picked by a hash
  of its id; no sheet is marked as the open one. A note may take a
  Stickies colour (sampled from Mac OS 9's Stickies: its pastels, the
  loud yellow and blue a step lighter, all in the 256-colour cube): the
  pad's sheet, its board card and the dog-ear's flap (the sampled greys
  multiplied by the tint) take it, and the next page's tint shows under
  the fold. It is chosen from a row of small squares at the right of the
  sheet's foot, 5px short of the scroll bar, never in the toolbar: each
  square its tint inside Stickies' edge colour, the chosen one ringed 2px
  in `--hl`. The note's writing has the toolbar's 10px of room at the top
  and sides; the foot carries, left to right, the dog-ear, the note's date
  in 11px `#777` (the longest form that keeps 16px from the page number,
  else none), the page number and the squares. With a note open the
  toolbar carries − + for the text's size (never 13px) and a Sans Serif |
  Serif segment (joined push buttons, the chosen one pressed; the serif
  Charter, then Georgia), and gives way a step at a time where the words
  will not fit: "Aa" samples for the faces, Corkboard as its pushpin, then
  tighter sides and gaps, then Delete and New Note as glyphs (a trash can,
  a sheet with a plus). A glyph on a push button is 12px of pixel art in
  the button's own ink (`currentColor`, so dimmed, pressed and armed
  follow the words' colours), centred in a 30px button, the same shapes
  drawn smooth between 1x and 2x. Send, left of Delete, is only ever its
  glyph (a tray with an arrow leaving it) and is there only when exe has
  found Claude Code or Codex: it opens the contextual menu block 2px
  under itself at its left edge, kept 4px inside the window, and stays
  pressed in while the menu is up; a press on it, a press elsewhere or
  Escape puts the menu away.
- Scrollbars: the pixel-sampled 15px block (track `#777 #888 #aaa #bbb
  #ccc`, thumb `#ccccff #9999ff #6666cc` with the ridged grip, 16px buttons
  with 8x4 arrows, only the trailing pair, the `scrolled-y` and `at-y-end`
  end merges). Link it, never copy it: `<link rel="stylesheet"
  href="/platinum/scrollbar.css">` (`internal/server/platinum/`), before
  the page's own `<style>`. Against a frame the bar has no trailing
  border; the frame's line is the bar's edge. A bar has two states and the
  block draws both: something to scroll, and nothing to scroll (the strip
  flat `#eee`, the arrows `#888` ghosts with no face, a `#555` line over
  the pair and an `#888` one between them). A bar that stays on
  (`overflow: scroll`) is in the second state whenever its content fits,
  and a copy made from a page whose bar comes and goes (`overflow: auto`)
  had only the first: Darkroom's Videos showed raised arrows and two lines
  where one should be (Livid's catch, 2026-11-16).
  `TestScrollBarsDrawBothStates` fails a system app that keeps a bar on
  without drawing it empty; a shot of a scroll bar shows it both ways.
  The thumb's end merges hang on classes the page's own scroll listener
  sets on the scroller: `scrolled-y` and `at-y-end`, and for a box that
  can scroll sideways `scrolled-x` and `at-x-end` too (the desk's listener
  sets all four). A page that sets only the y pair leaves a sideways
  thumb merged at its start all the way along (Paint, 2026-11-16).
  The block's last lines give
  each merge class a custom property of its own (`--sb-at-y-end: 1` and
  so on), and they are not dead weight: Safari redraws a custom scroll bar
  only when its element's own style changes, and a class that touches only
  `::-webkit-scrollbar` pseudo-elements changes none of it, so the merges
  stayed stale there and the thumb at the end doubled the line against the
  arrows (Livid's catch, 2026-10-09). Chrome restyles either way. Borders
  on `::-webkit-scrollbar-track-piece` would make the merges static, but
  Chrome never paints them on an active bar. Playwright's WebKit
  (`webkit.launch()`) shows the same as Safari; check a scroll bar there.
  The desk's own windows use the same flush bar: `.doc-scroll`, `.vflush`
  and a window's body (`.win-body`), each against the frame. The frame's
  line is the bar's right edge, and the status line's or the frame's
  bottom line is its foot. The desk's default 16px bar has a line of its
  own on each side, so against a frame it doubled both (Livid's catch,
  2026-11-24). When a body scrolls both ways, the corner square sits
  under the last arrows, and the second arrow keeps its far line there
  (`:corner-present`). Every Platinum scroll bar rule, in the desk's sheet
  and in the shared block, carries its guard on the scroller:
  `X:where(:root:not([data-skin="cde"]) *)`, so the CDE look draws its own
  bar (docs/skins.md, step 18). Written as an ancestor (`:where(:root…) X`),
  the guard never matches a scroll bar part with `:vertical` or `:end`, in
  Chromium or WebKit; `TestScrollBarRulesCanMatch` fails that form.

## Chrome the desktop draws

- Window: `#ccc` body, 1px `#262626` border, hard shadow `2px 2px 0`, inset
  white and `#999` bevel. Title bar: 13px boxes (close, zoom, shade) with a
  2px inner black ring, stripes of 2px rows `#fff / #777` on `#ddd`, a bold
  12px title on a `#ccc` field. An alert has a red-striped bar (`#fcc`
  field, `#fff / #f66` rows, `#f99` bevels), no title and no close box, and
  holds only an icon, a bold label beside it, a plain narrative and buttons.
  `ui/offline.html`, the alert the service worker shows when the daemon does
  not answer, carries its own copy of the window, alert-bar and button
  blocks (it must render with nothing else reachable). It names the apps
  that keep a copy on the device and gives each a button, Open and the
  app's name, left of Try Again, which keeps the ring; it is shown only
  once it knows them, so it comes up at the size it stays. The Hub app
  (`sysapps/hub`) carries the window and alert-bar blocks for the alert it
  raises over itself when the hub refuses a file or a post: change them in
  all three. An app's alert sits on its dialog veil, 380px at most and
  16px from a phone's edges, and holds the whole message, selectable.
- A desk window's title bar is made by one function, never written out
  (docs/skins.md). In the page's markup a bar says what it holds in
  `data-tb` and keeps only its title: `<div class="titlebar" data-tb="close
  zoom shade"><div class="title">Trash</div></div>`; `close:join-x` gives
  the close box an id, `""` is a bar with no boxes, `alert` the alert's
  red stripes. A script makes one with `titleBar("close zoom shade", text)`,
  an element (`.outerHTML` inside a template string). Both are `tbFill` in
  the small script before the main one, which fills the page's bars as
  soon as they are parsed. `TestTitleBarsAreBuilt` fails on a stripe or a title-bar
  box written anywhere else. The Stickies' bar is a note's and is the one
  exception.
- Stickies (a note stuck to the desk, `.sticky-window`), as Mac OS 9's
  Stickies draws a note — sampled in the QEMU guest on 2026-10-14, every
  colour through its Color menu. The window is the sheet in the note's
  tint with a 1px frame in the tint's edge, no bevel and no shadow. The
  title bar is 9px of a 1px checkerboard dither, edge and tint, the edge
  at the top-left; in it a 7px close box 4px in from the left and a 7px
  collapse box 4px in from the right, each a well of the tint with its
  glyph in the colour's ink (close `M6 0h1v6H6zM1 1h4v1H1zM1 2h1v3H1zM0
  6h7v1H0z`, collapse `M6 0h1v6H6zM4 1h1v1H4zM3 2h1v1H3zM2 3h1v1H2zM1
  4h1v1H1zM0 6h7v1H0z`). The text follows with no line between, 4px in
  from the frame and right under the bar, and the note has no scroll
  bar. An 8px size box sits on the bottom-right corner over the frame
  (`M4 0h4v1H4zM4 1h1v3H4zM7 1h1v6H7zM0 4h5v1H0zM0 5h1v2H0zM0 7h8v1H0z`).
  Inactive, a note is the sheet alone: no dither, no boxes, no size box,
  and only the right and bottom lines of its frame. Tint / edge / ink:
  yellow `#ffff99 / #ffcc00 / #ff9900` (the desk's Notes keeps its
  lighter `#ffffcc`), blue `#99ffff / #00ccff / #0099ff` (`#ccffff`
  here), green `#ccffcc / #66ff66 / #00ee00`, pink `#ffcccc / #ff9999 /
  #ff66ff`, purple `#ccccff / #9999ff / #9999ff`, gray `#eeeeee /
  #bbbbbb / #777777`; white is Note Pad's, not Stickies', and takes
  `#999999 / #777777`.
- Notices (`#notices`, notices.go): a toast that stays until it is
  closed, drawn as the note Kaleidoscope 2.3.1 puts above the Control
  Strip after its install, sampled from the Mac OS 9 guest's lossless
  screendump (`output/mac-os9/kaleidoscope/shots/v3.png`, 2026-09-30) and
  matched pixel for pixel at a ratio of 1. Outside in: a 1px `#000`
  frame; a 1px shadow of `#000` 2px in from the frame's top and left, on
  its right and bottom; a bevel of `#fff` top and left, `#999` bottom and
  right, `#ccc` in the two mixed corners; then, side by side, a 10px strip
  of `#ccc` and the well. The strip holds the 10px close box at its top
  and the 10px collapse box at its bottom (glyphs `NT_CLOSE` and
  `NT_SHADE`: a `#888` / `#fff` bevel, a `#222` ring, a `#999`→`#fff`
  diagonal inside; the collapse box crosses it with two `#222` lines),
  and between them, 2px clear of each, a grip of embossed dots: a 3px
  tile of `#ccc` with `#fff` at (1, 0) and `#777` at (2, 1). The well is
  sunk: `#999` top and left, `#fff` bottom and right, `#ccc` corners,
  then a 1px `#000` line around `#ffff99` (Stickies yellow). The words are
  11px on a 13px line (the guest's 9-point Geneva), 4px from the top and
  5px from the sides, the first line bold. A notice with an `at` starts
  its second line with that time, as Recent Moves writes it, then ` · `.
  A notice is 418px wide at most, 16px from the left, its frame 2px above
  the Control Strip (26px from the bottom), and notices stack 2px apart
  upwards; on a phone they
  span the screen inside the 16px gutters. A pressed box keeps its ring
  and bevel; the 6px well inside is a ramp from `#444` at the top left to
  `#bbb` at the bottom right (`#111` a step along either axis: counted
  from the box's top-left pixel, the one at x, y is `0x11·(x+y−1)`, never
  under `#444`), with `#999` down its right column and along its bottom
  row, and the collapse box keeps its two `#222` lines (`NT_CLOSE_DOWN`,
  `NT_SHADE_DOWN`, sampled 2026-10-29 from a Notification Manager note
  that `output/mac-os9/notetest` posts in the guest). The collapse box folds
  a notice in that browser alone, until the notice is said again, as the
  guest folds the note: at once, no animation, to its strip at its full
  height, 14px wide, the black frame, the bevel (`#fff` top and left,
  `#999` right and bottom, `#ccc` corners) and the shadow drawn around
  the strip alone; nothing of the well stays. It stays where its left
  edge was, on a phone too. Pressed again, it opens to what it was. No
  timer: the close box is the only way out.
- Every title bar has a menu, dialogs' too: a right-click, or a press held
  550ms on a touch screen (`winMenu`). Its one item, **Save a Screenshot**
  (`shotWindow`), draws the window a second time from a copy of its markup
  and the document's style sheets inside an SVG `foreignObject`, at a whole
  number of pixels to the point, and writes that density into the PNG as
  Apple does (`pHYs`, 72 to the inch a pixel: `shotDensity`), which is what
  makes Preview show a 2x picture at the window's size. So a window comes
  out right when what it
  shows is said in markup and style sheets. Carried over by the code:
  typed text, ticks, scroll positions, the focus ring, a canvas, a movie's
  frame, a same-origin frame. Not carried: `:hover`, a selection, a
  sandboxed frame, a WebGL canvas that does not draw every frame, and a
  control left to the browser's own theme (`appearance: auto`), which a
  picture draws its own way. Safari puts every `box-shadow` in the wrong
  place when such a picture goes straight onto a canvas (the bevels vanish
  at 2x), so there it goes through an `ImageBitmap` first
  (`shotShadowsBent` asks once which browser this is). A new window kind is
  checked against the browser's screenshot with
  `~/tools/playwright/exe-screenshot-compare.js`.
- A modal dialog that asks for something (the desktop's API Token, raised
  by itself when the API answers 401): a title, no close box, 380px at
  most. A bold line says why it is there, the guide follows in 16px
  lines, a command to run stands apart in the mono face and can be
  selected. Under its 20px field one status line is always present: what
  the field is for, then what became of the answer (`#7a1010` when it was
  refused), each short enough for one line at 320px in a phone's wide
  face, so the dialog never changes height. Cancel and OK are 58px, 12px
  apart, at the lower right; OK asks the daemon first and the dialog
  stays up on a no.
- Menu bar: 20px `#ddd`, inset white top and left, `#999` bottom and right,
  1px black bottom line; bold titles with 10px side padding; an open title
  inverts to `#333399`. Menus: `#eee`, 1px black, hard shadow `2px 2px 0
  rgba(38,38,38,.85)`, items `3px 22px 3px 18px`, hover inverted, disabled
  `#888`, separators a 1px `#999` line over a 1px white one. Contextual menus
  are `#ddd`. A line that is there to be read rather than picked (the price
  module's Recent Moves) is `dis` plus `info`: inert, never highlighted, but
  in the normal text colour; heads, footnotes and empty states stay `#888`.
- Desktop icons: 32x32 pixel art at exactly 32 CSS px, 11px white labels
  with a 1px black text shadow; selected is a `#333399` label and a darkened
  icon. Window lists show the 32px art scaled to 16.
- Control Strip (`#cstrip`, bottom-left, 24px, rebuilt pixel for pixel from
  OS 9): black outline, 13px sunk scroll wells, module tiles behind 1px
  separators (face `#c0c0c0`, white top/left L, `#a0a0a0` inner and
  `#808080` outer bottom/right L, a 16px icon at x2 y3, the solid 4x8 menu
  triangle 3px from the right edge), the 18px tab. A standard tile is 30px;
  a wide module (`.cs-mod.wide`, the Cloudflare heartbeat with its bytes
  a second, the price ticker, the agent usage meter and the activity
  module, as OS 9's battery gauge was wider) keeps the frame and bevel
  around a longer face and shows its 11px figure right-aligned in a slot
  of fixed width. Size that slot to the widest figure it can show and no
  wider — a gap ahead of the figure reads as a tile that is too wide. The
  font stack ends in whatever the system has, so measure the widest
  string in the running font before the first paint (`auFit`: string +
  2px, plus 34px of frame, icon and triangle) rather than fixing a pixel
  width tuned on one machine. A module that charts (the activity
  module) draws in a white well behind a sunken frame's two Ls — `#808080`
  top and left, white bottom and right, each a border — on a `<canvas>`
  sized in device pixels, one sample a CSS-pixel column with its edges
  rounded to whole device pixels, so the columns stay crisp at 150%. A
  module's menu is a
  contextual menu whose left edge sits on the tile's separator and whose
  bottom line runs two rows into the strip; its current choice wears OS
  9's dot (`mark` on the item), not a check mark: the real module menu
  (9pt Geneva, text 17px in) puts a 5px bullet 3px in from the border and
  10px short of the text, two rows below the cap top and one above the
  baseline; scaled to the 12px menu that is a 6px dot with its top 9px
  down the 24px row, centred sideways in its column (7px to the border
  and 7px to the text's ink; 6px each side of the coin in a panel with
  icons) rather than hugging the border as OS 9's does — Livid read the
  OS 9 spacing as unbalanced. A crispEdges sprite at integer scales, drawn
  `geometricPrecision` between 1x and 2x so 150% shows a round dot and
  not 7-then-8 device rows with a fringe.
  A module whose icon shows state (the Cloudflare lamp, the Tailscale
  panel's lit lamps) keeps reserved colours in its art that the code
  repaints per state — the icon stays one editable drawing. A pair of
  marked lines (Tailscale Active / Inactive, as OS 9's AppleTalk Switch
  module had) is how a module offers an on/off switch, not one line that
  changes its words. A module tied to something the machine may lack
  (Tailscale) hides its tile when the daemon says so and remembers that
  per browser, so the strip has its final width from the first paint.
- Show Desktop (the menubar button left of Show All Windows, inverted the
  same way while it is up): every open window slides off the desk to its
  nearest edge, 8px of it left in view, by the same `transform` and 200ms
  flight as Show All Windows below; the desk, its icons and the Control
  Strip stay in use. A parked window is one thing to the pointer
  (`pointer-events: none` on its children), and a press on its sliver
  brings them all back with that one in front, as do the button, Escape,
  and anything that opens, closes or re-lays a window.
- Show All Windows (the menubar button left of the magnifier, inverted
  like an open menu title while it is up): every open window flies into a
  grid on a field inset 24px from the desktop, 24px between tiles, 40px
  kept clear above the Control Strip. The column count is the one whose
  worst-fitted window comes out largest (a window never grows past scale
  1; ties go to the larger mean); tiles keep their spatial order, top row
  first, and a short last row sits centred. Windows move by `transform`
  alone, origin at their corner, so the saved geometry is untouched; the
  desktop icons step aside (`#rail` hidden) and a shield over the desktop
  takes the pointer. The tile under the pointer wears the wash
  (`.sa-hover`): `--hl` at 30 percent with a 1px `--hl` border and the
  window's name centred in bold 12px white with the icon labels' 1px
  black shadow; its colours fade in and out over 150ms (the name with
  them), off under `prefers-reduced-motion`. A pick, the desk, the
  button or Escape puts everything back.

## Seams, stability, phones

- Every seam where two pieces of chrome meet shows exactly one 1px dark
  line. When both sides bring a border, drop one. The stack is black line,
  then white highlight, then face.
- Nothing loaded later may move what is already on screen: paint the final
  structure as placeholders and fill it in place.
- A phone runs one fullscreen window under the 20px bar, keeps the safe
  areas and the home indicator clear, and shrinks a button row to glyphs
  when words will not fit (the Hub's Find, Refresh, Profile). A tapped
  desktop icon launches its window the way a home screen does: the tile
  scales to 1.35 and fades to nothing over 120ms ease-in, then the window
  covers it and the tile resets unseen (`launchIcon`). That, and the 200ms
  flights of Show Desktop and Show All Windows, is all the motion on the
  desktop but for Software Update's barber pole (above, Controls); all of
  them honour `prefers-reduced-motion`. In an app the one motion so far is Notes'
  zoom between its corkboard and a note (240ms ease-in-out: the sheet grows
  from its card's rectangle and fades in, and shrinks back into it), which
  honours it too and leaves nothing transformed. Activity Monitor turns a
  card's fan with the card's fan speed, moves its die's lit cells about and
  blinks a network port's activity lamp with its traffic, ten frames a
  second, still under `prefers-reduced-motion` and while hidden. Welcome has two: its
  pages slide (a feature's card comes in from the right as the first page
  leaves by the left, 220ms `cubic-bezier(.3, .7, .2, 1)`, and back the
  other way; Web Animations with no fill, so nothing stays transformed,
  and with less motion the other page is simply there), and its header
  moves on its own (above, Pixels at every scale). The header stays where
  it is while the pages slide: a page is the whole window with its first
  120px clear, and its 64px icon rides across the header's bottom line
  with it.
- A window that greets (Welcome, after the Planet app's welcome screen): a
  dark picture across the top, the icon at twice its size across the
  picture's bottom line, one heading and a line under it, the features two
  to a row — a 32px icon, a bold name, a blurb in 11px `#444` — and a
  button row under a separator: a button at the left, a check box in the
  middle (Show this window when the desktop opens), OK at the right,
  wearing the ring. A card's Back wears a chevron, the Hub's
  glyph-and-word layout (the glyph 9px in, 5px to the word): 5 by 7 with
  2px strokes, the weight of the bold word, on the caps' middle, in
  `currentColor`, stepped at whole scales with a smooth copy between 1x
  and 2x. A feature is pressed the way a desktop icon is picked
  (`--hl`, white words, the art darkened) and has no other state. What a
  card says of this machine keeps two lines from the first paint; the
  green check beside a ready feature's name keeps its 10px.
- A wizard (the Hub app's Join a Hub, `#join`): a task of several steps
  that a new user is walked through takes the app's whole face over its
  status bar, never a panel on the veil. A head: the app's 32px icon, the
  task's name in bold, one line under it in `#555`. Down the left, 132px
  behind a separator, the steps by name on 20px rows, read and never
  pressed: a done one wears the pass mark's green check, the one in hand
  OS 9's 6px dot and bold type (stepped pixels at whole scales, a circle
  between 1x and 2x), the ones to come are `#777`. Beside the list the
  step's page: a bold line that says what the step asks or shows, 16px
  lines of copy, the app's own rows and fields, 420px wide at most. Under
  a separator the button row, 12px all round: Cancel at the left, Go Back
  and Continue at the right, as the Installer had them, Continue wearing
  the ring and named for what it does on the last step (Join). All three
  are there from the first paint: Go Back is grey on the first step,
  both grey while the wizard waits for an answer. Return presses the
  ringed button, Escape is Cancel. A page asks or shows one thing, and
  nothing is kept before the last step's button. A line under a page's
  fields (`.j-note`) keeps two lines and says what the wizard is doing
  and what came of it, `#7a1010` when that was a refusal; a button of the
  page's own (Check Again) has a row with what it did in words beside it,
  two lines kept; a box whose words change when the button is pressed
  keeps the height it had, so the button stays under the pointer. Under
  460px the list gives its room to the page and the head's line counts
  instead (Step 2 of 4: The Hub). A phone's keyboard is not raised by a
  page's first field. What is behind the wizard keeps its place, hidden
  (`visibility`, since a `display: none` scroller loses its place), for
  whoever cancels; with nothing behind it, Cancel puts the window away.
  `~/tools/playwright/exe-hub-join-test.js` walks it against a mocked hub.
- A wizard in a window of its own (Extras, `sysapps/extras`, from
  Welcome's Apps card): the same head, list, page and button row with no
  status bar under them, in a fixed-size window with no grow box, sized
  so that its tallest page fits without a scroll bar (580 by 500). The
  tallest is the page of a thing that is not on the machine: three lines
  of text, two before the agent's line, three of it, and under the field
  two for what Find says, which are room the window leaves and not
  height the page asks for. Count the lines in Safari on a Mac, where
  Geneva and SF Mono run wider than a Linux test host's faces: a line
  more of each is a scroll bar there that no Linux picture shows. Its
  steps are a page for each of four things that can be on or off, and a
  last one, Review. A page says what the thing is, then under a
  separator how it stands on this machine — a bold line and two lines
  kept for the answer, under the green check when it is on and nothing
  is against it, `#7a1010` when something is — and has one check box,
  which is the choice. A line under the box, two lines kept, says what
  the last step will do while the box differs from the machine. A thing
  that cannot be chosen has its box dead and its label `#777`, and in
  the line's place how to get it: the words for a coding agent in a
  sunken white box (mono, selectable), Copy Prompt in a row with what it
  did beside it, and a 20px field with Find on one row for the folder of
  a copy exe did not find. Review lists each thing on a line, its name
  bold in an 84px column and what becomes of it beside it, `#777` where
  nothing changes. Its button is Apply while there is a change to make
  and Done when there is none; after Apply each line says what came of
  it, under the green check or in `#7a1010` with the daemon's own words,
  and the button says Apply again while something is left. Put away by
  its close box, the wizard starts over the next time. Its icon is a
  jigsaw piece, as Mac OS drew its extensions.
  `~/tools/playwright/exe-extras-test.js` walks it.
- A wizard with nothing to apply (Agent Setup, `sysapps/agents`, opened by
  **Set Up…** on Welcome's Claude Code and Codex card, named short so the
  card's five buttons fit one row): the same window (580 by 500, no grow
  box), a page for each of the two CLIs and Review, whose button is Done.
  A page says what the CLI is, then under the separator how it
  stands here — Installed with its version and path under the green
  check, in `#7a1010` when it is there but would not say its version —
  and then one of two things. For one that is installed, a bold line
  and four bullets on what exe adds, and its Open button in a row with
  a line of words beside it. For one that is not, the way onto this kind
  of machine: a line of lead, the command in the sunken mono box, the
  other way in 11px `#555` under it, Copy Command and Install in
  Terminal… in a row with what they did beside them, a line on the
  sign-in after, and Check Again on a row of its own with its answer on
  the line under (one line; two are counted as room, as Extras counts
  Find's). Review is a row for each CLI and one for Sessions (tmux),
  under the check where it is so and `#777` where not. The buttons that
  open things go through the desk bridge, which lets a system app open
  a terminal on a command (`terminal`) and have the desk look at the
  machine again (`refresh`), so a CLI installed while the desktop is up
  gets its icon. Its icon is the agents' compact Mac, its screen showing
  an arrow coming down onto a line.
  `~/tools/playwright/exe-agents-test.js` walks it, the desk half with the
  desk's actions stubbed, since a real Open would start the CLI and a
  real Install would run an installer on the host.
- A stack of screens on a phone (Projects, `/www/exe-projects`): an app
  of columns shows them one at a time, each filling the window over the
  status bar, which stays. The screens lie over one another in one box
  (`overflow: clip`, so no `scrollIntoView` can shift it) and the ones
  that do not show are `visibility: hidden`, so each keeps its scroll and
  its selection: coming back, a screen is where it was left. Each screen
  has a bar of its own at the top, so a screen is whole wherever it
  stands while two of them move. The bar is the held row turned over:
  44px of `#ddd` over a 1px black line, 12px all round a 20px row. At
  the left Back, under Welcome's chevron (the glyph 9px in, 5px to the
  word), named for the screen it leads to and never wider than a third
  of the bar (an ellipsis); in the middle the screen's name in bold,
  centred on the window while the sides leave it the room (a grid of
  `minmax(max-content, 1fr) minmax(0, auto) minmax(max-content, 1fr)`,
  8px between) and cut with an ellipsis before any button gives way; at
  the right the screen's one main action, a push button in words. A
  button that makes something wears an 8px plus alone (2px strokes, the
  chevron's weight, in a 30px button) under 360px. A row's own action
  (Projects' Open in Claude Code) is a 30px glyph button at the row's
  right, 12px in, centred on the row: the glyph in the button's ink with
  the ground showing through (the Hub's `.k` and `.w`, which goes dark
  with a press), dimmed as the row's menu item is, and only in the desk,
  where there is a window to ask. What else a screen
  can do has a row at its foot, where a thumb is: the held row itself (a
  1px black top line, 12px all round), a pop-up at the left at the
  button's 20px, buttons at the right, the status bar under it keeping
  its own line. A field that is written in from that screen (a comment)
  is such a row too: one line deep until it is written in, growing as
  the Hub's composer does.
- It moves like this. Going deeper pushes: the new screen comes in from
  the right as the old one leaves by the left, and Back pops the other
  way; 250ms, Welcome's `cubic-bezier(.3, .7, .2, 1)`, two Web Animations
  of `transform` with no fill, so nothing stays transformed, and a newer
  move ends a running one where it was going. The seam between two
  moving screens is one black line: a `box-shadow: -1px 0 0` outside
  each screen's left edge, off the window at rest, the deeper screen
  lying over the other. A tapped row is picked at once and the screen is
  pushed when what it will show has been read, so the screen that comes
  in is whole and nothing on it jumps. A change of screen under a sheet
  is not animated. A drag from the window's first 24px pops: told from a
  scroll after 8px (more sideways than up or down, and rightward; the
  scrollers carry `touch-action: pan-y pinch-zoom`), the screen is then
  under the finger with the one before it beside it. What it does when
  the finger lifts goes by how the finger was moving at that moment, over
  its last 100ms: going right faster than 0.3px a millisecond it pops (a
  flick, however long the finger rested first), going left it stays (a
  drag taken back, however far it went), and a finger that was still or
  slow leaves it to where the screen stands, popping past half the
  width, over what is left of the 250ms. When it stays, or when the
  browser takes the touch away or a second finger lands, it goes back
  over 160ms. With
  `prefers-reduced-motion` the other screen is simply there; the drag
  still follows the finger and lands at once. The window opens again on
  the screen it was left on (per browser), with no slide. This is the
  fourth motion in an app, after Notes' zoom and Welcome's two.
- A finger on such a stack: a button stays 20px and answers over more,
  an undrawn `::after` pad out to the bar's edges in a button row and
  8px elsewhere, never past half the 12px between two buttons; a row
  with a 32px icon is 44px, a menu's line 32px. No scroller draws a bar.
  What a right-click gives on the desk, a press held 550ms within 8px
  gives: the same `contextmenu` event is dispatched at the finger (to
  whatever is under it by then, since a list may be drawn again under a
  resting finger), so the menu is the desk's own; a browser's own event
  makes ours stand down, and the click that follows the lifted finger is
  swallowed wherever it lands, since the menu came up under it. Where a
  hold must give a menu, the text is not selectable (the menu copies it).
- A sheet on a phone fills the window and comes up from its foot (the
  same 250ms; back down the same way; neither with less motion): its
  name centred in a bar of its own, the form scrolling between two lines
  with its names over its fields, and at the foot the button row with
  Cancel and the default alone, 12px in and 12px apart. What else the
  row held on the desk (Delete…, Archive, Discard Draft) is the form's
  last group, under a separator. No field takes the keyboard by itself.
  The keyboard lifts the row with the window: as a window of the desk
  the frame is already the visual viewport's height; as the page itself
  the body takes `visualViewport.height` (`--vvh`) and the pan is
  undone; either way the field being written in is kept in view. Type
  stays 12px: an iPhone is kept from zooming by the desk's
  `maximum-scale=1`, said again by an app opened bare. Safe areas are
  the desk's; only a bare page pads itself (Dict's rule). A line that
  says how an upload goes puts the figure first ("40% of name"), and one
  that says what went wrong takes a line of its own over the buttons
  while it is there. `tests/phone-test.js` in exe-projects walks all of
  it in Chromium and WebKit. None of it has been held in a hand yet: the
  drag's feel, iOS's own long press and the real keyboard are still to
  be tried on an iPhone.
- A question asked in place (Projects' drafts): when the daemon refuses
  a save because the same draft was changed on another desk, the sheet
  keeps its words in its fields, saves nothing, and asks which to keep in
  the line over its buttons, in the text's colour and not the error's,
  with the two answers (Use the Other, Keep Mine) standing where the
  button they displace stood (Discard Draft in the sheet, Attach… in the
  comment row). Nothing is a modal alert, so no Return or Escape pressed
  out of habit can throw words away. On a row too narrow for the words
  the question takes a line of its own over the buttons.
- A picture window on a phone is put away by swiping it down: the window
  follows the finger from 6px of vertical travel (a sideways drag and a
  second finger stay the browser's), springs back over 160ms under 90px,
  and closes past it or on a flick of 40px inside 300ms. A drag the
  browser cancels springs back however far it went — a cancelled touch is
  not a dismissal — and the gesture stands down entirely while
  `visualViewport.scale` is above 1, since a pinch-zoomed page pans with
  one finger and the desktop allows the pinch. What the window covers
  shows through the gap while the finger is down, and since a phone
  window borrows the menu bar's bottom border for its own top line, a
  window off the bar wears that line itself — drawn as a shadow above the
  frame, so nothing inside shifts by the pixel a border would take.
- A tmux-backed terminal (the agent windows, and a Terminal on a host
  with tmux) has no scrollback of its own, so a finger drag there turns
  into synthetic wheel notches, one per
  cell travelled, that take the wheel's own road (tmux copy mode, or the
  CLI's mouse reports); a flick glides on with a per-ms decay of 0.995.
  The box carries `touch-action: none` so the page never pans instead.
- A terminal window that is not an agent's takes the title its program
  sets (OSC 0 or 2) after its own name, as an app's window takes its
  subtitle: "Terminal 2 — ✳ Fix the build", at most 80 characters, and an
  empty title is the name alone. On tmux the session hands its pane's
  title on (`set-titles`, `termTitleFormat`), the host's name, tmux's
  default, as none. tmux reads an APC string as a title, and Claude Code
  sends a Kitty graphics query in one just after its own: the window
  ignores it (`openHostTermWin`). `~/tools/playwright/exe-term-title-test.js`
  checks it on a scratch daemon.
- A run of a desk menu's rows can drag into an order of the reader's own
  (the ticker's tokens): each item carries its `key` and the same
  `reorder`, which is told the keys in their new order (`ctxDragBegin`).
  The pick-up is the lists' below, a mouse after 4px and a finger after
  resting 500ms within 8px, so a click and a tap still pick the row. The
  row picked up stays lit and no other lights under the pointer; a 2px
  line of ink at the gap says where it would go, and there is none at the
  two gaps beside the row itself, where a release moves nothing. The line
  is the `box-shadow` of the row next to the gap, not a box placed in the
  menu: a placed box was painted half a pixel off at 150%. The release
  moves the row where it stands and leaves the menu up, and the click
  that follows a drag picks nothing. `~/tools/playwright/exe-cstrip-order-test.js`
  checks it with a mouse and a finger, on a scratch daemon.
- A list whose rows drag to reorder (Todo, Weather) is the opposite case:
  a finger must still scroll it, so the rows keep the default
  `touch-action`. A mouse picks a row up after 4px; a touch only after
  resting 500ms within 8px (the phone's long press), and from then a
  non-passive `touchmove` on the list calls `preventDefault` so the
  browser does not take the pan. Moving sooner is a scroll (the browser
  sends `pointercancel`), a quick lift a tap.
- A terminal's type is one stack for every terminal (`TERM_FONT`,
  `newTerm`): MesloLGS NF where it is installed, then the Mac's faces and
  the browser's monospace, 12px. Its last name is the desk's own symbols
  face, "exe Terminal Symbols": the seven transport symbols ⏴⏵⏶⏷⏸⏹⏺
  (U+23F4–23FA) that Claude Code's mode row is drawn with ("⏵⏵ auto mode
  on", "⏸ plan mode on") and that few monospace faces hold. Without it a
  browser draws a box for each, or a colour emoji that ignores the row's
  colour. `docs/term-symbols.py` draws the face on Meslo's metrics and
  writes it into the page's `@font-face` rule as a data URI (480 bytes),
  so it needs no request and works offline. A symbol that shows as a box
  in a terminal gets its shape there. The face joins a terminal's stack
  only once the browser has it: xterm keeps the width it first measured
  for a character, and a changed `fontFamily` is what makes it measure
  again.
- A drop target's ring is a 2px `--hl` inset shadow: on the Finder's icon
  area, the desktop, and over a terminal's screen as an `::after` overlay
  (an inset shadow on the box itself hides under xterm's canvases). A
  terminal window's held row (`.held`, the paths of a drop that landed
  while the link was down) is a row of its own under the terminal, 12px
  padding, its text ellipsised, three 68px buttons 12px apart at the
  right, Insert dead until the socket is back; its top line is its seam
  with the terminal and the status bar keeps its own.
- A list beside a terminal (the agent windows' session column): a 160px
  sunken white list of 18px rows, the selected row `--hl` with white
  text, its one seam with the terminal the 1px line on its right — a 6px
  grip astride it drags the list's width, saved in the layout — and its
  buttons in a row of their own under the list: New, and in the Claude
  Code window Search beside it, 58px each and 12px apart, centred. A
  column under 153px cannot hold both words, so Search is the Hub's 13px
  magnifier alone in 31px (`.sess-col.tight`), and under 122px New gives
  up width too; a phone's strip always wears the glyph. The column keeps the
  terminal's height (`contain: size`) and the list scrolls inside it; a
  long list never grows the window. The list is `.vflush`: the column's
  right line is its bar's trailing line and the button row's top line is
  its last arrow's, so one line stands between the two arrows and one
  under them. When the current session changes the
  list scrolls its row into view, the least distance that does it, and
  otherwise stays where it was scrolled. On a phone the column turns
  into a strip of tabs above the terminal, sliding sideways to the
  current one the same way. The Claude Code window's title is the
  current session's whole title (the row's, less Claude Code's `✳`),
  which the column cuts short, and "Claude Code" while none is
  selected; the title bar's 70% and ellipsis cut a longer one, and
  the Window menu and Show All Windows say it as the bar does. A row's mark sits left of its
  title: the 7px black dot when the session wants someone (a hook's word,
  or the bell), or the Chat list's 6px pulsing green dot while it works
  — green means "live" everywhere. A Claude Code session whose
  turn ended while subagents it started in the background still work
  (`agentsubagents.go`) wears the 7px hollow dot of a stopped row in that
  green, breathing over 2.4s, half the working dot's pace, with their
  number at its right in 10px `#777` (`.sess-subs`); the Search dialog's
  7px slot takes the dot alone. The selected row, the session on screen,
  keeps those two marks, pulsing and breathing as ever, in its own white
  on `--hl` (`currentColor`, so a look or the night recolours them with
  its text), and never the black dot: the person is looking at it. Its
  green dot needs a hook's "working" or the title's spinner, never the
  pane's activity alone, which the person's typing makes (`sessWorks`).
  Codex's rows follow the last
  user message, newest first, using creation time until the first message
  so New puts a session at the top. Creation time breaks ties. Output and
  selection do not reorder them. In the Claude Code window
  the sessions go under the day each started (`.sess-day`): a row of
  the same 18px and line, the Finder's disclosure triangle (`FL_SHUT`,
  `FL_OPEN`, darkened while the row is pressed) 5px in and 3px down,
  the day ("Today", "Yesterday", "Tue, Oct 20", the year once it
  differs) and its count at the right in 10px `#777`. An open day's rows
  stand 20px in, under its date; a shut day wears its rows' black dot,
  green dot or hollow green dot and number before the count, the session
  on screen counted for work but never for the black dot. Every day is open by default; the browser
  keeps the days shut by hand (`exe_sessdays_claude`).
- A terminal window's body never scrolls. Any other window's body stops
  at the viewport less 130px and scrolls past it, but beside a terminal
  that is a second scroll bar. When the terminal and the rows round it
  (the prompt line, the Upload… row) stand taller than that, after a
  saved or dragged height near the foot of the screen or a shorter
  browser, the terminal gives up the difference and refits its rows. It
  takes its own height back when there is room again
  (`~/tools/playwright/exe-term-short-test.js`).

- A terminal window's key row on a phone (`.keyrow`, `keyRowButtons`):
  the keys a phone's keyboard has not, in a row of their own under the
  terminal and over the status bar — Esc, Tab, Shift-Tab and the four
  arrows, seven ghost buttons sharing the width, 8px apart and 12px from
  the edges, 20px tall in a 32px row whose top line is its one seam with
  the terminal. Shift is the Mac's hollow arrow, 7 by 8, before its
  word; the arrows are the scroll bars' 7px triangle on a stem, all in
  `currentColor`. A finger gets the row's whole height and half of each
  gap through a `::before`; the button keeps its 20px look. A press
  takes no focus (`pointerdown` cancelled), so the keyboard stays up,
  and raises none when it was down. Off a phone the row is `display:
  none`. `~/tools/playwright/exe-term-keyrow-test.js` checks it.

- An agent window's toolbar (`.uprow`), Upload… alone in it for now. On
  a desk it closes the session's side (`.agent-main`) under the
  terminal, in the shape of the column's button row beside it, so the
  two rows' top lines are one line across the window: 12px round the
  20px ghost buttons, 12px apart from the left, Upload… at least 58px.
  On a phone it is a row under the key row, in the key row's shape — the
  button takes the width 12px from the edges, 20px tall in a 32px row.
  Its top line is its one seam either way. Upload… asks for no type: an
  iPhone's sheet offers the photo library, the camera and its files
  either way, so Picture… and File… were one button twice. A press takes
  no focus, as a key's does. While the files go (`.going`) the buttons
  give way to the Workspace's upload line (`wsUpRow`: name, figure,
  Stop) in the same 20px, its progress line 2px over the row's foot,
  and come back when it is done; the row never changes height. Claude
  Code and Codex only: a plain Terminal has no prompt to type a path
  into.
  `~/tools/playwright/exe-term-uprow-test.js` checks it.

- A Workspace window's row on a phone (`.ws-tools`): what the desk's
  menus give the window, in the foot row of a stack's screen. The View
  pop-up (as Icons, as List) is at the left at the button's 20px, and
  New Folder… and Upload… are at the right, 12px apart. The row's top
  line is its one seam with the icons. New Folder… makes something, so
  it gives up its words for Projects' 8px plus in a 30px button when the
  row cannot hold them (`.tight`, measured by a ResizeObserver, since
  the words' width differs by language: English keeps them at 360px,
  Japanese at 390px). What an item can do stays on its held press: on a
  phone a tap opens an item, so no button would have a selection to act
  on. Off a phone the row is `display: none`.
- Uploads into a Workspace folder stack under the count line of its
  window and of each window above it (`.up-stack`, `wsUps`,
  `wsUpsDraw`): a row a file in the order they go, its name at the left,
  how far at the right (Waiting, 40%, Failed, Stopped) and a Stop
  `button.ghost` 12px on, and under it a 2px line in `--hl`, the drop
  ring's blue, as long as the share that has gone. A file whose bytes
  have all gone shows 99% till the daemon answers, its Stop greyed: the
  daemon has it. Stop is hidden, its place kept, once a file is done,
  failed or stopped, so the figures stay in line (`wsUpStop`: a waiting
  file is passed over, a going one's XHR aborted, and the daemon drops a
  body that comes short). On a phone its press reaches 4px above and
  below and 8px either side. A
  row is made once and only repainted, so two uploads at once never
  fight over one line, and every row stays till the last upload ends: the
  stack comes and goes once, with the folder's new icons. Past four rows
  it scrolls (vertical bar only), keeping the file that is going in view.
  The Upload window's line is one such row, bare, at the height it keeps
  when empty. A refusal is also a toast. The upload is an XHR (`wsPut`),
  since fetch cannot tell how much of a body has gone.

- A modal dialog of a window's own (the Claude Code window's Search,
  `.sess-veil`): a veil of the overlay's 15% black over the window's
  frame, so its title bar stays free, the desk's other windows go on
  working and the dialog travels with its window. On the veil, centred,
  the modal dialog's box: a title, no close box, 440px wide and never
  nearer than 16px to a phone's edges. Inside, the Search window's query
  bar with the 20px field; a white list of the column's 18px rows,
  fourteen of them from the first paint so the box keeps its height
  whatever is found, a short window taking rows off and never the
  buttons; and a button row with a count in 11px at its left and Cancel
  and Open at its right, 58px each, Open in the ring. The list is
  `.vflush`: the frame's border is its bar's trailing line and the button
  row's top line is its last arrow's. A row is the column's: the mark in
  a 7px slot, the title, and at the right in 10px `#777` the folder and
  the day; a rule parts the sessions here from the conversations that
  are not. A press outside the field takes no focus, so typing always
  narrows the list; a click selects, a double click or Return opens,
  Escape is Cancel, and Tab goes round the dialog only. The box is not a
  `.window`, so the window lists, Show All Windows and the saved layout
  never see it. `~/tools/playwright/exe-claude-search-test.js` walks it.

- The Claude Code window's prompt line (`.sess-last`): a 20px band in
  the column's grey over the terminal, holding the first line of the
  session's latest prompt and, at its right in the Search rows' 10px
  `#777`, the count; `#777` words while there is none. Its 1px bottom
  line is its one seam with the terminal, the column's right line its
  one seam with the column. A click opens Prompts, the Search box again
  but with a close box at its title bar's left (Livid asked for the tile,
  2026-10-14; the stripe on its right runs to the edge, as on a window
  with no zoom or shade box): a white list of 18px rows — the number in a slot as wide as the count,
  the first line, the time at the right — fourteen from the first paint,
  a 1px line that is the list's last arrow's, then the selected prompt
  whole in a sunken white box six lines tall (98px, selectable,
  scrolling), and the button row in three columns, the outer two equal:
  Archive… at the left, as wide as its word (Get Info's), the count
  centred on the dialog, and Copy and OK in the ring at the right. On a
  phone the count gives way a few pixels where the buttons need them.
  `~/tools/playwright/exe-claude-prompts-test.js` walks it, the
  phone's layout too.

## The Workspace as a list

- A Workspace window is icons or a list (`renderFinder`): **View** in the
  white-area menu, the check mark on the view in force, as the Finder's
  own contextual menu has it. The list was sampled from the Finder of the
  QEMU Mac OS 9 and agrees with the HIG's fig. 2-43.
- The header is a row of cells 19px high, between the status line's rule
  and a rule of its own. A cell is outlined left and right, so there are
  two black pixels between two cells and beside the frame. This is the
  one exception to "one seam, one line", and it is the Finder's. A cell's
  face is `#ddd` under a white top and left and an `#aaa` right and
  bottom. The column the list is sorted by wears `#666` under `#555` and
  `#777`, its label still black, and is `#ddd` down the list where the
  others are `#eee`. The header ends in a blank cell over the scroll bar,
  one black line between them.
- A row is 18px and a white line. Its icon is the 32px art at 16, 22px
  into the Name column; its name starts a pixel past the icon; a
  column's text is 6px in and its header's 8px. Size is set right. Dates
  read "Today, 3:03 AM", "Yesterday, 11:40 PM", "Sun, Jun 1, 2003, 12:02
  PM"; a folder's size is a dash and an empty file's "zero K".
- A folder's row has the Finder's disclosure triangle in the 15px before
  the icon (`FL_SHUT`, `FL_OPEN`: the sampled pixels, 11 tall pointing
  right, 10 wide pointing down, `#ccccff` `#9999ff` `#6666cc` in a black
  outline with an `#888` and `#bbb` shadow that is part of the drawing).
  Pressed, its lavender is `#333366` and its shadow `#444` and `#555`.
  The flip between the two has no frame in between. The triangle is 7px
  into the Name column at every depth: an open folder's items are listed
  under it with icon and name 24px further in a level, and a folder among
  them keeps its triangle in the same gutter. Each folder's items are
  sorted among themselves. The status line counts every row shown, as
  the Finder's does. The gutter's 16px, the row's height, takes the click;
  it does not select. Right and Left open and shut the selected folder
  (the Finder's Command-arrows, which a browser keeps for its history).
- An item is its icon and its name. The rest of its row is the window's
  ground: a click there lets the selection go and a right-click gives the
  window's menu, so a full list can still be asked for its view.
- Name takes the room the other columns leave, down to 180px (the
  Finder's is a fixed 214px, and a column cannot be dragged wider here).
  Those 180px leave a name two levels in some 85px; from the third level
  on the least grows by 24px a level (the Finder widens Name by every
  level, which here would scroll a window of the first size sideways as
  soon as one folder opened).
  The other three are as wide as the widest thing each can say in the
  desk's type, measured once (`flCols`), so no column moves with what a
  folder holds. A window too narrow scrolls sideways, header and all.
- The box that holds the icons keeps its size as a list: the header sits
  in it and the scrolling moves to `.fl-body`, so switching views never
  resizes the window, and the saved layout's height means the same thing
  in both.
- A click on a header sorts by it, in the Finder's first order: newest
  first, largest first with folders last, kinds from A. There is no
  sort-order button and no pressed state.
- A folder's view, its sort and the folders left open in it are its own,
  kept by path in the System app data's `views.json` and applied before
  the folder's first drawing (`viewsReady`), so a list never opens as
  icons and turns over. Only what differs from icons, by name, all shut,
  is written. A folder shut keeps the record of the open ones inside it;
  one that is gone is dropped at the next save. A redrawn list keeps its
  scroll position.
  `~/tools/playwright/exe-finder-views-test.js` holds all of this, on a
  scratch daemon.

## Icons

- The palette standard is in index.html above `MINI_CHAT_ICON`: grays `#000
  #444 #777 #888 #aaa #ccc #eee #fff`; the platinum beige ramp `#55524b
  #6e6a61 #8b867b #b7b2a7 #c8c3b8 #dad5ca #edeae2`; the folder blue-violet
  ramp `#222244` to `#ececfd`; one accent hue per meaning (VM screen-green
  `#7fd67f` is reserved). Outlines pure black, highlights pure white,
  shadows are black at 0.2 to 0.5 opacity, never gray pixels; chromatic
  colours as 6-digit hex.
- An icon is a 32x32 `crispEdges` SVG of rects and paths on a one-pixel
  grid, rendered at exactly 32 CSS px; the window lists show the same art
  halved to 16 (`sizeSvg`), and hand-drawn 16px minis are not wanted (tried
  and reverted; the few that remain serve search results and About). The
  icon carries no shadow of its own: the desktop adds the drop shadow with
  a filter and darkens the art when selected. An icon is an object you can
  name, drawn the way OS 9 drew its own (a machine, a document, a tool);
  a logo is not an icon, and a 16px glyph scaled to 2x2 blocks is the
  wrong grid.
- A file kind's icon is the document's page (`DOC_ICON`: the outline and
  the folded corner) with one thing drawn on it, in columns 9 to 22 under
  the fold: a landscape, a film strip, lines of text, a disc, a number
  sign. Two change the page itself: the zip's zipper runs its whole
  height, and the classic Mac archive's vise pinches its waist. `fileIcon`
  picks by extension, and each kind registers in `ICON_DEFS`.
- The Icon Editor (Windows → Icon Editor) is a hand-maintained registry,
  `ICON_DEFS` in index.html, not discovery. An entry has `key`, `label`,
  `size` and either `dom` (a selector, when the art lives in one place in
  the page) or `get` + `set` (when it lives in a `let` variable that every
  draw site rereads, or repaints through `applyIconOverrides`); `disp`
  re-stamps art displayed smaller than its grid (the Apple menu's 15px).
  Factory art is captured at load into `ICON_FACTORY`; a repaint is saved
  to the System app data as `icons.json` (`{icons: overrides, custom:
  user-made}`), which reaches every desktop on the node and every joined
  node like any app data, and the gallery offers Edit, Copy SVG (the
  run-length form the editor writes) and Revert to Factory. The editor
  rasterises an SVG one to one onto its grid, so it faithfully keeps
  whatever grid it is given.
- A node's icon (Configuration → General → Icon) comes from a set of its
  own, `ui/node-icons.json`: exe's computer, the default, then 64 retro
  computing objects, each 32 rows of palette keys and a Home Screen tile
  colour. The daemon draws the PWA's files from the picked one
  (`nodeicon.go`: the touch icon 4x on its 180px tile, the maskable icon
  9x, inside the safe circle), the picker draws the same rows as SVG. They
  are not in the Icon Editor: a repaint there could not reach the PNGs the
  daemon draws. The kit that made them (palette, rules, a checker and a
  preview sheet) is `~/tools/exe-node-icons`.
- Art that changes with state keeps a reserved colour the code repaints
  at draw time: the VM screen-green, the Cloudflare lamp's two greens; the
  phone clock draws its hands live over registered face art.
- User app bundles (exe-apps) stay outside the editor by design: their
  `icon.svg` is drawn as an image. A system app embedded in the exe binary
  (`internal/server/sysapps/*`) is system UI and its icon belongs in the
  editor. The app-list API supplies a trusted `system_icon` SVG only for
  embedded bundles. The desktop registers it as `app-<name>` with get/set,
  keeps its factory art, and uses the registry on the desktop and in Windows
  lists. Leave `<title>` out of these decorative SVGs: inline titles create
  browser tooltips that override the surrounding app label. Disk bundles
  cannot supply inline art through this field, including
  when they override a built-in app's name.

## Apps

- One `index.html`, vanilla JS, inline CSS, no frameworks or CDNs; the
  bundle folder is the app's identity; `app.json` sizes the window.
- An app that reads without the daemon says `"offline"` in its app.json
  (`ui/sw.js`, "what an app keeps", is the contract; Projects the worked
  example). While it shows a kept copy its status line says so and how old
  the copy is, "Offline: the copy of 5 min ago", and whatever would write
  is dimmed where it stands: nothing is hidden and nothing moves. It asks
  every few seconds whether the daemon is back, and is whole again by
  itself. The alert opens it in a new tab, beside itself; in an installed
  app, which has no tabs, in its own place (`?from=offline`), and then a
  phone's first screen has Back to exe in its bar.
- An app window follows its app's code: `/v1/apps` lists each app's
  `version` (a fingerprint of its files) and the daemon announces a change
  on the app-data stream as `{app: "@apps", path, version}`; the desk
  reloads a window left on an older version once nobody is using it (at
  once in a hidden tab, 3 quiet seconds for a closed window, 30 for one on
  screen, never over a typed draft or an open menu), on its latest args, and
  tells a closed one `hide` again. An app needs nothing new for it beyond
  the contract: flush on pagehide, and mark a field it saves as typed
  `data-autosave` (a field without it holds the reload while it has text).
- The desktop bridge: `{exe:"focus"}` on pointerdown, `grow-start / grow /
  grow-end`, `hide` and `show` (pause loops and timers), `data-changed`,
  `workspace-changed` (a Workspace file moved: `path`, `deleted`, `client`).
  An app opens another with `{exe:"open-app", app, path}`: the desk opens
  that app's window with `?path=` on a first open, or posts `{exe:"open",
  path}` into the window already there (Planet hands a post to the Writer).
  `{exe:"view-image", url, name}` opens a picture in a PictureViewer window
  of the desk's (a hub embed, a Projects attachment): `url` is the whole
  http(s) address, fetched by the desk itself, and `name` the title.
  `{exe:"title", title}` names the app's window for what it shows, after
  the app's own name — "Projects — EXE-12" while that issue is open — and
  an empty `title` is the app's name alone again; the Window menu and Show
  All Windows read the title bar, so they say it too.
  `{exe:"close"}` puts the app's own window away (Welcome's OK). A system
  app — one embedded in the binary, never a disk bundle — may also ask for
  something of the desktop's with `{exe:"desk", act, args}`: `act` is one
  of the desktop menu's action names that open a window (`newvm`,
  `winconfig`, `cfwizard`, `docs`, `app`…, the `BRIDGE_ACTS` set), `args`
  its strings, and an action the menu would show greyed does nothing.
  `winconfig` takes a pane's name and `docs` a chapter's heading there
  (Welcome's Read More…; the same Go test holds each card to a chapter
  that exists).
- An app that shows a screen of a size of its own (the VNC app, in
  `/www/exe-vnc`: another computer's screen) says `"display": true` in its
  app.json's `window`. Its window is fitted to that screen as an emulated
  Mac's is: the page posts `{exe:"display-size", width, height,
  chromeHeight, minWidth}` (the screen in its own pixels, and the height
  of the page's bar and status line), and the desk gives the window the
  size at which a screen pixel is a whole number of device pixels, the
  most that fit the desk, or the whole desk's room when not even one
  does. Such a window has no grow box and no edges to drag; its zoom box
  fits it again. `{exe:"display-fullscreen", active}` fills the desk with
  it, for a browser with no full screen of its own. The page says a size
  before it has a screen (the last one it showed), so the window does not
  change size when the screen comes.
- An app that is opened from a menu and not from the desktop says
  `"hidden": true` in app.json (Welcome, under Help): it is listed, so its
  window, its icon in the window lists and the Icon Editor all work, but
  it has no desktop icon and is left out of the menu's `@apps`.
- State goes through `/v1/apps/<Name>/data/<file>` under the sync contract
  in `/www/exe-apps/CLAUDE.md`: debounced serialized whole-document PUT
  with `X-Exe-Seq` and `X-Exe-Client`, keepalive flush on pagehide, a
  loaded guard, ids and updated stamps and tombstones on records.
- A shelf of pictures (Darkroom, after iMovie's clip Shelf): white paper
  under the toolbar's seam, cells of one size from the first paint (136 by
  124, a 120 by 90 box framed in ink), each picture fitted into its box on
  `--g400` and each video on `#262626`, as film is; the name under it in
  11px, one line. The chosen cell's box wears a 2px `--hl` ring 1px out and
  its name the desk's highlight. A thumbnail fills its box when it comes,
  three at a time as the cells scroll into view, so nothing moves. A
  video's length is a 10px white label in its box's lower right corner.
  Beside the shelf a source list (Darkroom's places): white, rows of 18px
  with a 16px icon, the name and the count in 10px `#777` at the right;
  the kinds first, then a `FOLDERS` heading (10px bold `#777`) and each
  folder indented 14px a level under its parent, one that holds only
  folders a grey heading that cannot be chosen. The chosen row is the
  `--hl` highlight. A folder with folders inside folds (Livid's mix of
  two mockups, hub 85a2c14a): its icon is an open folder while they show
  and wears a second tab while they are hidden, and the word Hide or Show
  (10px `--hl`, underlined, white on the chosen row) stands in a 30px slot
  at the row's right end that every row keeps, so the counts stay in one
  column. The word and the icon both fold; a folded folder's count adds a
  grey `+N`. The folded folders are the browser's.
  Tags (Livid's mix of two mockups, hub bfdeb36c): under each picture's
  name a row of up to three labels, 15px, 10px type, a 1px `#888` line
  round each (dotted for a model's, solid for a person's, black on the
  chosen cell), a 7px square of the tag's colour before its word. The
  colours are the Finder's seven labels, picked by a hash of the tag's
  name so a tag keeps its colour everywhere. On the chosen cell each label
  has a dark red `×` and a `+` label adds one, a field with the menu block
  of tags in use under it. In the list the tags are a cloud of the same
  labels at 18px with counts in 9px, under a `TAGS` heading that folds
  like a folder, and a line of 10px `#555` that says how tagging stands,
  its actions the Hide word's underlined `--hl`. A 5px divider stands between list and shelf: black
  lines either side (each pane's edge, no other), white and `#aaa` inside,
  a dotted grip; it drags from 120 to 320px and the width is the
  browser's. Over it the pointer is `col-resize`, and while it is dragged
  everywhere in the page, so it never flickers back to the arrow: an
  exception to the plain arrow that Livid asked for by name. On a phone the list is the first screen, rows 34px, and the
  toolbar's Back returns to it.
- Two videos compared (Darkroom's Compare): one QuickTime controller under
  both, the original leading and the other following it frame by frame.
  Side by side is two panes with a 1px line between; a wipe is one picture
  with a divider you drag, a white line between two black ones and a
  13 by 24 grip at its middle, the trial on its right. Each side's figures
  are a line of 11px type over it, in a strip with the toolbar's bevel.
- Check every change in headless Chromium at 1x, 1.5x and 2x, and look at
  the screenshot. Where a real OS 9 sample exists, diff against it.
