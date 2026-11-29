// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initAspectSwitches() {
  var roots = document.querySelectorAll("[data-aspect-switch]");
  if (!roots.length) return;
  roots.forEach(function(el) {
    if (el.dataset.apBound === "1") return;
    el.dataset.apBound = "1";
    var frame = el.querySelector(".sky-ap-frame");
    var btns = el.querySelectorAll(".sky-ap-btn");
    el.addEventListener("click", function(e) {
      var target = e.target;
      var btn = target.closest(".sky-ap-btn");
      if (!btn || !frame) return;
      var w = Number(btn.dataset.w || 0);
      var h = Number(btn.dataset.h || 0);
      if (w > 0 && h > 0) {
        frame.style.width = w + "px";
        frame.style.height = h + "px";
      }
      btns.forEach(function(b) {
        var on = b === btn;
        b.classList.toggle("is-active", on);
        b.setAttribute("aria-pressed", on ? "true" : "false");
      });
      el.dispatchEvent(new CustomEvent("sky:aspect", { bubbles: true, detail: { ratio: btn.dataset.ratio || "" } }));
    });
  });
}
