/* A dialog in an app window keeps the keyboard (docs/platinum.md, "A
   dialog in an app"): while a .veil is up (.on), Tab and Shift-Tab go
   round the controls of its panel and nowhere else, and a Tab pressed
   from outside the panel lands on its first control. Only the Mac apps
   did this; in the others Tab walked out under the veil into the page.
   An app links the script once, <script src="/platinum/dialog.js">
   </script>, and has nothing to call. Return and Escape stay each
   dialog's own: what they do is the dialog's business. The sheet is
   /platinum/dialog.css. */
(function () {
  "use strict";
  const SHOWN = 'a[href], button:not(:disabled), select:not(:disabled), input:not(:disabled):not([type=hidden]), textarea:not(:disabled), [tabindex="0"]';
  document.addEventListener("keydown", e => {
    if (e.key !== "Tab" || e.altKey || e.ctrlKey || e.metaKey) return;
    // the veil that is up; the last one in the page when one stands over another
    const veils = [...document.querySelectorAll(".veil.on")].filter(v => v.getClientRects().length);
    const veil = veils[veils.length - 1];
    if (!veil) return;
    const items = [...veil.querySelectorAll(SHOWN)].filter(el => el.getClientRects().length);
    const first = items[0], last = items[items.length - 1], at = document.activeElement;
    if (!first) { e.preventDefault(); return; }
    if (!veil.contains(at)) { e.preventDefault(); (e.shiftKey ? last : first).focus(); }
    else if (e.shiftKey && at === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && at === last) { e.preventDefault(); first.focus(); }
  }, true);
})();
