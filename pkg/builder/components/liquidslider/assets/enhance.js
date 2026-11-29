// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initLiquidSliders() {
  var els = document.querySelectorAll("[data-liquid-slider]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.lqBound === "1") return;
    el.dataset.lqBound = "1";
    const range = el.querySelector(".sky-lq-range");
    if (!range) return;
    var hidden = el.querySelector('input[type="hidden"]');
    var out = el.querySelector(".sky-lq-value");
    var paint = function() {
      var min = parseFloat(range.min || "0");
      var max = parseFloat(range.max || "100");
      var span = max - min || 1;
      var pct = (parseFloat(range.value) - min) * 100 / span;
      el.style.setProperty("--sky-lq-pct", pct + "%");
      if (hidden) hidden.value = range.value;
      if (out) out.textContent = range.value;
    };
    range.addEventListener("pointerdown", function() {
      el.classList.add("is-dragging");
    });
    var end = function() {
      el.classList.remove("is-dragging");
    };
    range.addEventListener("pointerup", end);
    range.addEventListener("pointercancel", end);
    range.addEventListener("input", paint);
    paint();
  });
}
