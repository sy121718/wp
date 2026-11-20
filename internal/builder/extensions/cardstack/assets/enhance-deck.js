// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCardDecks() {
  var roots = document.querySelectorAll("[data-cardstack-deck]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    var cards = [].slice.call(root.querySelectorAll(".sky-cardstack-card"));
    if (cards.length < 2) return;
    var total = cards.length;
    var active = parseInt(root.getAttribute("data-cardstack-deck") || "", 10) || 0;
    if (active < 0 || active >= total) active = Math.floor(total / 2);
    var loop = root.getAttribute("data-cardstack-loop") === "1";
    var axisY = root.getAttribute("data-cardstack-deck-axis") === "y";
    var drag = null;
    var moved = false;
    var SWIPE_PX = 70;
    function axisOf(e) {
      return axisY ? e.clientY : e.clientX;
    }
    function apply() {
      var half = total / 2;
      cards.forEach(function(c, i) {
        var off = i - active;
        if (loop && total > 1) {
          off = ((off + half) % total + total) % total - half;
        }
        c.style.setProperty("--sky-deck-off", String(off));
        c.style.setProperty("--sky-deck-abs", String(Math.abs(off)));
        c.classList.toggle("is-active", off === 0);
      });
    }
    function go(i) {
      var next;
      if (loop) {
        next = (i % total + total) % total;
      } else {
        next = Math.max(0, Math.min(i, total - 1));
      }
      if (next === active) return;
      active = next;
      apply();
    }
    root.addEventListener("pointerdown", function(e) {
      if (e.button && e.button !== 0) return;
      drag = { x: axisOf(e), dx: 0 };
      moved = false;
      if (root.setPointerCapture) root.setPointerCapture(e.pointerId);
    });
    root.addEventListener("pointermove", function(e) {
      if (!drag) return;
      drag.dx = axisOf(e) - drag.x;
      if (Math.abs(drag.dx) > 8) {
        moved = true;
        root.classList.add("is-dragging");
      }
    });
    function endDrag() {
      if (!drag) return;
      var dx = drag.dx;
      drag = null;
      root.classList.remove("is-dragging");
      if (dx <= -SWIPE_PX) go(active + 1);
      else if (dx >= SWIPE_PX) go(active - 1);
    }
    root.addEventListener("pointerup", endDrag);
    root.addEventListener("pointercancel", endDrag);
    root.addEventListener("lostpointercapture", endDrag);
    var clickNext = root.getAttribute("data-deck-click") === "next";
    root.addEventListener("click", function(e) {
      if (moved) {
        moved = false;
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      if (clickNext) {
        e.preventDefault();
        e.stopPropagation();
        go(active + 1);
        return;
      }
      var el = e.target;
      var card = el && el.closest ? el.closest(".sky-cardstack-card") : null;
      var idx = card ? cards.indexOf(card) : -1;
      if (idx >= 0 && idx !== active) {
        e.preventDefault();
        e.stopPropagation();
        go(idx);
      }
    }, true);
    var prevBtn = root.querySelector("[data-cardstack-prev]");
    var nextBtn = root.querySelector("[data-cardstack-next]");
    if (prevBtn) prevBtn.addEventListener("click", function() {
      go(active - 1);
    });
    if (nextBtn) nextBtn.addEventListener("click", function() {
      go(active + 1);
    });
    var prevKey = axisY ? "ArrowUp" : "ArrowLeft";
    var nextKey = axisY ? "ArrowDown" : "ArrowRight";
    root.addEventListener("keydown", function(e) {
      if (e.key === prevKey) {
        go(active - 1);
        e.preventDefault();
      } else if (e.key === nextKey) {
        go(active + 1);
        e.preventDefault();
      }
    });
    var WHEEL_STEP = 50;
    var WHEEL_COOLDOWN = 380;
    var acc = 0;
    var lockUntil = 0;
    root.addEventListener("wheel", function(e) {
      var d = e.deltaY !== 0 ? e.deltaY : e.deltaX;
      if (!d) return;
      var now = Date.now();
      if (now < lockUntil) {
        acc = 0;
        e.preventDefault();
        return;
      }
      acc += d;
      if (Math.abs(acc) < WHEEL_STEP) {
        e.preventDefault();
        return;
      }
      var dir = acc > 0 ? 1 : -1;
      acc = 0;
      var next = active + dir;
      if (!loop && (next < 0 || next >= total)) return;
      go(next);
      lockUntil = now + WHEEL_COOLDOWN;
      e.preventDefault();
    }, { passive: false });
    apply();
  });
}
