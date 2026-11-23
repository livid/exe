// The CDE desk (docs/skins.md, step 3). Under the CDE look, on a desk that
// is not a phone, the desk works as CDE's did:
//
// - the Front Panel along the bottom takes the menu bar's place: every
//   item of its menus is in a subpanel (made from the menus themselves, so
//   none is lost), and it has CDE's clock, date and workspace switch;
// - the left box of a title bar opens the window menu (Restore, Minimize,
//   Maximize, Lower, the workspaces, Close); a double click closes;
// - minimize puts the window away as an icon on the backdrop, and a
//   double click on the icon brings it back;
// - four workspaces, One to Four, each with its own backdrop; a window
//   lives in one, or in all of them;
// - the Control Strip's modules are Front Panel controls (Livid's pick A,
//   hub 4147517c): Activity, Cloudflare, Tailscale, Solana and agent usage
//   show the strip's own figures, and a control or its arrow opens the
//   module's own menu above it. The strip keeps doing the work, out of
//   sight; Appearance is not here, the palette being the look.
//
// None of it touches Platinum. At load the script only listens for the
// look being chosen (exe-skin on the root, and the storage event of
// another tab) and names exeCdeDesk(); it builds nothing, replaces nothing
// and listens to nothing else until the reader chooses CDE (the root's
// data-skin), and on the way back it takes away all it added. The Front Panel
// is built before the menu bar is hidden, so a fault leaves the menu bar
// (and Special → Platinum Look) where it was. Where a window is, minimized
// or in another workspace, is this browser's own (localStorage
// exe-cde-desk), like the look; the layout the desk shares with other
// browsers does not change. A window is put out of sight with visibility,
// never `hidden` (that would close it on every other desk) nor display
// (a Terminal or an emulated Mac would lose its size).
"use strict";
(() => {
  const R = document.documentElement;
  const KEY = "exe-cde-desk";
  // Every window of the desk is a CDE window, with the frame and the window
  // menu: the emulated machines (their viewers measure the screen they show,
  // whatever the frame), a display, a Sticky. A dialog on its overlay is not
  // one of the desk's windows; it has a dialog's window menu (dialogMenu).
  const NOT_FRAMED = ".modal";
  const WS = () => [L("One"), L("Two"), L("Three"), L("Four")];
  // the four backdrops, 8 by 8, in colour sets 8, 5, 6 and 7 (the mockup's)
  const TILES = [
    ["X...X...", ".X.X....", "..X.....", ".X.X....", "X...X...", ".....X.X", "......X.", ".....X.X"],
    [".X......", "XXX.....", ".X......", "........", ".....X..", "....XXX.", ".....X..", "........"],
    ["X.......", ".X......", "..X.....", "...X....", "....X...", ".....X..", "......X.", ".......X"],
    ["XXXXXXXX", "X.......", "X.......", "X.......", "XXXXXXXX", "....X...", "....X...", "....X..."],
  ];
  const TILE_SET = [8, 5, 6, 7];

  let on = false;
  // the first seconds of a desk: the saved layout and the Terminals come
  // back through openWin, and that is not the reader opening them
  let settling = true;
  winRestored.then(() => setTimeout(() => { settling = false; }, 4000));
  let st = { ws: 1, at: {}, iconic: [] };
  let fp = null, iconBox = null, menu = null, sub = null, obs = null, clockT = 0, orig = null, styleBox = null;
  // the Control Strip's modules on the Front Panel: tile id → its control
  const STRIP = [["cs-mon", () => L("Activity")], ["cs-cf", () => "Cloudflare"], ["cs-ts", () => "Tailscale"],
    ["cs-sol", () => "Solana"], ["cs-ai", () => L("Agent usage")]];
  let stripCols = new Map(), stripObs = null, ctxObs = null, menuFrom = null, menuClosedAt = 0, mirrorRaf = 0, stripT = 0;
  let fpObs = null;

  const want = () => R.dataset.skin === "cde" && !IS_MOBILE;
  const load = () => {
    try {
      const s = JSON.parse(localStorage.getItem(KEY) || "{}");
      st = { ws: [1, 2, 3, 4].includes(s.ws) ? s.ws : 1, at: s.at && typeof s.at === "object" ? s.at : {}, iconic: Array.isArray(s.iconic) ? s.iconic : [] };
    } catch (e) { st = { ws: 1, at: {}, iconic: [] }; }
    saved = JSON.stringify(st);
  };
  let saved = "";
  const save = () => {
    const j = JSON.stringify(st);
    if (j === saved) return;
    saved = j;
    try { localStorage.setItem(KEY, j); } catch (e) {}
  };
  const deskWins = () => [...document.querySelectorAll("#desktop .window")].filter(w => w.id);
  const framed = w => w.matches("#desktop .window") && !w.matches(NOT_FRAMED);
  // a window without the CDE frame has no window menu to move it: it lives
  // in every workspace
  const wsOf = w => (!framed(w) ? 0 : st.at[w.id] === undefined ? st.ws : st.at[w.id]);
  // the Icon Editor paints Platinum's pixel icons: not on the CDE desk
  // (Livid); one another desk opens is kept out of sight here, not closed
  const isIconEditor = w => w.id === "win-icons" || w.id.startsWith("win-ic-");
  const isAway = w => { if (isIconEditor(w)) return true; const n = wsOf(w); return n !== 0 && n !== st.ws; };
  const isIconic = w => st.iconic.includes(w.id);
  const outOfSight = w => isAway(w) || isIconic(w);
  const css = n => getComputedStyle(R).getPropertyValue(n).trim();
  // an app's window kept out of sight here, an icon or on another
  // workspace, is unseen as a rolled-up one is: its app is told (appSight)
  const platinumUnseen = window.winUnseen;
  window.winUnseen = w => platinumUnseen(w) || w.classList.contains("cde-iconic") || w.classList.contains("cde-away");

  // ---- keeping the windows, their icons and the front in step ----
  // the frame's eight notches, on a window that can be resized (dtwm gives
  // a window it cannot resize no corner pieces); cde.css places them
  const NOTCHES = ["n-tl", "n-tr", "n-bl", "n-br", "n-lt", "n-lb", "n-rt", "n-rb"];
  function notch(w) {
    const want = framed(w) && winResizable(w), has = w.querySelector(":scope > .cde-notch");
    if (want && !has) w.append(...NOTCHES.map(k => el("i", { class: "cde-notch " + k, "aria-hidden": "true" })));
    else if (!want && has) w.querySelectorAll(":scope > .cde-notch").forEach(n => n.remove());
  }
  function reconcile() {
    if (!on) return;
    for (const w of deskWins()) {
      notch(w);
      // a Sticky's bar has no title of its own: cde.css shows its note's
      if (w.classList.contains("sticky-window")) w.querySelector(":scope > .titlebar").dataset.cdeTitle = winLabel(w);
      if (!w.hidden && st.at[w.id] === undefined && framed(w)) st.at[w.id] = st.ws;
      const away = !w.hidden && isAway(w), iconic = !w.hidden && isIconic(w);
      w.classList.toggle("cde-away", away);
      w.classList.toggle("cde-iconic", iconic);
      let ic = iconBox.querySelector(`[data-win="${CSS.escape(w.id)}"]`);
      if (iconic && !ic) ic = iconBox.appendChild(makeIcon(w));
      if (!iconic && ic) { ic.remove(); ic = null; }
      if (ic) { ic.hidden = away; ic.querySelector(".lb").textContent = winLabel(w); }
    }
    for (const ic of [...iconBox.children]) if (!document.getElementById(ic.dataset.win)) ic.remove();
    const a = document.activeElement;
    if (a && a !== document.body) { const w = a.closest && a.closest("#desktop .window"); if (w && outOfSight(w)) a.blur(); }
    const front = document.querySelector("#desktop .window.front");
    if (front && (front.hidden || outOfSight(front))) focusTop();
    save();
  }
  // the front goes to the highest window the reader can see
  function focusTop() {
    const seen = deskWins().filter(w => !w.hidden && !outOfSight(w))
      .sort((a, b) => (+b.style.zIndex || 0) - (+a.style.zIndex || 0));
    if (seen[0]) orig.focusWin(seen[0]);
    else document.querySelectorAll("#desktop .window.front").forEach(w => w.classList.remove("front"));
  }
  // a box clicked as the desk would take it (collapse, zoom), past the
  // CDE handler that takes the clicks in the capture phase
  let passing = false;
  function nativeClick(box) { passing = true; try { box.click(); } finally { passing = false; } }
  const boxOf = (w, k) => w.querySelector(`:scope > .titlebar > .tbox.${k}`);
  // back to its size: out of a zoom, and open from a collapse (a window
  // collapsed under Platinum, whose box minimizes here)
  function unfold(w) {
    if (w._zoom && boxOf(w, "zoom")) nativeClick(boxOf(w, "zoom"));
    if (w.classList.contains("shaded") && boxOf(w, "shade")) nativeClick(boxOf(w, "shade"));
  }
  function minimize(w) {
    if (!st.iconic.includes(w.id)) st.iconic.push(w.id);
    reconcile();
  }
  function restore(w) {
    st.iconic = st.iconic.filter(id => id !== w.id);
    if (isAway(w)) st.at[w.id] = st.ws;
    reconcile();
    if (w.classList.contains("shaded") && boxOf(w, "shade")) nativeClick(boxOf(w, "shade"));
    orig.focusWin(w);
  }
  // Close Window: the front window the reader can see, never one put away
  function closeFront() {
    const f = document.querySelector("#desktop .window.front");
    if (f && !f.hidden && !outOfSight(f)) closeWin(f);
  }
  // Show Desktop and Show All Windows, from the desk menu or a key: Show
  // Desktop minimizes this workspace's windows and, again, brings them
  // back; Show All Windows is the Windows subpanel, every open window
  let shown = null;
  function showDesk() {
    const seen = deskWins().filter(w => !w.hidden && !outOfSight(w));
    if (seen.length) { shown = seen.map(w => w.id); seen.forEach(w => { if (!st.iconic.includes(w.id)) st.iconic.push(w.id); }); reconcile(); }
    else if (shown) { st.iconic = st.iconic.filter(id => !shown.includes(id)); shown = null; reconcile(); focusTop(); }
  }
  function showAll() { const ar = fp && fp.querySelector('.ar[aria-label="' + L("Windows") + '"]'); if (ar) ar.click(); }
  // a title bar the reader drags under the Front Panel comes back above it
  // (that is the reader's move, shared as any drag is; a window that only
  // stands there is left alone)
  function keepAbove(w) {
    if (!w || w.hidden || outOfSight(w) || !fp) return;
    const r = w.getBoundingClientRect(), d = $("#desktop").getBoundingClientRect();
    const most = fp.getBoundingClientRect().top - 26;
    if (r.top > most) { w.style.top = Math.max(0, most - d.top) + "px"; winSave(); }
  }
  function lower(w) {
    w.style.zIndex = 1;
    zCompact();
    focusTop();
  }
  function occupy(w, n) {
    st.at[w.id] = n;
    reconcile();
  }
  function switchTo(n) {
    st.ws = n;
    reconcile();
    focusTop();
    paintBackdrop();
    setSwitch();
  }
  function paintBackdrop() {
    const rows = TILES[st.ws - 1], set = TILE_SET[st.ws - 1];
    let d = "";
    rows.forEach((r, y) => { for (let x = 0; x < 8; x++) if (r[x] === "X") d += "M" + x + " " + y + "h1v1h-1z"; });
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 8 8" shape-rendering="crispEdges">' +
      '<rect width="8" height="8" fill="' + css("--c" + set) + '"/><path fill="' + css("--c" + set + "s") + '" d="' + d + '"/></svg>';
    document.body.style.setProperty("--cde-backdrop", 'url("data:image/svg+xml,' + encodeURIComponent(svg) + '")');
  }

  // ---- the icon of a minimized window ----
  function makeIcon(w) {
    const b = el("button", { class: "cde-icon", "data-win": w.id, title: winLabel(w) });
    const im = el("span", { class: "im" });
    im.innerHTML = sizeSvg(winIcon(w), 32);
    b.append(im, el("span", { class: "lb" }, winLabel(w)));
    let last = 0;
    b.addEventListener("click", e => {
      iconBox.querySelectorAll(".cde-icon.sel").forEach(x => x.classList.toggle("sel", x === b));
      b.classList.add("sel");
      // a touch screen has no double click to spare: one tap restores
      if (e.pointerType === "touch" || Date.now() - last < 400) restore(w);
      last = Date.now();
    });
    b.addEventListener("keydown", e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); restore(w); } });
    return b;
  }

  // ---- menus: the window menu and the Front Panel's subpanels ----
  function closeMenus() {
    if (menu) { menu.remove(); menu = null; }
    if (sub) { sub.el.remove(); sub.arrow.classList.remove("open"); sub = null; }
  }
  function item(label, act, opts = {}) {
    const d = el("div", { class: "dd-item" + (opts.dis ? " dis" : "") + (opts.check ? " chk" : "") });
    if (opts.check) { const c = el("span", { class: "dd-chk" }); c.innerHTML = CHECK_MARK; d.append(c); }
    d.append(label);
    if (!opts.dis) d.addEventListener("click", e => { e.stopPropagation(); closeMenus(); act(); });
    return d;
  }
  function windowMenu(w, box) {
    closeMenus();
    const zb = boxOf(w, "zoom");
    const zoomed = !!w._zoom, folded = zoomed || w.classList.contains("shaded");
    const m = el("div", { class: "dropdown cde-winmenu", role: "menu" });
    m.append(
      item(L("Restore"), () => unfold(w), { dis: !folded }),
      item(L("Move"), () => {}, { dis: true }),
      item(L("Size"), () => {}, { dis: true }),
      item(L("Minimize"), () => minimize(w)),
      item(L("Maximize"), () => nativeClick(zb), { dis: !zb || zoomed }),
      item(L("Lower"), () => lower(w)),
      el("div", { class: "dd-sep" }),
      item(L("Occupy Workspace"), () => {}, { dis: true }));
    WS().forEach((name, i) => m.append(item(name, () => occupy(w, i + 1), { check: wsOf(w) === i + 1 })));
    m.append(item(L("All Workspaces"), () => occupy(w, wsOf(w) === 0 ? st.ws : 0), { check: wsOf(w) === 0 }),
      el("div", { class: "dd-sep" }),
      item(L("Close"), () => closeBy(w)));
    m._win = w;
    document.body.append(m);
    const r = box.getBoundingClientRect();
    m.style.left = Math.min(r.left, innerWidth - m.offsetWidth - 4) + "px";
    m.style.top = Math.min(r.bottom, innerHeight - m.offsetHeight - 4) + "px";
    menu = m;
  }
  // Close does what the window's own close box does: a Sticky goes off the
  // desk, a dialog says it is done, any window runs what it set on its box
  function closeBy(w) {
    const cb = boxOf(w, "close");
    if (cb) nativeClick(cb); else closeWin(w);
  }
  // a dialog's window menu, as Motif's for a dialog: it cannot be minimized,
  // moved or lowered here, so only Close is live
  function dialogMenu(w, box) {
    closeMenus();
    const m = el("div", { class: "dropdown cde-winmenu", role: "menu" });
    for (const k of ["Restore", "Move", "Size", "Minimize", "Maximize", "Lower"]) m.append(item(L(k), () => {}, { dis: true }));
    m.append(el("div", { class: "dd-sep" }), item(L("Close"), () => closeBy(w)));
    m._win = w;
    document.body.append(m);
    const r = box.getBoundingClientRect();
    m.style.left = Math.min(r.left, innerWidth - m.offsetWidth - 4) + "px";
    m.style.top = Math.min(r.bottom, innerHeight - m.offsetHeight - 4) + "px";
    menu = m;
  }
  // a subpanel rises from its arrow; rows() gives [{icon, label, act, dis, check}] or "-" for a line
  function openSub(arrow, title, rows) {
    const was = sub && sub.arrow === arrow;
    closeMenus();
    if (was) return;
    const p = el("div", { class: "cde-subp", role: "menu" });
    p.append(el("div", { class: "cde-subp-title" }, title));
    for (const r of rows()) {
      if (r === "-") { p.append(el("div", { class: "dd-sep" })); continue; }
      const b = el("button", { class: "sr" + (r.check ? " chk" : ""), disabled: r.dis ? "" : null });
      if (r.dis) b.disabled = true; else b.removeAttribute("disabled");
      const i = el("span", { class: "ico" });
      if (r.icon) i.innerHTML = r.icon;
      b.append(i, el("span", {}, r.label));
      b.addEventListener("click", e => { e.stopPropagation(); closeMenus(); r.act(); });
      p.append(b);
    }
    document.body.append(p);
    const a = arrow.getBoundingClientRect(), f = fp.getBoundingClientRect();
    p.style.left = Math.max(4, Math.min(a.left + a.width / 2 - p.offsetWidth / 2, innerWidth - p.offsetWidth - 4)) + "px";
    p.style.bottom = (innerHeight - f.top) + "px";
    arrow.classList.add("open");
    sub = { el: p, arrow };
  }
  // the rows of one of the menu bar's menus: its items, as they stand now
  // (hidden, disabled), each doing what its menu item does
  function menuRows(id) {
    return [...document.querySelectorAll(`#${id} > .dd-item, #${id} > .dd-sep`)]
      .filter(n => !n.hidden && !n.classList.contains("dd-win") && n.dataset.act !== "winicons")
      .map(n => n.classList.contains("dd-sep") ? "-" : { label: n.textContent.trim(), dis: n.classList.contains("dis"), check: n.classList.contains("chk"), act: () => n.click() })
      .filter((r, i, a) => r !== "-" || (i > 0 && a[i - 1] !== "-"));
  }
  function windowRows() {
    return openWindows().filter(w => w.id !== "win-about" && !isIconEditor(w)).sort((a, b) => winLabel(a).localeCompare(winLabel(b)))
      .map(w => ({ icon: winIcon(w), label: winLabel(w), check: w.classList.contains("front") && !outOfSight(w), act: () => openWin(w) }));
  }

  // ---- the CDE icon set (docs/skins.md step 12) ----
  // Drawn for CDE, never Platinum's art (ui/cde-icons; the guide is
  // docs/cde-icons/STYLE.md), fetched as one bundle by the CDE look alone.
  // An icon goes in as one <svg class="cde-ic"> on a 32 grid holding its
  // drawings at 16, 32 and 48 as groups: cde.css shows the one its width
  // asks for, so sizeSvg, which sets a root's width, picks the drawing too.
  // The desk reads its icons from globals that applyIconOverrides sets
  // (ICON_DEFS[].set) and repaints with; wrapped here, each run of it under
  // the CDE look is followed by one in CDE's art (dress). Leaving the look,
  // Platinum's own run puts its art back, Livid's repaints with it:
  // iconOv, iconCustom and ICON_FACTORY are only ever read here.
  const CDE_FOR_KEY = {
    vm: "vm", "vm-mini": "vm", terminal: "terminal", update: "update", claude: "claude", "claude-mini": "claude",
    codex: "codex", "codex-mini": "codex", folder: "folder", doc: "document", image: "image", page: "page",
    movie: "movie", archive: "archive", text: "text", disc: "disc", sit: "sit", hash: "hash", log: "log",
    app: "app", news: "newsfeed", chat: "chat", "chat-mini": "chat", "note-mini": "notes", "todo-mini": "todo",
    trash: "trash", "trash-full": "trash-full", window: "window", deskmenu: "menu", sshkey: "key",
    publish: "publish", join: "join", config: "config", cloudflare: "cloudflare", tailscale: "tailscale",
    solana: "solana", search: "search",
    // the ticker's coins (PX_ICON's keys); SOL's is the Solana icon above
    pump: "pump", meteora: "meteora", seeker: "seeker", spcx: "spcx", ant: "ant",
    "mon-cpu": "cpu", "mon-mem": "memory", "mon-gpu": "gpu", "mon-net": "network", "mon-disk": "harddisk",
  };
  // an app's icon by its name (any case, no spaces); an app with no drawing
  // of its own has CDE's application diamond, as in CDE
  const CDE_FOR_APP = {
    activity: "activity", agents: "agents", extras: "extras", mountworkspace: "mountworkspace", welcome: "welcome",
    analytics: "analytics", bluepencil: "bluepencil", city: "city", darkroom: "darkroom",
    dict: "dict", easel: "easel", light: "light", hub: "hub", macos9: "macos9", macosx: "macosx",
    macosxintel: "macosx", notes: "notes", paint: "paint", ping: "ping", planet: "planet", projects: "projects",
    solana: "solana", solaris: "solaris", tides: "tides", todo: "todo", vnc: "vnc", weather: "weather", worldclock: "worldclock",
    writer: "writer",
  };
  const lookIsCDE = () => R.dataset.skin === "cde"; // the look, on a phone too (on is the desk)
  const appIconName = name => CDE_FOR_APP[String(name || "").toLowerCase().replace(/\s+/g, "")] || "app";
  let ICONS = null, iconsLoading = null, isDressed = false; // ICONS: name → {16, 32, 48}; false: it could not come
  const fetchIconSet = () => iconsLoading || (iconsLoading = fetch("/ui/cde-icons.json")
    .then(r => r.ok ? r.json() : false, () => false).then(j => (ICONS = j || false)));
  const dressing = () => lookIsCDE() && !!ICONS;
  const drawings = new Map(); // name → its groups, made once
  function cdeIcon(name, size, lamp) {
    const d = ICONS && ICONS[name];
    if (!d) return null;
    let g = drawings.get(name);
    if (!g) {
      const inner = s => s.replace(/^\s*<svg\b[^>]*>/, "").replace(/<\/svg>\s*$/, "");
      g = [[32, 1], [16, 2], [48, 2 / 3]].filter(([z]) => d[z])
        .map(([z, k]) => `<g class="d${z}"${k === 1 ? "" : ` transform="scale(${+k.toFixed(6)})"`}>${inner(d[z])}</g>`).join("");
      drawings.set(name, g);
    }
    // the root's own width and height come first: sizeSvg rewrites the first pair
    return `<svg width="${size}" height="${size}" viewBox="0 0 32 32" shape-rendering="crispEdges" class="cde-ic" aria-hidden="true"${lamp ? ` style="--state:${lamp}"` : ""}>${g}</svg>`;
  }
  // a lamp's colour by state comes from the desk's own tables; it is set on
  // the icon's own root, as --state, which only its lamp reads
  const vmLamp = state => SCREEN_COLORS[state] || SCREEN_COLORS.stopped;
  const platinumArt = {
    apply: window.applyIconOverrides, macIcon: window.macIcon, miniMacIcon: window.miniMacIcon,
    appIcon: window.appIcon, showCtxMenu: window.showCtxMenu, trashPaint: window.trashPaint,
  };
  window.applyIconOverrides = function () {
    const r = platinumArt.apply.apply(this, arguments);
    if (dressing()) dress(true);
    return r;
  };
  window.macIcon = function (state, size) { return (dressing() && cdeIcon("vm", size, vmLamp(state))) || platinumArt.macIcon.apply(this, arguments); };
  window.miniMacIcon = function (state) { return (dressing() && cdeIcon("vm", 16, vmLamp(state))) || platinumArt.miniMacIcon.apply(this, arguments); };
  window.appIcon = function (app, size = 32) { return (dressing() && app && cdeIcon(appIconName(app.name), size)) || platinumArt.appIcon.apply(this, arguments); };
  // the strip's menus take their rows' icons from iconCurrent, Platinum's
  // art: each such icon is known by its markup and swapped as a menu opens
  let menuSwap = new Map();
  window.showCtxMenu = function (x, y, items, ...rest) {
    if (dressing() && Array.isArray(items)) items = items.map(it => {
      const n = it && typeof it === "object" && typeof it.icon === "string" && menuSwap.get(it.icon);
      return n ? { ...it, icon: cdeIcon(n, 16) } : it;
    });
    return platinumArt.showCtxMenu.call(this, x, y, items, ...rest);
  };
  // the Front Panel's Trash follows the Trash's state
  window.trashPaint = function () { const r = platinumArt.trashPaint.apply(this, arguments); if (on) panelIcons(); return r; };
  function dress(afterPlatinum) {
    isDressed = true;
    for (const d of ICON_DEFS) {
      const svg = CDE_FOR_KEY[d.key] && (d.set || d.dom) && cdeIcon(CDE_FOR_KEY[d.key], d.size || 32);
      if (!svg) continue;
      if (d.set) d.set(svg);
      if (d.dom) { const n = $(d.dom); if (n) n.outerHTML = d.disp ? sizeSvg(svg, d.disp) : svg; }
    }
    menuSwap = new Map();
    for (const [k, n] of Object.entries(CDE_FOR_KEY)) {
      const s = iconCurrent(k);
      if (s) { menuSwap.set(s, n); menuSwap.set(sizeSvg(s, 16), n); }
    }
    // what applyIconOverrides repaints, now in CDE's art; About is this computer
    renderIcons(lastVMs);
    docsIcon();
    const about = $("#about-icon");
    if (about) about.innerHTML = cdeIcon("workstation", 48);
    // the open folders and My Apps: Platinum's run that came just before
    // has asked for them again, and draws them as they come, by then in
    // CDE's art; at a change of look a folder is drawn again from the
    // listing it holds
    if (!afterPlatinum) {
      document.querySelectorAll(".finder-window").forEach(w => { if (!w.hidden) renderFinder(w); });
      if (!$("#win-myapps").hidden) loadMyApps().catch(() => {});
    }
    if (!$("#win-search").hidden) renderSearch();
    if (on) { panelIcons(); minimizedIcons(); mirrorSoon(); }
  }
  // the look changes: CDE's art goes on once the set is here, Platinum's back on leaving
  function iconsForLook() {
    if (lookIsCDE()) fetchIconSet().then(() => { if (dressing()) dress(); else if (on) panelIcons(); });
    else if (isDressed) { isDressed = false; platinumArt.apply.call(window, iconOv); }
  }
  R.addEventListener("exe-skin", iconsForLook);
  if (lookIsCDE()) iconsForLook();

  // ---- the Front Panel ----
  const PALETTE_ICON = () => '<svg width="32" height="32" viewBox="0 0 32 32" shape-rendering="crispEdges">' +
    [1, 2, 3, 4, 5, 6, 7, 8].map(i => `<rect x="${3 + ((i - 1) % 4) * 7}" y="${8 + Math.floor((i - 1) / 4) * 9}" width="6" height="8" fill="var(--c${i})" stroke="#000" stroke-width="1"/>`).join("") + "</svg>";
  function control({ icon, name, label, act, rows, cls = "" }) {
    const col = el("div", { class: "fpc " + cls });
    const ar = el("button", { class: "ar", "aria-label": label, title: label });
    ar.innerHTML = '<svg width="9" height="5" viewBox="0 0 9 5" shape-rendering="crispEdges"><path d="M4 0h1v1H4zM3 1h3v1H3zM2 2h5v1H2zM1 3h7v1H1zM0 4h9v1H0z" fill="currentColor"/></svg>';
    if (rows) ar.addEventListener("click", e => { e.stopPropagation(); openSub(ar, label, rows); });
    else ar.disabled = true;
    const c = el("button", { class: "ctl", "aria-label": label, title: label });
    if (name) { c.dataset.icon = name; c._platinum = icon; c.innerHTML = launcherIcon(c); }
    else c.innerHTML = icon;
    c.addEventListener("click", e => { e.stopPropagation(); closeMenus(); act ? act() : ar.click(); });
    col.append(ar, c);
    return col;
  }
  // a launcher's icon: CDE's at 48 once the set is here, a blank of that
  // size until then (nothing moves when it comes), Platinum's own only if
  // the set could not come. The Trash's follows what the Trash holds.
  function launcherIcon(c) {
    let name = c.dataset.icon;
    if (name === "trash" && trashState.items.length) name = "trash-full";
    if (ICONS === false || !lookIsCDE()) return c._platinum();
    return cdeIcon(name, 48) || '<svg width="48" height="48" aria-hidden="true"></svg>';
  }
  function panelIcons() {
    if (!fp) return;
    fp.querySelectorAll(".fpc .ctl[data-icon]").forEach(c => {
      const html = launcherIcon(c);
      if (c._src !== html) { c._src = html; c.innerHTML = html; }
    });
  }
  // the icons of minimized windows, again in the art of the moment
  function minimizedIcons() {
    if (!iconBox) return;
    iconBox.querySelectorAll(".cde-icon").forEach(b => {
      const w = document.getElementById(b.dataset.win), im = b.querySelector(".im");
      if (w && im) im.innerHTML = sizeSvg(winIcon(w), 32);
    });
  }
  function clockFace() {
    const d = new Date(), h = d.getHours() % 12 + d.getMinutes() / 60, m = d.getMinutes();
    const hand = (a, len, wdt) => { const r = (a - 90) * Math.PI / 180; return `<line x1="20" y1="20" x2="${(20 + Math.cos(r) * len).toFixed(1)}" y2="${(20 + Math.sin(r) * len).toFixed(1)}" stroke="#000" stroke-width="${wdt}" stroke-linecap="round"/>`; };
    let ticks = "";
    for (let i = 0; i < 12; i++) { const r = i * 30 * Math.PI / 180; ticks += `<circle cx="${(20 + Math.cos(r) * 15).toFixed(1)}" cy="${(20 + Math.sin(r) * 15).toFixed(1)}" r="${i % 3 ? .8 : 1.4}" fill="#000"/>`; }
    return `<svg width="40" height="40" viewBox="0 0 40 40"><circle cx="20" cy="20" r="18" fill="var(--c4)" stroke="var(--c8b)" stroke-width="1.5"/>${ticks}${hand(h * 30, 9, 2.4)}${hand(m * 6, 13, 1.6)}</svg>`;
  }
  function dateFace() {
    const d = new Date(), lang = document.documentElement.lang || "en";
    return `<span class="cal"><b>${d.toLocaleDateString(lang, { month: "short" })}</b><i>${d.getDate()}</i></span>`;
  }
  function tick() {
    if (!fp) return;
    fp.querySelector(".clock .ctl").innerHTML = clockFace();
    fp.querySelector(".date .ctl").innerHTML = dateFace();
    fp.querySelector(".clock .ctl").title = new Date().toLocaleTimeString(document.documentElement.lang || "en", { hour: "numeric", minute: "2-digit" });
  }
  function buildPanel() {
    const nodeIcon = $("#menubar .menu.appl > .node-icon") || $("#menubar .menu.appl > svg");
    const p = el("div", { id: "cde-fp", class: "cde-fp" });
    const handle = () => { const h = el("div", { class: "fph" }); h.append(el("i"), el("i"), el("i")); return h; };
    const sw = el("div", { class: "sw" });
    const light = el("span", { class: "light", title: L("Busy") });
    const left = el("div", { class: "side" }), right = el("div", { class: "side" });
    left.append(light);
    const find = el("button", { class: "find", "aria-label": L("Search"), title: L("Search") });
    find.innerHTML = '<svg width="15" height="15" viewBox="0 0 15 15" shape-rendering="crispEdges" fill="currentColor"><path d="M4 1h4v1H4zM3 2h1v1H3zM8 2h1v1H8zM2 3h1v4H2zM9 3h1v4H9zM3 7h1v1H3zM8 7h1v1H8zM4 8h4v1H4zM9 9h2v1H9zM10 10h2v1h-2zM11 11h2v1h-2zM12 12h2v1h-2z"/></svg>';
    find.addEventListener("click", e => { e.stopPropagation(); closeMenus(); openSearchWin(); });
    right.append(find);
    const grid = el("div", { class: "wsb" });
    WS().forEach((name, i) => {
      const b = el("button", { "aria-pressed": String(i + 1 === st.ws) }, name);
      b.addEventListener("click", e => { e.stopPropagation(); closeMenus(); switchTo(i + 1); });
      grid.append(b);
    });
    sw.append(left, grid, right);
    p.append(handle(),
      control({ cls: "clock", icon: "", label: L("Clock"), act: () => {} }),
      control({ cls: "date", icon: "", label: L("Date"), act: () => {} }),
      control({ name: "workstation", icon: () => nodeIcon ? sizeSvg(nodeIcon.outerHTML, 32) : sizeSvg(WINDOW_ICON, 32), label: L("This Computer"), act: () => ACTIONS.about(),
        // the Apple menu is filled as it opens (Reload for Update, the update mark)
        rows: () => { appleMenuFill(); return [...menuRows("dd-apple"), "-", ...menuRows("dd-file")]; } }),
      control({ name: "windows", icon: () => sizeSvg(WINDOW_ICON, 32), label: L("Windows"), rows: () => {
        const w = windowRows();
        return [...menuRows("dd-windows"), ...(w.length ? ["-", ...w] : [])];
      } }),
      control({ name: "folder", icon: () => sizeSvg(FOLDER_ICON, 32), label: L("Workspace"), act: () => openFinderWin(""),
        rows: () => [{ icon: sizeSvg(FOLDER_ICON, 16), label: L("Workspace"), act: () => openFinderWin("") },
          { icon: sizeSvg(TRASH_ICON, 16), label: L("Trash"), act: () => openTrashWin() }] }),
      control({ name: "terminal", icon: () => sizeSvg(TERMINAL_ICON, 32), label: L("Terminal"), act: () => openHostTermWin() }),
      control({ name: "appmanager", icon: () => sizeSvg(APP_FALLBACK_ICON, 32), label: L("My Apps"), act: () => ACTIONS.winmyapps(),
        rows: () => appsList.filter(a => !a.hidden).map(a => ({ icon: appIcon(a, 16), label: a.title || a.name, act: () => openAppWin(a.name) })) }),
      sw,
      ...STRIP.map(([id, label]) => stripControl(id, label())).filter(Boolean),
      control({ name: "tools", icon: () => sizeSvg(CONFIG_ICON, 32), label: L("Special"), rows: () => menuRows("dd-special") }),
      control({ name: "style", icon: PALETTE_ICON, label: L("Style Manager"), act: openStyle }),
      control({ name: "help", icon: () => sizeSvg(DOC_ICON, 32), label: L("Help"), act: () => ACTIONS.docs(), rows: () => menuRows("dd-help") }),
      control({ name: "trash", icon: () => $("#trash-icon svg") ? sizeSvg($("#trash-icon svg").outerHTML, 32) : sizeSvg(TRASH_ICON, 32), label: L("Trash"), act: () => openTrashWin() }),
      handle());
    return p;
  }

  // ---- the Control Strip's modules as Front Panel controls ----
  const ARROW = '<svg width="9" height="5" viewBox="0 0 9 5" shape-rendering="crispEdges"><path d="M4 0h1v1H4zM3 1h3v1H3zM2 2h5v1H2zM1 3h7v1H1zM0 4h9v1H0z" fill="currentColor"/></svg>';
  function stripControl(id, label) {
    const tile = document.getElementById(id);
    if (!tile) return null;
    const col = el("div", { class: "fpc cde-strip", "data-tile": id });
    const ar = el("button", { class: "ar", "aria-label": label, title: label });
    ar.innerHTML = ARROW;
    const c = el("button", { class: "ctl", "aria-label": label });
    c.append(el("span", { class: "ico" }));
    if (id === "cs-mon") c.append(el("canvas", { class: "chart", width: "88", height: "48" }));
    c.append(el("span", { class: "txt" }));
    // the module's own menu: its tile is clicked, and placeMenu puts the
    // menu above this control; a second click closes it
    const open = e => {
      e.stopPropagation();
      const again = menuFrom === col && (!ctxMenu.hidden || Date.now() - menuClosedAt < 400);
      closeMenus();
      if (again) { if (!ctxMenu.hidden) hideCtxMenu(); menuFrom = null; return; }
      menuFrom = col;
      tile.click();
    };
    ar.addEventListener("click", open);
    c.addEventListener("click", open);
    col.append(ar, c);
    stripCols.set(id, col);
    return col;
  }
  // a strip control's icon in CDE's art, its lamp in the state the tile's
  // shows (the desk's own tables); Solana's control shows the coin of the
  // token whose price it shows, at the size the others have (the tile's
  // is 16)
  function stripIcon(id) {
    if (!dressing()) return null;
    if (id === "cs-cf") return cdeIcon("cloudflare", 32, CF_LAMP[!cfLast ? "off" : cfLast.status === "ok" ? "ok" : "warn"][0]);
    if (id === "cs-ts") return cdeIcon("tailscale", 32, TS_LAMP[tsLampState()][0]);
    if (id === "cs-mon") return cdeIcon("activity", 32);
    if (id === "cs-ai") return cdeIcon("agentusage", 32);
    if (id === "cs-sol") return cdeIcon(CDE_FOR_KEY[PX_ICON[pxShown]] || "solana", 32);
    return null;
  }
  // the controls show what the strip's tiles show, as they change
  function mirror() {
    mirrorRaf = 0;
    for (const [id, col] of stripCols) {
      const tile = document.getElementById(id);
      // a module is shown or not by its hidden attribute alone (no sheet
      // hides one), read without asking the page for its style
      const off = !tile || tile.hidden;
      col.hidden = off;
      if (off) continue;
      const ico = tile.querySelector(".cs-ico"), txt = tile.querySelector(".cs-txt");
      const ci = col.querySelector(".ico"), ct = col.querySelector(".txt");
      const own = stripIcon(id), html = own || (ico ? ico.innerHTML : "");
      if (own ? ci._src !== own : ci.innerHTML !== html) { ci._src = own; ci.innerHTML = html; }
      let t = txt ? txt.textContent.trim() : "";
      // Tailscale's tile is a lamp alone: the count of machines online
      if (!txt) { const m = /(\d+) of (\d+)/.exec(tile.title || ""); t = m ? m[1] + "/" + m[2] : ""; }
      if (ct.textContent !== t) ct.textContent = t;
      const tip = tile.title || tile.getAttribute("aria-label") || "";
      if (col.querySelector(".ctl").title !== tip) col.querySelector(".ctl").title = tip;
    }
    // the activity chart is drawn on a canvas: copied, pixel for pixel,
    // when the strip has drawn it anew (monStripPaint) or the copy is new
    const src = document.querySelector("#cs-mon .cs-chart canvas"), dst = fp && fp.querySelector('.cde-strip[data-tile="cs-mon"] canvas');
    if (src && dst && src.width && src.height && (chartDrawn || dst !== chartCopy)) {
      chartDrawn = false; chartCopy = dst;
      const g = dst.getContext("2d");
      g.imageSmoothingEnabled = false;
      g.clearRect(0, 0, dst.width, dst.height);
      g.drawImage(src, 0, 0, dst.width, dst.height);
    }
  }
  let chartDrawn = true, chartCopy = null;
  const platinumMonPaint = window.monStripPaint;
  window.monStripPaint = function () { chartDrawn = true; return platinumMonPaint.apply(this, arguments); };
  const mirrorSoon = () => { if (!mirrorRaf) mirrorRaf = requestAnimationFrame(mirror); };
  // a module's menu, opened from its control, stands above that control
  function placeMenu(tile) {
    const col = stripCols.get(tile && tile.id);
    if (!on || !col || col.hidden || !fp) return orig.csMenuAt(tile);
    const r = col.getBoundingClientRect(), f = fp.getBoundingClientRect(), m = ctxMenu.getBoundingClientRect();
    ctxMenu.style.left = Math.max(4, Math.min(r.left + r.width / 2 - m.width / 2, innerWidth - m.width - 4)) + "px";
    ctxMenu.style.top = Math.max(0, f.top - m.height) + "px";
    ctxMenu.classList.add("cde-fp-menu");
    stripCols.forEach(c => c.querySelector(".ar").classList.toggle("open", c === col));
  }

  // ---- the Style Manager: the palette ----
  function openStyle() {
    closeStyle();
    const was = exeCdePalette();
    const ov = el("div", { class: "overlay", id: "cde-style" });
    const w = el("div", { class: "window modal front cde-style" });
    const bar = titleBar("close", L("Style Manager"));
    const body = el("div", { class: "win-body" });
    body.append(el("div", { class: "cde-style-head" }, L("Palette")));
    const pals = el("div", { class: "cde-pals" });
    for (const p of exeCdePalettes()) {
      const b = el("button", { class: "ghost cde-pal", "aria-pressed": String(p.name === was) });
      const strip = el("span", { class: "strip" });
      p.colours.forEach(c => { const i = el("i"); i.style.background = c; strip.append(i); });
      b.append(el("span", {}, p.name), strip);
      b.addEventListener("click", () => {
        exeCdePalette(p.name);
        pals.querySelectorAll(".cde-pal").forEach(x => x.setAttribute("aria-pressed", String(x === b)));
        paintBackdrop();
      });
      pals.append(b);
    }
    const look = el("button", { class: "ghost" }, L("Platinum Look"));
    look.addEventListener("click", () => { closeStyle(); exeSkin("platinum"); });
    const cancel = el("button", { class: "ghost" }, L("Cancel"));
    const ok = el("button", { class: "ghost default" }, L("OK"));
    cancel.addEventListener("click", () => { exeCdePalette(was); paintBackdrop(); closeStyle(); });
    ok.addEventListener("click", closeStyle);
    bar.querySelector(".tbox.close").addEventListener("click", () => cancel.click());
    const row = el("div", { class: "row cde-style-btns" }, look, el("span", { class: "grow" }), cancel, ok);
    body.append(pals, row);
    const frame = el("div", { class: "win-frame" }, body);
    w.append(bar, frame);
    ov.append(w);
    ov.addEventListener("keydown", e => { if (e.key === "Escape") cancel.click(); });
    document.body.append(ov);
    styleBox = ov;
    ok.focus();
  }
  function closeStyle() { if (styleBox) { styleBox.remove(); styleBox = null; } }

  // ---- the title bar's boxes, taken in the capture phase, before the desk's own ----
  function onClick(e) {
    if (!on || passing) return;
    const t = e.target, hadMenuFor = menu ? menu._win : null;
    // a click outside an open menu or subpanel closes it
    if (menu && !menu.contains(t)) closeMenus();
    if (sub && !sub.el.contains(t) && !fp.contains(t)) closeMenus();
    const box = t.closest && t.closest(".titlebar > .tbox");
    if (!box) return;
    const w = box.closest(".window");
    if (!w) return;
    // Motif: a double click on the window menu button closes the window
    if (w.closest(".overlay") && box.classList.contains("close")) {
      e.stopPropagation(); e.preventDefault();
      if (e.detail >= 2) { closeMenus(); closeBy(w); return; }
      if (hadMenuFor !== w) dialogMenu(w, box);
      return;
    }
    if (!framed(w)) return;
    if (box.classList.contains("close")) {
      e.stopPropagation(); e.preventDefault();
      if (e.detail >= 2) { closeMenus(); closeBy(w); return; }
      if (hadMenuFor !== w) windowMenu(w, box);
    } else if (box.classList.contains("shade")) {
      e.stopPropagation(); e.preventDefault();
      closeMenus();
      minimize(w);
    }
  }
  function onKey(e) { if (on && e.key === "Escape" && (menu || sub)) closeMenus(); }
  function onUp(e) { if (on && e.target.closest && e.target.closest("#desktop .window")) setTimeout(() => keepAbove(document.querySelector("#desktop .window.front")), 0); }
  function setSwitch() { if (fp) fp.querySelectorAll(".wsb button").forEach((b, i) => b.setAttribute("aria-pressed", String(i + 1 === st.ws))); }
  function onSkin() { load(); if (want()) activate(); else deactivate(); if (on) paintBackdrop(); }

  // The Front Panel stands centred on a whole device pixel, and the
  // notices on its left end (Livid's pick D, hub cdfca38e; platinum/cde.css).
  // Centred by the sheet's translateX(-50%), an odd width put the panel's
  // edge on half a pixel, where every line of it smeared over two at
  // ratios 1 and 1.5. Said again whenever the panel's size (its controls'
  // figures, a narrower screen's controls) or the window's changes.
  function placePanel() {
    if (!fp) return;
    const d = devicePixelRatio, w = fp.getBoundingClientRect().width;
    const x = Math.max(0, Math.round((document.documentElement.clientWidth - w) / 2 * d)) / d;
    fp.style.left = x + "px";
    fp.style.transform = "none";
    document.body.style.setProperty("--cde-fpl", x + "px");
    document.body.style.setProperty("--cde-fph", fp.offsetHeight + "px");
  }

  // A folded notice keeps the height it had open, measured as it folded,
  // and a CDE notice is not a Platinum one's height: drawn again as the
  // look changes, each fold is measured again in the new look.
  function redrawNotices() {
    if (typeof noticesDraw === "function" && typeof noticesShown !== "undefined") noticesDraw(noticesShown);
  }

  // ---- on and off ----
  function activate() {
    if (on) { reconcile(); return; }
    let panel;
    try {
      load();
      panel = buildPanel();
      iconBox = el("div", { id: "cde-icons" });
      document.body.append(iconBox, panel);
      fp = panel;
      tick();
      mirror();
      clockT = setInterval(() => { tick(); mirror(); }, 20000);
      stripT = setInterval(mirror, 1000);
      orig = { openWin: window.openWin, focusWin: window.focusWin, closeFront: window.closeFrontWindow,
        acts: {}, desk: {} };
      // the menus hold these functions themselves, not their names: each is
      // swapped while CDE is on, in the menu bar's actions and the desk menu's
      window.closeFrontWindow = closeFront;
      orig.csMenuAt = window.csMenuAt;
      window.csMenuAt = placeMenu;
      for (const [k, f] of [["closewin", closeFront], ["showdesk", showDesk], ["showall", showAll], ["winicons", () => {}]]) {
        orig.acts[k] = ACTIONS[k];
        ACTIONS[k] = f;
        if (DESK_ACTS[k]) { orig.desk[k] = DESK_ACTS[k].run; DESK_ACTS[k].run = f; }
      }
      // a window the reader opens comes back from its icon or its
      // workspace; one the desk puts back (the saved layout, another
      // browser's, the Terminals at load) stays where it was
      window.openWin = function (sel) {
        const w = typeof sel === "string" ? document.querySelector(sel) : sel;
        if (on && w && w.id && w.matches("#desktop .window") && !winApplying && !settling) {
          if (isIconic(w)) st.iconic = st.iconic.filter(id => id !== w.id);
          if (isAway(w)) { st.ws = wsOf(w); paintBackdrop(); setSwitch(); }
          w.classList.remove("cde-iconic", "cde-away");
        }
        const r = orig.openWin.apply(this, arguments);
        reconcile();
        return r;
      };
      // the front is never a window the reader cannot see
      window.focusWin = function (w) {
        if (on && w && w.id && outOfSight(w) && !w.hidden) return focusTop();
        return orig.focusWin.apply(this, arguments);
      };
      document.addEventListener("click", onClick, true);
      document.addEventListener("keydown", onKey, true);
      document.addEventListener("pointerup", onUp, true);
      stripObs = new MutationObserver(mirrorSoon);
      stripObs.observe($("#cstrip"), { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ["title", "hidden", "class", "style"] });
      ctxObs = new MutationObserver(() => {
        if (!ctxMenu.hidden) return;
        menuClosedAt = Date.now();
        ctxMenu.classList.remove("cde-fp-menu");
        stripCols.forEach(c => c.querySelector(".ar").classList.remove("open"));
      });
      ctxObs.observe(ctxMenu, { attributes: true, attributeFilter: ["hidden"] });
      const desk = $("#desktop");
      // only a window's own coming, going or closing matters, not what
      // changes inside one (a Terminal printing, a status line)
      obs = new MutationObserver(muts => {
        let touched = false;
        // closed, here or on another desk: it forgets its icon and its workspace
        const forget = w => { st.iconic = st.iconic.filter(id => id !== w.id); delete st.at[w.id]; };
        for (const m of muts) {
          const w = m.target;
          if (m.type === "childList" && w === desk) {
            touched = true;
            // a window taken out of the desk (a Terminal is, as it closes)
            for (const n of m.removedNodes) if (n.classList && n.classList.contains("window") && n.id && !document.getElementById(n.id)) forget(n);
          } else if (m.type === "attributes" && w.classList && w.classList.contains("window")) {
            touched = true;
            if (w.hidden && w.id) forget(w);
          }
        }
        if (touched) reconcile();
      });
      obs.observe(desk, { subtree: true, childList: true, attributes: true, attributeFilter: ["hidden"] });
      on = true;
      placePanel();
      fpObs = new ResizeObserver(placePanel);
      fpObs.observe(panel);
      addEventListener("resize", placePanel);
      paintBackdrop();
      reconcile();
      // last: the menu bar goes only once the Front Panel stands
      document.body.classList.add("cde-desk");
      // and a window fitted to its screen stops above the Front Panel
      if (window.refitDisplays) refitDisplays();
      redrawNotices();
    } catch (err) {
      console.error("CDE desk:", err);
      deactivate();
    }
  }
  function deactivate() {
    const was = on;
    document.body.classList.remove("cde-desk");
    closeMenus();
    closeStyle();
    if (obs) { obs.disconnect(); obs = null; }
    if (stripObs) { stripObs.disconnect(); stripObs = null; }
    if (fpObs) { fpObs.disconnect(); fpObs = null; }
    removeEventListener("resize", placePanel);
    if (ctxObs) { ctxObs.disconnect(); ctxObs = null; }
    clearInterval(stripT);
    if (mirrorRaf) { cancelAnimationFrame(mirrorRaf); mirrorRaf = 0; }
    stripCols = new Map();
    menuFrom = null;
    if (!ctxMenu.hidden && ctxMenu.classList.contains("cde-fp-menu")) hideCtxMenu();
    ctxMenu.classList.remove("cde-fp-menu");
    document.removeEventListener("click", onClick, true);
    document.removeEventListener("keydown", onKey, true);
    document.removeEventListener("pointerup", onUp, true);
    if (orig) {
      window.openWin = orig.openWin; window.focusWin = orig.focusWin; window.closeFrontWindow = orig.closeFront;
      window.csMenuAt = orig.csMenuAt;
      for (const k of Object.keys(orig.acts)) { ACTIONS[k] = orig.acts[k]; if (DESK_ACTS[k] && orig.desk[k]) DESK_ACTS[k].run = orig.desk[k]; }
      orig = null;
    }
    clearInterval(clockT);
    if (fp) { fp.remove(); fp = null; }
    if (iconBox) { iconBox.remove(); iconBox = null; }
    document.querySelectorAll("#desktop .window.cde-away, #desktop .window.cde-iconic").forEach(w => w.classList.remove("cde-away", "cde-iconic"));
    document.querySelectorAll("#desktop .window > .cde-notch").forEach(n => n.remove());
    document.querySelectorAll("#desktop .window > .titlebar[data-cde-title]").forEach(t => t.removeAttribute("data-cde-title"));
    document.body.style.removeProperty("--cde-fph");
    document.body.style.removeProperty("--cde-fpl");
    if (window.refitDisplays) setTimeout(refitDisplays, 0);
    document.body.style.removeProperty("--cde-backdrop");
    on = false;
    if (was) redrawNotices();
    // the front window may have been one CDE kept out of sight: Platinum shows them all
  }

  // ---- the terminals' face (Livid's pick A, hub 761df1b5) ----
  // Under the CDE look a terminal (Terminal, Claude Code, Codex, a VM's
  // console) draws in Go Mono, CDE's user font, as fields do; the desk's
  // own face follows it for the symbols and box corners Go Mono lacks.
  // It goes with the look, not the desk: a phone under CDE has it too.
  // Platinum's terminals keep TERM_FONT. Every terminal comes from
  // newTerm(), wrapped here so each one is known; Go Mono is set once it
  // has loaded, so that xterm measures its cells in it, and the window
  // refits (its pty hears the new size).
  const GO_MONO = '"Go Mono", ';
  // the page's own list (newTerm), which holds the terminals a restored
  // window made before this script ran
  const terms = liveTerms;
  let monoReady = null;
  const loadMono = () => monoReady || (monoReady = document.fonts.load('12px "Go Mono"').then(f => f.length > 0, () => false));
  const bare = fam => fam.startsWith(GO_MONO) ? fam.slice(GO_MONO.length) : fam;
  function termFace(t) {
    const fam = t.options.fontFamily || "";
    const want = lookIsCDE() ? GO_MONO + bare(fam) : bare(fam);
    if (fam === want) return false;
    t.options.fontFamily = want;
    return true;
  }
  // a terminal open before Go Mono arrived keeps the cells it measured in
  // the face before it, though it is given Go Mono (xterm measures again
  // only when the face changes after the font is in place): the face is
  // said once more a frame later, and xterm measures again
  function remeasure(t) {
    requestAnimationFrame(() => {
      const fam = t.options.fontFamily || "";
      if (!t.element || !t.element.isConnected || !fam.startsWith(GO_MONO)) return;
      t.options.fontFamily = bare(fam);
      t.options.fontFamily = fam;
      refit(t);
    });
  }
  function refit(t) {
    const w = t.element && t.element.closest(".window");
    if (w && w._fit) w._fit(); else window.dispatchEvent(new Event("resize"));
  }
  function refaceAll() {
    const go = late => {
      for (const t of [...terms]) {
        if (t.element && !t.element.isConnected) { terms.delete(t); continue; } // closed
        if (termFace(t)) { refit(t); if (late) remeasure(t); }
      }
    };
    // only a terminal that was waiting for Go Mono's arrival is measured
    // again: once the face is here, setting it measures the cells in it
    // (each measuring pays a restyle, three to a terminal at every switch)
    if (lookIsCDE()) {
      const late = !document.fonts.check('12px "Go Mono"');
      loadMono().then(ok => { if (ok && lookIsCDE()) go(late); });
    } else go(false);
  }
  const platinumNewTerm = window.newTerm;
  window.newTerm = function () {
    const t = platinumNewTerm.apply(this, arguments);
    // Go Mono goes in now if it is here, else once it is (refaceAll); and
    // again after newTerm says its stack anew as the symbols face arrives
    const monoHere = () => document.fonts.check('12px "Go Mono"');
    if (lookIsCDE() && monoHere()) termFace(t); else refaceAll();
    termSymbolsReady.then(() => { if (lookIsCDE() && !monoHere()) refaceAll(); else if (termFace(t)) refit(t); });
    return t;
  };
  R.addEventListener("exe-skin", refaceAll);
  // fetched now, so the terminals a desk restores open in it; and any it
  // restored before this script ran take it as soon as it is here
  if (lookIsCDE()) refaceAll();

  // the look is chosen before this runs (the skin script, in the head); the
  // choice can change at any time, here or in another tab
  R.addEventListener("exe-skin", onSkin);
  // another tab of this browser moved a window or switched workspace
  window.addEventListener("storage", e => { if (e.key === KEY && on) { load(); reconcile(); paintBackdrop(); setSwitch(); } });
  if (want()) activate();
  // for tests and the curious: what this desk holds
  window.exeCdeDesk = () => ({ on, settling, ws: st.ws, at: { ...st.at }, iconic: [...st.iconic] });
})();
