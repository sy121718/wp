// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initDragSorts() {
  var roots = document.querySelectorAll("[data-dragsort]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    if (root.dataset.dsBound === "1") return;
    root.dataset.dsBound = "1";
    var handleMode = root.dataset.handle === "1";
    function items() {
      return [].slice.call(root.querySelectorAll(".sky-ds-item"));
    }
    function sync() {
      var list = items();
      var vals = [];
      list.forEach(function(it, i) {
        it.setAttribute("aria-posinset", String(i + 1));
        it.setAttribute("aria-setsize", String(list.length));
        vals.push(it.dataset.value || "");
      });
      var hidden = root.querySelector('input[type="hidden"]');
      if (hidden) hidden.value = vals.join(",");
    }
    function emit(el, from, to) {
      sync();
      el.focus();
      root.dispatchEvent(new CustomEvent("sky:reorder", { bubbles: true, detail: { from, to } }));
    }
    function gapPx() {
      var gap = parseFloat(getComputedStyle(root).rowGap || "0");
      return isFinite(gap) ? gap : 0;
    }
    function shiftOf(it) {
      var v = parseFloat(getComputedStyle(it).getPropertyValue("--sky-ds-shift") || "0");
      return isFinite(v) ? v : 0;
    }
    function paintShift(drag, at, dy) {
      var list = items();
      var from = list.indexOf(drag);
      var step = drag.offsetHeight + gapPx();
      list.forEach(function(it, i) {
        if (it === drag) return;
        var shift = 0;
        if (from < at && i > from && i <= at) shift = -step;
        else if (from > at && i >= at && i < from) shift = step;
        it.style.setProperty("--sky-ds-shift", shift ? shift + "px" : "0px");
      });
      drag.style.setProperty("--sky-ds-dy", dy + "px");
    }
    function clearShift() {
      items().forEach(function(it) {
        it.style.removeProperty("--sky-ds-shift");
        it.style.removeProperty("--sky-ds-dy");
      });
    }
    function targetOf(drag) {
      var list = items();
      var mid = drag.getBoundingClientRect().top + drag.offsetHeight / 2;
      var before = 0;
      list.forEach(function(it) {
        if (it === drag) return;
        var r = it.getBoundingClientRect();
        if (mid > r.top + r.height / 2 + shiftOf(it)) before++;
      });
      return Math.max(0, Math.min(before, list.length - 1));
    }
    function applyMove(el, to) {
      var list = items();
      var from = list.indexOf(el);
      if (from < 0 || to < 0 || to >= list.length || from === to) return;
      if (to > from) root.insertBefore(el, list[to].nextSibling);
      else root.insertBefore(el, list[to]);
      emit(el, from, to);
    }
    var dragEl = null;
    var pointerId = null;
    var startY = 0;
    var active = false;
    var suppressClick = false;
    root.addEventListener("pointerdown", function(e) {
      if (pointerId !== null) return;
      if (e.pointerType === "mouse" && e.button !== 0) return;
      var target = e.target;
      const item = target && target.closest ? target.closest(".sky-ds-item") : null;
      if (!item || item.parentElement !== root) return;
      if (handleMode && e.pointerType !== "mouse" && !target.closest(".sky-ds-handle")) return;
      dragEl = item;
      pointerId = e.pointerId;
      startY = e.clientY;
      active = false;
      item.setPointerCapture(e.pointerId);
    });
    root.addEventListener("pointermove", function(e) {
      if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
      var dy = e.clientY - startY;
      if (!active && Math.abs(dy) > 4) {
        active = true;
        dragEl.classList.add("is-dragging");
      }
      if (!active) return;
      paintShift(dragEl, targetOf(dragEl), dy);
      if (e.cancelable) e.preventDefault();
    });
    function finish(e) {
      if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
      if (dragEl.hasPointerCapture && dragEl.hasPointerCapture(e.pointerId)) {
        dragEl.releasePointerCapture(e.pointerId);
      }
      var el = dragEl;
      var moved = active;
      var to = active ? targetOf(el) : -1;
      dragEl = null;
      pointerId = null;
      active = false;
      el.classList.remove("is-dragging");
      clearShift();
      suppressClick = moved;
      if (moved) applyMove(el, to);
    }
    root.addEventListener("pointerup", finish);
    root.addEventListener("pointercancel", finish);
    document.addEventListener("pointerup", finish);
    root.addEventListener("click", function(e) {
      if (!suppressClick) return;
      suppressClick = false;
      e.preventDefault();
      e.stopPropagation();
    }, true);
    root.addEventListener("keydown", function(e) {
      if (!e.altKey) return;
      var target = e.target;
      const item = target && target.closest ? target.closest(".sky-ds-item") : null;
      if (!item || item.parentElement !== root) return;
      var list = items();
      var from = list.indexOf(item);
      if (e.key === "ArrowUp") applyMove(item, from - 1);
      else if (e.key === "ArrowDown") applyMove(item, from + 1);
      else if (e.key === "Home") applyMove(item, 0);
      else if (e.key === "End") applyMove(item, list.length - 1);
      else return;
      e.preventDefault();
    });
    sync();
  });
}
