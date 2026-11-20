/* The Platinum menu's script, one for every app window. The sheet is
   /platinum/menu.css; docs/platinum.md, "Menus in an app", is the rule.
   Each app that had a menu had written this for itself, and no two were
   alike: one lit its rows by :hover and had no arrow keys, one closed
   when the window lost the keyboard and one did not. An app links the
   script before its own, <script src="/platinum/menu.js"></script>, and
   keeps only what is its own: what the rows are and what a pick does.

   What every menu does, here and nowhere else:
   - One menu is up at a time; showing one puts the other away.
   - One row is lit at a time (.on): the row under the pointer, or the
     one the arrow keys reached. An item that cannot be had (.dis) never
     lights, and the pointer leaving the menu leaves no row lit.
   - A press and release on a row picks it, and so does a release on a
     row after a press held from somewhere else on the menu, as a Mac's
     menus pick. { drag: true } says the press that showed the menu is
     still down, so its release on a row picks too. A press let go on the
     row it began on is picked by its click, not by its release: the menu
     is then still under the finger when the click comes, where a menu
     put away at the release would let a finger's click through to the
     page beneath (it opened an issue under Projects' menu, 2026-11-19).
     A release that picks is followed by no click the page can hear.
   - ArrowDown and ArrowUp walk the rows that can be had and stop at the
     ends, Home and End go to them, Return picks the lit row. Escape puts
     the menu away and is the menu's alone: nothing under it hears it.
     Tab puts it away and goes on.
   - A press anywhere else puts it away, and so does the window losing
     the keyboard.
   - It never takes the keyboard's place: the caret stays where it was.

     const m = platinumMenu(el, opts)
   el is the .dropdown, in the page and hidden. opts, all optional:
     pick(row)   a row was chosen; without it the row's own act runs
                 (platinumMenu.row gives a row one)
     button      the button the menu belongs to: a click on it shows the
                 menu under `anchor` and puts it away, ArrowDown or
                 ArrowUp on it shows it, and it says aria-expanded
     anchor      the box the menu hangs under, the button's frame
                 (default: the button); a press on it does not close
     fill()      called before the menu shows: the app writes its rows
     current()   the row that is the choice now: lit when the menu shows
                 under its button, and where the arrows start from
     keys        false for a menu over words being written: the arrows
                 and Return stay the field's, Escape is still the menu's
     min         the least width of a menu under a box, when the box is
                 narrower than a menu should be
     opened(), closed()
   and what it gives back:
     m.under(box, { drag })  show it 2px under box at box's left edge,
                 at least as wide, kept inside the window, no taller
                 than the room under the box: past that it scrolls
     m.at(x, y, { pin, drag, min, anchor })  show it at a point, kept
                 inside the window; pin: it stays at y and scrolls inside
                 when the window's foot is nearer than its own; anchor:
                 the button this showing hangs from, for a menu that
                 several buttons share (a press on it does not close the
                 menu: the button's own handler does)
     m.close()   m.isOpen   m.light(row)
   platinumMenu.row(item) makes a row: "-" is a separator, and an item is
   { label, act, dis, check, title } (label a string or a node).
   platinumMenu.check is the check mark's markup, for a row an app makes
   itself. platinumMenu.close() puts away whichever menu is up. */
