// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initSegmented() {
  var els = document.querySelectorAll("[data-segmented]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.segBound === "1") return;
    el.dataset.segBound = "1";
    const items = el.querySelectorAll(".sky-seg-item");
    el.addEventListener("click", function(e) {
      var target = e.target;
      var btn = target.closest(".sky-seg-item");
      if (!btn) return;
      var idx = parseInt(btn.dataset.segIndex || "0", 10);
      el.style.setProperty("--sky-seg-index", String(idx));
      items.forEach(function(b) {
        var on = b === btn;
        b.classList.toggle("is-active", on);
        b.setAttribute("aria-selected", on ? "true" : "false");
      });
      el.dispatchEvent(new CustomEvent("sky:segmented", { bubbles: true, detail: { index: idx } }));
    });
  });
}
