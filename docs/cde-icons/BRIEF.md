# Brief for a CDE icon designer

You draw part of a new icon set for the "CDE look" of exe, a personal VM cloud whose web desktop can be
drawn as a Solaris/HP-UX CDE 1.x workstation (Motif frames, a Front Panel, CDE palettes). The owner
approved five anchor icons ("they look great"); your icons join that family.

## Keep CDE and Platinum apart

The desk has two looks. Platinum (Mac OS 9) keeps its own pixel icons; this set is for CDE only.
- Draw everything new. Never open, copy, trace or edit a Platinum icon's source. The pictures in
  `ref/` exist only to tell you which subject the owner knows; they are Platinum art, not a model.
- The CDE art you may build on: the five anchors in `set/` and the mockup's own drawings (below).
- Do not touch /www/exe, /www/exe-apps or any repository; no git; do not start or stop a server or
  daemon; do not post anywhere. Write only your own files in `set/`; keep scripts and scratch in
  `/tmp/<your folder>/`.

## Read first

- `~/tools/exe-skins/icons/STYLE.md`: binding. Its section "The anchors: match them" sets the base
  rows, the page template, the bevel, the accents.
- `~/tools/exe-skins/icons/catalog.json`: each icon's subject and sizes.
- The anchors: `~/tools/exe-skins/icons/set/{terminal,folder,trash}.{48,32,16}.svg` and
  `{document,app}.{32,16}.svg`. Open their SVG and look at them rendered.
- The mockup the owner loved: `~/.exe/workspace/Artifacts/exe on CDE.html`, its
  `const ICON = {…}` (term, vms, hub, notes, style, help, trash, clock, cal on a 48 grid). Those are
  this project's own CDE drawings: where your subject is one of them, carry it to your sizes.
- Your slice's reference sheet `~/tools/exe-skins/icons/ref/slice-N.png` (subjects only).
- Optional, to study and never trace (the repository is public): the CDE sources' icons,
  https://github.com/cdesktopenv/cde/tree/master/cde/programs/icons (XPM `.pm`: `.l` 48, `.m` 32,
  `.t` 16).

## What good is

- Each icon reads at a glance at 1x, at 16 as well as 32 (and 48 where the catalog has it), on all
  four grounds of the sheet, and stands off the dark Charcoal ground.
- It belongs with the anchors: the same 1px black outline, the 1px Motif bevel lit from the top
  left, front view, the base row, symbolic colour classes, restraint.
- No two icons in the set can be mistaken for each other at 16. Your brief names the neighbours to
  keep clear of.
- An object, never a logo; no letters (a pixel glyph such as an arrow, a tick or `#` is fine).
- At most three plain hex colours per icon, muted, and reuse the anchors' hexes where they fit.

## Check, and look

```sh
mkdir -p /tmp/<your folder>
export PATH=$HOME/.nvm/versions/node/v24.22.1/bin:$PATH NODE_PATH=$HOME/tools/playwright/node_modules
node ~/tools/exe-skins/icons/render.js --only terminal,folder,trash,document,app,<your names> --out /tmp/<your folder>/sheet.png
```

Fix every error it lists. Read the PNG every time and judge at 1x, not only enlarged. Iterate until
each icon is right; then look at your whole slice beside the anchors once more.

## Report (short)

For each icon: the plain hex colours used (if any) and one line on the design. Which drawing is
weakest and why. The path of your final sheet.