(function () {
  "use strict";
  const CHECK = '<span class="dd-chk"><svg width="10" height="8" viewBox="0 0 10 8" shape-rendering="crispEdges" aria-hidden="true"><path d="M9 0h1v2H9zM8 1h1v2H8zM7 2h1v2H7zM6 3h1v2H6zM5 4h1v2H5zM4 5h1v2H4zM3 6h1v2H3zM0 3h1v2H0zM1 4h1v2H1zM2 5h1v2H2z"/></svg></span>';
  let up = null; // the menu that is up
  let px = NaN, py = NaN; // where the pointer last was, over a menu

  const live = row => !!row && !row.classList.contains("dis");
  const rowAt = (m, t) => {
    const row = t && t.closest ? t.closest(".dd-item") : null;
    return row && m.el.contains(row) ? row : null;
  };
  const rows = m => [...m.el.querySelectorAll(".dd-item")].filter(live);
  const lit = m => m.el.querySelector(".dd-item.on");
  const stop = e => { e.preventDefault(); e.stopPropagation(); };

  function light(m, row, bring) {
    for (const r of m.el.querySelectorAll(".dd-item.on")) if (r !== row) r.classList.remove("on");
    if (!live(row)) return;
    row.classList.add("on");
    if (bring) row.scrollIntoView({ block: "nearest" });
  }
  function close(m) {
    if (!m || up !== m) return;
    up = null;
    m.el.hidden = true;
    light(m, null);
    if (m.o.button) m.o.button.setAttribute("aria-expanded", "false");
    if (m.o.closed) m.o.closed();
  }
  function choose(m, row) {
    if (up !== m || !live(row)) return;
    close(m);
    if (m.o.pick) m.o.pick(row);
    else if (row._act) row._act();
  }
  // quiet: the click that may follow a release that picked is nobody's.
  // The menu is away by then, and the click would go to what was under it.
  function quiet() {
    const eat = e => { e.preventDefault(); e.stopPropagation(); off(); };
    const off = () => { document.removeEventListener("click", eat, true); clearTimeout(t); };
    const t = setTimeout(off, 500);
    document.addEventListener("click", eat, true);
  }
  // show: the rows are written, the menu is laid out at the window's
  // corner to be measured, a whole number of pixels wide so that its
  // right line is one device pixel, and then put in its place
  function show(m, opt, place) {
    if (up) close(up);
    if (m.o.fill) m.o.fill();
    const s = m.el.style;
    s.left = s.top = "0";
    s.minWidth = s.width = s.maxHeight = "";
    m.el.hidden = false;
    place(s, () => { s.width = ""; s.width = Math.ceil(m.el.getBoundingClientRect().width) + "px"; });
    up = m;
    m.from = (opt && opt.anchor) || null;
    m.armed = !!(opt && opt.drag);
    m.down = null;
    px = py = NaN;
    if (m.o.button) m.o.button.setAttribute("aria-expanded", "true");
    if (m.o.opened) m.o.opened();
  }

  function platinumMenu(el, opts) {
    const m = { el, o: opts || {}, armed: false };
    const o = m.o;
    el.addEventListener("pointermove", e => {
      if (up !== m || (e.clientX === px && e.clientY === py)) return; // a row scrolled under a pointer at rest
      px = e.clientX; py = e.clientY;
      const row = rowAt(m, e.target);
      if (row !== lit(m) || !live(row)) light(m, row);
    });
    el.addEventListener("pointerleave", () => { if (up === m) light(m, null); });
    el.addEventListener("pointerdown", e => {
      if (up !== m || e.button) return;
      m.armed = true;
      m.down = rowAt(m, e.target);
      light(m, m.down);
    });
    el.addEventListener("pointerup", e => {
      if (up !== m || e.button || !m.armed) return;
      const row = rowAt(m, e.target), same = row && row === m.down;
      m.down = null;
      if (same || !live(row)) return; // one row pressed and let go: its click picks
      quiet();
      choose(m, row);
    });
    // a press let go where it began, and a click that no pointer made (a
    // screen reader's, a script's)
    el.addEventListener("click", e => choose(m, rowAt(m, e.target)));
    el.addEventListener("mousedown", e => e.preventDefault()); // the caret stays where it is
    el.addEventListener("contextmenu", e => e.preventDefault());
    const api = {
      el,
      get isOpen() { return up === m; },
      close() { close(m); },
      light(row) { light(m, row, true); },
      under(box, opt) {
        show(m, opt, (s, whole) => {
          const r = box.getBoundingClientRect();
          s.minWidth = Math.max(o.min || 0, Math.ceil(r.width)) + "px";
          s.top = (r.bottom + 2) + "px";
          s.maxHeight = Math.max(72, innerHeight - r.bottom - 10) + "px";
          whole();
          s.left = Math.max(4, Math.min(r.left, innerWidth - el.offsetWidth - 6)) + "px";
        });
        light(m, o.current ? o.current() : null, true);
      },
      at(x, y, opt) {
        show(m, opt, (s, whole) => {
          if (opt && opt.min) s.minWidth = Math.ceil(opt.min) + "px";
          whole();
          const r = el.getBoundingClientRect();
          s.left = Math.max(4, Math.min(x, innerWidth - r.width - 4)) + "px";
          if (opt && opt.pin) {
            s.top = y + "px";
            s.maxHeight = Math.max(90, innerHeight - y - 6) + "px";
          } else s.top = Math.max(4, Math.min(y, innerHeight - r.height - 4)) + "px";
        });
      },
    };
    if (o.button) {
      const box = () => o.anchor || o.button;
      o.button.addEventListener("click", () => { if (up === m) close(m); else api.under(box()); });
      o.button.addEventListener("keydown", e => {
        if (up !== m && (e.key === "ArrowDown" || e.key === "ArrowUp")) { stop(e); api.under(box()); }
      });
    }
    m.api = api;
    return api;
  }
  platinumMenu.check = CHECK;
  platinumMenu.close = () => close(up);
  platinumMenu.row = it => {
    const d = document.createElement("div");
    if (it === "-") { d.className = "dd-sep"; return d; }
    d.className = "dd-item" + (it.dis ? " dis" : "");
    d.setAttribute("role", "menuitem");
    if (it.dis) d.setAttribute("aria-disabled", "true");
    if (it.check) d.innerHTML = CHECK;
    d.append(it.label);
    if (it.title) d.title = it.title;
    d._act = it.act;
    return d;
  };

  document.addEventListener("pointerdown", e => {
    const m = up;
    if (!m || m.el.contains(e.target)) return;
    for (const box of [m.from, m.o.anchor, m.o.button]) if (box && box.contains(e.target)) return;
    close(m);
  }, true);
  addEventListener("blur", () => close(up));
  document.addEventListener("keydown", e => {
    const m = up;
    if (!m) return;
    if (e.key === "Escape") { stop(e); close(m); return; }
    if (e.key === "Tab") { close(m); return; }
    if (m.o.keys === false || e.isComposing) return;
    const list = rows(m), on = lit(m);
    let at = list.indexOf(on);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const step = e.key === "ArrowDown" ? 1 : -1;
      if (at < 0 && m.o.current) at = list.indexOf(m.o.current());
      if (at < 0) at = step > 0 ? -1 : list.length;
      light(m, list[Math.max(0, Math.min(list.length - 1, at + step))], true);
    } else if (e.key === "Home") light(m, list[0], true);
    else if (e.key === "End") light(m, list[list.length - 1], true);
    else if (e.key === "Enter") { stop(e); choose(m, on); return; }
    else return;
    stop(e);
  }, true);

  window.platinumMenu = platinumMenu;
})();
