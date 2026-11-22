# The exe CDE icon set: style guide

The icons the exe desk shows under its CDE look (Special → CDE Look). They replace the Platinum
pixel-art icons there; Platinum keeps its own. The reference is the CDE mockup Livid loved
(`~/.exe/workspace/Artifacts/exe on CDE.html`, its `const ICON = {…}` in the script: term, vms,
hub, notes, style, help, trash, clock, cal) and CDE itself (Solaris / HP-UX CDE 1.x, dtfile and the
Front Panel icons: `.m.pm` 32×32 and `.t.pm` 16×16).

## What each icon is

Each icon is drawn at each of its sizes (the catalog's `sizes`), each drawing its own file in
`~/tools/exe-skins/icons/set/`:

- `<name>.48.svg`: 48×48, the large size, only for the Front Panel's launchers (catalog slice 1),
  as the mockup's Front Panel has them (its controls hold 48px icons on a 48 grid).
- `<name>.32.svg`: 32×32, the medium size (the desktop, minimized windows, the Workspace window,
  the Front Panel's Control Strip modules). The main drawing for every icon.
- `<name>.16.svg`: 16×16, the tiny size (subpanel rows, menus, window lists).

Each size is drawn for itself, never another size scaled: keep the silhouette, add detail at 48,
drop detail at 16.

Each file is one complete SVG element and nothing else:

```svg
<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32" shape-rendering="crispEdges">
  …
</svg>
```

## Pixels

- Pixel art: `rect`, `path` (with `h`/`v`/`H`/`V` steps or integer polygons) and `polygon`, every
  coordinate an integer. Diagonals step by whole pixels. `circle`/`ellipse` only when a pixel
  outline would be worse (a clock face), and then check it at 1×.
- No `text`, no gradients, no filters, no `opacity`, no `stroke` on shapes (draw lines as 1px
  rects), no `<style>`, no images, no links, no ids.
- Every pixel matters at 1×: look at the 1× render, not only the zoom.

## Colour: symbolic, so the icon follows the palette

CDE icons named their colours by job, and the desk's palette filled them in. Do the same with these
classes (the desk defines them; the render tool does too):

| class | colour | for |
|---|---|---|
| `ik` | #000000 black | the outline and ink |
| `iw` | #FFFFFF white | paper, highlights, a lit screen's white |
| `ig` | the ground of the set it stands on (`--bg`) | the body of a neutral object (metal, plastic) |
| `it` | that set's top shadow (`--ts`) | the lit top and left faces and edges |
| `ib` | that set's bottom shadow (`--bs`) | the shaded bottom and right faces, rules on paper |
| `is` | that set's select tone (`--sel`) | a darker face, a recess, a stripe |
| `lamp` | a state colour the desk sets (`--lamp`, green unless told) | a status lamp that changes with state: only for the icons whose subject says so (vm, cloudflare, tailscale) |

And fixed accents, with `fill="var(--…)"`, only for what has its own colour:
`--lamp` (#5FD35F, a lit lamp, a green screen prompt), `--yellow` (#F2C94C), `--red` (#C0392B),
`--blue` (#2F5FB3), and the palette's own colours `--c1` … `--c8` when the icon is about the
palette (Style Manager). A few plain colours that an object needs (a folder's manila, a coin's
gold, wood, sky) may be written as hex in `fill`, at most three per icon, muted (CDE was not
saturated): say which in your report.

- **Light comes from the top left.** Top and left faces and edges `it`, bottom and right `ib`, as a
  Motif bevel, 1px wide. The top-right and bottom-left corner pixels of a bevel take the dark
  edge's colour; a recess (a screen sunk in a bezel) reverses the two.
- **Front view**, as the mockup draws its icons and as the anchors do (below); a shallow top or
  side face only where an object needs depth to be recognised (a thick book, a box).
- **A 1px black outline (`ik`) round the silhouette.** It keeps the icon readable on all twelve
  palettes, dark (Charcoal) and light (Crimson's text areas).
- **An object, not a logo.** No brand marks (Apple, Anthropic, OpenAI, Cloudflare, Solana, StuffIt):
  draw the thing (a computer, a terminal, a cloud, a coin).
- **No letters.** Glyphs (a check, an arrow, a question mark made of pixels) are fine where the
  object needs one.
- Fill the box well: at 32 the object spans about 26–30px, centred, its base on row 28–30; at 48
  about 40–44px; at 16 about 14px.
- One family: the same outline weight, the same bevel logic, the same restraint as the mockup's
  nine. When in doubt, look at the mockup's `term`, `vms`, `trash` and `help`.

## The anchors: match them

Five icons set the family; every other icon matches them. They are in `set/`: `terminal`, `folder`,
`trash` (48, 32, 16), `document` and `app` (32, 16). Render yours beside them every time.

- **Base row:** the object stands on row 43 at 48, 29 at 32, 14 at 16.
- **Pages** (text, image, hash, every document-like icon) use the document's page: at 32 the page is
  x5–26, y2–29 with a 7px folded corner, leaving x6–25, y10–28 clear for the picture; at 16 the
  page is x3–12, y1–14 with a 4px corner, leaving x4–11, y6–13.
- **The full trash** uses the trash's can unchanged and lifts the lid at most 3, 2 and 1 rows (48,
  32, 16): the handle tops out at rows 3, 2 and 1.
- **Plain colours** so far: the folder's manila `#d6bd84`, lit `#efe0b4`, shaded `#a3884f`. Reuse
  them for anything paper-bag or wooden; do not invent a second manila.
- **Accents:** the terminal's prompt and any lit screen text are `var(--lamp)`; the app diamond's
  core is `var(--blue)`.

## How to check your work

```sh
export PATH=$HOME/.nvm/versions/node/v24.22.1/bin:$PATH NODE_PATH=$HOME/tools/playwright/node_modules
node ~/tools/exe-skins/icons/render.js --only terminal,folder,trash,document,app,name1,name2 --out /tmp/<your-folder>/sheet.png
```

It checks each file against the rules above (it names what breaks them) and draws a sheet: each icon
at each size at 1×, and enlarged, on four grounds (Crimson's Front Panel, Crimson's app windows,
a cream text area with set 5's colours, as a file stands in the Workspace window, and Charcoal's
app windows). Read the PNG and look: at 1× it must read at a glance; on the dark ground
it must still separate from the background. Fix and render again until it is right.
