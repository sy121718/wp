// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initBottomSheets() {
  var sheets = document.querySelectorAll("[data-bottom-sheet]");
  if (!sheets.length) return;
  sheets.forEach(function(el) {
    if (el.dataset.bottomSheetBound === "1") return;
    el.dataset.bottomSheetBound = "1";
    el.addEventListener("click", function(e) {
      var target = e.target;
      if (target instanceof Element && target.closest(".sky-bs-backdrop")) {
        el.removeAttribute("open");
      }
    });
    el.addEventListener("keydown", function(e) {
      if (e.key === "Escape" && el.hasAttribute("open")) {
        el.removeAttribute("open");
      }
    });
  });
}
