// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initLiquidSliders() {
  var els = document.querySelectorAll("[data-liquid-slider]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.lqBound === "1") return;
    el.dataset.lqBound = "1";
    const range = el.querySelector(".sky-lq-range");
    if (!range) return;
    const fill = el.querySelector(".sky-lq-fill");
    var hidden = el.querySelector('input[type="hidden"]');
    var out = el.querySelector(".sky-lq-value");
    var dragging = false;
    var lastX = 0;
    var lastT = 0;
    var velocity = 0;
    var dir = 1;
    var ratio = 0;
    var paint = function() {
      var min = parseFloat(range.min || "0");
      var max = parseFloat(range.max || "100");
      var span = max - min || 1;
      ratio = (parseFloat(range.value) - min) / span;
      if (ratio < 0) ratio = 0;
      if (ratio > 1) ratio = 1;
      el.style.setProperty("--sky-lq-pct", (ratio * 100).toFixed(2) + "%");
      el.style.setProperty("--sky-lq-ratio", ratio.toFixed(4));
      if (hidden) hidden.value = range.value;
      if (out) out.textContent = range.value;
    };
    var setTilt = function(deg) {
      el.style.setProperty("--sky-lq-tilt", deg.toFixed(1) + "deg");
    };
    var onMove = function(e) {
      if (!dragging) return;
      var now = Date.now();
      var dt = Math.max(1, now - lastT);
      var dx = e.clientX - lastX;
      if (dx !== 0) dir = dx > 0 ? 1 : -1;
      velocity = velocity * 0.6 + dx / dt * 0.4;
      lastX = e.clientX;
      lastT = now;
      setTilt(Math.max(-9, Math.min(9, velocity * 6)));
    };
    var endDrag = function() {
      if (!dragging) return;
      dragging = false;
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", endDrag);
      window.removeEventListener("pointercancel", endDrag);
      var speed = Math.abs(velocity);
      velocity = 0;
      el.classList.remove("is-dragging");
      if (fill && speed >= 0.04) {
        var splash = Math.max(3, Math.min(10, speed * 18)) * dir;
        el.style.setProperty("--sky-lq-splash", splash.toFixed(1) + "px");
        el.classList.remove("is-splash");
        void fill.offsetWidth;
        el.classList.add("is-splash");
      }
      setTilt(0);
    };
    range.addEventListener("pointerdown", function(e) {
      dragging = true;
      lastX = e.clientX;
      lastT = Date.now();
      velocity = 0;
      el.classList.add("is-dragging");
      window.addEventListener("pointermove", onMove);
      window.addEventListener("pointerup", endDrag);
      window.addEventListener("pointercancel", endDrag);
    });
    if (fill) {
      fill.addEventListener("animationend", function() {
        el.classList.remove("is-splash");
      });
    }
    range.addEventListener("blur", endDrag);
    range.addEventListener("input", paint);
    paint();
  });
}
