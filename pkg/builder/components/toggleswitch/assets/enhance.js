// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initToggleSwitches() {
  var els = document.querySelectorAll("[data-toggle-switch]");
  if (!els.length) return;
  els.forEach(function(el) {
    const btn = el.querySelector(".sky-toggle-track");
    if (!btn) return;
    if (btn.dataset.toggleBound === "1") return;
    btn.dataset.toggleBound = "1";
    var input = el.querySelector('input[type="hidden"]');
    btn.addEventListener("click", function() {
      var next = btn.getAttribute("aria-checked") !== "true";
      btn.setAttribute("aria-checked", next ? "true" : "false");
      if (input) input.value = next ? "1" : "0";
    });
    btn.addEventListener("keydown", function(e) {
      if (e.key === " " || e.key === "Enter") {
        e.preventDefault();
        btn.click();
      }
    });
  });
}
