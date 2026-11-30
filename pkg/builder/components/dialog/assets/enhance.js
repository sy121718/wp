// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initDialogs() {
  var dialogs = document.querySelectorAll("[data-dialog]");
  dialogs.forEach(function(el) {
    if (el.dataset.dialogBound === "1") return;
    el.dataset.dialogBound = "1";
    var close = function() {
      el.removeAttribute("open");
    };
    el.addEventListener("click", function(e) {
      var target = e.target;
      if (target instanceof Element) {
        if (target.closest(".sky-dlg-backdrop") || target.closest("[data-dialog-close]")) {
          close();
        }
      }
    });
    el.addEventListener("keydown", function(e) {
      if (e.key === "Escape" && el.hasAttribute("open")) {
        close();
        var trigger = el.querySelector(".sky-dlg-trigger");
        if (trigger) trigger.focus();
      }
    });
  });
}
