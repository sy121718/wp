// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initMagneticOptions() {
  var els = document.querySelectorAll("[data-magnetic-options]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.mgBound === "1") return;
    el.dataset.mgBound = "1";
    var items = el.querySelectorAll(".sky-mg-item");
    el.addEventListener("click", function(e) {
      var target = e.target;
      const btn = target.closest(".sky-mg-item");
      if (!btn) return;
      items.forEach(function(b) {
        var on = b === btn;
        b.classList.toggle("is-active", on);
        b.setAttribute("aria-checked", on ? "true" : "false");
      });
      el.dispatchEvent(new CustomEvent("sky:magnetic", { bubbles: true, detail: { value: btn.dataset.value } }));
    });
    if (!el.hasAttribute("data-magnetic-tilt")) return;
    var reset = function() {
      el.style.setProperty("--sky-mg-rx", "0deg");
      el.style.setProperty("--sky-mg-ry", "0deg");
    };
    el.addEventListener("pointermove", function(e) {
      var r = el.getBoundingClientRect();
      if (!r.width || !r.height) return;
      var nx = (e.clientX - r.left) / r.width - 0.5;
      var ny = (e.clientY - r.top) / r.height - 0.5;
      el.style.setProperty("--sky-mg-ry", (nx * 12).toFixed(2) + "deg");
      el.style.setProperty("--sky-mg-rx", (-ny * 10).toFixed(2) + "deg");
    });
    el.addEventListener("pointerleave", reset);
  });
}
