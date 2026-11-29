// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initDragSorts() {
  var els = document.querySelectorAll("[data-dragsort]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.dsBound === "1") return;
    el.dataset.dsBound = "1";
    var items = function() {
      return [].slice.call(el.querySelectorAll(".sky-ds-item"));
    };
    var sync = function() {
      var list = items();
      var hidden = el.querySelector('input[type="hidden"]');
      var vals = [];
      list.forEach(function(it, i) {
        it.setAttribute("aria-posinset", String(i));
        vals.push(it.dataset.value || "");
      });
      if (hidden) hidden.value = vals.join(",");
    };
    var dragEl = null;
    var startY = 0;
    var moved = false;
    el.addEventListener("pointerdown", function(e) {
      var t = e.target;
      const item = t.closest(".sky-ds-item");
      if (!item || item.parentElement !== el) return;
      dragEl = item;
      startY = e.clientY;
      moved = false;
      item.setPointerCapture(e.pointerId);
    });
    el.addEventListener("pointermove", function(e) {
      if (!dragEl) return;
      if (Math.abs(e.clientY - startY) > 4) {
        moved = true;
        dragEl.classList.add("is-dragging");
      }
      if (!moved) return;
      var list = items();
      var over = list.find(function(it) {
        if (it === dragEl) return false;
        var r = it.getBoundingClientRect();
        return e.clientY >= r.top && e.clientY <= r.bottom;
      });
      if (!over || !dragEl) return;
      var overIdx = list.indexOf(over);
      var dragIdx = list.indexOf(dragEl);
      if (overIdx < dragIdx) el.insertBefore(dragEl, over);
      else el.insertBefore(dragEl, over.nextSibling);
    });
    var finish = function() {
      if (!dragEl) return;
      dragEl.classList.remove("is-dragging");
      dragEl = null;
      sync();
      el.dispatchEvent(new CustomEvent("sky:reorder", { bubbles: true, detail: { order: items().map(function(it) {
        return it.dataset.value;
      }) } }));
    };
    el.addEventListener("pointerup", finish);
    el.addEventListener("pointercancel", finish);
    el.addEventListener("keydown", function(e) {
      if (!e.altKey) return;
      var t = e.target;
      const item = t.closest(".sky-ds-item");
      if (!item) return;
      if (e.key === "ArrowUp" && item.previousElementSibling) {
        el.insertBefore(item, item.previousElementSibling);
        item.focus();
        sync();
        e.preventDefault();
      } else if (e.key === "ArrowDown" && item.nextElementSibling) {
        el.insertBefore(item.nextElementSibling, item);
        item.focus();
        sync();
        e.preventDefault();
      }
    });
  });
}
