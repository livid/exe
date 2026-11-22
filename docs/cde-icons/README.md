# The CDE icon set

The icons the desk shows under the CDE look (docs/skins.md, steps 12 and 13): 74 icons, drawn for
CDE at 32 and 16 pixels and the Front Panel's ten at 48 too, never from Platinum's art. The drawings
are `internal/server/ui/cde-icons/<name>.<size>.svg`; `TestCDEIcons` checks them.

- `STYLE.md` is the style guide every drawing follows (pixels, the colour classes, the anchors).
- `catalog.json` names each icon, what it shows and its sizes.
- `BRIEF.md` is the brief the designers worked from.

The kit that renders a sheet of them on CDE's grounds and checks them against the guide is
`~/tools/exe-skins/icons/` on spark (`render.js`, `grid.js`); new or redrawn icons are made there
and copied into `internal/server/ui/cde-icons/`.
